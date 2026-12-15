package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	c "github.com/dujiao-next/internal/modules/vcard/contract"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"regexp"
	"strings"
	"time"
)

var namePattern = regexp.MustCompile("^[A-Za-z][A-Za-z .'-]{0,39}$")
var digits = regexp.MustCompile("^[0-9]{4}$")

type OpenInput struct {
	Version        uint64 `json:"version"`
	AccountVersion uint64 `json:"account_version"`
	First          string `json:"first"`
	Last           string `json:"last"`
	Code           string `json:"code"`
	Amount         int64  `json:"amount"`
	Expected       int64  `json:"expected"`
}

func refID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "vc:" + hex.EncodeToString(b[:]), nil
}
func findProduct(all []d.Product, code string) (d.Product, bool) {
	for _, x := range all {
		if x.Code == code {
			return x, true
		}
	}
	return d.Product{}, false
}
func (s *Service) Open(ctx context.Context, uid uint, in OpenInput) (d.Operation, error) {
	var op d.Operation
	in.First = strings.TrimSpace(in.First)
	in.Last = strings.TrimSpace(in.Last)
	if uid == 0 || !namePattern.MatchString(in.First) || !namePattern.MatchString(in.Last) {
		return op, d.ErrInvalid
	}
	cfg, err := s.Store.Settings()
	if err != nil {
		return op, err
	}
	if !allowed(cfg, uid) || cfg.Paused || cfg.Version != in.Version {
		return op, d.ErrClosed
	}
	ac, err := s.Store.Account(uid)
	if err != nil {
		return op, err
	}
	if ac.Status != d.Approved || ac.Version != in.AccountVersion {
		return op, d.ErrConflict
	}
	items, err := s.Store.Products()
	if err != nil {
		return op, err
	}
	p, ok := findProduct(items, in.Code)
	if !ok || in.Amount < p.Min || in.Amount > p.Max || !saleable(p, cfg.Rate) {
		return op, d.ErrInvalid
	}
	price, err := d.Price("open", in.Amount, cfg.Rate, 0, 0, 0)
	if err != nil || price != in.Expected {
		return op, d.ErrConflict
	}
	if err = s.checkMerchant(ctx, cfg, in.Amount+p.Cost); err != nil {
		return op, err
	}
	live, err := s.Gateway.Products(ctx)
	if err != nil {
		return op, d.ErrProvider
	}
	now, found := findProduct(live, in.Code)
	if !found || now.Cost != p.Cost || now.Min != p.Min || now.Max != p.Max {
		return op, d.ErrConflict
	}
	ref, err := refID()
	if err != nil {
		return op, err
	}
	card := d.Card{UserID: uid, Product: p.Code, Status: "opening", Basis: cfg.Rate}
	// Serialize against settings, approval, duplicate clicks and exit. The account
	// version is consumed even if another card slot is available.
	err = s.Store.Within(func(tx c.Tx) error {
		cur, e := tx.Settings()
		if e != nil {
			return e
		}
		if cur.Version != cfg.Version || !allowed(cur, uid) || cur.Paused || !s.fresh(cur) {
			return d.ErrClosed
		}
		a, e := tx.Account(uid)
		if e != nil {
			return e
		}
		if a.Version != in.AccountVersion || a.Status != d.Approved || a.Deposit != d.DepositFen {
			return d.ErrConflict
		}
		cards, e := tx.Cards(uid)
		if e != nil {
			return e
		}
		active, recent := 0, 0
		for _, x := range cards {
			if x.Blocked || x.Status == "opening" {
				return d.ErrConflict
			}
			if x.Status != "closed" && x.Status != "failed" {
				active++
			}
			if x.Status != "failed" && x.CreatedAt.After(s.Now().Add(-30*24*time.Hour)) {
				recent++
			}
		}
		if active >= a.Quota || recent >= 2 {
			return d.ErrConflict
		}
		if e = tx.SaveAccount(&a); e != nil {
			return e
		}
		if e = tx.SaveCard(&card); e != nil {
			return e
		}
		op = d.Operation{UserID: uid, CardID: card.ID, Ref: ref, Kind: "open", Amount: in.Amount, Fen: price, Rate: cur.Rate, Status: "pending"}
		if e = tx.AddOperation(&op); e != nil {
			return e
		}
		if e = tx.Wallet().Change(uid, -price, ref, "open"); e != nil {
			return e
		}
		return tx.Log(&d.Event{UserID: uid, Reference: ref, Action: "open", Amount: -price})
	})
	if err != nil {
		return d.Operation{}, err
	}
	// After commit, no retry of an unknown outcome and no other request with this reference.
	remote, err := s.Gateway.Open(ctx, c.OpenRequest{Code: in.Code, First: in.First, Last: in.Last, Amount: in.Amount}, ref)
	rejected := errors.Is(err, c.ErrRejected)
	if err != nil && !rejected {
		return op, nil
	}
	if err = s.finishOpen(uid, ref, remote, rejected); err != nil {
		return op, nil
	}
	if rejected {
		op.Status = "failed"
	} else if ready(remote) {
		op.Status = "complete"
	}
	return op, nil
}
func ready(r c.RemoteCard) bool {
	return r.ID != "" && digits.MatchString(r.Last4) && r.Available != nil && *r.Available >= 0 && (r.Status == "ACTIVE" || r.Status == "FROZEN")
}
func hydrate(card *d.Card, r c.RemoteCard) {
	card.Last4 = r.Last4
	card.Balance = *r.Available
	card.Status = strings.ToLower(r.Status)
	card.Blocked = card.Blocked || r.RiskLocked
	if card.Blocked {
		card.Status = "risk_frozen"
	}
}
func (s *Service) finishOpen(uid uint, ref string, r c.RemoteCard, failed bool) error {
	return s.Store.Within(func(tx c.Tx) error {
		if _, e := tx.Settings(); e != nil {
			return e
		}
		op, e := tx.Operation(ref)
		if e != nil {
			return e
		}
		if op.UserID != uid || op.Kind != "open" || op.Status != "pending" {
			return d.ErrConflict
		}
		cards, e := tx.Cards(uid)
		if e != nil {
			return e
		}
		for _, card := range cards {
			if card.ID != op.CardID || card.Status != "opening" {
				continue
			}
			if failed {
				if card.RemoteID != nil {
					return d.ErrConflict
				}
				if e = tx.Wallet().Change(uid, op.Fen, ref+":return", "open_refund"); e != nil {
					return e
				}
				if e = tx.Log(&d.Event{UserID: uid, Action: "open_refund", Amount: op.Fen, Reference: ref + ":return"}); e != nil {
					return e
				}
				card.Status = "failed"
				op.Status = "failed"
			} else {
				if r.ID == "" || card.Product != r.Product || card.RemoteID != nil && *card.RemoteID != r.ID {
					return d.ErrConflict
				}
				card.RemoteID = &r.ID
				if ready(r) {
					hydrate(&card, r)
					op.Status = "complete"
				}
			}
			if e = tx.SaveCard(&card); e != nil {
				return e
			}
			return tx.SaveOperation(&op)
		}
		return d.ErrConflict
	})
}
func (s *Service) Refresh(ctx context.Context, uid, id uint, freeze bool) error {
	if s.simulation {
		return d.ErrClosed
	}
	if s.Gateway == nil || uid == 0 || id == 0 {
		return d.ErrClosed
	}
	cards, err := s.Store.Cards(uid)
	if err != nil {
		return err
	}
	var current d.Card
	for _, card := range cards {
		if card.ID == id {
			current = card
			break
		}
	}
	if current.RemoteID == nil || current.Status == "failed" || current.Status == "closed" {
		return d.ErrConflict
	}
	cfg, err := s.Store.Settings()
	if err != nil {
		return err
	}
	m, err := s.Gateway.Account(ctx)
	if err != nil || m.ID != cfg.Merchant {
		return d.ErrProvider
	}
	remote := *current.RemoteID
	if freeze {
		ref, err := refID()
		if err != nil {
			return err
		}
		if err = s.Gateway.SetFrozen(ctx, remote, true, ref); err != nil {
			return d.ErrProvider
		}
	}
	r, err := s.Gateway.Lookup(ctx, remote)
	if err != nil || r.ID != remote || r.Product != current.Product || !ready(r) || freeze && r.Status != "FROZEN" {
		return d.ErrProvider
	}
	if current.Status == "opening" {
		ops, err := s.Store.Operations(uid)
		if err != nil {
			return err
		}
		for _, op := range ops {
			if op.CardID == id && op.Kind == "open" {
				return s.finishOpen(uid, op.Ref, r, false)
			}
		}
		return d.ErrConflict
	}
	return s.Store.Within(func(tx c.Tx) error {
		if _, err := tx.Settings(); err != nil {
			return err
		}
		rows, err := tx.Cards(uid)
		if err != nil {
			return err
		}
		for _, card := range rows {
			if card.ID != id || !card.UpdatedAt.Equal(current.UpdatedAt) {
				continue
			}
			hydrate(&card, r)
			if err = tx.SaveCard(&card); err != nil {
				return err
			}
			if freeze {
				return tx.Log(&d.Event{UserID: uid, Action: "freeze", Reference: fmt.Sprintf("vc:lock:%d:%d", id, s.Now().UnixNano())})
			}
			return nil
		}
		return d.ErrConflict
	})
}
