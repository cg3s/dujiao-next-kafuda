package mock_test

import (
	"encoding/json"
	"testing"

	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/mock"
	"github.com/shopspring/decimal"
)

func TestPrecisionAndPolicy(t *testing.T) {
	rows, err := mock.Catalog("normal")
	if err != nil || len(rows) != 10 {
		t.Fatal(err, len(rows))
	}
	policy, err := (d.Pricing{Percent: "10", MaxMarkup: "15"}).Rule()
	if err != nil {
		t.Fatal(err)
	}
	q := rows[2]
	q.ServiceFee = "0"
	price, err := q.Estimate(policy, nil)
	if err != nil || price.DebitUSD != "22.0890" || price.FundingFeeUSD != "0.1890" ||
		price.CostCNY != "135.53" || price.SaleCNY != "150.00" {
		t.Fatal(price, err)
	}
	debit, _ := d.Parse(price.DebitUSD, 4)
	if debit.Mul(decimal.NewFromInt(1000)).StringFixed(4) != "22089.0000" {
		t.Fatal(debit)
	}
	for pct, want := range map[string]string{"0": "136.00", "20": "163.00"} {
		got, err := q.Estimate(policy, &pct)
		if err != nil || got.SaleCNY != want {
			t.Fatal(pct, got, err)
		}
	}
	q.AmountUSD = "18.01"
	if got, err := q.Estimate(policy, nil); err != nil || got.DebitUSD != "22.0991" || got.FundingFeeUSD != "0.1891" {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"", "0", "-10", "0.001e2", "1.1234567", " 4", "100000000"} {
		q.AmountUSD = bad
		if _, err := q.Estimate(policy, nil); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	q = rows[0]
	q.Restricted = true
	if _, err := q.Estimate(policy, nil); err == nil {
		t.Fatal("restricted card")
	}
}

func TestOrderEvidence(t *testing.T) {
	for s, want := range map[string]string{"success": d.Completed, "decline": d.Declined, "partial": d.Review, "timeout": d.Completed, "unconfirmed": d.Review} {
		first := mock.Lookup("test", "plus", s, false)
		last := mock.Lookup("test", "plus", s, true)
		if first.Stage() != d.Processing || first.ID != last.ID || last.Stage() != want {
			t.Fatal(s, first, last)
		}
	}
	var unsafe d.Evidence
	if err := json.Unmarshal([]byte(`{"id":"example","status":"completed","operationStatus":"SUCCEEDED","payment":{"status":"paid","targetConfirmed":true}}`), &unsafe); err != nil || unsafe.Stage() != d.Review {
		t.Fatal(err, unsafe)
	}
	e := mock.Lookup("test", "plus", "decline", true)
	e.Payment.AuthorizationObserved = true
	if e.Stage() != d.Review {
		t.Fatal("authorization still at risk")
	}
	e = mock.Lookup("test", "plus", "success", true)
	e.Operation = "PENDING"
	if e.Stage() != d.Review {
		t.Fatal("unsettled success")
	}
}
