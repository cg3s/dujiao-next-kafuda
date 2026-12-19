package application

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dujiao-next/internal/crypto"
	settings "github.com/dujiao-next/internal/modules/settings/contract"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
)

var (
	ErrWebhook   = errors.New("webhook_active")
	ErrStorage   = errors.New("storage")
	tokenPattern = regexp.MustCompile(`^[1-9][0-9]{0,18}:[a-zA-Z0-9_-]{20,220}$`)
	tokenInText  = regexp.MustCompile(`[1-9][0-9]{0,18}:[a-zA-Z0-9_-]{20,}`)
)

type Service struct {
	content   func() (settings.TelegramContent, error)
	store     contract.Store
	telegram  contract.Telegram
	data      contract.Data
	staff     contract.Staff
	translate func(string, string) string
	key       []byte
	wake      chan struct{}
}

func New(store contract.Store, api contract.Telegram, data contract.Data, secret string, translate func(string, string) string) *Service {
	s := &Service{store: store, telegram: api, data: data, translate: translate, wake: make(chan struct{}, 1)}
	if strings.TrimSpace(secret) != "" {
		s.key = crypto.DeriveKey("shopbot:" + secret)
	}
	return s
}

// AttachStaff runs during bootstrap, before either HTTP or polling starts.
func (s *Service) AttachStaff(staff contract.Staff) { s.staff = staff }

type StaffSettings struct {
	StaffEnabled     bool `json:"staff_enabled"`
	StaffCreated     bool `json:"staff_created"`
	StaffReply       bool `json:"staff_reply"`
	StaffOverdue     bool `json:"staff_overdue"`
	StaffAttachments bool `json:"staff_attachments"`
}

type Preferences struct {
	*StaffSettings
	Enabled              bool              `json:"enabled"`
	SiteURL              string            `json:"site_url"`
	Welcome              map[string]string `json:"welcome"`
	NotificationsEnabled bool              `json:"notifications_enabled"`
}
type Input struct {
	Preferences
	BotToken string `json:"bot_token"`
}
type View struct {
	Preferences
	Configured bool   `json:"bot_token_configured"`
	Username   string `json:"bot_username"`
	Status     string `json:"status"`
	LastSeenAt string `json:"last_seen_at,omitempty"`
	LastError  string `json:"last_error,omitempty"`
}
type Inspection struct {
	Username      string `json:"bot_username"`
	WebhookActive bool   `json:"webhook_active"`
}

func view(c domain.Config) View {
	v := View{Preferences: Preferences{Enabled: c.Enabled, SiteURL: c.SiteURL, NotificationsEnabled: c.NotificationsEnabled,
		StaffSettings: &StaffSettings{StaffEnabled: c.StaffEnabled, StaffCreated: !c.StaffSkipCreated, StaffReply: !c.StaffSkipReply, StaffOverdue: !c.StaffSkipOverdue, StaffAttachments: c.StaffAttachments},
		Welcome:       map[string]string{"zh-CN": c.WelcomeCN, "zh-TW": c.WelcomeTW, "en-US": c.WelcomeEN}},
		Configured: c.TokenEncrypted != "", Username: c.BotUsername, Status: "disabled", LastError: c.LastError}
	if c.LastSeenAt > 0 {
		v.LastSeenAt = time.Unix(c.LastSeenAt, 0).UTC().Format(time.RFC3339)
	}
	if c.Enabled {
		v.Status = "starting"
		if c.LastError != "" {
			v.Status = "error"
		} else if c.LastSeenAt > 0 && c.LeaseUntil > time.Now().Unix() {
			v.Status = "running"
		}
	}
	return v
}
func (s *Service) Settings() (View, error) {
	cfg, err := s.store.Config()
	if err != nil {
		return View{}, ErrStorage
	}
	if s.content != nil && !cfg.WelcomeSet {
		content, err := s.content()
		if err == nil {
			applyWelcome(&cfg, content)
		}
	}
	return view(cfg), nil
}

