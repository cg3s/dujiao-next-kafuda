package client

import (
	"context"
	"encoding/json"
	"strings"
	"unicode"

	"github.com/dujiao-next/internal/modules/orbitcard/domain"
)

// Only legacy omission means chatgpt. Preserve new service identifiers for
// review without relabelling them as known services.
func readServiceCode(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "chatgpt", true
	}
	var code string
	if json.Unmarshal(raw, &code) != nil || !readerID.MatchString(code) || code == "all" {
		return "", false
	}
	return code, true
}

func validLabel(value string) bool {
	return len(value) <= 256 && strings.IndexFunc(value, unicode.IsControl) < 0 &&
		!strings.Contains(value, "://") && !strings.ContainsAny(value, "<>@")
}

func (r *reader) Plans(ctx context.Context) (domain.Plans, error) {
	var data struct {
		Enabled  *bool  `json:"enabled"`
		TierID   int64  `json:"tier_id"`
		TierName string `json:"tier_name"`
		Plans    []struct {
			domain.Plan
			Service json.RawMessage `json:"service_code"`
		} `json:"plans"`
	}
	if err := r.read(ctx, "getSubscriptionPlans", readInput{ServiceCode: "all"}, &data); err != nil {
		return domain.Plans{}, err
	}
	if data.Enabled == nil || data.Plans == nil || (!*data.Enabled && len(data.Plans) != 0) ||
		data.TierID < 0 || !validLabel(data.TierName) {
		return domain.Plans{}, invalidData()
	}
	out := domain.Plans{Enabled: *data.Enabled, TierID: data.TierID, TierName: data.TierName, Plans: make([]domain.Plan, 0, len(data.Plans))}
	seen := make(map[string]bool, len(data.Plans))
	for _, row := range data.Plans {
		p := row.Plan
		service, ok := readServiceCode(row.Service)
		// Regions takes only type, so even cross-service duplicates are ambiguous.
		if !ok || !readerID.MatchString(p.Type) || seen[p.Type] || strings.TrimSpace(p.Name) == "" || !validLabel(p.Name) ||
			(p.Category != "" && !readerID.MatchString(p.Category)) || (p.FeeConfigured && p.ServiceFee == nil) {
			return domain.Plans{}, invalidData()
		}
		if p.SeatConfiguration != "" {
			if _, valid := domain.SeatCount(p.SeatConfiguration); !valid || !p.RequiresSeatQuantity {
				return domain.Plans{}, invalidData()
			}
		}
		p.ServiceCode = service
		seen[p.Type] = true
		out.Plans = append(out.Plans, p)
	}
	return out, nil
}

func (r *reader) Regions(ctx context.Context, plan string) ([]domain.Region, error) {
	if !readerID.MatchString(plan) {
		return nil, invalidRead()
	}
	var data struct {
		Type    string `json:"plan_type"`
		Regions []struct {
			Code    string          `json:"code"`
			Default bool            `json:"default"`
			Payment json.RawMessage `json:"payment"`
		} `json:"payment_regions"`
	}
	if err := r.read(ctx, "getSubscriptionPaymentRegions", readInput{PlanType: plan}, &data); err != nil {
		return nil, err
	}
	if data.Type != plan || data.Regions == nil {
		return nil, invalidData()
	}
	seen := make(map[string]bool)
	out := make([]domain.Region, 0, len(data.Regions))
	for _, row := range data.Regions {
		region := domain.Region{Code: row.Code, Default: row.Default}
		if !readerRegion.MatchString(region.Code) {
			return nil, invalidData()
		}
		// The current contract only guarantees code/default. Accept an
		// explicit payment pair on this exact row if supplied. Never guess
		// from a bare amount, account points, plan name or order history.
		var payment domain.Payment
		if len(row.Payment) > 0 && json.Unmarshal(row.Payment, &payment) == nil {
			region.QuotedAmount = payment.Amount.String()
			region.QuotedCurrency = payment.Currency
		}
		if !seen[region.Code] {
			out = append(out, region)
			seen[region.Code] = true
		}
	}
	return out, nil
}

func validOrderRef(ref domain.SubscriptionRef) bool {
	if (ref.TaskNo == "" && ref.ClientOrderNo == "") ||
		(ref.TaskNo != "" && !readerID.MatchString(ref.TaskNo)) ||
		(ref.ClientOrderNo != "" && !readerID.MatchString(ref.ClientOrderNo)) ||
		(ref.PlanType != "" && !readerID.MatchString(ref.PlanType)) ||
		(ref.Region != "" && !readerRegion.MatchString(ref.Region)) {
		return false
	}
	if ref.SeatConfiguration != "" {
		_, valid := domain.SeatCount(ref.SeatConfiguration)
		return valid
	}
	return true
}

func (r *reader) Orders(ctx context.Context, page int) ([]domain.Summary, error) {
	if !validPage(page) {
		return nil, invalidRead()
	}
	var data struct {
		readPage
		Items []struct {
			domain.Summary
			Service  json.RawMessage `json:"service_code"`
			Currency string          `json:"currency"`
		} `json:"items"`
	}
	in := readInput{ServiceCode: "all", Page: page, PageSize: readerPageSize}
	if err := r.read(ctx, "getSubscriptionList", in, &data); err != nil {
		return nil, err
	}
	if data.Items == nil || !data.valid(page, len(data.Items)) {
		return nil, invalidData()
	}
	out := make([]domain.Summary, 0, len(data.Items))
	seen := make(map[string]bool)
	for _, row := range data.Items {
		s := row.Summary
		service, valid := readServiceCode(row.Service)
		if !valid || s.TaskNo == "" || seen[s.TaskNo] || !validOrderRef(s.SubscriptionRef) || s.PlanType == "" ||
			!readerID.MatchString(s.Status) || (s.ServiceFee != nil && row.Currency != "USDT") {
			return nil, invalidData()
		}
		switch s.FeeStatus {
		case domain.FeeNone, domain.FeeFrozen, domain.FeeChargePending, domain.FeeSettled, domain.FeeChargeFailed, domain.FeeReleasePending, domain.FeeReleased:
		default:
			s.FeeStatus = ""
		}
		if s.Stage != "awaiting_captcha" && s.Stage != "captcha_submitted" {
			s.Stage = ""
		}
		s.ServiceCode = service
		seen[s.TaskNo] = true
		out = append(out, s)
	}
	return out, nil
}

func (r *reader) Verify(ctx context.Context, ref domain.SubscriptionRef) (domain.Subscription, error) {
	if !validOrderRef(ref) || (ref.ServiceCode != "" && ref.ServiceCode != "chatgpt" && ref.ServiceCode != "grok") {
		return domain.Subscription{}, invalidRead()
	}
	// Send exactly one lookup key. Keep all other bound identity fields local
	// and require the response to match them before returning any evidence.
	in := readInput{TaskNo: ref.TaskNo}
	if ref.TaskNo == "" {
		in.ClientOrderNo = ref.ClientOrderNo
	}
	var raw json.RawMessage
	if err := r.read(ctx, "getSubscription", in, &raw); err != nil {
		return domain.Subscription{}, err
	}
	return domain.ParseSubscriptionDetail(raw, ref)
}
