package application

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dujiao-next/internal/constants"
	settings "github.com/dujiao-next/internal/modules/settings/contract"
	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

const site = "main"

var (
	ErrUnavailable   = errors.New("ticket unavailable")
	ErrInvalid       = errors.New("invalid ticket request")
	ErrSensitive     = errors.New("sensitive content")
	ErrMissing       = errors.New("ticket not found")
	ErrSourceMissing = errors.New("ticket reference not found")
	ErrLimited       = errors.New("ticket rate limit")
	ErrOwner         = errors.New("ticket assigned to another agent")
	ErrClosed        = errors.New("ticket closed")
	categories       = []string{"payment", "direct", "delivery", "invoice", "refund", "other"}
	keyPattern       = regexp.MustCompile(`^[A-Za-z0-9_.:-]{8,80}$`)
	orderPattern     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	merchantNumber   = regexp.MustCompile(`(?i)\bDJ[0-9]{16,24}\b`)
	sensitive        = regexp.MustCompile(`(?i)(?:access[_-]?token|refresh[_-]?token|session[_-]?token|authorization|password|api[_-]?key|密码|密碼|验证码|驗證碼|口令|密钥|金鑰|cvv|cvc|otp|verification code)["'\s]*(?:[:=：是为為]|\s)\s*["']?\S+|bearer\s+\S+|eyJ[A-Za-z0-9_-]{15,}\.|sk-[A-Za-z0-9_-]{15,}|(?:\d[ -]?){15}\d|(?:验证码|驗證碼)\d{4,8}`)
)

type Config struct {
	Businesses              Businesses    `json:"businesses"`
	Mode                    string        `json:"mode"`
	MemberEnabled           bool          `json:"member_enabled"`
	GuestEnabled            bool          `json:"guest_enabled"`
	Categories              []string      `json:"categories"`
	AutoCloseHours          int           `json:"auto_close_hours"`
	EmailEnabled            bool          `json:"email_enabled"`
	Gray                    bool          `json:"gray"`
	UserIDs                 []uint        `json:"user_ids"`
	OrderNos                []string      `json:"order_nos"`
	AttachmentsEnabled      bool          `json:"attachments_enabled"`
	AttachmentRetentionDays int           `json:"attachment_retention_days"`
	Hours                   BusinessHours `json:"hours"`
	ResponseMinutes         int           `json:"response_minutes"`
	UrgentMinutes           int           `json:"urgent_minutes"`
	OpsEvents               []string      `json:"ops_events"`
	QuickReplies            []QuickReply  `json:"quick_replies"`
}

type Actor struct {
	AdminID, UserID          uint
	OrderNo, Email, Password string
}

func (a Actor) identity() (string, uint) {
	if a.AdminID != 0 {
		return domain.RoleStaff, a.AdminID
	}
	return domain.RoleUser, a.UserID
}

type Agent struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
}

// Order carries only the safe display fields and validated order targets.
type Order struct {
	ID            uint       `json:"-"`
	No            string     `json:"-"`
	Targets       []Target   `json:"-"`
	Status        string     `json:"status"`
	Currency      string     `json:"currency"`
	Amount        string     `json:"amount"`
	PaidAt        *time.Time `json:"paid_at,omitempty"`
	Region        string     `json:"region,omitempty"`
	DirectStatus  string     `json:"direct_status,omitempty"`
	InvoiceStatus string     `json:"invoice_status,omitempty"`
}
type Target struct {
	Kind                 string
	OrderNo              string
	ID                   uint
	Name, Region, Direct string
	SourceID             uint
}

func (o *Order) target(kind string, id uint) *Target {
	for i := range o.Targets {
		t := &o.Targets[i]
		if t.Kind == kind && (t.ID == id || kind == "order" && id == 0) {
			return t
		}
	}
	return nil
}

type Dependencies struct {
	Sources          func(contract.SourceQuery) (contract.SourcePage, error)
	SourcePermission func(adminID uint, kind string) bool
	Store            contract.Store
	Settings         settings.Store
	Order            func(Actor) (*Order, error)
	Progress         func(context.Context, Target) string
	Agents           func() ([]Agent, error)
	Notify           func(context.Context, domain.Ticket, BuyerNotice) error
	NotifyOperators  func(context.Context, OperatorNotice, []string) ([]string, error)
	StaffEvents      func() []string
	NotifyStaff      func(context.Context, uint, string, []string) ([]string, error)
}
type Service struct {
	Dependencies
	now func() time.Time
}

func New(d Dependencies) *Service {
	return &Service{Dependencies: d, now: func() time.Time { return time.Now().UTC() }}
}

