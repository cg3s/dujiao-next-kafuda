package epay

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	pay "github.com/dujiao-next/internal/modules/payment/contract"
	"github.com/shopspring/decimal"
)

type RefundGateway struct{}

func (RefundGateway) SupportsRefund(p pay.RefundPayment) bool {
	cfg, err := ParseConfig(p.Config)
	return p.Provider == constants.PaymentProviderEpay && p.Currency == "CNY" && p.Trade != "" && p.OrderNo != "" && err == nil && cfg != nil && cfg.EpayVersion == VersionV2 && strings.HasPrefix(cfg.GatewayURL, "https://") && ValidateConfig(cfg) == nil
}

// After dispatch, even a timeout is followed by refundquery only. The signed
// query must identify the original transaction and the full merchant refund.
func (g RefundGateway) Refund(ctx context.Context, p pay.RefundPayment, query bool) (string, bool, error) {
	if !g.SupportsRefund(p) || p.Number == "" {
		return "", false, ErrConfigInvalid
	}
	cfg, _ := ParseConfig(p.Config)
	amount, err := decimal.NewFromString(p.Amount)
	if err != nil || !amount.IsPositive() {
		return "", false, ErrResponseInvalid
	}
	if !query {
		order, err := QueryOrder(ctx, cfg, QueryInput{TradeNo: p.Trade, OutTradeNo: p.OrderNo})
		if err != nil {
			return "", false, err
		}
		captured, err := decimal.NewFromString(order.Money)
		if err != nil || !captured.Equal(amount) || order.Status != 1 || order.OutTradeNo != p.OrderNo || order.TradeNo != p.Trade {
			return "", false, ErrResponseInvalid
		}
	}
	params := map[string]string{"pid": cfg.MerchantID, "timestamp": strconv.FormatInt(time.Now().Unix(), 10), "out_refund_no": p.Number}
	path := "/api/pay/refundquery"
	if !query {
		params["money"] = p.Amount
		params["trade_no"] = p.Trade
		path = "/api/pay/refund"
	}
	signature, err := signRSA(buildSignContent(params), cfg.PrivateKey)
	if err != nil {
		return "", false, err
	}
	params["sign"], params["sign_type"] = signature, epaySignTypeRSA
	body, err := postForm(ctx, buildEndpoint(cfg.GatewayURL, path), params)
	if err != nil {
		return "", false, err
	}
	raw, err := decodeJSONMapUseNumber(body)
	if err != nil {
		return "", false, err
	}
	if verifyRSA(buildSignContent(extractSignableParams(raw)), parseJSONString(raw["sign"]), cfg.PublicKey) != nil {
		return "", false, ErrSignatureInvalid
	}
	code, ok := parseJSONInt(raw["code"])
	refunded, err := decimal.NewFromString(parseJSONString(raw["money"]))
	receipt := parseJSONString(raw["refund_no"])
	if !ok || code != 0 || err != nil || !refunded.Equal(amount) || receipt == "" || p.ExternalRef != "" && p.ExternalRef != receipt || parseJSONString(raw["trade_no"]) != p.Trade || parseJSONString(raw["out_refund_no"]) != p.Number {
		return "", false, ErrResponseInvalid
	}
	if !query {
		return receipt, false, nil
	}
	status, ok := parseJSONInt(raw["status"])
	if !ok || status != 1 || parseJSONString(raw["out_trade_no"]) != p.OrderNo {
		return receipt, false, ErrResponseInvalid
	}
	return receipt, true, nil
}
