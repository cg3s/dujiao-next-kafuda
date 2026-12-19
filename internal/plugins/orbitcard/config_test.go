package orbitcard_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/plugins/orbitcard"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	siteKey   = "test-only-site-key-for-encrypted-orbitcard-settings"
	apiKey    = "private-fixture-key"
	apiSecret = "private-fixture-secret"
)

func configDB(t *testing.T) *gorm.DB {
	t.Helper()
	for _, k := range []string{"ALLOW_READS", "ALLOW_VERIFICATION", "API_KEY", "API_SECRET", "CARD_ACTIONS", "MAX_AMOUNT"} {
		t.Setenv("ORBITCARD_"+k, "")
	}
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
	if err := db.AutoMigrate((orbitcard.Plugin{}).AutoMigrateModels()...); err != nil {
		t.Fatal(err)
	}
	return db
}

// Each call creates a fresh production instance against the same database.
// Only the local settings endpoint is exercised. No account is contacted.
func configAPI(t *testing.T, db *gorm.DB, key string) func(gin.H, int, gin.H) {
	t.Helper()
	p := orbitcard.Plugin{}
	s, err := p.Init(db, &config.Config{App: config.AppConfig{SecretKey: key}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	p.RegisterAdminRoutes(r.Group("/api/v1/admin", func(ctx *gin.Context) {
		if ctx.GetHeader("X-Test-Admin") == "yes" {
			ctx.Set("admin_id", uint(11))
		}
	}), s)
	return func(body gin.H, code int, want gin.H) {
		t.Helper()
		method := "GET"
		var buf bytes.Buffer
		if body != nil {
			method = "PUT"
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, "/api/v1/admin/orbitcard/config", &buf)
		req.Header.Set("Content-Type", "application/json")
		if code != 401 {
			req.Header.Set("X-Test-Admin", "yes")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var res struct {
			Code int                        `json:"status_code"`
			Data map[string]json.RawMessage `json:"data"`
		}
		if w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "private-fixture") ||
			strings.Contains(w.Body.String(), siteKey) {
			t.Fatal("unsafe configuration response")
		}
		if json.Unmarshal(w.Body.Bytes(), &res) != nil || res.Code != code {
			t.Fatalf("%s config returned %d, want %d", method, res.Code, code)
		}
		for name, value := range want {
			encoded, err := json.Marshal(value)
			if err != nil || !bytes.Equal(res.Data[name], encoded) {
				t.Fatalf("%s config: %s = %s, want %s", method, name, res.Data[name], encoded)
			}
		}
	}
}

func draft(version int, changes gin.H) gin.H {
	body := gin.H{
		"version": version, "mode": "production", "enabled": true, "detail_reconcile_enabled": true,
		"card_operations_enabled": false, "allowed_actions": []string{"create"}, "max_amount": "10.25",
	}
	maps.Copy(body, changes)
	return body
}

func TestConfigEncryptedPersistence(t *testing.T) {
	db := configDB(t)
	first := draft(1, gin.H{"api_key": apiKey, "api_secret": apiSecret, "allowed_actions": []string{}, "max_amount": ""})
	weak := configAPI(t, db, "change-me-32-byte-secret-key!!")
	weak(nil, 0, gin.H{"key_ready": false})
	weak(first, 400, nil)
	do := configAPI(t, db, siteKey)
	do(first, 401, nil)
	do(nil, 0, gin.H{"key_ready": true, "credentials_configured": false, "version": 1})
	saved := gin.H{
		"version": 2, "credentials_configured": true, "read_ready": true, "enabled": true,
		"detail_reconcile_enabled": true, "allowed_actions": []string{}, "max_amount": "", "live_writes": false,
	}
	do(first, 0, saved)
	do(first, 400, nil)
	for _, table := range []string{"orbitcard_settings", "orbitcard_audits"} {
		var rows []map[string]any
		if err := db.Table(table).Find(&rows).Error; err != nil || len(rows) == 0 {
			t.Fatalf("missing %s: %v", table, err)
		}
		for _, row := range rows {
			for _, field := range row {
				if b, ok := field.([]byte); ok {
					field = string(b)
				}
				if strings.Contains(fmt.Sprint(field), "private-fixture") {
					t.Fatalf("plaintext credential in %s", table)
				}
			}
		}
	}
	restarted := configAPI(t, db, siteKey)
	restarted(nil, 0, saved)
	restarted(draft(2, gin.H{"api_key": "", "api_secret": "", "detail_reconcile_enabled": false}), 0,
		gin.H{"version": 3, "read_ready": true, "enabled": true, "detail_reconcile_enabled": false,
			"allowed_actions": []string{"create"}, "max_amount": "10.25", "live_writes": false})
	wrong := configAPI(t, db, siteKey+"-different")
	wrong(nil, 0, gin.H{"credentials_configured": true, "read_ready": false, "enabled": false, "live_writes": false})
	wrong(draft(3, nil), 400, nil)
	do(nil, 0, gin.H{"read_ready": true, "enabled": true, "version": 3})
}

func TestConfigPolicyAndCredentialRotation(t *testing.T) {
	do := configAPI(t, configDB(t), siteKey)
	for _, invalid := range []gin.H{
		{"api_key": apiKey}, {"api_secret": apiSecret}, {"api_key": apiKey, "api_secret": apiSecret + "\n"},
		{"api_key": apiKey, "api_secret": apiSecret, "card_operations_enabled": true, "confirm_card_operations": true},
	} {
		do(draft(1, invalid), 400, nil)
	}
	do(draft(1, gin.H{"api_key": apiKey, "api_secret": apiSecret}), 0, gin.H{"version": 2})
	for _, actions := range [][]string{{}, {"invalid"}, {"create", "create"}} {
		do(draft(2, gin.H{"allowed_actions": actions}), 400, nil)
	}
	for _, amount := range []string{"", "0.00", "-1", "0.001", "1e2", "1000000000000"} {
		do(draft(2, gin.H{"max_amount": amount}), 400, nil)
	}
	do(draft(2, gin.H{"card_operations_enabled": true}), 400, nil)
	do(draft(2, gin.H{"card_operations_enabled": true, "confirm_card_operations": true}), 0,
		gin.H{"version": 3, "live_writes": true, "sales_enabled": false})
	do(draft(3, gin.H{"card_operations_enabled": true, "max_amount": "20"}), 400, nil)
	do(draft(3, gin.H{"card_operations_enabled": true, "allowed_actions": []string{"recharge"}}), 400, nil)
	do(draft(3, gin.H{"card_operations_enabled": true, "max_amount": "20", "confirm_card_operations": true}), 0,
		gin.H{"version": 4, "live_writes": true, "max_amount": "20"})
	replace := gin.H{"api_key": apiKey + "-new", "api_secret": apiSecret + "-new", "card_operations_enabled": true, "confirm_card_operations": true}
	do(draft(4, replace), 400, nil)
	replace["api_key"] = apiKey
	do(draft(4, replace), 400, nil)
	do(nil, 0, gin.H{"version": 4, "live_writes": true, "max_amount": "20"})
	do(draft(4, gin.H{"api_key": apiKey + "-new", "api_secret": apiSecret + "-new"}), 0,
		gin.H{"version": 5, "enabled": true, "live_writes": false, "card_operations_enabled": false})
}

func TestConfigLegacyImportAndClear(t *testing.T) {
	db := configDB(t)
	// A pre-upgrade merchant had explicitly enabled reads and detail verification.
	scope := fmt.Sprintf("merchant-%x", sha256.Sum256([]byte(apiKey)))
	err := db.Table("orbitcard_settings").Create(map[string]any{
		"id": 1, "version": 9, "mode": "production", "scope": scope, "enabled": true,
		"detail_reconcile_enabled": true, "card_operations_enabled": false,
	}).Error
	if err != nil {
		t.Fatal(err)
	}
	legacy := map[string]string{
		"ORBITCARD_ALLOW_READS": "1", "ORBITCARD_ALLOW_VERIFICATION": "1",
		"ORBITCARD_API_KEY": apiKey, "ORBITCARD_API_SECRET": apiSecret,
		"ORBITCARD_CARD_ACTIONS": "freeze", "ORBITCARD_MAX_AMOUNT": "50.25",
	}
	for k, v := range legacy {
		t.Setenv(k, v)
	}
	imported := gin.H{
		"version": 9, "credentials_configured": true, "enabled": true, "detail_reconcile_enabled": true,
		"allowed_actions": []string{"freeze"}, "max_amount": "50.25", "live_writes": false,
	}
	configAPI(t, db, siteKey)(nil, 0, imported)
	for k := range legacy {
		t.Setenv(k, "")
	}
	do := configAPI(t, db, siteKey)
	do(nil, 0, imported)
	do(draft(9, gin.H{"clear_credentials": true}), 400, nil)
	cleared := gin.H{
		"version": 10, "credentials_configured": false, "read_ready": false, "enabled": false,
		"detail_reconcile_enabled": false, "live_writes": false, "allowed_actions": []string{}, "max_amount": "",
	}
	do(draft(9, gin.H{"clear_credentials": true, "enabled": false, "detail_reconcile_enabled": false,
		"allowed_actions": []string{}, "max_amount": ""}), 0, cleared)
	for k, v := range legacy {
		t.Setenv(k, v)
	}
	configAPI(t, db, siteKey)(nil, 0, cleared)
}
