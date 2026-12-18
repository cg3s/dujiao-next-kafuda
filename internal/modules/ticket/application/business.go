package application

import (
	"slices"
	"strings"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
)

type Businesses struct {
	Order     bool `json:"order"`
	Consult   bool `json:"consult"`
	Wallet    bool `json:"wallet"`
	SMS       bool `json:"sms"`
	Lottery   bool `json:"lottery"`
	Affiliate bool `json:"affiliate"`
}

func (b Businesses) hasServices() bool {
	return b.Consult || b.Wallet || b.SMS || b.Lottery || b.Affiliate
}

func (b Businesses) enabled(k string) bool {
	switch k {
	case "order":
		return b.Order
	case "consult":
		return b.Consult
	case "wallet":
		return b.Wallet
	case "sms":
		return b.SMS
	case "lottery":
		return b.Lottery
	case "affiliate":
		return b.Affiliate
	}
	return false
}

func (c Config) intakeValid() bool {
	if c.Businesses.Order {
		return len(c.Categories) > 0 && (c.MemberEnabled || c.GuestEnabled)
	}
	return c.MemberEnabled && c.Businesses.hasServices()
}

// Turning off any of these flags stops new requests only. History, replies
// and image downloads continue to use the original authenticated owner.
func (x access) memberIntake() Businesses {
	if x.actor.AdminID != 0 || x.actor.UserID == 0 || !x.cfg.MemberEnabled || x.cfg.Mode != "open" || x.scope.OrderNos != nil {
		return Businesses{}
	}
	return x.cfg.Businesses
}

var serviceChannels = []string{"consult", "wallet", "sms", "lottery", "affiliate"}
var serviceCategories = map[string][]string{
	"consult":   {"account", "purchase", "balance", "affiliate", "enterprise", "feedback", "other"},
	"wallet":    {"recharge_missing", "recharge_amount", "recharge_duplicate", "other"},
	"sms":       {"sms_timeout", "sms_unusable", "sms_refund", "sms_charge", "other"},
	"lottery":   {"chances_missing", "chances_wrong", "prize_missing", "coupon_issue", "other"},
	"affiliate": {"invite_missing", "commission_missing", "commission_amount", "withdraw_issue", "other"},
}

func knownCategory(k string) bool {
	if slices.Contains(categories, k) {
		return true
	}
	for _, keys := range serviceCategories {
		if slices.Contains(keys, k) {
			return true
		}
	}
	return false
}

func referenceChannel(kind string) string {
	switch kind {
	case "recharge":
		return "wallet"
	case "sms_order":
		return "sms"
	case "draw", "grant", "lottery_order":
		return "lottery"
	case "profile", "commission", "withdraw":
		return "affiliate"
	}
	return ""
}

func validLink(c Command) bool {
	if !slices.Contains(serviceCategories[c.Business], c.Category) {
		return false
	}
	if c.ReferenceType == "" {
		if c.ReferenceNo != "" {
			return false
		}
		switch c.Business {
		case "consult":
			return true
		case "lottery":
			return c.Category == "chances_missing" || c.Category == "chances_wrong" || c.Category == "other"
		case "affiliate":
			return c.Category == "invite_missing" || c.Category == "commission_missing" || c.Category == "other"
		}
		return false
	}
	if c.Business != referenceChannel(c.ReferenceType) || !orderPattern.MatchString(c.ReferenceNo) {
		return false
	}
	switch c.ReferenceType {
	case "lottery_order", "grant":
		return c.Category == "chances_missing" || c.Category == "chances_wrong" || c.Category == "other"
	case "commission":
		return c.Category == "commission_missing" || c.Category == "commission_amount" || c.Category == "other"
	case "withdraw":
		return c.Category == "withdraw_issue" || c.Category == "other"
	case "profile":
		return c.Category == "invite_missing" || c.Category == "commission_missing" || c.Category == "other"
	}
	return true
}

