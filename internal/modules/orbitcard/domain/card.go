package domain

import "encoding/json"

// A positive CardID is exposed only on confirmed success. ErrorCode is an
// individual batch request error, not a terminal card order failure.
type CardOrder struct {
	Index             int     `json:"index,omitempty"`
	OrderNo           string  `json:"order_no,omitempty"`
	CardID            int64   `json:"card_id,omitempty"`
	Outcome           Outcome `json:"outcome"`
	Refunded          bool    `json:"refunded,omitempty"`
	RetryAfterSeconds int     `json:"retry_after_seconds,omitempty"`
	ErrorCode         int     `json:"error_code,omitempty"`
	InitialAmount     *Amount `json:"initial_amount,omitempty"`
	OpenCardFee       *Amount `json:"open_card_fee,omitempty"`
	RechargeFee       *Amount `json:"recharge_fee,omitempty"`
	TotalFeeAmount    *Amount `json:"total_fee_amount,omitempty"`
	TotalDebitAmount  *Amount `json:"total_debit_amount,omitempty"`
}

type cardOrderWire struct {
	OrderNo           string       `json:"order_no"`
	Status            string       `json:"status"`
	CardID            int64        `json:"card_id"`
	Completed         evidenceBool `json:"completed"`
	RetryAfterSeconds int          `json:"retry_after_seconds"`
	InitialAmount     *Amount      `json:"initial_amount"`
	OpenCardFee       *Amount      `json:"open_card_fee"`
	RechargeFee       *Amount      `json:"recharge_fee"`
	TotalFeeAmount    *Amount      `json:"total_fee_amount"`
	TotalDebitAmount  *Amount      `json:"total_debit_amount"`
}

// ParseCardOrder checks the data object against the order from the first
// response, or accepts a new order number if none was previously known.
func ParseCardOrder(data []byte, expectedOrderNo string) (CardOrder, error) {
	var w cardOrderWire
	if json.Unmarshal(data, &w) != nil {
		return CardOrder{}, ErrInvalidEvidence
	}
	return w.classify(expectedOrderNo)
}

func (w cardOrderWire) classify(expectedOrderNo string) (CardOrder, error) {
	if !evidenceID.MatchString(w.OrderNo) || w.RetryAfterSeconds < 0 {
		return CardOrder{}, ErrInvalidEvidence
	}
	if expectedOrderNo != "" && expectedOrderNo != w.OrderNo {
		return CardOrder{}, ErrEvidenceMismatch
	}
	out := CardOrder{OrderNo: w.OrderNo, RetryAfterSeconds: w.RetryAfterSeconds, InitialAmount: w.InitialAmount,
		OpenCardFee: w.OpenCardFee, RechargeFee: w.RechargeFee, TotalFeeAmount: w.TotalFeeAmount, TotalDebitAmount: w.TotalDebitAmount}
	if w.Completed.present && w.Completed.value == nil {
		return out, nil
	}
	if w.Completed.value != nil && !*w.Completed.value {
		out.Outcome = Pending
		return out, nil
	}
	switch w.Status {
	case "success":
		if w.CardID > 0 {
			out.CardID = w.CardID
			out.Outcome = Succeeded
		}
	case "failed", "refunded":
		out.Refunded = w.Status == "refunded"
		out.Outcome = Failed
	case "created", "validating", "balance_locked", "processing", "pending_confirm":
		if !w.Completed.present {
			out.Outcome = Pending
		}
	}
	return out, nil
}

// ParseCardBatch orders the result by the one-based request index. Callers
// must compare each OrderNo to its stored identity before applying a replay.
func ParseCardBatch(data []byte, quantity int) ([]CardOrder, error) {
	var batch struct {
		Total     int  `json:"total"`
		Succeeded *int `json:"succeeded"`
		Failed    *int `json:"failed"`
		Items     []struct {
			Index   int            `json:"index"`
			Success *bool          `json:"success"`
			Data    *cardOrderWire `json:"data"`
			Error   *struct {
				Code int `json:"code"`
			} `json:"error"`
		} `json:"items"`
	}
	if quantity < 2 || quantity > 20 || json.Unmarshal(data, &batch) != nil || batch.Total != quantity || len(batch.Items) != quantity {
		return nil, ErrInvalidEvidence
	}
	result := make([]CardOrder, quantity)
	orders := make(map[string]bool, quantity)
	cards := make(map[int64]bool, quantity)
	retrieved := 0
	for _, item := range batch.Items {
		if item.Index < 1 || item.Index > quantity || result[item.Index-1].Index != 0 || item.Success == nil {
			return nil, ErrInvalidEvidence
		}
		if !*item.Success {
			if item.Data != nil || item.Error == nil || item.Error.Code <= 0 {
				return nil, ErrInvalidEvidence
			}
			result[item.Index-1] = CardOrder{Index: item.Index, ErrorCode: item.Error.Code}
			continue
		}
		if item.Data == nil || item.Error != nil {
			return nil, ErrInvalidEvidence
		}
		order, err := item.Data.classify("")
		if err != nil {
			return nil, err
		}
		if orders[order.OrderNo] || (order.CardID > 0 && cards[order.CardID]) {
			return nil, ErrEvidenceMismatch
		}
		orders[order.OrderNo] = true
		if order.CardID > 0 {
			cards[order.CardID] = true
		}
		order.Index = item.Index
		result[item.Index-1] = order
		retrieved++
	}
	// These are envelope counts only, never counts of issued cards.
	if (batch.Succeeded != nil && *batch.Succeeded != retrieved) || (batch.Failed != nil && *batch.Failed != quantity-retrieved) {
		return nil, ErrInvalidEvidence
	}
	return result, nil
}
