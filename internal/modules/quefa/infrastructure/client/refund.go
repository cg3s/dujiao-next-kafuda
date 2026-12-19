package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	q "github.com/dujiao-next/internal/modules/quefa/contract"
	d "github.com/dujiao-next/internal/modules/quefa/domain"
	"github.com/shopspring/decimal"
)

var _ q.RefundGateway = (*Client)(nil)

func invalidRefund() error { return &q.APIError{Category: "invalid_response"} }

// ReconcileRefund replays only an identical application when its response was
// lost. Once a receipt exists all subsequent calls are strictly read-only.
func (c *Client) ReconcileRefund(ctx context.Context, in q.RefundInput) (q.RefundResult, error) {
	var result q.RefundResult
	amount, err := decimal.NewFromString(in.Amount)
	if err != nil || !amount.IsPositive() || amount.StringFixed(2) != in.Amount || !d.IsValidCollectionMode(in.Mode) || in.OrderID == "" || in.MerchantOrderNo == "" {
		return result, invalidRefund()
	}
	procurement := in.Mode == d.CollectionModeAgentCollect
	if in.Receipt == "" {
		if len(in.Number) < 8 || len(in.Number) > 64 || in.Reason == "" {
			return result, invalidRefund()
		}
		path := "/v1/refund-applications"
		payload := map[string]string{"order_id": in.OrderID, "type": "full", "merchant_refund_no": in.Number, "amount": in.Amount, "reason": in.Reason}
		if procurement {
			path = "/v1/tickets"
			payload = map[string]string{"orderId": in.OrderID, "category": "refund", "refundAmount": in.Amount, "title": "Refund " + in.Number, "body": in.Reason}
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return result, err
		}
		body, _, _, err := c.do(ctx, http.MethodPost, path, nil, raw, in.Number)
		if err != nil {
			return result, err
		}
		data, err := unwrapData(body)
		if err != nil || !matchesApplication(data, in, procurement) {
			return result, invalidRefund()
		}
		if procurement {
			in.Receipt = readString(data, "id")
		} else {
			in.Receipt = readString(data, "refund_id")
		}
	}
	if in.Receipt == "" || len(in.Receipt) > 128 || strings.ContainsAny(in.Receipt, "./?#\\") {
		return result, invalidRefund()
	}
	result.Receipt = in.Receipt
	path := "/v1/refunds/"
	if procurement {
		path = "/v1/tickets/"
	}
	body, _, _, err := c.do(ctx, http.MethodGet, path+url.PathEscape(in.Receipt), nil, nil, "")
	if err != nil {
		return result, err
	}
	data, err := unwrapData(body)
	if err != nil || !matchesApplication(data, in, procurement) {
		return result, invalidRefund()
	}
	state := readString(data, "status")
	if procurement {
		var app map[string]json.RawMessage
		if readString(data, "id") != in.Receipt || json.Unmarshal(data["refundApplication"], &app) != nil || readString(app, "kind") != "procurement" || readString(app, "requestedAmount") != in.Amount {
			return result, invalidRefund()
		}
		state = readString(app, "status")
		if state == "succeeded" && readString(app, "amount") != in.Amount {
			return result, invalidRefund()
		}
	} else if readString(data, "refund_id") != in.Receipt {
		return result, invalidRefund()
	}
	switch state {
	case "succeeded":
		// A ticket can be successful for a partial amount. Bind the receipt to the
		// original merchant order and check the upstream payment before settlement.
		snapshot, err := c.GetOrder(ctx, in.OrderID)
		if err != nil {
			return result, err
		}
		if snapshot.OrderID != in.OrderID || snapshot.MerchantOrderNo != in.MerchantOrderNo ||
			(snapshot.CollectionMode != "" && snapshot.CollectionMode != in.Mode) || snapshot.Currency != "CNY" ||
			snapshot.SaleAmount == nil || !snapshot.SaleAmount.Equal(amount) ||
			snapshot.FulfillmentStatus == "succeeded" || snapshot.FulfillmentStatus == "completed" {
			return result, invalidRefund()
		}
		if !procurement && (snapshot.PaymentStatus != "refunded" || snapshot.RefundedAmount != nil && !snapshot.RefundedAmount.Equal(amount)) {
			return result, invalidRefund()
		}
	case "requested", "approved", "pending", "processing", "rejected", "cancelled", "failed", "review_required":
	default:
		return result, invalidRefund()
	}
	result.State = state
	return result, nil
}

func matchesApplication(data map[string]json.RawMessage, in q.RefundInput, procurement bool) bool {
	if procurement {
		return readString(data, "orderId") == in.OrderID && readString(data, "category") == "refund" && readString(data, "title") == "Refund "+in.Number
	}
	return readString(data, "order_id") == in.OrderID && readString(data, "type") == "full" && readString(data, "amount") == in.Amount &&
		readString(data, "merchant_refund_no") != "" && (in.Number == "" || readString(data, "merchant_refund_no") == in.Number)
}
