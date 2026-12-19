package application

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/review/contract"
	"github.com/dujiao-next/internal/modules/review/domain"
	settings "github.com/dujiao-next/internal/modules/settings/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/jsonslice"
)

var (
	ErrInput     = errors.New("invalid review input")
	ErrDisabled  = errors.New("review unavailable")
	ErrSensitive = errors.New("sensitive review content")
	privateText  = regexp.MustCompile(`(?i)@|＠|https?://|www\.|(?:\d[ -]?){11}|DJ[0-9]{6,}|(?:access|refresh|session)[_-]?token|(?:password|secret|authorization|api[_-]?key|密码|密碼|验证码|驗證碼|口令|密钥|金鑰|cvv|cvc|otp)["'\s]*(?:[:=：是为為]|\s)\s*\S+|bearer\s+\S+|[a-z0-9_-]{32,}|eyJ[a-z0-9_-]{10,}\.|sk-[a-z0-9_-]{12,}|(?:验证码|驗證碼)\d{4,8}|[<>]`)
)

type Service struct {
	Store         contract.Store
	Settings      settings.Store
	ProductActive func(uint) (bool, error)
}

type Config struct {
	Enabled       bool   `json:"enabled"`
	GuestEnabled  bool   `json:"guest_enabled"`
	AllowEdit     bool   `json:"allow_edit"`
	ReviewDays    int    `json:"review_days"`
	Moderation    string `json:"moderation"`
	MaxLength     int    `json:"max_length"`
	LowRating     int    `json:"low_rating"`
	RewardEnabled bool   `json:"reward_enabled"`
	RewardChances int    `json:"reward_chances"`
}

