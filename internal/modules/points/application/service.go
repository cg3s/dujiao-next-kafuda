package application

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dujiao-next/internal/crypto"
	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	uploadcontract "github.com/dujiao-next/internal/modules/upload/contract"
)

type Service struct {
	store contract.Store
	key   []byte
	now   func() time.Time
}

func New(store contract.Store, secret string) *Service {
	s := &Service{store: store, now: time.Now}
	switch strings.TrimSpace(secret) {
	case "", "change-me-32-byte-secret-key!!", "your-secret-key-change-in-production-please":
		// Allow the rest of the store to start without enabling insecure imports.
	default:
		s.key = crypto.DeriveKey("points/v1/" + secret)
	}
	return s
}

func (s *Service) sign(purpose, text string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(purpose))
	mac.Write([]byte{0})
	mac.Write([]byte(text))
	return hex.EncodeToString(mac.Sum(nil))
}

type Campaign struct {
	domain.Campaign
	Status         string `json:"status"`
	Claimed        int64  `json:"claimed"`
	RemainingStock int64  `json:"remaining_stock"`
	TotalStock     int64  `json:"total_stock"`
	IssuedCount    int64  `json:"issued_count"`
}

func summarize(c domain.Campaign, stock contract.Stock, now time.Time) Campaign {
	status := "active"
	switch {
	case !c.Enabled:
		status = "paused"
	case now.Before(c.StartsAt):
		status = "upcoming"
	case !now.Before(c.EndsAt):
		status = "ended"
	case stock.Total <= stock.Issued:
		status = "sold_out"
	}
	return Campaign{Campaign: c, Status: status, Claimed: stock.Claimed, RemainingStock: stock.Total - stock.Issued, TotalStock: stock.Total, IssuedCount: stock.Issued}
}

type Overview struct {
	EarningRules        domain.Rules `json:"earning_rules"`
	Debt                int64        `json:"debt"`
	CheckedIn           bool         `json:"checked_in"`
	Enabled             bool         `json:"enabled"`
	RegistrationEnabled bool         `json:"registration_enabled"`
	RegistrationPoints  int64        `json:"registration_points"`
	Balance             int64        `json:"balance"`
	HasHistory          bool         `json:"has_history"`
	RegistrationAwarded bool         `json:"registration_awarded"`
	Verified            bool         `json:"verified"`
	Campaigns           []Campaign   `json:"campaigns"`
}

func (s *Service) Overview(uid uint) (Overview, error) {
	return s.overview(uid, true)
}

// OverviewReadOnly shows settled points without applying pending rewards or refunds.
func (s *Service) OverviewReadOnly(uid uint) (Overview, error) {
	return s.overview(uid, false)
}

func (s *Service) overview(uid uint, reconcile bool) (Overview, error) {
	out := Overview{Campaigns: []Campaign{}, EarningRules: domain.Rules{}}
	cfg, err := s.store.Settings()
	if err != nil {
		return out, err
	}
	out.Enabled = cfg.Enabled
	out.RegistrationEnabled = cfg.Enabled && cfg.RegistrationEnabled
	out.RegistrationPoints = cfg.RegistrationPoints
	if cfg.Enabled {
		for k, r := range cfg.EarningRules {
			if r.Enabled {
				out.EarningRules[k] = r
			}
		}
	}
	if uid != 0 && reconcile {
		if err := s.Reconcile(uid, nil); err != nil {
			return out, err
		}
	}
	if uid != 0 {
		a, verified, err := s.store.Account(uid)
		if err != nil {
			return out, err
		}
		out.Balance = a.Balance
		out.Debt = a.Debt
		if out.EarningRules[domain.Checkin].Enabled {
			checked, err := s.store.Entry(uid, dayKey(s.now()))
			if err != nil {
				return out, err
			}
			out.CheckedIn = checked != nil
		}
		out.Verified = verified
		out.RegistrationAwarded = a.Awarded
		out.HasHistory = a.HasActivity || a.Awarded || a.Balance > 0
	}
	if cfg.Enabled {
		out.Campaigns, err = s.Campaigns(uid, false)
	}
	return out, err
}