// Sources is a read-only picker. The actor, not the query string, supplies
// the member ID. The same lookup is repeated on submit, before the write tx.
func (s *Service) ListSources(a Actor, kind, ref string, page, size int) (contract.SourcePage, error) {
	empty := contract.SourcePage{Items: []contract.Source{}}
	x, err := s.authorize(a)
	if err != nil {
		return empty, err
	}
	if !x.memberIntake().enabled(referenceChannel(kind)) || s.Sources == nil {
		return empty, ErrUnavailable
	}
	if a.OrderNo != "" || page < 1 || page > 1000000 || size < 1 || size > 50 || (ref != "" && !orderPattern.MatchString(ref)) {
		return empty, ErrInvalid
	}
	result, err := s.Sources(contract.SourceQuery{UserID: a.UserID, Type: kind, Reference: ref, Page: page, PageSize: size})
	if err != nil {
		return empty, err
	}
	if result.Items == nil {
		return empty, nil
	}
	return result, nil
}

type subject struct {
	business, reference string
	target              Target
}

func (s *Service) resolveSubject(x access, c Command) (*subject, error) {
	if x.actor.AdminID != 0 {
		return nil, ErrMissing
	}
	if x.order != nil {
		if (c.Business != "" && c.Business != "order") || c.ReferenceType != "" || c.ReferenceNo != "" {
			return nil, ErrInvalid
		}
		target := x.order.target(c.TargetType, c.TargetID)
		if target == nil {
			return nil, ErrInvalid
		}
		if !slices.Contains(x.available(target), c.Category) {
			return nil, ErrUnavailable
		}
		return &subject{business: "order", target: *target}, nil
	}
	if c.Business == "order" || c.TargetType != "" || c.TargetID != 0 {
		return nil, ErrInvalid
	}
	if !x.memberIntake().enabled(c.Business) {
		return nil, ErrUnavailable
	}
	if !validLink(c) {
		return nil, ErrInvalid
	}

	// Non-order tickets reserve their active slot by record, or by member
	// for unlinked requests. Neither key can overlap a storefront order.
	target := Target{Kind: c.Business, ID: x.actor.UserID}
	if c.ReferenceType == "" {
		return &subject{business: c.Business, target: target}, nil
	}
	if s.Sources == nil {
		return nil, ErrUnavailable
	}
	rows, err := s.Sources(contract.SourceQuery{UserID: x.actor.UserID, Type: c.ReferenceType, Reference: c.ReferenceNo, Page: 1, PageSize: 1})
	if err != nil {
		return nil, err
	}
	if len(rows.Items) != 1 {
		return nil, ErrSourceMissing
	}
	r := rows.Items[0]
	if r.ID == 0 || r.Type != c.ReferenceType || r.Reference != c.ReferenceNo {
		return nil, ErrSourceMissing
	}
	target.Kind, target.ID, target.Name = r.Type, r.ID, strings.TrimSpace(r.Title)
	return &subject{business: c.Business, reference: r.Reference, target: target}, nil
}

// The linked record is re-read using its immutable ID and the original
// requester. A deleted or inaccessible record must not hide the conversation.
func (s *Service) linkedSource(a Actor, t *domain.Ticket) *contract.Source {
	if t.ReferenceNo == "" || t.UserID == 0 || t.OrderID != 0 || s.Sources == nil || referenceChannel(t.TargetType) != t.Business {
		return nil
	}
	q := contract.SourceQuery{UserID: t.UserID, Type: t.TargetType, ID: t.TargetID, Page: 1, PageSize: 1}
	if a.AdminID != 0 {
		if s.SourcePermission == nil || !s.SourcePermission(a.AdminID, t.TargetType) {
			return nil
		}
		q.IncludeFinance = t.TargetType == "commission"
	}
	page, err := s.Sources(q)
	if err != nil || len(page.Items) != 1 {
		return nil
	}
	r := page.Items[0]
	if r.ID != t.TargetID || r.Type != t.TargetType || r.Reference != t.ReferenceNo {
		return nil
	}
	return &r
}
