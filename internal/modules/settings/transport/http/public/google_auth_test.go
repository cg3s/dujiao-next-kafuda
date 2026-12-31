package publicconfighttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/gin-gonic/gin"
)

type googleAuthPublicStub map[string]interface{}

func (s googleAuthPublicStub) PublicConfig() map[string]interface{} {
	return map[string]interface{}(s)
}

func TestResolveGoogleAuthPublicConfig(t *testing.T) {
	tests := []struct {
		name     string
		source   GoogleAuthPublic
		fallback GoogleAuthFallback
		want     map[string]interface{}
	}{
		{
			name:     "fallback enabled",
			fallback: GoogleAuthFallback{Enabled: true, ClientID: " fallback-client "},
			want:     map[string]interface{}{"enabled": true, "client_id": "fallback-client"},
		},
		{
			name:     "service overrides fallback",
			source:   googleAuthPublicStub{"enabled": true, "client_id": " runtime-client ", "unexpected": "private"},
			fallback: GoogleAuthFallback{Enabled: false, ClientID: "fallback-client"},
			want:     map[string]interface{}{"enabled": true, "client_id": "runtime-client"},
		},
		{
			name:     "missing client id fails closed",
			source:   googleAuthPublicStub{"enabled": true, "client_id": ""},
			fallback: GoogleAuthFallback{Enabled: true, ClientID: "fallback-client"},
			want:     map[string]interface{}{"enabled": false, "client_id": ""},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := resolveGoogleAuthPublicConfig(test.source, test.fallback); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("public config = %#v, want %#v", got, test.want)
			}
		})
	}
}

type memoryConfigCache struct {
	data map[string][]byte
}

func newMemoryConfigCache() *memoryConfigCache {
	return &memoryConfigCache{data: make(map[string][]byte)}
}

func (c *memoryConfigCache) CacheKey(resellerID *uint) string {
	return "public:config:main"
}

func (c *memoryConfigCache) GetJSON(_ context.Context, key string, dest *map[string]interface{}) (bool, error) {
	raw, ok := c.data[key]
	if !ok {
		return false, nil
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return false, err
	}
	return true, nil
}

func (c *memoryConfigCache) SetJSON(_ context.Context, key string, value interface{}, _ time.Duration) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	c.data[key] = raw
	return nil
}

type stubSettings struct{}

func (stubSettings) GetRebateBarRoutes() []string { return nil }

func (stubSettings) GetConfig(defaults map[string]interface{}) (map[string]interface{}, error) {
	out := make(map[string]interface{}, len(defaults))
	for k, v := range defaults {
		out[k] = v
	}
	return out, nil
}
func (stubSettings) GetWalletRechargeChannelIDs() []uint { return nil }
func (stubSettings) GetWalletOnlyPayment() bool          { return false }
func (stubSettings) GetAffiliateSettingMap() (map[string]interface{}, error) {
	return map[string]interface{}{"enabled": false}, nil
}
func (stubSettings) GetSMTPEnabled() bool                             { return false }
func (stubSettings) GetRegistrationEnabled(def bool) (bool, error)    { return def, nil }
func (stubSettings) GetEmailVerificationEnabled(d bool) (bool, error) { return d, nil }
func (stubSettings) GetRegistrationInviteOnly() (bool, error)         { return false, nil }
func (stubSettings) GetAutoClaimGuestOrdersEnabled() (bool, error)    { return false, nil }
func (stubSettings) GetRegistrationEmailDomainPolicy() (bool, []string, error) {
	return false, nil, nil
}
func (stubSettings) GetByKey(string) (interface{}, error)            { return nil, nil }
func (stubSettings) GetActiveHomeAnnouncement() (jsonmap.JSON, bool) { return nil, false }

type stubPayments struct{}

func (stubPayments) GetOrderPaymentChannels() ([]map[string]interface{}, error) {
	return []map[string]interface{}{}, nil
}

type autoClaimSettings struct {
	stubSettings
	enabled bool
	err     error
}

func (s autoClaimSettings) GetAutoClaimGuestOrdersEnabled() (bool, error) {
	return s.enabled, s.err
}

func TestGetConfigReportsGuestOrderAutoClaim(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []autoClaimSettings{{}, {enabled: true}, {enabled: true, err: context.Canceled}} {
		cache := newMemoryConfigCache()
		h := NewHandler(cache, tc, stubPayments{}, nil, nil, TelegramAuthFallback{}, nil, GoogleAuthFallback{}, nil)
		r := gin.New()
		RegisterPublicRoutes(r.Group("/api/v1/public"), h)
		// Exercise both a fresh response and a cache hit.
		for range 2 {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/public/config", nil))
			var resp struct {
				Data map[string]any `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Data["auto_claim_guest_orders_enabled"] != (tc.err == nil && tc.enabled) {
				t.Fatalf("unexpected public auto-claim flag: %s", rec.Body.String())
			}
		}
	}
}

func TestGetConfigRefreshesSmsVerifyStorefrontOnCacheHit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := newMemoryConfigCache()
	h := NewHandler(cache, stubSettings{}, stubPayments{}, nil, nil, TelegramAuthFallback{}, nil, GoogleAuthFallback{}, nil)

	enabled, path := true, "/codex-sms"
	reads := 0
	h.SetSmsVerifyStorefront(func() (bool, string) {
		reads++
		return enabled, path
	})

	r := gin.New()
	RegisterPublicRoutes(r.Group("/api/v1/public"), h)

	fetch := func() map[string]interface{} {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/config", nil)
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			Data map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		return resp.Data
	}

	check := func() {
		t.Helper()
		got := fetch()
		if got["sms_verify_enabled"] != enabled || got["sms_verify_path"] != path {
			t.Fatalf("SMS storefront = (%v, %v), want (%v, %v)", got["sms_verify_enabled"], got["sms_verify_path"], enabled, path)
		}
	}
	check()
	if len(cache.data) != 1 {
		t.Fatal("expected a cached public configuration")
	}
	path = "/other-sms"
	check()
	enabled = false
	check()
	if reads != 3 {
		t.Fatalf("expected one storefront lookup per request, got %d", reads)
	}
	h.SetSmsVerifyStorefront(nil)
	path = "/sms"
	check()
}
