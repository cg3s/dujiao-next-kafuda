package application

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
)

type StaffStatus struct {
	Enabled     bool                 `json:"enabled"`
	CanBind     bool                 `json:"can_bind"`
	BotUsername string               `json:"bot_username"`
	Binding     *domain.StaffBinding `json:"binding,omitempty"`
	Pending     *PendingLink         `json:"pending,omitempty"`
}
type PendingLink struct {
	ID         uint      `json:"id"`
	ExpiresAt  time.Time `json:"expires_at"`
	TelegramID string    `json:"telegram_id"`
	Username   string    `json:"telegram_username"`
}
type Link struct {
	ID        uint      `json:"id"`
	ExpiresAt time.Time `json:"expires_at"`
	URL       string    `json:"url"`
}
type StaffOverview struct {
	Bindings []domain.StaffBinding `json:"bindings"`
	Logs     []domain.StaffLog     `json:"logs"`
	Total    int64                 `json:"total"`
}

func staffOn(c domain.Config) bool {
	return c.Enabled && c.StaffEnabled && c.BotID > 0 && c.BotUsername != ""
}
func hashLink(text string) string {
	v := sha256.Sum256([]byte(text))
	return hex.EncodeToString(v[:])
}
func audit(id contract.StaffIdentity, action, no string) domain.StaffLog {
	return domain.StaffLog{AdminID: id.ID, AdminName: id.Name, Action: action, TicketNo: no}
}
func (s *Service) account(admin uint) (contract.StaffIdentity, error) {
	if s.staff == nil || admin == 0 {
		return contract.StaffIdentity{}, contract.ErrDenied
	}
	return s.staff.Identity(admin)
}
func (s *Service) StaffStatus(admin uint) (StaffStatus, error) {
	var out StaffStatus
	c, err := s.store.Config()
	if err != nil {
		return out, ErrStorage
	}
	out.Enabled = staffOn(c)
	out.BotUsername = c.BotUsername
	b, err := s.store.Binding(admin)
	if err != nil {
		return out, ErrStorage
	}
	out.Binding = b
	actor, err := s.account(admin)
	out.CanBind = err == nil && actor.ID == admin
	if b != nil && (b.BotID != c.BotID || b.AdminVersion != actor.Version) {
		// Leave the stale link visible so the operator can remove it.
		out.CanBind = false
	}
	if !out.CanBind || !out.Enabled || b != nil {
		return out, nil
	}
	l, err := s.store.StaffLink(admin)
	if err != nil {
		return out, ErrStorage
	}
	if l != nil && l.BotID == c.BotID && l.ConfigVersion == c.Version && l.AdminVersion == actor.Version && l.ExpiresAt.After(time.Now()) {
		out.Pending = &PendingLink{ID: l.ID, Username: l.Username, ExpiresAt: l.ExpiresAt}
		if l.ChatID > 0 {
			out.Pending.TelegramID = strconv.FormatInt(l.ChatID, 10)
		}
	}
	return out, nil
}
func (s *Service) StaffLink(admin uint) (Link, error) {
	c, err := s.store.Config()
	if err != nil {
		return Link{}, ErrStorage
	}
	if !staffOn(c) {
		return Link{}, contract.ErrUnavailable
	}
	actor, err := s.account(admin)
	if err != nil {
		return Link{}, err
	}
	var buf [24]byte
	rand.Read(buf[:])
	code := base64.RawURLEncoding.EncodeToString(buf[:])
	link := domain.StaffLink{AdminID: admin, AdminVersion: actor.Version, BotID: c.BotID, ConfigVersion: c.Version, Digest: hashLink(code), ExpiresAt: time.Now().UTC().Add(5 * time.Minute)}
	err = s.store.StartLink(&link, audit(actor, "link", ""))
	if err != nil {
		return Link{}, err
	}
	return Link{ID: link.ID, ExpiresAt: link.ExpiresAt, URL: "https://t.me/" + c.BotUsername + "?start=staff_" + code}, nil
}
func (s *Service) openStaffLink(c domain.Config, u contract.Update, arg string) bool {
	code := strings.TrimPrefix(arg, "staff_")
	if !staffOn(c) || u.FromID <= 0 || len(code) != 32 || !reference.MatchString(code) {
		return false
	}
	name := u.Username
	if !reference.MatchString(name) || len(name) > 64 {
		name = ""
	}
	b, err := s.store.BoundChat(c.BotID, u.FromID)
	if err != nil || b != nil {
		return false
	}
	return s.store.OpenLink(c.Version, c.BotID, u.FromID, hashLink(code), name, locale(u.Language), time.Now().UTC()) == nil
}
func (s *Service) ConfirmStaff(admin, id uint, telegram string) error {
	actor, err := s.account(admin)
	if err != nil {
		return err
	}
	l, err := s.store.StaffLink(admin)
	if err != nil {
		return ErrStorage
	}
	now := time.Now().UTC()
	if l == nil || id == 0 || l.ID != id || l.AdminVersion != actor.Version || l.ChatID <= 0 || strconv.FormatInt(l.ChatID, 10) != telegram || !l.ExpiresAt.After(now) {
		return contract.ErrStale
	}
	b := domain.StaffBinding{AdminID: admin, AdminName: actor.Name, AdminVersion: actor.Version, BotID: l.BotID, ChatID: l.ChatID, Username: l.Username, Locale: l.Locale, Nonce: l.Digest,
		StaffPreferences: domain.StaffPreferences{Created: true, Reply: true, Overdue: true}}
	return s.store.ConfirmLink(*l, &b, now)
}
func (s *Service) StaffPreferences(admin uint, p domain.StaffPreferences) error {
	actor, err := s.account(admin)
	if err != nil {
		return err
	}
	b, err := s.store.Binding(admin)
	if err != nil {
		return ErrStorage
	}
	if b == nil || b.AdminVersion != actor.Version {
		return contract.ErrStale
	}
	return s.store.ChangePreferences(b.ID, p, audit(actor, "preferences", ""))
}
func (s *Service) UnbindStaff(admin uint) error {
	b, err := s.store.Binding(admin)
	if err != nil {
		return ErrStorage
	}
	var id uint
	actor := contract.StaffIdentity{ID: admin}
	if b != nil {
		id, actor.Name = b.ID, b.AdminName
	}
	return s.store.Unbind(admin, id, audit(actor, "unbind", ""))
}
func (s *Service) RevokeStaff(admin, binding uint) error {
	if admin == 0 || binding == 0 {
		return contract.ErrDenied
	}
	return s.store.Unbind(0, binding, audit(contract.StaffIdentity{ID: admin}, "revoke", ""))
}
func (s *Service) StaffOverview(page, size int) (StaffOverview, error) {
	var out StaffOverview
	if page < 1 || page > 1000000 || size < 1 || size > 100 {
		return out, contract.ErrInvalidInput
	}
	var err error
	out.Bindings, err = s.store.Bindings()
	if err != nil {
		return out, ErrStorage
	}
	out.Logs, out.Total, err = s.store.Logs(page, size)
	return out, err
}

func (s *Service) validateBinding(b domain.StaffBinding) (contract.StaffIdentity, error) {
	id, err := s.account(b.AdminID)
	if err == nil && id.ID == b.AdminID && id.Version == b.AdminVersion {
		return id, nil
	}
	if err == nil || errors.Is(err, contract.ErrDenied) {
		// Revoked access is final even if a role is granted again later.
		_ = s.store.Unbind(b.AdminID, b.ID, audit(contract.StaffIdentity{ID: b.AdminID, Name: b.AdminName}, "revoke", ""))
		return contract.StaffIdentity{}, contract.ErrDenied
	}
	return contract.StaffIdentity{}, err
}
