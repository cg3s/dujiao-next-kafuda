// Package mock is a deterministic, offline simulator. No API key, HTTP
// transport or account credential is accepted by this adapter.
package mock

import (
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/google/uuid"
)

// Catalog supplies explicit fixtures, never a cartesian product of regions and plans.
func Catalog(scenario string) ([]d.Quote, error) {
	if scenario != "normal" && scenario != "rise" && scenario != "withdraw" {
		return nil, d.ErrInvalid
	}
	var rows []d.Quote
	for _, p := range []struct{ plan, country, currency, usd string }{
		{"go", "US", "USD", "8.00"}, {"plus", "US", "USD", "20.00"}, {"plus", "JP", "JPY", "18.00"},
		{"pro_5x", "US", "USD", "100.00"}, {"pro_20x", "US", "USD", "200.00"}, {"pro_25x", "US", "USD", "500.00"},
		{"credits_250", "US", "USD", "10.00"}, {"credits_1000", "US", "USD", "40.00"},
		{"credits_2500", "US", "USD", "100.00"}, {"credits_5000", "US", "USD", "200.00"},
	} {
		if scenario == "withdraw" && p.country == "JP" {
			continue
		}
		if scenario == "rise" && p.plan == "plus" {
			p.usd = "22.00"
		}
		rows = append(rows, d.Quote{Plan: p.plan, Country: p.country, Currency: p.currency, AmountUSD: p.usd,
			ServiceFee: "0.20", OpenFee: "0.90", RechargeRate: "0.009", Minimum: "10", Maximum: "1000", FX: "7.10"})
	}
	return rows, nil
}

func ValidScenario(s string) bool {
	switch s {
	case "success", "timeout", "decline", "partial", "unconfirmed", "challenge", "no_quote":
		return true
	}
	return false
}

// Reconcile models a later, independently verified entitlement on the same
// order. It is available only after observing an ambiguous fixture.
func Reconcile(request, plan, scenario string) d.Evidence {
	if scenario != "partial" && scenario != "unconfirmed" {
		return d.Evidence{}
	}
	e := Lookup(request, plan, "success", true)
	e.Revision = 3
	return e
}

// Lookup uses a stable synthetic UUID, so losing the acceptance response or
// restarting the server never changes the identity of a simulated charge.
func Lookup(request, plan, scenario string, final bool) d.Evidence {
	e := d.Evidence{ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("avanfinity-mock:"+request)).String(),
		RequestID: request, Plan: plan, Revision: 1, Status: "queued", Operation: "PENDING"}
	e.Processing.Active = true
	e.Processing.Status = "running"
	e.Payment.Status = "not_submitted"
	if !final {
		return e
	}
	e.Revision = 2
	e.Processing.Active = false
	e.Processing.Status = "finished"
	switch scenario {
	case "success", "timeout", "unconfirmed":
		e.Status = "completed"
		e.Operation = "SUCCEEDED"
		e.Payment.Status = "paid"
		e.Payment.TargetConfirmed = scenario != "unconfirmed"
	case "decline":
		e.Status = "declined"
		e.Operation = "COMPENSATED"
		e.Payment.Status = "declined"
	case "partial":
		e.Status = "failed"
		e.Operation = "RECONCILE_REQUIRED"
		e.Payment.Status = "partially_paid"
	default:
		e.Status = "requires_action"
		e.Payment.Status = "unknown"
	}
	return e
}
