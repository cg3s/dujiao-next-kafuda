package application

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	"github.com/shopspring/decimal"
)

const maxPoints int64 = 1<<53 - 1
const batchSize = 128

var businessZone = time.FixedZone("UTC+8", 8*60*60)
var sources = []string{domain.Order, domain.Recharge, domain.Commission, domain.Review, domain.GroupBuy, domain.Enterprise, domain.Lottery}

func kindsFor(kind string) []string {
	switch kind {
	case domain.Order:
		return []string{kind, domain.FirstOrder}
	case domain.Recharge:
		return []string{kind, domain.FirstRecharge}
	default:
		return []string{kind}
	}
}

func monetary(kind string) bool {
	return kind == domain.Order || kind == domain.Recharge || kind == domain.Commission
}

func validateRules(rules domain.Rules) error {
	defaults := domain.DefaultRules()
	if len(rules) != len(defaults) {
		return contract.ErrInvalid
	}
	for key := range defaults {
		rule, ok := rules[key]
		if !ok || rule.Points < 1 || rule.Points > 999999 || rule.Unit < 1 || rule.Unit > 999999 || (!monetary(key) && rule.Unit != 1) {
			return contract.ErrInvalid
		}
	}
	return nil
}

// Refunds cannot take back a revealed code. Carry an outstanding reversal
// separately from spendable points, and settle it before crediting any reward.
func changeBalance(a *domain.Account, delta int64) error {
	net := a.Balance - a.Debt + delta
	if net < -maxPoints || net > maxPoints {
		return contract.ErrInvalid
	}
	a.Balance = max(int64(0), net)
	a.Debt = max(int64(0), -net)
	a.HasActivity = true
	return nil
}

func dayKey(t time.Time) string { return "checkin:" + t.In(businessZone).Format("2006-01-02") }

type CheckinReceipt struct {
	Balance   int64 `json:"balance"`
	Debt      int64 `json:"debt"`
	Awarded   int64 `json:"awarded"`
	CheckedIn bool  `json:"checked_in"`
}

func (s *Service) Checkin(uid uint) (CheckinReceipt, error) {
	var out CheckinReceipt
	if uid == 0 {
		return out, contract.ErrInvalid
	}
	err := s.store.Transaction(func(tx contract.Store) error {
		cfg, err := tx.Settings()
		if err != nil {
			return err
		}
		rule := cfg.EarningRules[domain.Checkin]
		if !cfg.Enabled || !rule.Enabled {
			return contract.ErrDisabled
		}
		a, verified, err := tx.Account(uid)
		if err != nil {
			return err
		}
		if !verified {
			return contract.ErrEmail
		}
		now := s.now().UTC()
		key := dayKey(now)
		entry, err := tx.Entry(uid, key)
		if err != nil {
			return err
		}
		if entry == nil {
			if rule.Points < 1 || rule.Points > 999999 {
				return contract.ErrInvalid
			}
			if err = changeBalance(&a, rule.Points); err != nil {
				return err
			}
			e := domain.Entry{Kind: domain.Checkin, UserID: uid, EventKey: key, Version: cfg.Version, Amount: rule.Points, Balance: a.Balance, CreatedAt: now}
			if err = tx.Record(&a, &e); err != nil {
				return err
			}
			out.Awarded = rule.Points
		}
		out.Balance = a.Balance
		out.Debt = a.Debt
		out.CheckedIn = true
		return nil
	})
	if err != nil {
		return CheckinReceipt{}, err
	}
	return out, nil
}

func ruleAt(revs []domain.Revision, at time.Time, kind string, old domain.Allocation) (domain.EarningRule, uint) {
	for _, v := range revs {
		if old.Changes > 0 {
			if v.Version != old.RuleVersion {
				continue
			}
		} else if at.Before(v.EffectiveAt) {
			continue
		}
		if !v.Enabled {
			break
		}
		return v.Rules[kind], v.Version
	}
	return domain.EarningRule{}, 0
}

// Earn based on whole multiples, using exact decimal arithmetic. First-order
// and first-top-up bonuses are independent of the per-amount switches.
func entitlement(src contract.Source, kind string, r domain.EarningRule, now time.Time) (int64, error) {
	if !src.Valid || src.UserID == 0 || src.At.IsZero() || src.At.After(now) || !r.Enabled {
		return 0, nil
	}
	if r.Points < 1 || r.Unit < 1 {
		return 0, contract.ErrInvalid
	}
	if (kind == domain.FirstOrder || kind == domain.FirstRecharge) && !src.First {
		return 0, nil
	}
	if !monetary(kind) {
		return r.Points, nil
	}
	if !src.Amount.IsPositive() {
		return 0, nil
	}
	units, _ := src.Amount.QuoRem(decimal.NewFromInt(r.Unit), 0)
	total := units.Mul(decimal.NewFromInt(r.Points))
	if total.GreaterThan(decimal.NewFromInt(maxPoints)) {
		return 0, contract.ErrInvalid
	}
	return total.IntPart(), nil
}

type rewardCandidate struct {
	source   contract.Source
	kind     string
	previous domain.Allocation
}

func (c rewardCandidate) target(revs []domain.Revision, now time.Time) (int64, uint, error) {
	r, ver := ruleAt(revs, c.source.At, c.kind, c.previous)
	amount, err := entitlement(c.source, c.kind, r, now)
	return amount, ver, err
}

