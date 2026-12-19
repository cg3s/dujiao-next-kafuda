package application

import (
	"context"
	"crypto/rand"
	"errors"
	"strconv"
	"time"

	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

func (s connection) operationsAccess(cfg d.Settings, actor uint, version uint64) error {
	if actor == 0 {
		return d.ErrForbidden
	}
	if version != cfg.Version {
		return d.ErrConflict
	}
	if !s.ready() || (cfg.Enabled && cfg.Scope != "" && cfg.Scope != s.live.Scope) {
		return d.ErrBlocked
	}
	return nil
}

func (service *Service) Operations(ctx context.Context, actor uint, version uint64, page int) ([]d.Operation, error) {
	if page < 1 || page > 100000 {
		return nil, d.ErrInvalid
	}
	cfg, err := service.store.Settings(ctx)
	if err != nil {
		return nil, err
	}
	s := service.forSettings(cfg)
	if err := s.operationsAccess(cfg, actor, version); err != nil {
		return nil, err
	}
	rows, err := s.store.Operations(ctx, s.live.Scope, page)
	if err != nil {
		return nil, err
	}
	current, err := s.store.Settings(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.operationsAccess(current, actor, version); err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i] = s.publicOperation(rows[i], current, actor)
	}
	return rows, nil
}

func (s connection) publicOperation(op d.Operation, cfg d.Settings, actor uint) d.Operation {
	decision := "reconcile"
	if op.Action == "create" {
		decision = "replay"
	}
	op.CanReconcile = s.reviewAllowed(cfg, op, actor, decision) == nil
	op.CanApprove = s.reviewAllowed(cfg, op, actor, "approve") == nil
	op.Key, op.Scope, op.RequestID = "", "", ""
	return op
}

func (s *Service) saveCard(r c.Records, op *d.Operation, actor uint, version uint64, event string) error {
	if err := r.SaveOperation(op); err != nil {
		return err
	}
	return s.audit(r, actor, "card."+op.Action+"."+event, strconv.FormatUint(uint64(op.ID), 10), version)
}

// RequestCard only records an immutable request. The browser's UUID deduplicates
// retries of this endpoint. An independent server key is used with the supplier.
func (service *Service) RequestCard(ctx context.Context, actor uint, in CardRequest) (d.Operation, error) {
	var out d.Operation
	if actor == 0 {
		return out, d.ErrForbidden
	}
	err := service.store.Change(ctx, func(r c.Records, cfg *d.Settings) error {
		s := service.forSettings(*cfg)
		if err := s.operationsAccess(*cfg, actor, in.Version); err != nil {
			return err
		}
		if !s.status(*cfg).LiveWrites {
			return d.ErrBlocked
		}
		op, err := in.operation(actor, s.live.Scope)
		if err != nil {
			return err
		}
		if err := s.live.check(op); err != nil {
			return err
		}
		prev, err := r.ByRequest(op.Scope, op.RequestID)
		if err != nil {
			return err
		}
		if prev != nil {
			if prev.Actor != actor || prev.Action != op.Action || prev.Amount != op.Amount || prev.ProductCode != op.ProductCode ||
				(prev.Action != "create" && prev.CardID != op.CardID) {
				return d.ErrConflict
			}
			out = s.publicOperation(*prev, *cfg, actor)
			return nil
		}
		// All unresolved creates use the zero slot until the supplier assigns
		// an ID. An uncertain create cannot be duplicated with a fresh UUID.
		busy, err := r.InFlight(op.Scope, op.CardID)
		if err != nil {
			return err
		}
		if busy {
			return d.ErrConflict
		}
		op.Key = "oc_" + rand.Text()
		if err := s.saveCard(r, &op, actor, cfg.Version, "request"); err != nil {
			return err
		}
		out = s.publicOperation(op, *cfg, actor)
		return nil
	})
	if err != nil {
		return d.Operation{}, err
	}
	return out, nil
}