func (s *Service) Campaigns(uid uint, admin bool) ([]Campaign, error) {
	rows, err := s.store.Campaigns(admin)
	if err != nil {
		return nil, err
	}
	stats, err := s.store.Stock(0, uid)
	if err != nil {
		return nil, err
	}
	byID := map[uint]contract.Stock{}
	for _, v := range stats {
		byID[v.CampaignID] = v
	}
	list := make([]Campaign, 0, len(rows))
	now := s.now()
	for _, v := range rows {
		row := summarize(v, byID[v.ID], now)
		if !admin && row.Status == "ended" {
			continue
		}
		list = append(list, row)
	}
	if !admin {
		sort.SliceStable(list, func(i, j int) bool { return list[i].Status == "active" && list[j].Status != "active" })
	}
	return list, nil
}

func (s *Service) Settings() (domain.Settings, error) { return s.store.Settings() }

func (s *Service) SaveSettings(admin uint, v domain.Settings) (domain.Settings, error) {
	if admin == 0 || v.RegistrationPoints < 1 || v.RegistrationPoints > 999999 || v.Version > 1<<53 {
		return domain.Settings{}, contract.ErrInvalid
	}
	if v.Enabled && len(s.key) == 0 {
		return domain.Settings{}, contract.ErrKey
	}
	if v.EarningRules == nil {
		// Older registration-only clients must preserve previously saved rates.
		cfg, err := s.store.Settings()
		if err != nil {
			return domain.Settings{}, err
		}
		v.EarningRules = cfg.EarningRules
		if v.EarningRules == nil {
			v.EarningRules = domain.DefaultRules()
		}
	}
	if err := validateRules(v.EarningRules); err != nil {
		return domain.Settings{}, err
	}
	v.AdminID = admin
	err := s.store.SaveSettings(&v)
	return v, err
}

func (s *Service) SaveCampaign(admin, id uint, c domain.Campaign) (Campaign, error) {
	if admin == 0 || c.Version > 1<<53 || (id == 0) != (c.Version == 0) || c.Cost < 1 || c.Cost > 999999 || c.PerUserLimit < 1 || c.PerUserLimit > 999999 ||
		c.StartsAt.Year() < 2000 || c.EndsAt.Year() > 9999 || !c.StartsAt.Before(c.EndsAt) {
		return Campaign{}, contract.ErrInvalid
	}
	languages := []string{"zh-CN", "zh-TW", "en-US"}
	names := map[string]string{}
	fallback := ""
	for _, lang := range languages {
		v := strings.TrimSpace(c.Name[lang])
		if utf8.RuneCountInString(v) > 80 || strings.ContainsAny(v, "<>\r\n\x00") {
			return Campaign{}, contract.ErrInvalid
		}
		if fallback == "" {
			fallback = v
		}
		names[lang] = v
	}
	if fallback == "" {
		return Campaign{}, contract.ErrInvalid
	}
	for _, lang := range languages {
		if names[lang] == "" {
			names[lang] = fallback
		}
	}
	// Older clients omit image_url on edits. Only an explicit empty string clears it.
	if c.ImageURL == nil && id != 0 {
		current, err := s.store.Campaign(id)
		if err != nil {
			return Campaign{}, err
		}
		c.ImageURL = current.ImageURL
	}
	image := ""
	if c.ImageURL != nil {
		image = strings.TrimSpace(*c.ImageURL)
		if image != "" && (len(image) > 512 || !uploadcontract.IsImagePath(image)) {
			return Campaign{}, contract.ErrImage
		}
	}
	c.ImageURL = &image
	c.Name = names
	c.ID = id
	c.AdminID = admin
	c.StartsAt = c.StartsAt.UTC()
	c.EndsAt = c.EndsAt.UTC()
	if err := s.store.SaveCampaign(&c); err != nil {
		return Campaign{}, err
	}
	stats, err := s.store.Stock(c.ID, 0)
	var v contract.Stock
	if len(stats) > 0 {
		v = stats[0]
	}
	return summarize(c, v, s.now()), err
}

