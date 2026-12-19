package integrationtest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
)

// Pause an approval between its read-only preflight and its write claim.
type pausedMerchant struct {
	*opGateway
	started, release chan struct{}
}

func (p *pausedMerchant) Card(ctx context.Context, id int64) (d.Card, error) {
	close(p.started)
	select {
	case <-ctx.Done():
		return d.Card{}, ctx.Err()
	case <-p.release:
		return p.opGateway.Card(ctx, id)
	}
}

func TestManagedMerchantRotationDuringApproval(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	db := readDB(t)
	old := &pausedMerchant{opFake(), make(chan struct{}), make(chan struct{})}
	next := opFake()
	next.balance.AvailableBalance = *opAmount("71.23")
	build := func(key, secret string, cards bool) (app.Live, error) {
		var live app.Live
		switch {
		case key == "old:key" && secret == "old:secret":
			live = app.Live{Reader: old, Scope: "one"}
			if cards {
				live.Operator = old
			}
		case key == "new:key" && secret == "new:secret":
			live = app.Live{Reader: next, Scope: "two"}
			if cards {
				live.Operator = next
			}
		default:
			return app.Live{}, d.ErrInvalid
		}
		return live, nil
	}
	s := app.NewManaged(gormstore.New(db), "test-only-orbitcard-encryption-key", build)
	initial, err := s.Configure(ctx, 1, app.ConfigInput{
		Mode: d.ModeProduction, Version: 1, Enabled: true, APIKey: "old:key", APISecret: "old:secret",
		AllowedActions: []string{"recharge"}, MaxAmount: new("20.00"),
	})
	readCheck(t, err)
	enabled, err := s.Configure(ctx, 1, app.ConfigInput{
		Mode: d.ModeProduction, Version: initial.Version, Enabled: true,
		CardOperationsEnabled: true, ConfirmCardOperations: true,
	})
	readCheck(t, err)
	over := opRequest(enabled.Version, "recharge")
	over.Amount = "20.01"
	if _, err = s.RequestCard(ctx, 1, over); !errors.Is(err, d.ErrBlocked) {
		t.Fatal("configured cap not enforced", err)
	}
	if _, err = s.RequestCard(ctx, 1, opRequest(enabled.Version, "freeze")); !errors.Is(err, d.ErrBlocked) {
		t.Fatal("unlisted action accepted", err)
	}
	op := opAsk(t, s, opRequest(enabled.Version, "recharge"))
	if _, err = s.ReviewCard(ctx, 1, enabled.Version, op.ID, "approve"); !errors.Is(err, d.ErrForbidden) {
		t.Fatal("actor approved own request", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.ReviewCard(ctx, 2, enabled.Version, op.ID, "approve")
		done <- err
	}()
	select {
	case <-old.started:
	case <-ctx.Done():
		t.Fatal("preflight did not start")
	}

	// The new merchant can be used immediately, without restarting the service.
	rotated, err := s.Configure(ctx, 1, app.ConfigInput{
		Mode: d.ModeProduction, Version: enabled.Version, Enabled: true, APIKey: "new:key", APISecret: "new:secret",
	})
	readCheck(t, err)
	if rotated.LiveWrites || !rotated.Enabled {
		t.Fatal("new merchant inherited old grant or remained unavailable")
	}
	if _, err = s.Read(ctx, 1, app.Query{Resource: "balance", Version: enabled.Version}); !errors.Is(err, d.ErrConflict) {
		t.Fatal("stale tab could access the new merchant", err)
	}
	balance, err := s.Read(ctx, 1, app.Query{Resource: "balance", Version: rotated.Version})
	readCheck(t, err)
	if balance != next.balance {
		t.Fatal("client did not switch merchants")
	}
	rows, err := s.Operations(ctx, 1, rotated.Version, 1)
	readCheck(t, err)
	if len(rows) != 0 {
		t.Fatal("old approvals leaked to a different merchant")
	}
	close(old.release)
	if err = <-done; !errors.Is(err, d.ErrConflict) || old.calls.Load() != 0 || next.calls.Load() != 0 {
		t.Fatal("approval crossed configuration change", err)
	}
}
