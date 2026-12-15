package application

import (
	"context"
	"fmt"
	c "github.com/dujiao-next/internal/modules/vcard/contract"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"slices"
)

type Decision struct {
	Version         uint64 `json:"version"`
	SettingsVersion uint64 `json:"settings_version"`
	Purpose         string `json:"purpose"`
	Agreement       string `json:"agreement"`
	Quota           int    `json:"quota"`
	Reason          string `json:"reason"`
}

func (s *Service) Apply(ctx context.Context, uid uint, in Decision) error {
	if uid == 0 || in.Agreement != d.Agreement || !slices.Contains([]string{"ai", "developer", "cloud"}, in.Purpose) {
		return d.ErrInvalid
	}
	cfg, err := s.Store.Settings()
	if err != nil {
		return err
	}
	if !allowed(cfg, uid) || cfg.Version != in.SettingsVersion || cfg.Paused {
		return d.ErrClosed
	}
	products, err := s.Store.Products()
	if err != nil {
		return err
	}
	need := int64(0)
	for _, p := range products {
		if saleable(p, cfg.Rate) && (need == 0 || p.Min+p.Cost < need) {
			need = p.Min + p.Cost
		}
	}
	if need <= 0 {
		return d.ErrClosed
	}
	if err = s.checkMerchant(ctx, cfg, need); err != nil {
		return err
	}
	return s.change(uid, 0, "apply", in)
}

// Decide is called only by the role-specific endpoints. No arbitrary status
// or user-provided wallet amount is ever passed to the repository.
func (s *Service) Decide(uid, admin uint, action string, in Decision) error {
	if uid == 0 || action == "apply" || ((action == "withdraw" || action == "exit") != (admin == 0)) {
		return d.ErrInvalid
	}
	if (action == "withdraw" || action == "release" || action == "reject") && !s.currencyOK() {
		return d.ErrClosed
	}
	return s.change(uid, admin, action, in)
}
func (s *Service) change(uid, admin uint, action string, in Decision) error {
	now := s.Now().Unix()
	return s.Store.Within(func(tx c.Tx) error {
		cfg, err := tx.Settings()
		if err != nil {
			return err
		}
		a, err := tx.Account(uid)
		if err != nil {
			return err
		}
		if in.Version != a.Version {
			return d.ErrConflict
		}
		var delta int64
		switch action {
		case "apply":
			if !allowed(cfg, uid) || cfg.Version != in.SettingsVersion || cfg.Paused || !s.fresh(cfg) {
				return d.ErrClosed
			}
			if !slices.Contains([]string{"", d.Rejected, d.Released, d.Withdrawn}, a.Status) || a.Deposit != 0 {
				return d.ErrConflict
			}
			a.Status = d.Pending
			a.Purpose = in.Purpose
			a.Agreement = d.Agreement
			a.AppliedAt = now
			a.Reason = ""
			a.Quota = 0
			a.Deposit = d.DepositFen
			delta = -a.Deposit
		case "approve", "quota":
			if !allowed(cfg, uid) || cfg.Paused || !s.fresh(cfg) {
				return d.ErrClosed
			}
			if (action == "approve" && a.Status != d.Pending) || (action == "quota" && a.Status != d.Approved) || a.Deposit != d.DepositFen {
				return d.ErrConflict
			}
			if in.Quota == 0 && action == "approve" {
				in.Quota = 1
			}
			if in.Quota < 1 || in.Quota > 10 {
				return d.ErrInvalid
			}
			a.Status = d.Approved
			a.Quota = in.Quota
		case "withdraw", "reject":
			if a.Status != d.Pending || a.Deposit != d.DepositFen {
				return d.ErrConflict
			}
			if action == "reject" {
				if !slices.Contains([]string{"purpose", "profile", "risk"}, in.Reason) {
					return d.ErrInvalid
				}
				a.Status = d.Rejected
				a.Reason = in.Reason
			} else {
				a.Status = d.Withdrawn
			}
			delta = a.Deposit
			a.Deposit = 0
		case "exit", "release":
			if (action == "exit" && a.Status != d.Approved) || (action == "release" && a.Status != d.Exiting) || a.Deposit <= 0 || now < a.ReleaseAfter {
				return d.ErrConflict
			}
			cards, err := tx.Cards(uid)
			if err != nil {
				return err
			}
			for _, card := range cards {
				if card.Blocked || (card.Status != "closed" && card.Status != "failed") {
					return d.ErrConflict
				}
			}
			a.Status = d.Exiting
			a.Quota = 0
			if action == "release" {
				a.Status = d.Released
				delta = a.Deposit
				a.Deposit = 0
			}
		default:
			return d.ErrInvalid
		}
		if err = tx.SaveAccount(&a); err != nil {
			return err
		}
		ref := fmt.Sprintf("vc:account:%d:%d", uid, a.Version)
		if delta != 0 {
			if err := tx.Wallet().Change(uid, delta, ref, action); err != nil {
				return err
			}
		}
		return tx.Log(&d.Event{UserID: uid, AdminID: admin, Action: action, Amount: delta, Reference: ref})
	})
}
