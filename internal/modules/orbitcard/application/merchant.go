package application

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dujiao-next/internal/crypto"
	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

// LiveFactory builds clients without I/O. Only requests with a valid, saved
// card policy need an operator.
type LiveFactory func(key, secret string, cards bool) (Live, error)

type merchantSettings struct {
	key   []byte
	build LiveFactory
}

// A connection belongs to one version of the merchant settings. The shared
// Service never swaps clients while a read or financial operation is in flight.
type connection struct {
	*Service
	live Live
}

func NewManaged(store c.Store, appKey string, build LiveFactory) *Service {
	s := New(store, c.Simulation{}, Live{})
	s.merchant = &merchantSettings{build: build}
	switch strings.TrimSpace(appKey) {
	case "", "change-me-32-byte-secret-key!!", "your-secret-key-change-in-production-please":
		// Fail closed for this integration only.
	default:
		s.merchant.key = crypto.DeriveKey("orbitcard/merchant/v1:" + appKey)
	}
	return s
}

func (ConfigInput) Format(w fmt.State, _ rune) { fmt.Fprint(w, "[redacted]") }

func validCredential(value string) bool {
	return value != "" && len(value) <= 1024 && utf8.ValidString(value) &&
		strings.IndexFunc(value, unicode.IsSpace) < 0 && strings.IndexFunc(value, unicode.IsControl) < 0
}

func (m *merchantSettings) encrypt(key, secret string) (string, error) {
	if len(m.key) == 0 {
		return "", d.ErrBlocked
	}
	if !validCredential(key) || !validCredential(secret) {
		return "", d.ErrInvalid
	}
	raw, err := json.Marshal([2]string{key, secret})
	if err != nil {
		return "", d.ErrInvalid
	}
	return crypto.Encrypt(m.key, string(raw))
}

func (s *Service) forSettings(cfg d.Settings) connection {
	if s.merchant == nil {
		return connection{Service: s, live: s.fixed}
	}
	actions := allowedActions(cfg.AllowedActions, cfg.MaxAmount)
	conn := connection{Service: s}
	if len(actions) != 0 {
		conn.live.AllowedActions, conn.live.MaxAmount = actions, cfg.MaxAmount
	}
	if cfg.EncryptedCredentials == "" || len(s.merchant.key) == 0 {
		return conn
	}
	raw, err := crypto.Decrypt(s.merchant.key, cfg.EncryptedCredentials)
	var pair [2]string
	if err != nil || json.Unmarshal([]byte(raw), &pair) != nil || !validCredential(pair[0]) || !validCredential(pair[1]) {
		return conn
	}
	live, err := s.merchant.build(pair[0], pair[1], len(actions) != 0)
	if err != nil {
		return conn
	}
	live.AllowedActions, live.MaxAmount = conn.live.AllowedActions, conn.live.MaxAmount
	conn.live = live
	return conn
}

// Missing policy fields preserve an existing policy for older clients.
// An explicit empty list and empty limit remove all card permissions.
func (s *Service) updateMerchant(cfg *d.Settings, in ConfigInput) error {
	replace := in.APIKey != "" || in.APISecret != ""
	if s.merchant == nil {
		if replace || in.ClearCredentials || in.AllowedActions != nil || in.MaxAmount != nil {
			return d.ErrInvalid
		}
		return nil
	}
	if (in.AllowedActions == nil) != (in.MaxAmount == nil) {
		return d.ErrInvalid
	}
	if in.MaxAmount != nil {
		actions := allowedActions(in.AllowedActions, *in.MaxAmount)
		if (len(in.AllowedActions) != 0 || *in.MaxAmount != "") && len(actions) == 0 {
			return d.ErrInvalid
		}
		cfg.AllowedActions, cfg.MaxAmount = actions, *in.MaxAmount
	}
	switch {
	case in.ClearCredentials:
		if replace || in.Enabled || in.DetailReconcileEnabled || in.CardOperationsEnabled ||
			len(in.AllowedActions) != 0 || (in.MaxAmount != nil && *in.MaxAmount != "") {
			return d.ErrInvalid
		}
		cfg.EncryptedCredentials, cfg.AllowedActions, cfg.MaxAmount = "", nil, ""
	case replace:
		// A new merchant must explicitly opt in to financial operations
		// after the credentials have been saved, even with the same API key.
		if in.CardOperationsEnabled {
			return d.ErrBlocked
		}
		encrypted, err := s.merchant.encrypt(in.APIKey, in.APISecret)
		if err != nil {
			return err
		}
		cfg.EncryptedCredentials = encrypted
	}
	cfg.CredentialsManaged = true
	return nil
}

// ImportLegacy is the only upgrade path from a previously provisioned
// deployment. Do not grant a new scope, increase permissions or invalidate
// outstanding approvals merely because the storage location changed.
func (s *Service) ImportLegacy(ctx context.Context, key, secret string, verify bool, actions []string, limit string) error {
	if s.merchant == nil || len(s.merchant.key) == 0 || !validCredential(key) || !validCredential(secret) {
		return nil
	}
	current, err := s.store.Settings(ctx)
	if err != nil || current.CredentialsManaged {
		return err
	}
	encrypted, err := s.merchant.encrypt(key, secret)
	if err != nil {
		return err
	}
	return s.store.Change(ctx, func(_ c.Records, cfg *d.Settings) error {
		if cfg.CredentialsManaged {
			return nil
		}
		cfg.CredentialsManaged, cfg.EncryptedCredentials = true, encrypted
		cfg.AllowedActions = allowedActions(actions, limit)
		if len(cfg.AllowedActions) > 0 {
			cfg.MaxAmount = limit
		}
		view := s.forSettings(*cfg).status(*cfg)
		cfg.Enabled = view.Enabled
		cfg.DetailReconcileEnabled = verify && view.DetailReconcileEnabled
		cfg.CardOperationsEnabled = view.LiveWrites
		return nil
	})
}
