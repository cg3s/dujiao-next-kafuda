package application

import (
	"crypto/hmac"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
)

// RewardVerifiedUser is invoked after main-site mailbox verification or
// registration via a verified provider. All methods share one welcome award.
func (s *Service) RewardVerifiedUser(uid uint) error {
	if uid == 0 {
		return contract.ErrInvalid
	}
	return s.store.Transaction(func(tx contract.Store) error {
		cfg, err := tx.Settings()
		if err != nil {
			return err
		}
		a, verified, err := tx.Account(uid)
		if err != nil {
			return err
		}
		if !verified {
			return contract.ErrEmail
		}
		if a.VerifiedAt != nil || a.Awarded {
			return nil
		}
		now := s.now().UTC()
		a.VerifiedAt = &now
		if !cfg.Enabled || !cfg.RegistrationEnabled {
			return tx.Record(&a, nil)
		}
		return award(tx, &a, cfg.RegistrationPoints, domain.Registration, 0, now)
	})
}

func award(tx contract.Store, a *domain.Account, amount int64, kind string, admin uint, now time.Time) error {
	if a.Awarded {
		return contract.ErrConflict
	}
	if amount < 1 || amount > 999999 {
		return contract.ErrInvalid
	}
	if err := changeBalance(a, amount); err != nil {
		return err
	}
	a.Awarded = true
	return tx.Record(a, &domain.Entry{UserID: a.UserID, EventKey: "welcome", Kind: kind, Amount: amount, Balance: a.Balance, AdminID: admin, CreatedAt: now})
}

type Preview struct {
	Count  int    `json:"count"`
	Points int64  `json:"points"`
	Total  int64  `json:"total"`
	More   bool   `json:"more"`
	Token  string `json:"token,omitempty"`
}

const batchLimit = 500

func (s *Service) preview(tx contract.Store, admin uint, expires int64) (Preview, []uint, error) {
	if admin == 0 || len(s.key) == 0 {
		return Preview{}, nil, contract.ErrInvalid
	}
	cfg, err := tx.Settings()
	if err != nil {
		return Preview{}, nil, err
	}
	if !cfg.Enabled {
		return Preview{}, nil, contract.ErrDisabled
	}
	ids, err := tx.Candidates(batchLimit + 1)
	if err != nil {
		return Preview{}, nil, err
	}
	more := len(ids) > batchLimit
	if more {
		ids = ids[:batchLimit]
	}
	p := Preview{Count: len(ids), Points: cfg.RegistrationPoints, Total: cfg.RegistrationPoints * int64(len(ids)), More: more}
	// The public token contains no user IDs. Recompute the same ordered cohort
	// under lock and reject a changed grant or selection instead of overpaying.
	payload := fmt.Sprintf("%d:%d:%d:%d:%v", admin, expires, cfg.Version, cfg.RegistrationPoints, ids)
	p.Token = strconv.FormatInt(expires, 10) + "." + s.sign("welcome-preview", payload)
	return p, ids, nil
}

func (s *Service) PreviewBackfill(admin uint) (Preview, error) {
	p, _, err := s.preview(s.store, admin, s.now().Add(10*time.Minute).Unix())
	return p, err
}

func (s *Service) Backfill(admin uint, token string) (Preview, error) {
	prefix, _, ok := strings.Cut(token, ".")
	expires, err := strconv.ParseInt(prefix, 10, 64)
	if !ok || err != nil || len(token) > 100 || s.now().Unix() >= expires {
		return Preview{}, contract.ErrConflict
	}
	var result Preview
	err = s.store.Transaction(func(tx contract.Store) error {
		p, ids, err := s.preview(tx, admin, expires)
		if err != nil {
			return err
		}
		if len(ids) == 0 || !hmac.Equal([]byte(p.Token), []byte(token)) || s.now().Unix() >= expires {
			return contract.ErrConflict
		}
		now := s.now().UTC()
		for _, uid := range ids {
			a, valid, err := tx.Account(uid)
			if err != nil {
				return err
			}
			if !valid || a.Awarded {
				return contract.ErrConflict
			}
			if err := award(tx, &a, p.Points, domain.Backfill, admin, now); err != nil {
				return err
			}
		}
		p.Token = ""
		result = p
		return nil
	})
	if err != nil {
		return Preview{}, err
	}
	return result, nil
}
