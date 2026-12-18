package integrationtest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	kafudawiring "github.com/dujiao-next/internal/bootstrap/kafudagpt"
	"github.com/dujiao-next/internal/config"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	kafudaapp "github.com/dujiao-next/internal/modules/kafudagpt/application"
	kafudadomain "github.com/dujiao-next/internal/modules/kafudagpt/domain"
	kafudastore "github.com/dujiao-next/internal/modules/kafudagpt/infrastructure/gormstore"
	kafudahttp "github.com/dujiao-next/internal/modules/kafudagpt/transport/http"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

type failedConfigRead struct{ kafudahttp.ConfigUseCase }

func (failedConfigRead) Get(context.Context) (kafudaapp.ConfigSnapshot, error) {
	return kafudaapp.ConfigSnapshot{}, kafudaapp.ErrConfigLoadFailed
}

func TestAdminConfigHotReloadsGatewayCatalogAndSalesReadiness(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const supplierOrigin = "https://supplier.kafuda.test"
	const apiKey = "kf_live_integration_secret_987654"
	const cardCode = "XL537872"
	const appKey = "integration-app-secret-key-0123456789"

	previousTransport := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "open.er-api.com" && r.URL.Path == "/v6/latest/CNY" {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"result":"success","base_code":"CNY","time_last_update_unix":1700000000,"rates":{"PHP":8,"USD":0.125}}`)),
				Header:     make(http.Header),
			}, nil
		}
		if r.URL.Scheme+"://"+r.URL.Host != supplierOrigin {
			return &http.Response{
				StatusCode: http.StatusBadGateway,
				Body:       io.NopCloser(strings.NewReader("")),
				Header:     make(http.Header),
			}, nil
		}
		if r.Header.Get("Authorization") != "Bearer "+apiKey {
			return &http.Response{
				StatusCode: http.StatusUnauthorized,
				Body:       io.NopCloser(strings.NewReader(`{"code":"unauthorized"}`)),
				Header:     make(http.Header),
			}, nil
		}
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/gpt/catalog" {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(
					`{"data":{"enabled":true,"plans":[{"plan":"plus","label":"Plus","credit":false,"service_price_cents":20,"regions":[
						{"country":"PH","currency":"PHP","estimated_plan_usd_cents":1000,"estimated_local_minor":55000},
						{"country":"CN","currency":"CNY","estimated_plan_usd_cents":null,"estimated_local_minor":15000}
					]}],"auto_card_products":[
						{"product_code":"XL537872","name":"Visa XL","restriction_reason":null,"gpt_recommended":true,"open_fee_cents":100,"min_amount_cents":500},
						{"product_code":"OTHER","restriction_reason":null,"open_fee_cents":50},
						{"product_code":"RESTRICTED","restriction_reason":"unavailable","open_fee_cents":0}
					]}}`,
				)),
				Header: http.Header{"Content-Type": []string{"application/json"}},
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Body:       io.NopCloser(strings.NewReader("")),
			Header:     make(http.Header),
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = previousTransport })

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&productdomain.Product{}, &productdomain.ProductSKU{}, &kafudadomain.Setting{}, &kafudadomain.Catalog{}, &kafudadomain.Recharge{}, &kafudadomain.Attempt{}); err != nil {
		t.Fatal(err)
	}
	// Create minimal orders table expected by syncLegacyManualOrders join.
	if err := db.Exec(`CREATE TABLE orders (id INTEGER PRIMARY KEY, parent_id INTEGER, status TEXT, deleted_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}

	orders := orderstore.New(db, "integration-order-secret")
	module, err := kafudawiring.NewWithSettings(
		db,
		config.KafudaGPTConfig{
			APIBaseURL:             "https://kafuda.com",
			PaymentFeeRateBPS:      60,
			AllowedKinds:           []string{"new"},
			CatalogTTLSeconds:      3600,
			PollIntervalSeconds:    10,
			PollReviewAfterSeconds: 86400,
		},
		appKey,
		orders,
		func(context.Context) bool { return true },
	)
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	handler := kafudawiring.NewAdminHandler(module)
	kafudahttp.RegisterAdminRoutes(router.Group("/admin"), handler)

	call := func(method, path, body string) (int, map[string]any, string) {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Accept-Language", "en-US")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		raw := rec.Body.String()
		if strings.Contains(raw, apiKey) {
			t.Fatalf("%s %s leaked raw API key in response body", method, path)
		}
		var envelope struct {
			StatusCode int            `json:"status_code"`
			Data       map[string]any `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
			t.Fatalf("%s %s decode failed: %v (%s)", method, path, err, raw)
		}
		return envelope.StatusCode, envelope.Data, raw
	}

	// 1. Initially unconfigured.
	code, data, _ := call(http.MethodGet, "/admin/kafuda-gpt/config", "")
	if code != response.CodeOK || data["configured"] != false || data["has_api_key"] != false || data["config_source"] != "config_file" || data["sales_block_reason"] != "gateway_not_configured" {
		t.Fatalf("unexpected initial config response: code=%d data=%+v", code, data)
	}
	if data["payment_fee_rate_bps"] != 60.0 || data["funding_fee_rate_bps"] != 100.0 || data["service_fee_cents"] != nil || data["open_fee_cents"] != nil {
		t.Fatal("expected YAML payment fee, 1% funding and supplier service/opening fees")
	}

	// 2. Test connection with unsaved credentials succeeds and returns cards.
	testPayload, _ := json.Marshal(map[string]any{
		"api_base_url": supplierOrigin,
		"api_key":      apiKey,
	})
	code, data, _ = call(http.MethodPost, "/admin/kafuda-gpt/config/test", string(testPayload))
	if code != response.CodeOK || data["ok"] != true || data["enabled"] != true {
		t.Fatalf("config test failed: code=%d data=%+v", code, data)
	}

	// 3. Save config via PUT -> hot-reloads Gateway and Commerce policy immediately.
	savePayload, _ := json.Marshal(map[string]any{
		"api_base_url":              supplierOrigin,
		"api_key":                   apiKey,
		"product_code":              cardCode,
		"max_cost_cents":            2500,
		"allowed_kinds":             []string{"new"},
		"sales_enabled":             true,
		"reference_lookup_verified": true,
		"catalog_ttl_seconds":       3600,
		"poll_interval_seconds":     10,
		"poll_review_after_seconds": 86400,
	})
	code, data, _ = call(http.MethodPut, "/admin/kafuda-gpt/config", string(savePayload))
	if code != response.CodeOK || data["configured"] != true || data["has_api_key"] != true || data["config_source"] != "database" || data["sales_block_reason"] != "catalog_stale" {
		t.Fatalf("unexpected save response: code=%d data=%+v", code, data)
	}
	if module.GatewayRef() == nil {
		t.Fatal("expected hot-reloaded gateway on module")
	}
	for _, invalid := range []string{`{"payment_fee_rate_bps":-1}`, `{"payment_fee_rate_bps":10001}`, `{"payment_fee_rate_bps":0.5}`} {
		if code, _, _ := call(http.MethodPut, "/admin/kafuda-gpt/config", invalid); code != response.CodeBadRequest {
			t.Fatalf("invalid payment fee rate %s returned %d", invalid, code)
		}
	}
	code, data, _ = call(http.MethodPut, "/admin/kafuda-gpt/config", `{"payment_fee_rate_bps":10000}`)
	if code != response.CodeOK || data["payment_fee_rate_bps"] != 10000.0 || data["has_api_key"] != true || data["sales_enabled"] != true {
		t.Fatalf("fee-only update failed to preserve merchant settings: %+v", data)
	}

	// 4. Sync catalog now works without restarting.
	code, data, _ = call(http.MethodPost, "/admin/kafuda-gpt/catalog/sync", "")
	if code != response.CodeOK || data["configured"] != true || data["stale"] != false {
		t.Fatalf("catalog sync after config save failed: code=%d data=%+v", code, data)
	}
	if reason, _ := data["sales_block_reason"].(string); reason != "" {
		t.Fatalf("expected sales ready after catalog sync, got reason %q", reason)
	}
	assertBreakdown := func(data map[string]any, shares float64, opening, payment string, total float64) {
		t.Helper()
		options, _ := data["options"].([]any)
		if len(options) != 2 {
			t.Fatalf("unexpected catalog options: %v", options)
		}
		unavailable, _ := options[1].(map[string]any)
		if unavailable["available"] != false || unavailable["estimated_cost_cny"] != nil || unavailable["cost_breakdown"] != nil {
			t.Fatalf("incomplete quote must remain unpriced on both sync and read: %+v", unavailable)
		}
		row, _ := options[0].(map[string]any)
		detail, _ := row["cost_breakdown"].(map[string]any)
		if row["estimated_cost_cny"] != total || detail["base_cny"] != "80.00" ||
			detail["fx_currency"] != "USD" || detail["fx_rate"] != 8.0 || detail["fx_amount"] != "10.00" ||
			detail["fx_source"] != "ExchangeRate-API" || detail["fx_updated_at"] != "2023-11-14T22:13:20Z" ||
			detail["open_fee_shares"] != shares || detail["open_fee_cny"] != opening || detail["service_fee_cny"] != "1.60" ||
			detail["funding_fee_cny"] != "0.80" || detail["funding_fee_rate_bps"] != 100.0 || detail["funding_amount_usd"] != "10.00" ||
			detail["payment_fee_cny"] != payment || detail["payment_fee_rate_bps"] != 10000.0 {
			t.Fatalf("unexpected cost breakdown for selected card: %+v", row)
		}
	}
	assertBreakdown(data, 3, "2.67", "85.07", 170.13)
	_, cached, _ := call(http.MethodGet, "/admin/kafuda-gpt/catalog", "")
	assertBreakdown(cached, 3, "2.67", "85.07", 170.13)
	// Switching cards leaves the saved snapshot intact until the next sync.
	code, data, _ = call(http.MethodPut, "/admin/kafuda-gpt/config", `{"product_code":"OTHER","open_fee_shares":2}`)
	if code != response.CodeOK || data["open_fee_shares"] != 2.0 {
		t.Fatalf("switch card: %d", code)
	}
	_, cached, _ = call(http.MethodGet, "/admin/kafuda-gpt/catalog", "")
	assertBreakdown(cached, 3, "2.67", "85.07", 170.13)
	_, data, _ = call(http.MethodPost, "/admin/kafuda-gpt/catalog/sync", "")
	assertBreakdown(data, 2, "2.00", "84.40", 168.80)

	// 5. GET config now reports fully ready with cards.
	code, data, _ = call(http.MethodGet, "/admin/kafuda-gpt/config", "")
	if code != response.CodeOK || data["sales_block_reason"] != "" || data["catalog_stale"] != false {
		t.Fatalf("expected ready config status, got: %+v", data)
	}
	if data["payment_fee_rate_bps"] != 10000.0 {
		t.Fatal("changing the card reset the payment fee rate")
	}
	code, data, _ = call(http.MethodPut, "/admin/kafuda-gpt/config", `{"payment_fee_rate_bps":0}`)
	if code != response.CodeOK || data["payment_fee_rate_bps"] != 0.0 {
		t.Fatal("payment fee rate must allow an explicit zero")
	}
	_, saved, _ := call(http.MethodGet, "/admin/kafuda-gpt/config", "")
	if saved["payment_fee_rate_bps"] != 0.0 {
		t.Fatal("saved zero rate must override the YAML fallback")
	}

	code, data, _ = call(http.MethodPut, "/admin/kafuda-gpt/config", `{"service_fee_cents":0,"open_fee_cents":100,"funding_fee_rate_bps":0}`)
	if code != response.CodeOK || data["service_fee_cents"] != 0.0 || data["open_fee_cents"] != 100.0 || data["funding_fee_rate_bps"] != 0.0 {
		t.Fatal("could not override fees independently")
	}
	_, cached, _ = call(http.MethodGet, "/admin/kafuda-gpt/catalog", "")
	assertBreakdown(cached, 2, "2.00", "84.40", 168.80)
	_, data, _ = call(http.MethodPost, "/admin/kafuda-gpt/catalog/sync", "")
	row := data["options"].([]any)[0].(map[string]any)
	detail := row["cost_breakdown"].(map[string]any)
	if row["estimated_cost_cny"] != 84.0 || detail["service_fee_cny"] != "0.00" || detail["open_fee_cny"] != "4.00" ||
		detail["funding_fee_rate_bps"] != 0.0 || detail["payment_fee_rate_bps"] != 0.0 || detail["payment_fee_cny"] != "0.00" {
		t.Fatalf("sync did not apply saved overrides: %+v", row)
	}
	code, data, _ = call(http.MethodPut, "/admin/kafuda-gpt/config", `{"clear_service_fee":true,"clear_open_fee":true,"funding_fee_rate_bps":100}`)
	if code != response.CodeOK || data["service_fee_cents"] != nil || data["open_fee_cents"] != nil {
		t.Fatal("could not restore supplier fees")
	}
	_, data, _ = call(http.MethodPost, "/admin/kafuda-gpt/catalog/sync", "")
	if row := data["options"].([]any)[0].(map[string]any); row["estimated_cost_cny"] != 84.40 {
		t.Fatalf("supplier fees not restored: %+v", row)
	}

	// Another instance saves a rate while the local reader still has zero cached.
	writer := kafudaapp.NewConfigService(t.Context(), kafudaapp.ConfigServiceOptions{
		Store: kafudastore.New(db), AppSecretKey: appKey,
	})
	if _, err := writer.Update(t.Context(), kafudaapp.ConfigPatch{PaymentFeeRateBPS: new(125)}); err != nil {
		t.Fatal(err)
	}
	if module.Config.Snapshot().Config.PaymentFeeRateBPS != 0 {
		t.Fatal("expected an independent cached config")
	}
	code, data, _ = call(http.MethodPost, "/admin/kafuda-gpt/catalog/sync", "")
	if code != response.CodeOK || data["options"].([]any)[0].(map[string]any)["estimated_cost_cny"] != 85.46 {
		t.Fatalf("sync missed a newly saved rate on another instance: %+v", data)
	}
	handler.Config = failedConfigRead{module.Config}
	if code, _, _ = call(http.MethodPost, "/admin/kafuda-gpt/catalog/sync", ""); code != response.CodeInternal {
		t.Fatalf("config failure must block sync, got %d", code)
	}
	code, cached, _ = call(http.MethodGet, "/admin/kafuda-gpt/catalog", "")
	if code != response.CodeOK || cached["synced_at"] != data["synced_at"] {
		t.Fatal("the last good snapshot must remain readable after a failed reload")
	}
	handler.Config = module.Config
	if _, err := writer.Update(t.Context(), kafudaapp.ConfigPatch{PaymentFeeRateBPS: new(0)}); err != nil {
		t.Fatal(err)
	}
	updated, err := module.Catalog.SyncOnDemand(t.Context(), 0)
	if err != nil || updated == nil || updated.Options[0].EstimatedCostCNY == nil || *updated.Options[0].EstimatedCostCNY != 84.40 {
		t.Fatalf("on-demand sync missed the new zero rate: %+v, %v", updated, err)
	}

	// 6. Do not replace missing costs with a local-only conversion, even on a cache read.
	_, _, _ = call(http.MethodPut, "/admin/kafuda-gpt/config", `{"product_code":"RESTRICTED"}`)
	for _, req := range []struct{ method, path string }{
		{http.MethodPost, "/admin/kafuda-gpt/catalog/sync"},
		{http.MethodGet, "/admin/kafuda-gpt/catalog"},
	} {
		code, data, _ = call(req.method, req.path, "")
		if code != response.CodeOK || data["fees_incomplete"] != true || data["sales_block_reason"] != "card_product_unavailable" {
			t.Fatalf("expected blocked card without a complete quote: %+v", data)
		}
		for _, option := range data["options"].([]any) {
			row := option.(map[string]any)
			if row["estimated_cost_cny"] != nil || row["cost_breakdown"] != nil {
				t.Fatalf("partial cost returned: %+v", row)
			}
		}
	}

	// 7. Clearing API key immediately disables gateway and blocks sales.
	code, data, _ = call(http.MethodPut, "/admin/kafuda-gpt/config", `{"clear_api_key":true}`)
	if code != response.CodeOK || data["configured"] != false || data["has_api_key"] != false || data["sales_block_reason"] != "gateway_not_configured" {
		t.Fatalf("expected cleared key to block sales, got: %+v", data)
	}
}
