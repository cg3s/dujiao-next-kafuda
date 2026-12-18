package domain

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Outcome is the business result, independent of the local task, renewal
// setting and fee ledger. Unknown never authorizes a retry with new identity.
type Outcome string

const (
	Unknown   Outcome = ""
	Pending   Outcome = "pending"
	Succeeded Outcome = "succeeded"
	Failed    Outcome = "failed"
)

var (
	ErrInvalidEvidence  = errors.New("invalid orbitcard evidence")
	ErrEvidenceMismatch = errors.New("orbitcard evidence identity mismatch")
	evidenceID          = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	evidenceRegion      = regexp.MustCompile(`^[A-Z]{2}$`)
)

// SeatCount validates the standard-premium seat split, including fixed offers.
func SeatCount(configuration string) (int, bool) {
	a, b, ok := strings.Cut(configuration, "-")
	if !ok {
		return 0, false
	}
	standard, err1 := strconv.ParseUint(a, 10, 8)
	premium, err2 := strconv.ParseUint(b, 10, 8)
	total := standard + premium
	if err1 != nil || err2 != nil || total < 1 || total > 200 {
		return 0, false
	}
	return int(total), true
}

type SubscriptionRef struct {
	ClientOrderNo     string `json:"client_order_no"`
	TaskNo            string `json:"task_no"`
	PlanType          string `json:"plan_type"`
	Region            string `json:"payment_region"`
	ServiceCode       string `json:"service_code"`
	SeatConfiguration string `json:"seat_configuration,omitempty"`
}

type FeeStatus string

const (
	FeeNone           FeeStatus = "none"
	FeeFrozen         FeeStatus = "frozen"
	FeeChargePending  FeeStatus = "charge_pending"
	FeeSettled        FeeStatus = "settled"
	FeeChargeFailed   FeeStatus = "charge_failed"
	FeeReleasePending FeeStatus = "release_pending"
	FeeReleased       FeeStatus = "released"
)

// Subscription is an allowlist. No login material, payment links, email,
// supplier messages or verification tickets belong in this model.
type Subscription struct {
	SubscriptionRef
	Outcome               Outcome    `json:"outcome"`
	QuerySource           string     `json:"query_source,omitempty"`
	ResultAt              *time.Time `json:"result_at,omitempty"`
	Stage                 string     `json:"stage,omitempty"`
	SubscriptionCancelled *bool      `json:"subscription_cancelled"`
	CancellationReported  bool       `json:"-"`
	BillingPolicy         string     `json:"billing_policy,omitempty"`
	FeeStatus             FeeStatus  `json:"fee_status,omitempty"`
	ServiceFee            *Amount    `json:"service_fee,omitempty"`
	Payment               *Payment   `json:"payment,omitempty"`
}

// Distinguish legacy omission from an explicit null or false.
type evidenceBool struct {
	present bool
	value   *bool
}

func (b *evidenceBool) UnmarshalJSON(raw []byte) error {
	b.present = true
	return json.Unmarshal(raw, &b.value)
}

type subscriptionWire struct {
	SubscriptionRef
	OrderID        string       `json:"orderId"`
	PaymentRegion  string       `json:"paymentRegion"`
	Service        string       `json:"serviceCode"`
	Seats          string       `json:"seatConfiguration"`
	Quantity       *int         `json:"seat_quantity"`
	SeatQuantity   *int         `json:"seatQuantity"`
	Status         string       `json:"status"`
	UpstreamStatus string       `json:"upstream_status"`
	Success        evidenceBool `json:"subscription_succeeded"`
	Cancelled      evidenceBool `json:"subscriptionCancelled"`
	QuerySource    string       `json:"query_source"`
	ResultAt       *time.Time   `json:"result_at"`
	RequestError   *struct{}    `json:"request_error"`
	Stage          string       `json:"stage"`
	Captcha        *struct{}    `json:"captcha"`
	FeeStatus      FeeStatus    `json:"fee_status"`
	ServiceFee     *Amount      `json:"service_fee"`
	Currency       string       `json:"currency"`
	BillingPolicy  string       `json:"billing_policy"`
	Payment        *Payment     `json:"payment"`
}

