package domain

import "time"

const ModeProduction = "production"

// CardIntent is immutable after submission. Its server-generated key never
// leaves the server except in the signed request to OrbitCard.
type CardIntent struct {
	Key                         string `json:"-"`
	Action, ProductCode, Amount string
	CardID                      int64
}

type CardResult struct {
	Outcome                                                            Outcome
	OrderNo, FeeAmount, TotalDebitAmount, CreditAmount, RefundedAmount string
	OpenCardFee, RechargeFee                                           string
	CardID                                                             int64
	RetryAfterSeconds                                                  int
}

const (
	AwaitingApproval   = "awaiting_approval"
	Rejected           = "rejected"
	Submitting         = "submitting"
	Uncertain          = "uncertain"
	Processing         = "processing"
	OperationSucceeded = "succeeded"
	OperationFailed    = "failed"
)

// One durable record per intent. Access is scoped to the original API key.
// Configuration and per-card serialization happen under the settings lock.
type Operation struct {
	ID               uint       `gorm:"primaryKey" json:"id"`
	Scope            string     `gorm:"uniqueIndex:idx_oc_request;index:idx_oc_card" json:"-"`
	RequestID        string     `gorm:"uniqueIndex:idx_oc_request" json:"-"`
	Key              string     `gorm:"uniqueIndex" json:"-"`
	Version          uint64     `json:"-"`
	Actor            uint       `json:"actor"`
	Approver         uint       `json:"approver"`
	Action           string     `json:"action"`
	ProductCode      string     `json:"product_code"`
	CardID           int64      `gorm:"index:idx_oc_card" json:"card_id"`
	Amount           string     `json:"amount"`
	Status           string     `json:"status"`
	OrderNo          string     `json:"order_no"`
	FeeAmount        string     `json:"fee_amount"`
	OpenCardFee      string     `json:"open_card_fee,omitempty"`
	RechargeFee      string     `json:"recharge_fee,omitempty"`
	TotalDebitAmount string     `json:"total_debit_amount"`
	CreditAmount     string     `json:"credit_amount"`
	RefundedAmount   string     `json:"refunded_amount"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	NextCheckAt      *time.Time `json:"next_check_at"`
	Attempt          uint       `json:"-"`
	CanReconcile     bool       `gorm:"-" json:"can_reconcile"`
	CanApprove       bool       `gorm:"-" json:"can_approve"`
}

func (Operation) TableName() string { return "orbitcard_card_operations" }

func (o Operation) Intent() CardIntent {
	return CardIntent{Key: o.Key, Action: o.Action, CardID: o.CardID, ProductCode: o.ProductCode, Amount: o.Amount}
}
