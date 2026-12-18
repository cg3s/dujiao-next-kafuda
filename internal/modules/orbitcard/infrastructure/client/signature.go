package client

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Headers contains sensitive signing material. It must not be serialized or logged.
type Headers struct {
	APIKey         string `json:"-"`
	Timestamp      string `json:"-"`
	Nonce          string `json:"-"`
	Signature      string `json:"-"`
	IdempotencyKey string `json:"-"`
}

func (Headers) Format(s fmt.State, _ rune) { fmt.Fprint(s, "[redacted]") }
func (Headers) LogValue() slog.Value       { return slog.StringValue("[redacted]") }

var (
	signatureNoncePattern  = regexp.MustCompile(`^[A-Za-z0-9._~-]{16,128}$`)
	errInvalidSigningInput = errors.New("orbitcard: invalid signing input")
)

// Sign creates headers for one POST attempt. It never sends a request.
// A retry must reuse the original body bytes and logical idempotency key.
func Sign(apiKey, secret, host, path string, body []byte, idempotencyKey string) (Headers, error) {
	return signAt(apiKey, secret, host, path, body, idempotencyKey, time.Now().Unix(), rand.Text())
}

func signAt(apiKey, secret, host, path string, body []byte, idempotencyKey string, timestamp int64, nonce string) (Headers, error) {
	if (host != "orbitcard.cc" && host != "orbitcard.invalid") ||
		!validSigningHeader(apiKey) || strings.TrimSpace(secret) == "" ||
		timestamp <= 0 || !signatureNoncePattern.MatchString(nonce) ||
		!validSigningTarget(path, idempotencyKey, len(body)) ||
		(len(body) > 0 && !validJSONObject(body)) {
		return Headers{}, errInvalidSigningInput
	}

	h := Headers{
		APIKey: apiKey, Timestamp: strconv.FormatInt(timestamp, 10),
		Nonce: nonce, IdempotencyKey: idempotencyKey,
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(h.canonical(host, path, body)))
	h.Signature = hex.EncodeToString(mac.Sum(nil))
	return h, nil
}

func (h Headers) canonical(host, path string, body []byte) string {
	hash := sha256.Sum256(body)
	// Keep the empty query and, on reads, the empty tenth field after the final LF.
	return strings.Join([]string{
		"ORBITCARD-HMAC-SHA256-V1", h.APIKey, h.Timestamp, h.Nonce, "POST",
		host, path, "", hex.EncodeToString(hash[:]), h.IdempotencyKey,
	}, "\n")
}

func validSigningHeader(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && utf8.ValidString(value) &&
		strings.IndexFunc(value, unicode.IsControl) < 0
}

func validSigningTarget(path, key string, size int) bool {
	if size > 1<<20 {
		return false
	}
	const prefix = "/api/open/v1/"
	switch path {
	case prefix + "getAccountBalance", prefix + "getProductCode", prefix + "getSubscriptionPlans":
		return key == "" // These endpoints explicitly accept a zero-byte body.
	case prefix + "getCardList", prefix + "cardDetail", prefix + "cardTransaction", prefix + "getCardFlow",
		prefix + "getSubscriptionCatalog", prefix + "getSubscriptionPaymentRegions",
		prefix + "getSubscriptionList", prefix + "getSubscription":
		return size > 0 && key == ""
	case prefix + "createCard", prefix + "freezeCard", prefix + "deleteCard",
		prefix + "rechargeCard", prefix + "refundCard", prefix + "createSubscription":
		return size > 0 && len(key) >= 8 && len(key) <= 128 && validSigningHeader(key)
	default:
		return false
	}
}