func (s *Service) applyReward(sourceKind string, c rewardCandidate, revs []domain.Revision) error {
	uid := c.source.UserID
	if c.previous.Changes > 0 {
		uid = c.previous.UserID
	}
	return s.store.Transaction(func(tx contract.Store) error {
		cfg, err := tx.Settings()
		if err != nil {
			return err
		}
		if cfg.Version != revs[0].Version {
			return contract.ErrConflict
		}
		a, _, err := tx.Account(uid)
		if err != nil {
			return err
		}
		// Reload the business record after taking the per-account lock. No payment
		// service, external callback, or other database connection inside this tx.
		fresh, err := tx.Source(sourceKind, c.source.ID)
		if err != nil && !errors.Is(err, contract.ErrMissing) {
			return err
		}
		if err != nil || fresh.UserID != uid {
			fresh = contract.Source{ID: c.source.ID, UserID: uid}
		}
		c.source = fresh
		old, err := tx.Allocations([]string{c.kind}, uid, fresh.ID-1, 1)
		if err != nil {
			return err
		}
		c.previous = domain.Allocation{Kind: c.kind, SourceID: fresh.ID, UserID: uid}
		if len(old) > 0 && old[0].SourceID == fresh.ID {
			c.previous = old[0]
		}
		now := s.now().UTC()
		target, version, err := c.target(revs, now)
		if err != nil {
			return err
		}
		delta := target - c.previous.Net
		if delta == 0 {
			return nil
		}
		if err = changeBalance(&a, delta); err != nil {
			return err
		}
		allocation := c.previous
		allocation.Changes++
		allocation.RuleVersion = version
		allocation.Net = target
		if err = tx.SaveAllocation(&allocation); err != nil {
			return err
		}
		kind := c.kind
		if allocation.Changes > 1 {
			kind = domain.Adjustment
		}
		return tx.Record(&a, &domain.Entry{
			EventKey: fmt.Sprintf("earn:%s:%d:%d", c.kind, fresh.ID, allocation.Changes), Kind: kind, SourceKind: c.kind, SourceID: fresh.ID,
			UserID: uid, Amount: delta, Balance: a.Balance, Version: version, CreatedAt: now,
		})
	})
}

// Merge source and allocation pages by stable ID so removed sources can also
// be reversed. The look-ahead row keeps a pair of first and base rewards together.
func (s *Service) reconcilePage(kind string, uid, after uint, revs []domain.Revision, since time.Time) (uint, error) {
	kinds := kindsFor(kind)
	rows, err := s.store.Sources(kind, uid, after, batchSize+1, since)
	if err != nil {
		return after, err
	}
	grants, err := s.store.Allocations(kinds, uid, after, batchSize*len(kinds)+1)
	if err != nil {
		return after, err
	}
	var next uint
	if len(rows) > batchSize {
		next = rows[batchSize].ID - 1
	}
	if len(grants) > batchSize*len(kinds) {
		bound := grants[len(grants)-1].SourceID - 1
		if next == 0 || bound < next {
			next = bound
		}
	}
	type key struct {
		kind string
		id   uint
	}
	candidates := map[key]rewardCandidate{}
	for _, src := range rows {
		if src.ID == 0 || (next > 0 && src.ID > next) {
			continue
		}
		for _, k := range kinds {
			candidates[key{k, src.ID}] = rewardCandidate{source: src, kind: k}
		}
	}
	for _, g := range grants {
		if next > 0 && g.SourceID > next {
			continue
		}
		key := key{g.Kind, g.SourceID}
		c := candidates[key]
		if c.source.UserID != g.UserID {
			c.source = contract.Source{ID: g.SourceID, UserID: g.UserID}
		}
		c.previous = g
		c.kind = g.Kind
		candidates[key] = c
	}
	now := s.now().UTC()
	var changed []rewardCandidate
	for _, c := range candidates {
		target, _, err := c.target(revs, now)
		if err != nil {
			return next, err
		}
		if target != c.previous.Net {
			changed = append(changed, c)
		}
	}
	sort.Slice(changed, func(i, j int) bool {
		if changed[i].source.ID == changed[j].source.ID {
			return changed[i].kind < changed[j].kind
		}
		return changed[i].source.ID < changed[j].source.ID
	})
	for _, c := range changed {
		if err := s.applyReward(kind, c, revs); err != nil {
			if errors.Is(err, contract.ErrMissing) {
				continue
			}
			return next, err
		}
	}
	return next, nil
}

// The periodic worker sweeps bounded pages, while a member opening their
// points center sees their own newly committed payments and refunds immediately.
func (s *Service) Reconcile(uid uint, cursors map[string]uint) error {
	revs, err := s.store.Revisions()
	if err != nil {
		return err
	}
	for _, kind := range sources {
		var since time.Time
		for _, r := range revs {
			if !r.Enabled {
				continue
			}
			for _, k := range kindsFor(kind) {
				if r.Rules[k].Enabled {
					since = r.EffectiveAt
				}
			}
		}
		if since.IsZero() {
			continue
		}
		after := cursors[kind]
		for {
			next, err := s.reconcilePage(kind, uid, after, revs, since)
			if cursors != nil {
				cursors[kind] = next
			}
			if err != nil {
				return fmt.Errorf("%s: %w", kind, err)
			}
			if next == 0 || cursors != nil {
				break
			}
			after = next
		}
	}
	return nil
}
