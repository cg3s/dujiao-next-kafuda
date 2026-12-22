package application

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"strings"
	"time"
)

type PreviewRules struct {
	d.Rules
	Budget string `json:"budget"`
}

type Form struct {
	d.Rules
	ID          uint          `json:"id"`
	CampaignID  uint          `json:"campaign_id"`
	GroupID     string        `json:"group_id"`
	OrderNo     string        `json:"order_no"`
	RuleVersion int           `json:"rule_version"`
	Version     int           `json:"version"`
	StartsAt    time.Time     `json:"starts_at"`
	EndsAt      time.Time     `json:"ends_at"`
	Budget      string        `json:"budget"`
	Preview     *PreviewRules `json:"rules,omitempty"`
	Status      string        `json:"status"`
	Reason      string        `json:"reason"`
	Action      string        `json:"action"`
	Approve     bool          `json:"approve"`
	Visible     bool          `json:"public"`
	Select      bool          `json:"select"`
	Token       string        `json:"token"`
	Visitor     string        `json:"visitor_key"`
	Affiliate   string        `json:"affiliate_code"`
}
type Command struct {
	ReadOnly                    bool
	Op, Key, Digest, ID, Cookie string
	User, Admin                 uint
	Finance                     bool
	Form                        Form
	Controls                    d.Controls
	Preference                  d.Preference
	Query                       map[string]string
	Page, Limit                 int
	Now                         time.Time
}
type Result struct {
	Body   any
	Cookie string
}
type Repository interface{ Run(Command) (Result, error) }
type Service struct{ Store Repository }

func Hash(s string) string { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }
func (s Service) Execute(c Command, raw []byte, write bool) (Result, error) {
	if c.Page < 1 || c.Page > 100000 {
		c.Page = 1
	}
	if c.Limit < 1 || c.Limit > 100 {
		c.Limit = 20
	}
	c.Now = time.Now().UTC()
	if write {
		if len(raw) > 65536 {
			return Result{}, d.ErrInvalid
		}
		var dst any = &c.Form
		switch c.Op {
		case "controls.update":
			dst = &c.Controls
		case "preferences.update":
			dst = &c.Preference
		case "accept", "resolve":
			var in struct {
				ID          string `json:"id"`
				Token       string `json:"token"`
				Select      bool   `json:"select"`
				Public      bool   `json:"public"`
				Visitor     string `json:"visitor_key"`
				Affiliate   string `json:"affiliate_code"`
				RuleVersion int    `json:"rule_version"`
			}
			if json.Unmarshal(raw, &in) != nil {
				return Result{}, d.ErrInvalid
			}
			c.ID = in.ID
			c.Form.Token = in.Token
			c.Form.Select = in.Select
			c.Form.Visible = in.Public
			c.Form.Visitor = in.Visitor
			c.Form.Affiliate = in.Affiliate
			c.Form.RuleVersion = in.RuleVersion
			dst = nil
		}
		if dst != nil && json.Unmarshal(raw, dst) != nil {
			return Result{}, d.ErrInvalid
		}
		if c.Op == "preview" && c.Form.Preview != nil && c.ReadOnly {
			return Result{}, d.ErrEligibility
		}
		if c.Op == "controls.update" {
			var reason struct {
				Reason string `json:"reason"`
			}
			_ = json.Unmarshal(raw, &reason)
			c.Form.Reason = reason.Reason
		}
		c.Form.Reason = strings.TrimSpace(c.Form.Reason)
		if len(c.Form.Reason) > 500 {
			return Result{}, d.ErrInvalid
		}
		if c.Op != "resolve" && c.Op != "preview" {
			if strings.TrimSpace(c.Key) == "" || len(c.Key) > 160 {
				return Result{}, d.ErrInvalid
			}
			c.Digest = Hash(c.Op + "|" + c.ID + "|" + string(raw))
		}
	}
	return s.Store.Run(c)
}