func (s *Service) token(c domain.Config, input string) (string, error) {
	token := strings.TrimSpace(input)
	if token == "" && c.TokenEncrypted != "" {
		var err error
		token, err = crypto.Decrypt(s.key, c.TokenEncrypted)
		if err != nil {
			return "", ErrStorage
		}
	}
	if !tokenPattern.MatchString(token) {
		return "", contract.ErrToken
	}
	return token, nil
}
func (s *Service) Test(ctx context.Context, input string) (Inspection, error) {
	c, err := s.store.Config()
	if err != nil {
		return Inspection{}, ErrStorage
	}
	token, err := s.token(c, input)
	if err != nil {
		return Inspection{}, err
	}
	info, err := s.telegram.Inspect(ctx, token)
	if err != nil {
		return Inspection{}, err
	}
	return Inspection{Username: info.Username, WebhookActive: info.WebhookActive}, nil
}

func root(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 512 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || strings.ContainsAny(raw, "?#\\") || u.RawPath != "" {
		return "", contract.ErrInvalidInput
	}
	return "https://" + u.Host, nil
}

func (s *Service) Save(ctx context.Context, in Input) (View, error) {
	c, err := s.store.Config()
	if err != nil {
		return View{}, ErrStorage
	}
	site, err := root(in.SiteURL)
	if err != nil || (in.Enabled && site == "") {
		return View{}, contract.ErrInvalidInput
	}
	for lang, msg := range in.Welcome {
		if (lang != "zh-CN" && lang != "zh-TW" && lang != "en-US") || utf8.RuneCountInString(msg) > 600 || strings.ContainsRune(msg, 0) || tokenInText.MatchString(msg) {
			return View{}, contract.ErrInvalidInput
		}
	}
	changed := strings.TrimSpace(in.BotToken) != ""
	reset := !in.Enabled || !c.Enabled || changed
	if changed || in.Enabled {
		if len(s.key) == 0 {
			return View{}, ErrStorage
		}
		token, err := s.token(c, in.BotToken)
		if err != nil {
			return View{}, err
		}
		if changed {
			c.TokenEncrypted, err = crypto.Encrypt(s.key, token)
			if err != nil {
				return View{}, ErrStorage
			}
			c.BotUsername, c.BotID = "", 0
		}
		if in.Enabled && reset {
			info, err := s.telegram.Inspect(ctx, token)
			if err != nil {
				return View{}, err
			}
			if info.WebhookActive {
				return View{}, ErrWebhook
			}
			if info.ID <= 0 || info.Username == "" {
				return View{}, contract.ErrToken
			}
			c.BotUsername, c.BotID = info.Username, info.ID
		}
	}
	c.Enabled, c.SiteURL, c.NotificationsEnabled = in.Enabled, site, in.NotificationsEnabled
	if in.StaffSettings != nil {
		c.StaffEnabled, c.StaffAttachments = in.StaffEnabled, in.StaffAttachments
		c.StaffSkipCreated, c.StaffSkipReply, c.StaffSkipOverdue = !in.StaffCreated, !in.StaffReply, !in.StaffOverdue
	}
	c.WelcomeSet = true
	c.WelcomeCN, c.WelcomeTW, c.WelcomeEN = strings.TrimSpace(in.Welcome["zh-CN"]), strings.TrimSpace(in.Welcome["zh-TW"]), strings.TrimSpace(in.Welcome["en-US"])
	if reset {
		c.ActivatedAt = time.Now().Unix()
		c.NextOffset, c.LastUpdateAt = 0, 0
	}
	c.Worker, c.LastError, c.LeaseUntil, c.LastSeenAt = "", "", 0, 0
	if err = s.store.Save(c, c.Version, reset); err != nil {
		return View{}, ErrStorage
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return view(c), nil
}

// ActiveBroadcastBot only resolves the enabled, verified store identity.
// Never use a channel client or the notification center as a fallback.
func (s *Service) ActiveBroadcastBot() (int64, string, error) {
	c, err := s.store.Config()
	if err != nil {
		return 0, "", ErrStorage
	}
	if !c.Enabled || c.BotID <= 0 || len(s.key) == 0 {
		return 0, "", contract.ErrUnavailable
	}
	token, err := s.token(c, "")
	if err != nil {
		return 0, "", err
	}
	return c.BotID, token, nil
}