type ImportResult struct {
	Imported       int   `json:"imported"`
	Duplicates     int   `json:"duplicates"`
	RemainingStock int64 `json:"remaining_stock"`
}

func (s *Service) Import(admin, cid uint, raw []string) (ImportResult, error) {
	var out ImportResult
	if admin == 0 || cid == 0 || len(raw) < 1 || len(raw) > 2000 {
		return out, contract.ErrInvalid
	}
	if len(s.key) == 0 {
		return out, contract.ErrKey
	}
	seen := map[string]bool{}
	cards := make([]domain.Card, 0, len(raw))
	batch := domain.Batch{CampaignID: cid, AdminID: admin}
	for _, v := range raw {
		code := strings.TrimSpace(v)
		if code == "" {
			continue
		}
		if len(code) > 512 || strings.ContainsAny(code, "\r\n\x00") {
			return out, contract.ErrInvalid
		}
		digest := s.sign("card", code)
		if seen[digest] {
			batch.Duplicates++
			continue
		}
		seen[digest] = true
		enc, err := crypto.Encrypt(s.key, code)
		if err != nil {
			return out, contract.ErrStorage
		}
		cards = append(cards, domain.Card{CampaignID: cid, Ciphertext: enc, Digest: digest})
	}
	if len(cards) == 0 {
		return out, contract.ErrInvalid
	}
	// Keep conflicting imports in the same row-lock order on PostgreSQL.
	sort.Slice(cards, func(i, j int) bool { return cards[i].Digest < cards[j].Digest })
	err := s.store.Transaction(func(tx contract.Store) error {
		c, err := tx.Campaign(cid)
		if err != nil {
			return err
		}
		batch.Name = c.Name
		if err = tx.Import(&batch, cards); err != nil {
			return err
		}
		stock, err := tx.Stock(cid, 0)
		if err != nil {
			return err
		}
		// The first import can consist entirely of codes from another campaign.
		out = ImportResult{Imported: batch.Imported, Duplicates: batch.Duplicates}
		if len(stock) > 0 {
			out.RemainingStock = stock[0].Total - stock[0].Issued
		}
		return nil
	})
	return out, err
}

type RedeemInput struct {
	Quantity  int    `json:"quantity"`
	Version   uint   `json:"version"`
	RequestID string `json:"request_id"`
}
type Receipt struct {
	Balance  int64  `json:"balance"`
	Quantity int    `json:"quantity"`
	Spent    int64  `json:"spent"`
	CardIDs  []uint `json:"card_ids"`
}

var validKey = regexp.MustCompile("^[A-Za-z0-9_-]{8,96}$")

