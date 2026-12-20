package orbitcard_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/authz"
	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/mock"
	"github.com/dujiao-next/internal/plugin/directfulfillment"
	"github.com/dujiao-next/internal/plugins/orbitcard"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type localCardOperator struct{}

func (localCardOperator) Execute(ctx context.Context, in d.CardIntent) (d.CardResult, error) {
	if in.Action != "freeze" || in.CardID != 1 || in.Key == "" {
		return d.CardResult{}, d.ErrInvalid
	}
	return d.CardResult{Outcome: d.Succeeded, CardID: 1}, nil
}

func admin(t *testing.T, withReader bool) func(uint, string, string, string, int) string {
	t.Helper()
	t.Setenv("ORBITCARD_ALLOW_READS", "")
	t.Setenv("ORBITCARD_ALLOW_VERIFICATION", "")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	plugin, ok := directfulfillment.Get("orbitcard")
	if !ok {
		t.Fatal("missing plugin")
	}
	for range 2 {
		if err := db.AutoMigrate(plugin.AutoMigrateModels()...); err != nil {
			t.Fatal(err)
		}
	}
	service, err := plugin.Init(db, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if db.Migrator().HasTable("orbitcard_simulations") {
		t.Fatal("simulation tables included in production migrations")
	}
	if withReader {
		service = app.New(gormstore.New(db), c.Simulation{}, app.Live{Reader: mock.Reader{}, Scope: "test-only", AllowDetails: true, Operator: localCardOperator{}, AllowedActions: []string{"freeze"}, MaxAmount: "50.00"})
	}
	r := gin.New()
	group := r.Group("/api/v1/admin", func(c *gin.Context) {
		if s := c.GetHeader("X-Test-Actor"); s != "" {
			id, _ := strconv.Atoi(s)
			c.Set("admin_id", uint(id))
		}
	})
	plugin.RegisterAdminRoutes(group, service)
	for _, route := range r.Routes() {
		if strings.Contains(route.Path, "/simulation") || strings.Contains(route.Path, "/cardsim") {
			t.Fatal("retired route registered")
		}
	}
	return func(actor uint, method, path, body string, code int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/admin/orbitcard/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if actor != 0 {
			req.Header.Set("X-Test-Actor", strconv.Itoa(int(actor)))
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var got struct {
			Code int             `json:"status_code"`
			Msg  string          `json:"msg"`
			Data json.RawMessage `json:"data"`
		}
		if w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Code != code ||
			strings.HasPrefix(got.Msg, "error.") || strings.Contains(w.Body.String(), "private-fixture") {
			t.Fatalf("%s %s expected %d, got %d %s", method, path, code, got.Code, got.Msg)
		}
		return string(got.Data)
	}
}

const enable = `{"enabled":true,"mode":"production","version":1,"detail_reconcile_enabled":true,"card_operations_enabled":true}`

func TestOrbitCardDirectCatalogAndIndependentPricing(t *testing.T) {
	do := admin(t, true)
	do(0, "GET", "direct-catalog", "", 401)
	do(1, "PUT", "config", enable, 0)
	do(1, "POST", "catalog/sync", `{"version":2}`, 0)
	initial := do(1, "GET", "pricing", "", 0)
	if !strings.Contains(initial, `"accounts_per_card":3`) || !strings.Contains(initial, `"sales_enabled":false`) {
		t.Fatal(initial)
	}
	policy := `{"version":1,"sales_enabled":true,"accounts_per_card":2,"card_product_code":"DEMO","service_fee_usdt":"0.12","open_card_fee":"","recharge_fee_percent":"1.00","payment_fee_percent":"0"}`
	for _, bad := range []string{
		strings.Replace(policy, `"version":1`, `"version":1,"version":1`, 1),
		strings.Replace(policy, `"version":1`, `"version":1,"api_key":"x"`, 1),
		strings.Replace(policy, `"payment_fee_percent":"0"`, `"payment_fee_percent":null`, 1),
		strings.Replace(policy, `"accounts_per_card":2,`, "", 1),
	} {
		do(1, "PUT", "pricing", bad, 400)
	}
	updated := do(1, "PUT", "pricing", policy, 0)
	if !strings.Contains(updated, `"version":2`) || !strings.Contains(updated, `"sales_enabled":true`) {
		t.Fatal(updated)
	}
	do(1, "PUT", "pricing", policy, 400)
	catalog := do(1, "GET", "direct-catalog", "", 0)
	for _, want := range []string{`"sales_effective":false`, `"ready":false`, `"sku_code":"OC-GPT-PLUS-PH"`, `"available":false`} {
		if !strings.Contains(catalog, want) {
			t.Fatalf("missing %s in %s", want, catalog)
		}
	}
	if strings.Contains(catalog, "test-only") || strings.Contains(catalog, "estimated_cost_cny") {
		t.Fatal("credential leak or fabricated amount")
	}
	config := do(1, "GET", "config", "", 0)
	if !strings.Contains(config, `"version":2`) || !strings.Contains(config, `"sales_enabled":false`) {
		t.Fatal(config)
	}
}

func TestClosedWithoutProductionCredentials(t *testing.T) {
	do := admin(t, false)
	cfg := do(1, "GET", "config", "", 0)
	if !strings.Contains(cfg, `"mode":"production"`) || !strings.Contains(cfg, `"enabled":false`) {
		t.Fatal(cfg)
	}
	do(1, "PUT", "config", enable, 400)
	do(1, "PUT", "config", `{"version":1,"mode":"mock","enabled":true,"card_operations_enabled":false,"detail_reconcile_enabled":false}`, 400)
	do(1, "GET", "balance?version=1", "", 400)
	do(1, "GET", "snapshot?version=1&resource=balance&optional=1", "", 400)
	do(1, "GET", "catalog?version=1", "", 400)
	do(1, "POST", "catalog/sync", `{"version":1}`, 400)
}

func TestCatalogAdminAPI(t *testing.T) {
	do := admin(t, true)
	do(1, "PUT", "config", enable, 0)
	do(1, "GET", "snapshot?version=2&resource=balance", "", 400)
	do(1, "GET", "snapshot?version=2&resource=plans&optional=1", "", 400)
	if data := do(1, "GET", "snapshot?version=2&resource=balance&optional=1", "", 0); data != "null" {
		t.Fatal("missing balance was not null")
	}
	do(1, "GET", "snapshot?version=1&resource=balance&optional=1", "", 400)
	do(1, "GET", "catalog", "", 400)
	do(0, "GET", "catalog?version=2", "", 401)
	do(0, "POST", "catalog/sync", `{"version":2}`, 401)
	for _, req := range []string{`{}`, `{"version":1}`, `{"version":2,"version":2}`, `{"version":2,"action":"create"}`, `{"version":2,"task_no":"private-fixture"}`} {
		do(1, "POST", "catalog/sync", req, 400)
	}
	before := do(1, "GET", "catalog?version=2", "", 0)
	var initial d.Catalog
	if json.Unmarshal([]byte(before), &initial) != nil || initial.Cache.Status != "empty" || initial.Cache.PolicyVersion != 1 ||
		initial.Cache.TTLSeconds != 3600 || initial.Cache.RefreshIntervalSeconds != -1 || initial.Cache.SyncedAt != nil ||
		!strings.Contains(before, `"plans":null,"products":null,"regions":{},"failed":{"plans":false,"products":false,"regions":[]}`) {
		t.Fatal("unexpected initial catalog", before)
	}
	const policy = `{"version":2,"policy_version":1,"ttl_seconds":600,"refresh_interval_seconds":120}`
	do(0, "PUT", "catalog/cache", policy, 401)
	for _, invalid := range []string{
		`{}`, strings.Replace(policy, `"version":2`, `"version":1`, 1),
		strings.Replace(policy, "600", "59", 1), strings.Replace(policy, "600", "86401", 1),
		strings.Replace(policy, "120", "-2", 1), strings.Replace(policy, "120", "45", 1),
		strings.Replace(policy, `"ttl_seconds":600,`, "", 1), strings.Replace(policy, "120", "null", 1),
		strings.Replace(policy, "120", `120,"ttl_seconds":120`, 1), strings.Replace(policy, "120", `120,"max_amount":"2"`, 1),
	} {
		do(1, "PUT", "catalog/cache", invalid, 400)
	}
	updated := do(1, "PUT", "catalog/cache", policy, 0)
	if !strings.Contains(updated, `"policy_version":2`) || !strings.Contains(updated, `"refresh_interval_seconds":120`) || strings.Contains(updated, "test-only") {
		t.Fatal(updated)
	}
	do(1, "PUT", "catalog/cache", policy, 400)
	synced := do(1, "POST", "catalog/sync", `{"version":2}`, 0)
	if !strings.Contains(synced, `"gpt-plus":{"fetched_at"`) || !strings.Contains(synced, `"product_code":"DEMO"`) || strings.Contains(synced, "test-only") {
		t.Fatal("unexpected catalog projection")
	}
	if saved := do(1, "GET", "catalog?version=2", "", 0); saved != synced {
		t.Fatal("catalog readback changed stored results")
	}
	if data := do(1, "GET", "snapshot?version=2&resource=balance&optional=1", "", 0); data != "null" {
		t.Fatal("catalog sync queried balance")
	}
	do(1, "GET", "balance?version=2", "", 0)
	if data := do(1, "GET", "snapshot?version=2&resource=balance&optional=1", "", 0); !strings.Contains(data, `"available_balance":"1000.00"`) {
		t.Fatal("missing saved balance")
	}
}
func TestIsolatedAdminAPI(t *testing.T) {
	do := admin(t, true)
	do(0, "GET", "config", "", 401)
	if cfg := do(1, "GET", "config", "", 0); !strings.Contains(cfg, `"sales_enabled":false`) || !strings.Contains(cfg, `"live_writes":false`) {
		t.Fatal("live capabilities must be closed")
	}
	do(1, "GET", "plans?version=1", "", 400)
	for _, body := range []string{
		"null", "{}", enable + "{}", strings.Replace(enable, "true", "null", 1),
		strings.Replace(enable, "production", "live", 1), strings.Replace(enable, "production", "read_only", 1),
		strings.Replace(enable, `"enabled":true`, `"enabled":false,"enabled":true`, 1),
		strings.Replace(enable, `"enabled":true`, `"enabled":true,"sales_enabled":true`, 1),
		strings.Replace(enable, `"enabled":true`, `"enabled":true,"api_key":"private-fixture"`, 1),
		enable + strings.Repeat(" ", 16384),
	} {
		do(1, "PUT", "config", body, 400)
	}
	do(1, "PUT", "config", enable, 0)
	do(1, "PUT", "config", enable, 400)
	for _, path := range []string{"cards/0?version=2", "cards/1", "orders?version=1", "orders?version=2&page=101", "flows?version=2&type=new&card_id=1", "snapshot?version=2&resource=plans"} {
		do(1, "GET", path, "", 400)
	}
	for _, path := range []string{"balance", "plans", "products", "regions&plan_type=gpt-plus", "cards", "cards/1", "transactions&card_id=1", "flows&card_id=1&type=recharge", "orders"} {
		k, p, _ := strings.Cut(path, "&")
		if p != "" {
			p = "&" + p
		}
		do(1, "GET", k+"?version=2"+p, "", 0)
	}
	if saved := do(1, "GET", "snapshot?version=2&resource=regions&plan_type=gpt-plus", "", 0); !strings.Contains(saved, "fetched_at") || !strings.Contains(saved, `"PH"`) {
		t.Fatal("missing region snapshot")
	}
	do(1, "POST", "orders/verify?version=2", `{"task_no":"DEMO-SUB-001","confirmed":false}`, 403)
	do(1, "POST", "orders/verify?version=2", `{"task_no":"DEMO-SUB-001","confirmed":true}`, 0)
	do(1, "POST", "orders/verify?version=2", `{"task_no":"DEMO-SUB-001","confirmed":true}`, 429)

}

func TestCardApprovalCannotBypassRoute(t *testing.T) {
	do := admin(t, true)
	do(1, "PUT", "config", enable, 0)
	request := `{"version":2,"request_id":"17594efe-c13c-4d29-a5ce-0884c8bfad39","action":"freeze","card_id":1}`
	approve := `{"version":2,"confirmed":true}`
	do(1, "POST", "card-operations", strings.Replace(request, `"action"`, `"scenario":"success","action"`, 1), 400)
	do(1, "POST", "card-operations", request, 0)
	do(2, "POST", "card-operations/1/approve", request, 400)
	do(2, "POST", "card-operations/1/approve", `{"version":2,"confirmed":false}`, 400)
	do(1, "POST", "card-operations/1/approve", approve, 403)
	do(2, "POST", "card-operations/1/approve", approve, 0)
	do(2, "POST", "card-operations/1/approve", approve, 400)
	out := do(2, "GET", "card-operations?version=2&page=1", "", 0)
	if !strings.Contains(out, `"status":"succeeded"`) || !strings.Contains(out, `"admin_id":2`) || strings.Contains(out, "request_id") || strings.Contains(out, "oc_") {
		t.Fatal("missing result or leaked idempotency key")
	}
}

func TestRouteSeeds(t *testing.T) {
	for _, rule := range (orbitcard.Plugin{}).RBACRules() {
		found := false
		for _, role := range authz.BuiltinRoleSeeds() {
			for _, p := range role.Policies {
				if p.Object != rule.Object || p.Action != rule.Action {
					continue
				}
				if role.Role == rule.Role {
					found = true
				}
				if strings.HasPrefix(p.Object, "/admin/orbitcard/catalog") && role.Role != "integration" {
					t.Fatal("catalog must be integration only")
				}
				if (strings.HasSuffix(p.Object, "/approve") || strings.HasSuffix(p.Object, "/reject") || strings.HasSuffix(p.Object, "/replay")) && strings.HasPrefix(p.Object, "/admin/orbitcard/") && role.Role != "finance" {
					t.Fatal("approval must be finance only")
				}
			}
		}
		if !found {
			t.Fatalf("missing seed %+v", rule)
		}
	}
}
