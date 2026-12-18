package client

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxResponseBytes = 4 << 20

// APIError describes this request only. Neither a failed request nor a delay
// authorizes a second submission, a refund, or any other order transition.
// It never retains an upstream message, raw body, or error from the transport.
type APIError struct {
	Status     int
	Code       int
	Kind       string
	RetryAfter time.Duration
	Rejected   bool // Explicit submission_outcome, meaningful only on create.
}

func (e *APIError) Error() string             { return "orbitcard request failed: " + e.Kind }
func (e *APIError) Category() string          { return e.Kind }
func (e *APIError) RetryDelay() time.Duration { return e.RetryAfter }

// DecodeResponse returns the data object for immediate typed decoding only.
// It may contain private fields. Do not persist, log or forward these bytes.
// An accepted envelope does not imply that a card or subscription succeeded.
func DecodeResponse(status int, body []byte, retryAfter string, now time.Time) (json.RawMessage, error) {
	failure := &APIError{
		Status:     status,
		Kind:       responseKind(status, 0),
		RetryAfter: retryDelay(retryAfter, now),
	}
	if len(body) > maxResponseBytes || !validJSONObject(body) {
		return nil, failure
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(body, &envelope) != nil {
		return nil, failure
	}
	// json.Unmarshal into int silently accepts null as zero.
	code, err := strconv.ParseUint(string(envelope["code"]), 10, 31)
	if err != nil {
		return nil, failure
	}
	failure.Code = int(code)
	failure.Kind = responseKind(status, failure.Code)

	raw := envelope["data"]
	var data map[string]json.RawMessage
	if len(raw) > 0 && json.Unmarshal(raw, &data) != nil {
		return nil, failure
	}
	// The two documented response shapes may place request_error beside
	// data or inside it. An explicit null means no request error.
	hasError := false
	rejected := true
	for _, fields := range []map[string]json.RawMessage{envelope, data} {
		failure.RetryAfter = max(failure.RetryAfter, secondsDelay(string(fields["retry_after_seconds"])))
		detail := fields["request_error"]
		if len(detail) == 0 || string(detail) == "null" {
			continue
		}
		hasError = true
		var reason struct {
			Code    string          `json:"code"`
			Outcome string          `json:"submission_outcome"`
			Delay   json.RawMessage `json:"retry_after_seconds"`
		}
		if json.Unmarshal(detail, &reason) != nil {
			failure.Kind = "protocol"
			return nil, failure
		}
		failure.RetryAfter = max(failure.RetryAfter, secondsDelay(string(reason.Delay)))
		rejected = rejected && reason.Outcome == "rejected"
		if reason.Code == "relay_query_busy" {
			failure.Kind = "query_busy"
		} else if failure.Kind == "protocol" || failure.Kind == "unknown" {
			failure.Kind = "request_error"
		}
	}
	if hasError {
		failure.Rejected = rejected && failure.Code != 0
		return nil, failure
	}
	if (status != http.StatusOK && status != http.StatusCreated) || code != 0 || data == nil {
		return nil, failure
	}
	return raw, nil
}

func responseKind(status, code int) string {
	switch status {
	case http.StatusUnauthorized:
		return "authentication"
	case http.StatusForbidden:
		return "permission"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusConflict:
		return "conflict"
	case http.StatusTooManyRequests:
		return "rate_limited"
	}
	switch code {
	case 11000:
		return "invalid_request"
	case 30002:
		return "funds"
	case 30004:
		return "conflict"
	case 59001, 59008, 59013, 59019:
		return "unavailable"
	case 59002:
		return "invalid_plan"
	case 59004:
		return "invalid_session"
	case 59005:
		return "card_unavailable"
	case 59007:
		return "authorization_required"
	case 59009:
		return "not_found"
	case 59015:
		return "fee_limit"
	case 59016:
		return "concurrency_limit"
	case 59018:
		return "request_error"
	case 59027:
		return "invalid_seats"
	}
	switch {
	case status == http.StatusBadRequest || status == http.StatusRequestEntityTooLarge:
		return "invalid_request"
	case status >= 500 && status < 600:
		return "unavailable"
	case code != 0:
		return "unknown"
	default:
		return "protocol"
	}
}

func retryDelay(header string, now time.Time) time.Duration {
	value := strings.TrimSpace(header)
	if until, err := http.ParseTime(value); err == nil {
		return max(0, until.Sub(now))
	}
	return secondsDelay(value)
}

// Saturate an unrepresentable positive delay rather than letting integer
// conversion wrap around to a negative duration and trigger an early retry.
func secondsDelay(s string) time.Duration {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0
	}
	seconds, err := strconv.ParseUint(s, 10, 64)
	if err != nil || seconds > math.MaxInt64/uint64(time.Second) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(seconds) * time.Second
}

// Keep signed inputs and decoded responses unambiguous. Go's encoding/json
// otherwise accepts duplicate keys and merges case variants in typed structs.
func validJSONObject(raw []byte) bool {
	if !utf8.Valid(raw) || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if !validJSONValue(dec, 0) {
		return false
	}
	_, err := dec.Token()
	return err == io.EOF
}

func validJSONValue(dec *json.Decoder, depth int) bool {
	token, err := dec.Token()
	if err != nil {
		return false
	}
	open, nested := token.(json.Delim)
	if !nested {
		return true
	}
	if depth >= 64 {
		return false
	}
	var keys map[string]bool
	if open == '{' {
		keys = make(map[string]bool)
	}
	for dec.More() {
		if open == '{' {
			key, err := dec.Token()
			name, ok := key.(string)
			if err != nil || !ok {
				return false
			}
			name = strings.ToUpper(name)
			if keys[name] {
				return false
			}
			keys[name] = true
		}
		if !validJSONValue(dec, depth+1) {
			return false
		}
	}
	_, err = dec.Token()
	return err == nil
}