func defaultConfig() Config {
	return Config{
		Businesses: Businesses{Order: true},
		Mode:       "off", MemberEnabled: true, Categories: slices.Clone(categories), AutoCloseHours: 72, UserIDs: []uint{}, OrderNos: []string{},
		AttachmentRetentionDays: 30, ResponseMinutes: 120, UrgentMinutes: 30,
		Hours:     BusinessHours{Timezone: "Asia/Shanghai", Weekdays: []int{1, 2, 3, 4, 5}, Start: "09:00", End: "18:00"},
		OpsEvents: []string{}, QuickReplies: []QuickReply{},
	}
}
func (s *Service) Config() (Config, error) {
	raw, ok, err := s.Settings.GetByKey(constants.SettingKeyTickets)
	if err != nil || !ok {
		return defaultConfig(), err
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return defaultConfig(), err
	}
	// Fill fields missing from settings written by the original ticket release.
	cfg := defaultConfig()
	if err = json.Unmarshal(data, &cfg); err != nil || !cfg.valid() {
		return defaultConfig(), ErrInvalid
	}
	return cfg, nil
}

func (c Config) valid() bool {
	if c.Mode != "off" && c.Mode != "open" && c.Mode != "paused" {
		return false
	}
	if c.AutoCloseHours < 0 || c.AutoCloseHours > 8760 || len(c.UserIDs) > 200 || len(c.OrderNos) > 200 || len(c.Categories) > len(categories) {
		return false
	}
	if c.Gray && len(c.UserIDs)+len(c.OrderNos) == 0 {
		return false
	}
	if c.Mode == "open" && !c.intakeValid() {
		return false
	}
	for i, k := range c.Categories {
		if !slices.Contains(categories, k) || slices.Contains(c.Categories[:i], k) {
			return false
		}
	}
	for _, v := range c.OrderNos {
		if !orderPattern.MatchString(v) {
			return false
		}
	}
	return !slices.Contains(c.UserIDs, 0) && c.validSupportOptions()
}
func (s *Service) SaveConfig(c Config) error {
	if !c.valid() {
		return ErrInvalid
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	var m jsonmap.JSON
	if err = json.Unmarshal(raw, &m); err != nil {
		return err
	}
	_, err = s.Settings.Upsert(constants.SettingKeyTickets, m)
	return err
}

func (s *Service) PublicConfig() map[string]any {
	cfg, err := s.Config()
	if err != nil {
		cfg = defaultConfig()
	}
	return map[string]any{"mode": cfg.Mode, "member_enabled": cfg.MemberEnabled, "guest_enabled": cfg.GuestEnabled, "categories": cfg.Categories, "gray": cfg.Gray, "attachments_enabled": cfg.AttachmentsEnabled, "businesses": cfg.Businesses}
}

type access struct {
	staffEvents []string
	subject     *subject
	actor       Actor
	scope       contract.Scope
	cfg         Config
	order       *Order
}

func (s *Service) authorize(a Actor) (access, error) {
	x := access{actor: a, scope: contract.Scope{Site: site, UserID: a.UserID, AdminID: a.AdminID}}
	cfg, err := s.Config()
	if err != nil {
		return x, err
	}
	x.cfg = cfg
	if a.AdminID != 0 {
		return x, nil
	}
	if cfg.Mode == "off" {
		return x, ErrUnavailable
	}
	if cfg.Gray && !slices.Contains(cfg.UserIDs, a.UserID) {
		x.scope.OrderNos = append([]string{}, cfg.OrderNos...)
	}
	if a.OrderNo == "" {
		if a.UserID == 0 {
			return x, ErrMissing
		}
		return x, nil
	}
	if !orderPattern.MatchString(a.OrderNo) || a.UserID == 0 && (a.Email == "" || a.Password == "") {
		return x, ErrMissing
	}
	o, err := s.Order(a)
	if err != nil {
		return x, err
	}
	if o == nil || o.ID == 0 || x.scope.OrderNos != nil && !slices.Contains(x.scope.OrderNos, o.No) {
		return x, ErrMissing
	}
	x.scope.OrderID = o.ID
	x.order = o
	return x, nil
}

func (x access) available(target *Target) []string {
	allowed := []string{}
	if x.order == nil || !x.cfg.Businesses.Order || x.cfg.Mode != "open" || x.actor.UserID == 0 && !x.cfg.GuestEnabled || x.actor.UserID != 0 && !x.cfg.MemberEnabled {
		return allowed
	}
	for _, k := range x.cfg.Categories {
		if k == "direct" && (target == nil || target.Direct == "") {
			continue
		}
		if k == "invoice" && x.order.InvoiceStatus == "" {
			continue
		}
		allowed = append(allowed, k)
	}
	return allowed
}

func validateText(body string, min, max int) error {
	if n := utf8.RuneCountInString(body); n < min || n > max || strings.ContainsRune(body, 0) {
		return ErrInvalid
	}
	if sensitive.MatchString(merchantNumber.ReplaceAllString(body, "")) {
		return ErrSensitive
	}
	return nil
}
