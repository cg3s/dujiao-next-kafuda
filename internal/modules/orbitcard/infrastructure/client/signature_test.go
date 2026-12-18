package client

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Synthetic fixtures from section 2.3 of the offline integration plan.
const (
	signTestAPIKey = "oc_demo_key"
	signTestSecret = "offline-only-secret"
	signTestTime   = 1700000000
	signTestNonce  = "demo_nonce_00000002"
	signTestKey    = "oc_demo_card_0001"
	signTestPath   = "/api/open/v1/createCard"
	signTestBody   = `{"product_code":"DEMO","amount":"20.00","quantity":1}`
)

func TestSignOfflineVectors(t *testing.T) {
	for _, tc := range []struct {
		path, nonce, body, key, digest, signature string
		length                                    int
	}{
		{
			"/api/open/v1/getSubscriptionPlans", "demo_nonce_00000001", `{"service_code":"all"}`, "",
			"6fb860763bc63cd274d05f2da130578c46b8517254797c8444c3598116d24434",
			"298e58e24a6a6ea53c705bdb8e7a35d838a92aad7d9f944b3f9d7a49b673b68b", 186,
		},
		{
			signTestPath, signTestNonce, signTestBody, signTestKey,
			"7f530decf4933b1b0cece384eec46d7ec0691983c39cf04a8e3b1670689c305f",
			"42d26ddc60027ae42361b99324bd4b7e716c4de7650e43404715afb1c0639cf1", 193,
		},
	} {
		t.Run(tc.path, func(t *testing.T) {
			body := []byte(tc.body)
			h, err := signAt(signTestAPIKey, signTestSecret, "orbitcard.cc", tc.path, body, tc.key, signTestTime, tc.nonce)
			if err != nil || h != (Headers{signTestAPIKey, "1700000000", tc.nonce, tc.signature, tc.key}) {
				t.Fatal("unexpected signed headers")
			}
			want := "ORBITCARD-HMAC-SHA256-V1\noc_demo_key\n1700000000\n" + tc.nonce +
				"\nPOST\norbitcard.cc\n" + tc.path + "\n\n" + tc.digest + "\n" + tc.key
			if got := h.canonical("orbitcard.cc", tc.path, body); got != want || len(got) != tc.length || string(body) != tc.body {
				t.Fatal("canonical bytes or original payload differ from fixture")
			}
		})
	}
}

func TestSignUsesExactBytes(t *testing.T) {
	seen := make(map[string]bool)
	for _, tc := range []struct{ body, key string }{
		{signTestBody, signTestKey},
		{signTestBody + " ", signTestKey},
		{signTestBody + "\n", signTestKey},
		{`{"quantity":1,"amount":"20.00","product_code":"DEMO"}`, signTestKey},
		{signTestBody, signTestKey + "2"},
	} {
		h, err := signAt(signTestAPIKey, signTestSecret, "orbitcard.invalid", signTestPath, []byte(tc.body), tc.key, signTestTime, signTestNonce)
		if err != nil || seen[h.Signature] {
			t.Fatal("changing the payload bytes or idempotency key must change the signature")
		}
		seen[h.Signature] = true
	}
}

func TestSignEndpointRules(t *testing.T) {
	for _, tc := range []struct {
		names        []string
		write, empty bool
	}{
		{[]string{"getAccountBalance", "getProductCode", "getSubscriptionPlans"}, false, true},
		{[]string{"getCardList", "cardDetail", "cardTransaction", "getCardFlow", "getSubscriptionCatalog",
			"getSubscriptionPaymentRegions", "getSubscriptionList", "getSubscription"}, false, false},
		{[]string{"createCard", "freezeCard", "deleteCard", "rechargeCard", "refundCard", "createSubscription"}, true, false},
	} {
		for _, name := range tc.names {
			sign := func(body, key string) (Headers, error) {
				return signAt(signTestAPIKey, signTestSecret, "orbitcard.invalid", "/api/open/v1/"+name, []byte(body), key, signTestTime, signTestNonce)
			}
			key, forbidden := "", signTestKey
			if tc.write {
				key, forbidden = forbidden, key
			}
			object, err := sign("{}", key)
			if err != nil {
				t.Errorf("%s rejected a valid signing target", name)
			}
			if _, err := sign("{}", forbidden); err == nil {
				t.Errorf("%s accepted an incorrect idempotency policy", name)
			}
			if empty, err := sign("", key); (err == nil) != tc.empty || (tc.empty && empty.Signature == object.Signature) {
				t.Errorf("%s did not distinguish empty body from empty object", name)
			}
		}
	}
}