func (w subscriptionWire) identity(expected SubscriptionRef) (SubscriptionRef, error) {
	ref := w.SubscriptionRef
	for _, pair := range []struct {
		dst   *string
		alias string
	}{
		{&ref.TaskNo, w.OrderID}, {&ref.Region, w.PaymentRegion},
		{&ref.ServiceCode, w.Service}, {&ref.SeatConfiguration, w.Seats},
	} {
		if pair.alias == "" {
			continue
		}
		if *pair.dst != "" && *pair.dst != pair.alias {
			return SubscriptionRef{}, ErrEvidenceMismatch
		}
		*pair.dst = pair.alias
	}
	if ref.ServiceCode == "" {
		ref.ServiceCode = "chatgpt"
	}
	if !evidenceID.MatchString(ref.TaskNo) || (ref.ClientOrderNo != "" && !evidenceID.MatchString(ref.ClientOrderNo)) ||
		(ref.PlanType != "" && !evidenceID.MatchString(ref.PlanType)) ||
		(ref.Region != "" && !evidenceRegion.MatchString(ref.Region)) ||
		(ref.ServiceCode != "chatgpt" && ref.ServiceCode != "grok") {
		return SubscriptionRef{}, ErrInvalidEvidence
	}
	if !ref.Matches(expected) {
		return SubscriptionRef{}, ErrEvidenceMismatch
	}
	if ref.SeatConfiguration != "" || w.Quantity != nil || w.SeatQuantity != nil {
		n, valid := SeatCount(ref.SeatConfiguration)
		if !valid || (w.Quantity != nil && *w.Quantity != n) || (w.SeatQuantity != nil && *w.SeatQuantity != n) {
			return SubscriptionRef{}, ErrEvidenceMismatch
		}
	}
	return ref, nil
}

func (ref SubscriptionRef) Matches(expected SubscriptionRef) bool {
	return (expected.TaskNo != "" || expected.ClientOrderNo != "") &&
		(expected.TaskNo == "" || ref.TaskNo == expected.TaskNo) &&
		(expected.ClientOrderNo == "" || ref.ClientOrderNo == expected.ClientOrderNo) &&
		(expected.PlanType == "" || ref.PlanType == expected.PlanType) &&
		(expected.Region == "" || ref.Region == expected.Region) &&
		(expected.ServiceCode == "" || ref.ServiceCode == expected.ServiceCode) &&
		ref.SeatConfiguration == expected.SeatConfiguration
}

// ParseSubscriptionDetail accepts only the data object of a verified detail
// response. Summaries lack query_source and cannot authorize delivery.
func ParseSubscriptionDetail(data []byte, expected SubscriptionRef) (Subscription, error) {
	var w subscriptionWire
	if json.Unmarshal(data, &w) != nil || w.RequestError != nil || (w.ServiceFee != nil && w.Currency != "USDT") {
		return Subscription{}, ErrInvalidEvidence
	}
	ref, err := w.identity(expected)
	if err != nil {
		return Subscription{}, err
	}
	out := Subscription{SubscriptionRef: ref, Payment: w.Payment, ServiceFee: w.ServiceFee,
		SubscriptionCancelled: w.Cancelled.value, CancellationReported: w.Cancelled.present, ResultAt: w.ResultAt}
	switch w.FeeStatus {
	case FeeNone, FeeFrozen, FeeChargePending, FeeSettled, FeeChargeFailed, FeeReleasePending, FeeReleased:
		out.FeeStatus = w.FeeStatus
	}
	switch w.BillingPolicy {
	case "reserve_v1", "success_debit_v1":
		out.BillingPolicy = w.BillingPolicy
	}
	switch w.QuerySource {
	case "snapshot":
		out.QuerySource = w.QuerySource
	case "upstream":
		out.QuerySource = w.QuerySource
		switch w.Stage {
		case "", "awaiting_captcha", "captcha_submitted":
			out.Stage = w.Stage
			out.Outcome = w.outcome()
		}
	}
	return out, nil
}

func (w subscriptionWire) outcome() Outcome {
	state := w.Status
	if state == "" {
		state = w.UpstreamStatus
	}
	if w.UpstreamStatus != "" && state != w.UpstreamStatus {
		return Unknown
	}
	if state == "pending" || state == "processing" {
		if w.Success.value != nil {
			return Unknown
		}
		return Pending
	}
	if w.Stage != "" || w.Captcha != nil {
		return Unknown
	}
	if state != "" && state != "succeeded" && state != "failed" {
		return Unknown
	}
	if w.Success.present {
		if w.Success.value == nil || (state != "" && *w.Success.value != (state == "succeeded")) {
			return Unknown
		}
		if *w.Success.value {
			return Succeeded
		}
		return Failed
	}
	switch state {
	case "succeeded":
		return Succeeded
	case "failed":
		return Failed
	}
	return Unknown
}
