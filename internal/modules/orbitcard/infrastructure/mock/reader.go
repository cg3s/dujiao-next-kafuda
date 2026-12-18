// Package mock supplies only synthetic, offline OrbitCard results.
package mock

import (
	"context"
	"encoding/json"
	"fmt"

	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

type Reader struct{}

var _ c.Reader = Reader{}

func amount(s string) *d.Amount {
	v, err := d.ParseAmount(s)
	if err != nil {
		panic("invalid OrbitCard fixture")
	}
	return &v
}

func (Reader) Plans(context.Context) (d.Plans, error) {
	return d.Plans{Enabled: true, TierID: 1, TierName: "DEMO", Plans: []d.Plan{
		{Type: "gpt-plus", Name: "ChatGPT Plus", Category: "subscription", ServiceCode: "chatgpt", FeeConfigured: true, ServiceFee: amount("0.15")},
		{Type: "credits-250", Name: "Codex 250", Category: "credits", ServiceCode: "chatgpt", FeeConfigured: true, ServiceFee: amount("0.00")},
		{Type: "team-month", Name: "ChatGPT Team", Category: "subscription", ServiceCode: "chatgpt", RequiresSeatQuantity: true, SeatConfiguration: "2-1", FeeConfigured: true, ServiceFee: amount("0.30")},
		{Type: "grok-super-monthly", Name: "Grok Super", Category: "subscription", ServiceCode: "grok", FeeConfigured: true, ServiceFee: amount("0.25")},
	}}, nil
}

func (Reader) Regions(_ context.Context, plan string) ([]d.Region, error) {
	switch plan {
	case "gpt-plus":
		return []d.Region{{Code: "PH", Default: true}, {Code: "US"}}, nil
	case "credits-250", "team-month", "grok-super-monthly":
		return []d.Region{{Code: "US", Default: true}}, nil
	default:
		return nil, d.ErrInvalid
	}
}

func (Reader) Balance(context.Context) (d.Balance, error) {
	return d.Balance{AvailableBalance: *amount("1000.00"), FrozenBalance: *amount("0.00"), TotalBalance: *amount("1000.00"), PendingDepositAmount: *amount("0.00"), EstimatedCardBalance: *amount("100.00"), UpdatedAt: "2026-12-01T00:00:00Z"}, nil
}
func (Reader) Products(context.Context) ([]d.CardProduct, error) {
	return []d.CardProduct{{ProductCode: "DEMO", CardType: "prepaid", Network: "DEMO", IssuingArea: "US", RemainingOpenCardNum: new(int64(5)), MinInitialAmount: amount("10.00"), MinRetainedBalance: amount("1.00")}}, nil
}
func pageOf[T any](rows []T, page int) ([]T, error) {
	if page < 1 || page > 100 {
		return nil, d.ErrInvalid
	}
	if page > 1 {
		return []T{}, nil
	}
	return rows, nil
}
func (Reader) Card(_ context.Context, id int64) (d.Card, error) {
	if id != 1 {
		return d.Card{}, d.ErrInvalid
	}
	return d.Card{CardID: 1, ProductCode: "DEMO", Status: "ACTIVE", LastFour: "0001", Balance: amount("100.00")}, nil
}
func (r Reader) Cards(ctx context.Context, page int) ([]d.Card, error) {
	v, _ := r.Card(ctx, 1)
	return pageOf([]d.Card{v}, page)
}
func (Reader) Transactions(_ context.Context, id int64, page int) ([]d.Transaction, error) {
	if id != 1 {
		return nil, d.ErrInvalid
	}
	return pageOf([]d.Transaction{{CardID: 1, TransactionID: "DEMO-SETTLE-001", TransactionType: "Settlement", Status: "success", SettlementAmount: amount("19.99"), SettlementCurrency: "USD"}}, page)
}
func (Reader) Flows(_ context.Context, id int64, kind string, page int) ([]d.Flow, error) {
	if id != 1 || kind != "recharge" && kind != "refund" {
		return nil, d.ErrInvalid
	}
	if kind == "refund" {
		return []d.Flow{}, nil
	}
	return pageOf([]d.Flow{{OrderNo: "DEMO-FUND-001", Amount: amount("100.00"), FeeAmount: amount("0.00"), Status: "success"}}, page)
}

func (Reader) Orders(_ context.Context, page int) ([]d.Summary, error) {
	return pageOf([]d.Summary{{
		SubscriptionRef: d.SubscriptionRef{ClientOrderNo: "DEMO-SHOP-001", TaskNo: "DEMO-SUB-001", PlanType: "gpt-plus", Region: "US", ServiceCode: "chatgpt"},
		Status:          "succeeded", FeeStatus: d.FeeChargePending, ServiceFee: amount("0.15"),
	}}, page)
}

func (r Reader) Verify(ctx context.Context, ref d.SubscriptionRef) (d.Subscription, error) {
	orders, _ := r.Orders(ctx, 1)
	if ref != orders[0].SubscriptionRef {
		return d.Subscription{}, d.ErrEvidenceMismatch
	}
	return d.ParseSubscriptionDetail([]byte(`{"task_no":"DEMO-SUB-001","orderId":"DEMO-SUB-001","client_order_no":"DEMO-SHOP-001","plan_type":"gpt-plus","paymentRegion":"US","status":"succeeded","subscription_succeeded":true,"subscriptionCancelled":null,"query_source":"upstream","payment":{"amount":19.99,"currency":"USD"},"service_fee":"0.15","currency":"USDT","billing_policy":"reserve_v1","fee_status":"charge_pending"}`), ref)
}

// Catalog is a deliberately separate local price source. Regions do not
// provide prices and the unquoted Philippine option must remain unpriced.
func Catalog(ctx context.Context) ([]d.SimQuote, error) {
	r := Reader{}
	plans, _ := r.Plans(ctx)
	var options []d.SimQuote
	for _, plan := range plans.Plans {
		regions, err := r.Regions(ctx, plan.Type)
		if err != nil {
			return nil, err
		}
		for _, region := range regions {
			q := d.SimQuote{ServiceCode: plan.ServiceCode, PlanType: plan.Type, Name: plan.Name, Category: plan.Category, Region: region.Code, SeatConfiguration: plan.SeatConfiguration, ServiceFeeUSDT: plan.ServiceFee.String()}
			if region.Code == "US" {
				switch plan.Type {
				case "gpt-plus":
					q.AmountUSD, q.DepositUSD = "19.99", "20.00"
				case "credits-250":
					q.AmountUSD, q.DepositUSD = "8.00", "10.00"
				case "team-month":
					q.AmountUSD, q.DepositUSD = "75.00", "75.00"
				case "grok-super-monthly":
					q.AmountUSD, q.DepositUSD = "30.00", "30.00"
				}
			}
			options = append(options, q)
		}
	}
	return options, nil
}

// Result simulates a detail lookup on the original merchant order. The mock
// never receives buyer login material or opens a verification page.
func Result(o d.SimOrder) (d.Subscription, error) {
	ref := d.SubscriptionRef{TaskNo: fmt.Sprintf("DEMO-SUB-%d", o.ID), ClientOrderNo: o.ChildNo, PlanType: o.SKU.PlanType, ServiceCode: o.SKU.ServiceCode, Region: o.SKU.Region, SeatConfiguration: o.SKU.SeatConfiguration}
	result := map[string]any{"orderId": ref.TaskNo, "client_order_no": ref.ClientOrderNo, "service_code": ref.ServiceCode, "plan_type": ref.PlanType, "paymentRegion": ref.Region, "seat_configuration": ref.SeatConfiguration, "query_source": "upstream", "billing_policy": "reserve_v1", "status": "succeeded", "subscription_succeeded": true, "subscriptionCancelled": true, "fee_status": "settled"}
	switch o.Scenario {
	case "captcha", "captcha_rotate":
		if o.VerificationRound == 0 || o.Scenario == "captcha_rotate" && o.VerificationRound == 1 {
			result["status"] = "processing"
			result["stage"] = "awaiting_captcha"
			result["subscription_succeeded"] = nil
			result["subscriptionCancelled"] = nil
			result["fee_status"] = "frozen"
		}
	case "timeout", "late_success":
		if o.Stage != "uncertain" {
			result["status"] = "failed"
			result["task_status"] = "failed"
			result["subscription_succeeded"] = nil
			result["subscriptionCancelled"] = nil
			result["query_source"] = "snapshot"
			result["fee_status"] = "released"
		} else if o.Scenario == "late_success" {
			result["fee_status"] = "released"
		}
	case "fee_pending":
		if !o.Delivered {
			result["fee_status"] = "charge_pending"
		}
		result["subscriptionCancelled"] = nil
	}
	if o.Scenario == "failed" || o.Scenario == "timeout" && o.Stage == "uncertain" {
		result["status"] = "failed"
		result["subscription_succeeded"] = false
		result["subscriptionCancelled"] = nil
		result["fee_status"] = "released"
	}
	if o.SKU.ServiceFeeUSDT == "0.00" {
		result["fee_status"] = "none"
	}
	result["service_fee"], result["currency"] = o.SKU.ServiceFeeUSDT, "USDT"
	if result["status"] == "succeeded" {
		result["payment"] = map[string]any{"currency": "USD", "amount": json.Number(o.SKU.AmountUSD)}
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return d.Subscription{}, d.ErrInvalid
	}
	return d.ParseSubscriptionDetail(raw, ref)
}