func TestSignInputValidation(t *testing.T) {
	type input struct {
		apiKey, secret, host, path, body, key, nonce string
		timestamp                                    int64
	}
	base := input{signTestAPIKey, signTestSecret, "orbitcard.invalid", signTestPath, signTestBody, signTestKey, signTestNonce, signTestTime}
	check := func(label string, in input, valid bool) {
		t.Helper()
		h, err := signAt(in.apiKey, in.secret, in.host, in.path, []byte(in.body), in.key, in.timestamp, in.nonce)
		if (err == nil) != valid || (err != nil && (h != (Headers{}) || err != errInvalidSigningInput)) {
			t.Errorf("%s: unexpected signing result or failure leaked input", label)
		}
	}
	in := base
	in.apiKey = ""
	check("missing API key", in, false)
	in.apiKey = "injected\r\nX-Header: bad"
	check("injected API key", in, false)
	in = base
	in.secret = " "
	check("blank secret", in, false)
	in = base
	in.timestamp = 0
	check("invalid timestamp", in, false)
	for _, host := range []string{"", "https://orbitcard.cc", "orbitcard.cc:443", "orbitcard.cc.evil.invalid", "user@orbitcard.cc"} {
		in = base
		in.host = host
		check("host", in, false)
	}
	for _, path := range []string{"createCard?x=1", "createCard?", "createCard#frag", "../v1/createCard", "unknown",
		"assistants/gpt/session", "assistants/gpt/latest-session", "assistants/gpt/upgrade-price",
		"assistants/gpt/auto-renewal", "assistants/gpt/billing-portal"} {
		in = base
		in.path = "/api/open/v1/" + path
		check("unlisted path", in, false)
		in.key = ""
		check("unlisted read path", in, false)
	}
	for _, body := range []string{" ", "null", "[]", "42", `"text"`, "{", "{}{}", "{} true", "{\"a\":\"\xff\"}", `{"a":1,"a":2}`} {
		in = base
		in.body = body
		check("malformed or ambiguous body", in, false)
	}
	in = base
	in.body = "{}" + strings.Repeat(" ", (1<<20)-2)
	check("1 MiB", in, true)
	in.body += " "
	check("over 1 MiB", in, false)
	for _, n := range []int{7, 8, 15, 16, 128, 129} {
		in = base
		in.key = strings.Repeat("k", n)
		check("key length", in, n >= 8 && n <= 128)
		in = base
		in.nonce = strings.Repeat("n", n)
		check("nonce length", in, n >= 16 && n <= 128)
	}
	in = base
	in.key += "\ninjected"
	check("key injection", in, false)
	in = base
	in.nonce += "/"
	check("unsafe nonce", in, false)
}

func TestSignRetryAndRedaction(t *testing.T) {
	body := []byte(signTestBody)
	before := time.Now().Unix()
	seenNonces, seenSignatures := make(map[string]bool), make(map[string]bool)
	for range 32 {
		h, err := Sign(signTestAPIKey, signTestSecret, "orbitcard.invalid", signTestPath, body, signTestKey)
		if err != nil || h.IdempotencyKey != signTestKey || seenNonces[h.Nonce] || seenSignatures[h.Signature] {
			t.Fatal("retry changed operation key or reused signing material")
		}
		ts, err := strconv.ParseInt(h.Timestamp, 10, 64)
		if err != nil || ts < before || ts > time.Now().Unix() {
			t.Fatal("timestamp must be current Unix seconds")
		}
		seenNonces[h.Nonce], seenSignatures[h.Signature] = true, true
		if data, err := json.Marshal(h); err != nil || string(data) != "{}" {
			t.Fatal("sensitive signing headers were serialized")
		}
		if fmt.Sprintf("%v %+v %#v", h, &h, h) != "[redacted] [redacted] [redacted]" ||
			slog.AnyValue(h).Resolve().String() != "[redacted]" {
			t.Fatal("sensitive signing headers appeared in logs")
		}
	}
}