func (c Config) valid() bool {
	return c.ReviewDays >= 0 && c.ReviewDays <= 365 && (c.Moderation == "manual" || c.Moderation == "auto") && c.MaxLength >= 1 && c.MaxLength <= 500 && c.LowRating >= 1 && c.LowRating <= 4 && c.RewardChances >= 1 && c.RewardChances <= 10
}
func (s *Service) Config() (Config, error) {
	cfg := Config{Enabled: true, GuestEnabled: true, AllowEdit: true, Moderation: "manual", MaxLength: 200, LowRating: 3, RewardChances: 1}
	raw, found, err := s.Settings.GetByKey(constants.SettingKeyReviews)
	if err != nil || !found {
		return cfg, err
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return cfg, err
	}
	if json.Unmarshal(b, &cfg) != nil || !cfg.valid() {
		return Config{}, ErrInput
	}
	return cfg, nil
}
func (s *Service) SaveConfig(cfg Config) error {
	if !cfg.valid() {
		return ErrInput
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var raw jsonmap.JSON
	if err = json.Unmarshal(b, &raw); err != nil {
		return err
	}
	_, err = s.Settings.Upsert(constants.SettingKeyReviews, raw)
	return err
}

type Input struct {
	ProductID uint     `json:"product_id"`
	Rating    int      `json:"rating"`
	Tags      []string `json:"tags"`
	Content   string   `json:"content"`
	Version   uint     `json:"version"`
}

func validateText(text string, limit int) error {
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > limit {
		return ErrInput
	}
	if privateText.MatchString(text) || strings.IndexFunc(text, func(r rune) bool {
		return (unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t') || unicode.Is(unicode.Bidi_Control, r)
	}) >= 0 {
		return ErrSensitive
	}
	return nil
}

func (in Input) validate(cfg Config) error {
	if in.ProductID == 0 || in.Rating < 1 || in.Rating > 5 || len(in.Tags) > 3 {
		return ErrInput
	}
	for i, tag := range in.Tags {
		if slices.Contains(in.Tags[:i], tag) {
			return ErrInput
		}
		switch tag {
		case "fast", "clear", "helpful", "value", "slow", "unclear", "invoice", "support":
		default:
			return ErrInput
		}
	}
	return validateText(in.Content, cfg.MaxLength)
}

func canReview(item contract.Item, existing bool, cfg Config, now time.Time) bool {
	return (!existing || cfg.AllowEdit) && (cfg.ReviewDays == 0 || (!item.DeliveredAt.IsZero() && now.Before(item.DeliveredAt.AddDate(0, 0, cfg.ReviewDays))))
}

func (s *Service) Submit(actor contract.Actor, in Input) (OrderView, error) {
	cfg, err := s.Config()
	if err != nil {
		return OrderView{}, err
	}
	if !cfg.Enabled || (actor.UserID == 0 && !cfg.GuestEnabled) {
		return OrderView{}, ErrDisabled
	}
	in.Content = strings.TrimSpace(in.Content)
	if err = in.validate(cfg); err != nil {
		return OrderView{}, err
	}
	err = s.Store.WithinOrder(actor, func(order *contract.Order, tx contract.Writer) error {
		now := time.Now().UTC()
		index := slices.IndexFunc(order.Items, func(item contract.Item) bool { return item.ProductID == in.ProductID })
		if index < 0 {
			return ErrDisabled
		}
		item := order.Items[index]
		rows, e := tx.ForOrder(order.ID)
		if e != nil {
			return e
		}
		existing := slices.IndexFunc(rows, func(r domain.Review) bool { return r.ProductID == in.ProductID })
		if !canReview(item, existing >= 0, cfg, now) {
			return ErrDisabled
		}
		var r domain.Review
		if existing >= 0 {
			r = rows[existing]
		}
		if r.Version != in.Version {
			return contract.ErrConflict
		}
		if existing < 0 {
			r = domain.Review{OrderID: order.ID, OrderNo: order.No, ProductID: in.ProductID, SKULabel: item.SKULabel, PlanGroup: item.Group, Alias: rand.Text()[:4]}
			for _, key := range []string{"zh-CN", "zh-TW", "en-US"} {
				if title, ok := item.Title[key].(string); ok && title != "" {
					r.ProductTitle = title
					break
				}
			}
			// The first review on the parent is the only opportunity to grant.
			// A later campaign, edit, rejection, or another product cannot re-award it.
			if len(rows) == 0 && cfg.RewardEnabled && order.UserID != 0 {
				issued, e := tx.Grant(order, cfg.RewardChances, now)
				if e != nil {
					return e
				}
				if issued {
					r.RewardOrderID = &order.ID
				}
			}
		}
		r.Rating = in.Rating
		r.Tags = append(jsonslice.Strings{}, in.Tags...)
		r.Content = in.Content
		r.Reason, r.Reply, r.ModeratorID, r.ReplyAdminID = "", "", 0, 0
		switch {
		case in.Content == "" && len(in.Tags) == 0:
			r.Status = domain.Rating
		case cfg.Moderation == "auto":
			r.Status = domain.Published
		default:
			r.Status = domain.Pending
		}
		return tx.SaveReview(&r)
	})
	if err != nil {
		return OrderView{}, err
	}
	return s.Order(actor)
}

type Decision struct {
	Version uint    `json:"version"`
	Action  string  `json:"action"`
	Reason  string  `json:"reason"`
	Reply   *string `json:"reply"`
}

func (s *Service) Moderate(admin, id uint, d Decision, reply bool) error {
	if admin == 0 || id == 0 {
		return ErrInput
	}
	r, err := s.Store.Find(id)
	if err != nil {
		return err
	}
	if r.Version != d.Version {
		return contract.ErrConflict
	}
	switch {
	case reply:
		if d.Reply == nil || r.Status != domain.Published {
			return ErrInput
		}
		body := strings.TrimSpace(*d.Reply)
		if err := validateText(body, 200); err != nil {
			return err
		}
		r.Reply, r.ReplyAdminID = body, admin
	case d.Action == "approve" && r.Status == domain.Pending:
		r.Status, r.ModeratorID = domain.Published, admin
	case d.Action == "return" && (r.Status == domain.Pending || r.Status == domain.Published):
		reason := strings.TrimSpace(d.Reason)
		if reason == "" {
			return ErrInput
		}
		if err := validateText(reason, 200); err != nil {
			return err
		}
		r.Status, r.Reason, r.ModeratorID = domain.Returned, reason, admin
		r.Reply, r.ReplyAdminID = "", 0
	default:
		return ErrInput
	}
	return s.Store.SaveReview(r)
}
