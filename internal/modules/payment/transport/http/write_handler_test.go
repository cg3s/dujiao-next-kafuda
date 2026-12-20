package paymenthttp

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	reseller "github.com/dujiao-next/internal/modules/reseller/contract"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

type paymentReviewLookup struct{}

func (paymentReviewLookup) GetLatestPendingByOrder(uint, time.Time) (*paymentdomain.Payment, error) {
	return nil, paymentcontract.ErrPaymentReviewPending
}

func TestLatestPaymentPendingReviewDoesNotExposeLink(t *testing.T) {
	c, recorder := newResponseTestContext()
	handler := LatestHandler{payments: paymentReviewLookup{}}
	handler.respondLatestPayment(c, &orderdomain.Order{ID: 1, OrderNo: "review", Status: constants.OrderStatusPendingPayment})
	var body response.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	data, ok := body.Data.(map[string]any)
	if !ok || body.StatusCode != response.CodeOK || len(data) != 2 || data["order_no"] != "review" || data["payment_review_pending"] != true {
		t.Fatalf("unexpected pending review response: %+v", body)
	}
}

type blockedOrbitCardPayment struct {
	UserOrderLookup
	GuestOrderLookup
	PaymentWriter
	order *orderdomain.Order
}

func (b blockedOrbitCardPayment) GetPayment(uint) (*paymentdomain.Payment, error) {
	return &paymentdomain.Payment{OrderID: b.order.ID}, nil
}

func (b blockedOrbitCardPayment) GetOrderByUserForTenant(reseller.TenantContext, uint, uint) (*orderdomain.Order, error) {
	return b.order, nil
}

func (b blockedOrbitCardPayment) GetOrderByGuestForTenant(reseller.TenantContext, uint, string, string) (*orderdomain.Order, error) {
	return b.order, nil
}

func TestOrbitCardCannotResumeOrCapturePayment(t *testing.T) {
	b := blockedOrbitCardPayment{order: &orderdomain.Order{
		ID: 1, Status: constants.OrderStatusPendingPayment,
		Children: []orderdomain.Order{{Items: []orderdomain.OrderItem{{FulfillmentType: constants.FulfillmentTypeOrbitCard}}}},
	}}
	// Only lookups are provided. Any attempt to actually capture or resume must fail the test.
	handler := NewWriteHandler(b, b, b)
	for _, capture := range []gin.HandlerFunc{handler.CapturePayment, handler.CaptureGuestPayment} {
		c, recorder := newResponseTestContext()
		c.Set("user_id", uint(1))
		c.Params = gin.Params{{Key: "id", Value: "1"}}
		c.Request.Header.Set("Authorization", "Guest "+base64.RawURLEncoding.EncodeToString([]byte("guest@example.test\ntest-only")))
		capture(c)
		assertErrorResponse(t, recorder, response.CodeBadRequest, "支付请求不合法")
	}
	c, recorder := newResponseTestContext()
	latest := LatestHandler{}
	latest.respondLatestPayment(c, b.order)
	assertErrorResponse(t, recorder, response.CodeBadRequest, "支付请求不合法")
}

func TestRespondPaymentCreateError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name string
		err  error
		code int
		msg  string
	}{
		{
			name: "payment pending review",
			err:  paymentcontract.ErrPaymentReviewPending,
			code: http.StatusConflict,
			msg:  "已收到付款通知，正在核对，请勿重复付款。",
		},
		{
			name: "gateway response invalid",
			err:  ErrPaymentGatewayResponseInvalid,
			code: response.CodeBadRequest,
			msg:  "支付网关响应异常",
		},
		{
			name: "recharge channel not allowed",
			err:  ErrPaymentChannelNotAllowedForRecharge,
			code: response.CodeBadRequest,
			msg:  "钱包充值不支持此支付渠道",
		},
		{
			name: "unknown error",
			err:  errors.New("boom"),
			code: response.CodeInternal,
			msg:  "创建支付失败",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, recorder := newResponseTestContext()

			respondPaymentCreateError(c, tt.err)

			assertErrorResponse(t, recorder, tt.code, tt.msg)
		})
	}
}

func TestRespondPaymentCaptureError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name string
		err  error
		code int
		msg  string
	}{
		{
			name: "amount mismatch",
			err:  ErrPaymentAmountMismatch,
			code: response.CodeBadRequest,
			msg:  "支付金额不匹配",
		},
		{
			name: "unknown error",
			err:  errors.New("boom"),
			code: response.CodeInternal,
			msg:  "支付回调处理失败",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, recorder := newResponseTestContext()

			respondPaymentCaptureError(c, tt.err)

			assertErrorResponse(t, recorder, tt.code, tt.msg)
		})
	}
}

func newResponseTestContext() (*gin.Context, *httptest.ResponseRecorder) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	return c, recorder
}

func assertErrorResponse(t *testing.T, recorder *httptest.ResponseRecorder, wantCode int, wantMsg string) {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("HTTP status = %d, want %d", recorder.Code, http.StatusOK)
	}
	var body response.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.StatusCode != wantCode {
		t.Fatalf("status_code = %d, want %d; body=%s", body.StatusCode, wantCode, recorder.Body.String())
	}
	if body.Msg != wantMsg {
		t.Fatalf("msg = %q, want %q; body=%s", body.Msg, wantMsg, recorder.Body.String())
	}
}