// Locks are always acquired in settings -> member -> campaign -> card order.
// The ledger is also the idempotency receipt. Retried requests never re-price
// or consume another allowance, even after the campaign is edited or closed.
func (s *Service) Redeem(uid, cid uint, in RedeemInput) (Receipt, error) {
	var out Receipt
	if uid == 0 || cid == 0 || in.Quantity < 1 || in.Quantity > 100 || in.Version == 0 || !validKey.MatchString(in.RequestID) {
		return out, contract.ErrInvalid
	}
	key := "redeem:" + in.RequestID
	if err := s.Reconcile(uid, nil); err != nil {
		return out, err
	}
	err := s.store.Transaction(func(tx contract.Store) error {
		cfg, err := tx.Settings()
		if err != nil {
			return err
		}
		a, verified, err := tx.Account(uid)
		if err != nil {
			return err
		}
		existing, err := tx.Entry(uid, key)
		if err != nil {
			return err
		}
		if existing != nil {
			if existing.CampaignID != cid || existing.Quantity != in.Quantity || existing.Version != in.Version {
				return contract.ErrConflict
			}
			ids, err := tx.IssuedIDs(uid, existing.ID)
			if err != nil {
				return err
			}
			if len(ids) != existing.Quantity {
				return contract.ErrStorage
			}
			out = Receipt{Balance: existing.Balance, Quantity: existing.Quantity, Spent: -existing.Amount, CardIDs: ids}
			return nil
		}
		if !cfg.Enabled {
			return contract.ErrDisabled
		}
		if !verified {
			return contract.ErrEmail
		}
		c, err := tx.Campaign(cid)
		if err != nil {
			return err
		}
		now := s.now().UTC()
		if !c.Enabled || now.Before(c.StartsAt) || !now.Before(c.EndsAt) {
			return contract.ErrDisabled
		}
		if c.Version != in.Version {
			return contract.ErrConflict
		}
		stock, err := tx.Stock(cid, uid)
		if err != nil {
			return err
		}
		if len(stock) != 1 {
			return contract.ErrStock
		}
		if stock[0].Claimed+int64(in.Quantity) > int64(c.PerUserLimit) {
			return contract.ErrLimit
		}
		if stock[0].Total-stock[0].Issued < int64(in.Quantity) {
			return contract.ErrStock
		}
		if c.Cost <= 0 || c.Cost > 999999 {
			return contract.ErrInvalid
		}
		cost := c.Cost * int64(in.Quantity)
		if a.Balance < cost {
			return contract.ErrBalance
		}
		cards, err := tx.Available(cid, in.Quantity)
		if err != nil {
			return err
		}
		if len(cards) != in.Quantity {
			return contract.ErrStock
		}
		ids := make([]uint, len(cards))
		for i, card := range cards {
			// Never debit a customer for an unusable card, including after a key mismatch.
			if _, err = s.decrypt(card); err != nil {
				return err
			}
			ids[i] = card.ID
		}
		a.Balance -= cost
		entry := domain.Entry{UserID: uid, EventKey: key, CampaignID: cid, Name: c.Name, Version: c.Version, Kind: domain.Redeem, Quantity: in.Quantity, Amount: -cost, Balance: a.Balance, CreatedAt: now}
		if err := tx.Record(&a, &entry); err != nil {
			return err
		}
		if err := tx.Assign(ids, &entry); err != nil {
			return err
		}
		out = Receipt{Balance: a.Balance, Quantity: in.Quantity, Spent: cost, CardIDs: ids}
		return nil
	})
	if err != nil {
		return Receipt{}, err
	}
	return out, nil
}

func (s *Service) decrypt(card domain.Card) (string, error) {
	if len(s.key) == 0 {
		return "", contract.ErrStorage
	}
	code, err := crypto.Decrypt(s.key, card.Ciphertext)
	if err != nil || code == "" || !hmac.Equal([]byte(card.Digest), []byte(s.sign("card", code))) {
		return "", contract.ErrStorage
	}
	return code, nil
}

func (s *Service) Reveal(uid, id uint) (string, error) {
	if uid == 0 || id == 0 {
		return "", contract.ErrMissing
	}
	card, err := s.store.OwnedCard(uid, id)
	if err != nil {
		return "", err
	}
	return s.decrypt(card)
}

func (s *Service) Batches(f contract.Filter) ([]domain.Batch, int64, error) {
	return s.store.Batches(f)
}

func (s *Service) Ledger(f contract.Filter) ([]domain.Entry, int64, error) {
	if f.UserID > 0 {
		if err := s.Reconcile(f.UserID, nil); err != nil {
			return nil, 0, err
		}
	}
	return s.store.Ledger(f)
}

// LedgerReadOnly only reads the viewed member's existing entries.
func (s *Service) LedgerReadOnly(f contract.Filter) ([]domain.Entry, int64, error) {
	if f.UserID == 0 {
		return nil, 0, contract.ErrInvalid
	}
	return s.store.Ledger(f)
}

func (s *Service) Redemptions(f contract.Filter) ([]contract.Redemption, int64, error) {
	return s.store.Redemptions(f)
}