func (s connection) reviewAllowed(cfg d.Settings, op d.Operation, actor uint, decision string) error {
	if op.Scope != s.live.Scope || actor == 0 {
		return d.ErrForbidden
	}
	status := s.status(cfg)
	switch decision {
	case "approve", "reject":
		if actor == op.Actor {
			return d.ErrForbidden
		}
		if op.Status != d.AwaitingApproval {
			return d.ErrConflict
		}
		if decision == "reject" {
			return nil
		}
		if op.Version != cfg.Version {
			return d.ErrConflict
		}
	case "replay", "reconcile":
		if op.Status != d.Processing && op.Status != d.Uncertain && op.Status != d.Submitting {
			return d.ErrConflict
		}
		if op.Approver == 0 || op.Approver == op.Actor {
			return d.ErrForbidden
		}
		if op.NextCheckAt != nil && s.now().Before(*op.NextCheckAt) {
			return d.ErrBusy
		}
		if decision == "reconcile" {
			if !status.Enabled || cfg.Mode != d.ModeProduction {
				return d.ErrBlocked
			}
			switch op.Action {
			case "freeze", "unfreeze":
				return nil
			case "recharge", "refund":
				if op.OrderNo != "" {
					return nil
				}
			}
			return d.ErrBlocked
		}
		if op.Action != "create" || op.Approver != actor {
			return d.ErrForbidden
		}
	default:
		return d.ErrInvalid
	}
	if !status.LiveWrites {
		return d.ErrBlocked
	}
	return s.live.check(op)
}

// Claim the operation under the same durable lock as settings. Only that
// claim can submit, and only its attempt can publish a result.
func (service *Service) ReviewCard(ctx context.Context, actor uint, version uint64, id uint, decision string) (d.Operation, error) {
	var empty, claimed d.Operation
	if actor == 0 {
		return empty, d.ErrForbidden
	}
	if id == 0 {
		return empty, d.ErrInvalid
	}
	cfg, err := service.store.Settings(ctx)
	if err != nil {
		return empty, err
	}
	s := service.forSettings(cfg)
	if err := s.operationsAccess(cfg, actor, version); err != nil {
		return empty, err
	}
	before, err := s.store.Operation(ctx, s.live.Scope, id)
	if err != nil {
		return empty, err
	}
	if before == nil {
		return empty, d.ErrForbidden
	}
	if err := s.reviewAllowed(cfg, *before, actor, decision); err != nil {
		return empty, err
	}
	if decision == "approve" {
		if err := s.live.preflight(ctx, *before); err != nil {
			return empty, err
		}
	}
	err = s.store.Change(ctx, func(r c.Records, current *d.Settings) error {
		if err := s.operationsAccess(*current, actor, version); err != nil {
			return err
		}
		op, err := r.Operation(s.live.Scope, id)
		if err != nil {
			return err
		}
		if op == nil || op.Attempt != before.Attempt || op.Intent() != before.Intent() {
			return d.ErrConflict
		}
		if err := s.reviewAllowed(*current, *op, actor, decision); err != nil {
			return err
		}
		if decision == "reject" {
			op.Status, op.Approver = d.Rejected, actor
		} else {
			if decision == "approve" {
				op.Approver = actor
			}
			op.Status = d.Submitting
			op.Attempt++
			until := s.now().Add(2 * time.Minute)
			op.NextCheckAt = &until
		}
		if err := s.saveCard(r, op, actor, version, decision); err != nil {
			return err
		}
		claimed = *op
		return nil
	})
	if err != nil {
		return empty, err
	}
	if decision == "reject" {
		return s.publicOperation(claimed, cfg, actor), nil
	}

	var evidence d.CardResult
	if decision == "reconcile" {
		evidence, err = s.live.lookup(ctx, claimed)
	} else {
		evidence, err = s.live.Operator.Execute(ctx, claimed.Intent())
	}
	// From the first attempted dispatch, transport failures are ambiguous.
	// Persist that fact even when the client closed the page.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	return s.finishCard(finish, claimed, actor, version, evidence, err)
}

func (s connection) finishCard(ctx context.Context, claim d.Operation, actor uint, version uint64, result d.CardResult, callErr error) (d.Operation, error) {
	var out d.Operation
	var stale bool
	err := s.store.Change(ctx, func(r c.Records, cfg *d.Settings) error {
		op, err := r.Operation(claim.Scope, claim.ID)
		if err != nil {
			return err
		}
		if op == nil || op.Attempt != claim.Attempt || op.Status != d.Submitting {
			return d.ErrConflict
		}
		delay := max(5*time.Second, time.Duration(result.RetryAfterSeconds)*time.Second)
		var remote c.ReadError
		if errors.As(callErr, &remote) {
			delay = max(delay, remote.RetryDelay())
		}
		until := s.now().Add(delay)
		op.Status, op.NextCheckAt = d.Uncertain, &until
		if callErr == nil {
			if err := applyEvidence(r, op, result); err != nil {
				return err
			}
		}
		if err := s.saveCard(r, op, actor, version, op.Status); err != nil {
			return err
		}
		stale = cfg.Version != version
		out = s.publicOperation(*op, *cfg, actor)
		return nil
	})
	if err != nil {
		return d.Operation{}, err
	}
	if stale {
		return d.Operation{}, d.ErrConflict
	}
	return out, nil
}
