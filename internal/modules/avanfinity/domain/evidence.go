package domain

const (
	Pending    = "pending_payment"
	Paid       = "awaiting_authorization"
	Processing = "processing"
	Review     = "manual_review"
	Declined   = "declined"
	Completed  = "completed"
	Refunded   = "refunded"
)

// Only the fields needed to reconcile a simulated GPT order. Do not persist
// supplier responses, credentials, payment links or account details.
type Evidence struct {
	ID        string `json:"id"`
	RequestID string `json:"clientRequestId"`
	Plan      string `json:"plan"`
	Revision  int64  `json:"revision"`
	Status    string `json:"status"`
	Operation string `json:"operationStatus"`
	Payment   struct {
		Status                string `json:"status"`
		TargetConfirmed       bool   `json:"targetConfirmed"`
		AuthorizationObserved bool   `json:"authorizationObserved"`
	} `json:"payment"`
	Processing struct {
		Active bool   `json:"active"`
		Status string `json:"status"`
	} `json:"processing"`
}

func (e Evidence) Stage() string {
	if e.Operation == "RECONCILE_REQUIRED" || e.Payment.Status == "partially_paid" || e.Payment.Status == "unknown" {
		return Review
	}
	if e.Processing.Active {
		switch e.Status {
		case "ready", "queued", "running", "awaiting_card", "funding_pending", "pending", "cancel_requested":
			return Processing
		}
		return Review
	}
	if e.Processing.Status != "finished" {
		return Review
	}
	switch e.Status {
	case "completed":
		if e.Operation == "SUCCEEDED" && e.Payment.Status == "paid" && e.Payment.TargetConfirmed {
			return Completed
		}
	case "declined", "failed_precharge", "cancelled":
		if e.Operation == "COMPENSATED" && !e.Payment.TargetConfirmed && !e.Payment.AuthorizationObserved &&
			(e.Payment.Status == "not_submitted" || e.Payment.Status == "declined") {
			return Declined
		}
	}
	return Review
}
