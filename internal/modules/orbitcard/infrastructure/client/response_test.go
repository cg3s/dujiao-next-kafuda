package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDecodeResponseSeparatesEnvelopeFromFulfillment(t *testing.T) {
	for _, status := range []int{200, 201} {
		// A valid business response may report a failed operation. Keep the
		// original JSON numbers and private data inside the parser boundary.
		data := `{"status":"failed","amount":100.00123456789123456789,"items":[{"id":1},{"id":2}],"request_error":null}`
		body := `{"code":0,"message":"ok","request_error":null,"unknown":false,"data":` + data + `}`
		got, err := DecodeResponse(status, []byte(body), "", time.Time{})
		if err != nil || string(got) != data {
			t.Fatalf("HTTP %d: unexpected response %s, %v", status, got, err)
		}
	}
}

func requireResponseError(t *testing.T, status int, body, retry string, now time.Time) *APIError {
	t.Helper()
	data, err := DecodeResponse(status, []byte(body), retry, now)
	var failure *APIError
	if data != nil || !errors.As(err, &failure) || failure.Status != status {
		t.Fatalf("HTTP %d: wanted only a classified request error, got %v", status, err)
	}
	return failure
}

func TestDecodeResponseRejectsAmbiguousEvidence(t *testing.T) {
	for _, body := range []string{
		"", `null`, `[]`, `{}`, `{"data":{}}`, `{"code":null,"data":{}}`,
		`{"code":"0","data":{}}`, `{"code":false,"data":{}}`, `{"code":0.0,"data":{}}`,
		`{"code":0}`, `{"code":0,"data":null}`, `{"code":0,"data":[]}`,
		`{"code":0,"data":"secret"}`, `{"code":0,"data":{}} {}`, `{"code":0,"data":{}} garbage`,
		`{"code":59018,"code":0,"data":{}}`, `{"code":0,"data":{},"d\u0061ta":{}}`,
		`{"code":0,"data":{"items":[{"status":"failed","STATUS":"succeeded"}]}}`,
		`{"code":0,"data":{"a":{},"a":{"b":1}}}`, `{"code":0,"data":{"request_error":{}}}`,
		`{"code":0,"data":{},"request_error":false}`, `{"code":0,"data":{},"request_error":[] }`,
		`{"code":0,"data":{"request_error":{"submission_outcome":"rejected"}}}`,
		`{"code":0,"data":{"value":"` + "\xff" + `"}}`,
		`{"code":0,"data":{"v":` + strings.Repeat("[", 80) + strings.Repeat("]", 80) + `}}`,
		`{"code":0,"data":{"v":"` + strings.Repeat("x", maxResponseBytes) + `"}}`,
	} {
		if failure := requireResponseError(t, 200, body, "", time.Time{}); failure.Rejected {
			t.Fatal("a malformed response must not prove a rejection")
		}
	}
}

func TestDecodeResponseMapsErrorsWithoutExposingPayload(t *testing.T) {
	for _, tc := range []struct {
		status, code int
		kind         string
	}{
		{202, 0, "protocol"}, {301, 0, "protocol"}, {400, 11000, "invalid_request"},
		{401, 0, "authentication"}, {403, 0, "permission"}, {404, 0, "not_found"},
		{409, 30004, "conflict"}, {413, 0, "invalid_request"}, {429, 0, "rate_limited"},
		{500, 0, "unavailable"}, {503, 0, "unavailable"}, {400, 30002, "funds"},
		{200, 59001, "unavailable"}, {200, 59002, "invalid_plan"}, {400, 59004, "invalid_session"},
		{400, 59005, "card_unavailable"}, {400, 59007, "authorization_required"},
		{400, 59008, "unavailable"}, {400, 59009, "not_found"}, {400, 59013, "unavailable"},
		{400, 59015, "fee_limit"}, {400, 59016, "concurrency_limit"},
		{502, 59018, "request_error"}, {400, 59019, "unavailable"},
		{400, 59027, "invalid_seats"}, {200, 65535, "unknown"},
	} {
		body := fmt.Sprintf(`{"code":%d,"msg":"private","data":{"session":"private","status":"succeeded"}}`, tc.code)
		failure := requireResponseError(t, tc.status, body, "", time.Time{})
		if failure.Kind != tc.kind || failure.Code != tc.code || failure.Rejected {
			t.Errorf("HTTP %d, code %d: got %#v", tc.status, tc.code, failure)
		}
	}
	for _, tc := range []struct {
		body     string
		rejected bool
	}{
		{`{"code":59018,"request_error":{"code":"private","submission_outcome":"rejected"},"data":null}`, true},
		{`{"code":59018,"data":{"task_no":"private","request_error":{"submission_outcome":"unknown"}}}`, false},
		{`{"code":59018,"request_error":{"submission_outcome":"unknown"},"data":{"request_error":{"submission_outcome":"rejected"}}}`, false},
		{`{"code":59018,"data":{"status":"failed","session":"private","error":"private"}}`, false},
		{`{"code":59018,"data":{"request_error":{"code":"private","submission_outcome":"private"}}}`, false},
	} {
		failure := requireResponseError(t, 502, tc.body, "", time.Time{})
		serialized, err := json.Marshal(failure)
		if err != nil || strings.Contains(fmt.Sprintf("%v %#v %s", failure, failure, serialized), "private") {
			t.Fatal("upstream data present in error projection")
		}
		if failure.Rejected != tc.rejected {
			t.Errorf("wanted rejected=%t, got %v", tc.rejected, failure.Rejected)
		}
	}
}

func TestDecodeResponseRetryLowerBound(t *testing.T) {
	now := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	const busy = `{"code":59018,"data":{"request_error":{"code":"relay_query_busy","retry_after_seconds":13}}}`
	for _, tc := range []struct {
		header, body string
		want         time.Duration
	}{
		{"4", busy, 13 * time.Second},
		{" 27 ", busy, 27 * time.Second},
		{now.Add(46 * time.Second).Format(http.TimeFormat), busy, 46 * time.Second},
		{now.Add(-time.Minute).Format(http.TimeFormat), "", 0},
		{"-10", busy, 13 * time.Second},
		{"999999999999999999999999", "", time.Duration(math.MaxInt64)},
		{"1", `{"code":59018,"request_error":{"retry_after_seconds":9223372037}}`, time.Duration(math.MaxInt64)},
		{"2", `{"code":59018,"request_error":{"retry_after_seconds":42},"data":{"retry_after_seconds":9}}`, 42 * time.Second},
		{"15", `{"code":59018,"request_error":{"retry_after_seconds":-10}}`, 15 * time.Second},
	} {
		failure := requireResponseError(t, 502, tc.body, tc.header, now)
		if failure.RetryAfter != tc.want || (tc.body == busy && failure.Kind != "query_busy") {
			t.Errorf("header %q: wanted %s, got %#v", tc.header, tc.want, failure)
		}
	}
}
