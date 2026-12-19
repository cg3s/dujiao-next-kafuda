package integrationtest

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/i18n"
	app "github.com/dujiao-next/internal/modules/shopbot/application"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
	"github.com/dujiao-next/internal/modules/shopbot/infrastructure/gormstore"
	shopbothttp "github.com/dujiao-next/internal/modules/shopbot/transport/http"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	adminPath = "/api/v1/admin/settings/telegram-assistant"
	testToken = "987:mock-only-not-a-real-credential"
)

// Any attempt to send a message or poll while editing settings fails the test.
type inspectBot struct {
	contract.Telegram
	checked       []string
	hook          bool
	duringInspect func()
	err           error
}

func (b *inspectBot) Inspect(_ context.Context, token string) (contract.Identity, error) {
	b.checked = append(b.checked, token)
	if b.duringInspect != nil {
		b.duringInspect()
	}
	return contract.Identity{ID: 987, Username: "shop_test_bot", WebhookActive: b.hook}, b.err
}

type unusedData struct{ contract.Data }

func setup(t *testing.T) (*gormstore.Store, *gin.Engine, *inspectBot) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	return setupDB(t, db)
}

func setupDB(t *testing.T, db *gorm.DB) (*gormstore.Store, *gin.Engine, *inspectBot) {
	t.Helper()
	for range 2 {
		require.NoError(t, db.AutoMigrate(&domain.Config{}, &domain.Subscription{}, &domain.ChatLanguage{}, &domain.StaffBinding{}, &domain.StaffLink{}, &domain.StaffLog{}, &domain.StaffPrompt{}))
	}
	store := gormstore.New(db)
	bot := &inspectBot{}
	service := app.New(store, bot, unusedData{}, "local-test-secret", i18n.T)
	router := gin.New()
	shopbothttp.RegisterAdminRoutes(router.Group("/api/v1/admin"), shopbothttp.New(service))
	return store, router, bot
}

// The admin connection only manages the random test schema. All application
// connections use that schema alone, without falling back to public tables.
func postgresDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("TEST_POSTGRES_DSN"))
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN not set")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test PostgreSQL DSN")
	}
	admin := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = admin.Close() })
	var suffix [12]byte
	_, err = rand.Read(suffix[:])
	require.NoError(t, err)
	schema := fmt.Sprintf("shopbot_test_%x", suffix)
	name := pgx.Identifier{schema}.Sanitize()
	_, err = admin.ExecContext(t.Context(), "CREATE SCHEMA "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + name + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg = cfg.Copy()
	cfg.RuntimeParams["search_path"] = schema
	conn := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = conn.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	var current string
	require.NoError(t, db.Raw("SELECT current_schema()").Scan(&current).Error)
	require.Equal(t, schema, current)
	return db
}

func TestPostgresSettings(t *testing.T) {
	db := postgresDB(t)
	s, r, bot := setupDB(t, db)
	request(t, r, http.MethodPut, `{"enabled":true,"bot_token":"`+testToken+`","site_url":"https://store.example.test"}`, true)
	c := config(t, s)
	require.True(t, c.Enabled)
	require.NotEmpty(t, c.TokenEncrypted)
	require.NotContains(t, c.TokenEncrypted, testToken)
	request(t, r, http.MethodPost, `{}`, true)
	require.Equal(t, []string{testToken, testToken}, bot.checked)

	// Race two polling workers at the same revision. Exactly one may own
	// the lease and advance the cursor.
	now := time.Now().Unix()
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, worker := range []string{"alpha", "beta"} {
		go func() {
			<-start
			results <- s.Lease(c.Version, worker, now)
		}()
	}
	close(start)
	err1, err2 := <-results, <-results
	if err1 != nil {
		err1, err2 = err2, err1
	}
	require.NoError(t, err1)
	require.ErrorIs(t, err2, contract.ErrStale)
	owner := config(t, s).Worker
	require.Contains(t, []string{"alpha", "beta"}, owner)
	require.NoError(t, s.Advance(c.Version, owner, now, 100))
	require.ErrorIs(t, s.Advance(c.Version, owner, now, 90), contract.ErrStale)
	require.NoError(t, s.Save(c, c.Version, false))
	require.ErrorIs(t, s.Advance(c.Version, owner, now, 101), contract.ErrStale)

	sub := domain.Subscription{BotID: c.BotID, ChatID: 4294967333, UserID: 17, Locale: "zh-TW", NextCheck: now}
	require.NoError(t, s.Subscribe(sub))
	sub.NextCheck++
	require.NoError(t, s.Subscribe(sub))
	require.NoError(t, db.AutoMigrate(&domain.Config{}, &domain.Subscription{}))
	next := config(t, s)
	require.Equal(t, int64(100), next.NextOffset)
	require.Equal(t, c.TokenEncrypted, next.TokenEncrypted)
	due, err := s.Due(c.BotID, now+1, 10)
	require.NoError(t, err)
	require.Equal(t, []domain.Subscription{sub}, due)
	require.NoError(t, s.Forget(c.BotID, sub.ChatID))
	require.NoError(t, s.Reschedule(sub))
	due, err = s.Due(c.BotID, now+1, 10)
	require.NoError(t, err)
	require.Empty(t, due)
}

func request(t *testing.T, router *gin.Engine, method, body string, wantSuccess bool) map[string]any {
	t.Helper()
	path := adminPath
	if method == http.MethodPost {
		path += "/test"
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	require.NotContains(t, w.Body.String(), testToken)
	var res struct {
		Code int            `json:"status_code"`
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	require.Equal(t, wantSuccess, res.Code == 0, w.Body.String())
	require.NotContains(t, res.Data, "bot_token")
	require.NotContains(t, res.Data, "token_encrypted")
	return res.Data
}

func config(t *testing.T, s *gormstore.Store) domain.Config {
	t.Helper()
	c, err := s.Config()
	require.NoError(t, err)
	return c
}

func TestSettingsEncryptAndInspectWithoutActivating(t *testing.T) {
	s, r, bot := setup(t)
	initial := request(t, r, http.MethodGet, "", true)
	require.Equal(t, "disabled", initial["status"])
	require.Equal(t, false, initial["enabled"])
	require.Equal(t, false, initial["bot_token_configured"])
	request(t, r, http.MethodPost, `{}`, false)

	body := `{"enabled":false,"bot_token":"` + testToken + `","site_url":"https://store.example.test/","welcome":{"zh-CN":"欢迎","zh-TW":"歡迎","en-US":"Welcome"},"notifications_enabled":true}`
	saved := request(t, r, http.MethodPut, body, true)
	require.Equal(t, "https://store.example.test", saved["site_url"])
	require.Equal(t, true, saved["bot_token_configured"])
	require.Equal(t, true, saved["notifications_enabled"])
	require.Equal(t, map[string]any{"zh-CN": "欢迎", "zh-TW": "歡迎", "en-US": "Welcome"}, saved["welcome"])
	require.Equal(t, saved, request(t, r, http.MethodGet, "", true))
	require.Empty(t, bot.checked)
	c := config(t, s)
	require.NotEmpty(t, c.TokenEncrypted)
	require.NotContains(t, c.TokenEncrypted, testToken)
	encoded, err := json.Marshal(saved)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), c.TokenEncrypted)

	// Explicit connection checks can read the saved token but may never
	// persist a new identity, overwrite the token or delete a webhook.
	bot.hook = true
	probe := request(t, r, http.MethodPost, `{"bot_token":""}`, true)
	require.Equal(t, true, probe["webhook_active"])
	require.Equal(t, "shop_test_bot", probe["bot_username"])
	require.Equal(t, []string{testToken}, bot.checked)
	const enable = `{"enabled":true,"bot_token":"","site_url":"https://store.example.test"}`
	request(t, r, http.MethodPut, enable, false)
	require.Equal(t, c, config(t, s))
	bot.hook = false
	bot.err = errors.New("sensitive upstream error " + testToken)
	request(t, r, http.MethodPost, `{}`, false)
	require.Equal(t, c, config(t, s))
	bot.err = nil
	next := request(t, r, http.MethodPut, enable, true)
	require.Equal(t, "starting", next["status"])
	require.Equal(t, "shop_test_bot", next["bot_username"])
	live := config(t, s)
	require.Equal(t, c.TokenEncrypted, live.TokenEncrypted)
	require.Equal(t, int64(987), live.BotID)
	require.True(t, live.Enabled)
	count := len(bot.checked)
	stopped := request(t, r, http.MethodPut, `{"enabled":false}`, true)
	require.Equal(t, "disabled", stopped["status"])
	require.Equal(t, count, len(bot.checked))
	require.Equal(t, c.TokenEncrypted, config(t, s).TokenEncrypted)
}

func TestInvalidSettingsDoNotContactTelegram(t *testing.T) {
	s, r, bot := setup(t)
	for _, site := range []string{"", "http://shop.test", "https://user@shop.test", "https://shop.test/account", "https://shop.test?ref=x", "https://shop.test/#fake"} {
		request(t, r, http.MethodPut, `{"enabled":true,"bot_token":"`+testToken+`","site_url":"`+site+`"}`, false)
	}
	request(t, r, http.MethodPut, `{"bot_token":"bad/token"}`, false)
	request(t, r, http.MethodPut, `{"welcome":{"zh-CN":"`+strings.Repeat("长", 601)+`"}}`, false)
	request(t, r, http.MethodPut, `{"welcome":{"xx":"bad"}}`, false)
	request(t, r, http.MethodPut, `{"welcome":{"zh-CN":"hello `+testToken+`"}}`, false)
	request(t, r, http.MethodPost, `{"bot_token":"`+strings.Repeat("x", 20<<10)+`"}`, false)
	require.Empty(t, bot.checked)
	require.Zero(t, config(t, s).Version)
}

func TestConcurrentSaveDuringProbeDoesNotOverwriteSettings(t *testing.T) {
	s, r, bot := setup(t)
	request(t, r, http.MethodPut, `{"enabled":false,"bot_token":"`+testToken+`"}`, true)
	// Simulate a second administrator saving while the probe is in flight.
	// The single SQLite connection must remain available during Inspect.
	bot.duringInspect = func() {
		request(t, r, http.MethodPut, `{"enabled":false,"welcome":{"en-US":"newer changes"}}`, true)
	}
	request(t, r, http.MethodPut, `{"enabled":true,"site_url":"https://shop.example.test"}`, false)
	current := config(t, s)
	require.False(t, current.Enabled)
	require.Equal(t, "newer changes", current.WelcomeEN)
	require.Equal(t, uint(2), current.Version)
}

func TestLeaseAndOffsetFencing(t *testing.T) {
	s, r, _ := setup(t)
	request(t, r, http.MethodPut, `{"enabled":true,"bot_token":"`+testToken+`","site_url":"https://shop.example.test"}`, true)
	now := time.Now().Unix()
	snapshot := config(t, s)
	v := snapshot.Version
	require.ErrorIs(t, s.Save(domain.Config{}, 0, false), contract.ErrStale)
	require.NoError(t, s.Lease(v, "one", now))
	require.ErrorIs(t, s.Lease(v, "two", now), contract.ErrStale)
	require.ErrorIs(t, s.Advance(v, "two", now, 5), contract.ErrStale)
	require.NoError(t, s.Advance(v, "one", now, 5))
	require.ErrorIs(t, s.Advance(v, "one", now, 3), contract.ErrStale)
	require.NoError(t, s.Report(v, "one", now, ""))
	require.Equal(t, "running", request(t, r, http.MethodGet, "", true)["status"])
	require.NoError(t, s.Report(v, "one", now, "conflict"))
	problem := request(t, r, http.MethodGet, "", true)
	require.Equal(t, "error", problem["status"])
	require.Equal(t, "conflict", problem["last_error"])
	require.ErrorIs(t, s.Advance(v, "one", now+61, 6), contract.ErrStale)
	require.NoError(t, s.Lease(v, "two", now+61))
	require.ErrorIs(t, s.Report(v, "one", now+62, "network"), contract.ErrStale)
	require.NoError(t, s.Release(v, "one"))
	require.Equal(t, "two", config(t, s).Worker)
	require.NoError(t, s.Advance(v, "two", now+62, 9))

	// Snapshot predates both polls. A text edit must preserve their cursor.
	snapshot.WelcomeEN = "updated"
	require.NoError(t, s.Save(snapshot, v, false))
	require.Equal(t, int64(9), config(t, s).NextOffset)
	require.Equal(t, now+62, config(t, s).LastUpdateAt)
	require.ErrorIs(t, s.Advance(v, "two", now+63, 10), contract.ErrStale)
	require.ErrorIs(t, s.Lease(v, "one", now+63), contract.ErrStale)

	// Telegram may restart the sequence at a lower ID after a week of inactivity.
	later := now + 8*86400
	require.NoError(t, s.Lease(v+1, "three", later))
	require.NoError(t, s.Advance(v+1, "three", later, 2))
	require.ErrorIs(t, s.Advance(v+1, "three", later+1, 1), contract.ErrStale)
	require.Equal(t, int64(2), config(t, s).NextOffset)
	request(t, r, http.MethodPut, `{"enabled":false}`, true)
	off := config(t, s)
	require.Zero(t, off.NextOffset)
	require.Zero(t, off.LastUpdateAt)
	require.ErrorIs(t, s.Lease(off.Version, "three", now+63), contract.ErrStale)
}

func TestSubscriptionsSeparateBotsAndDoNotReviveAfterOptOut(t *testing.T) {
	s, _, _ := setup(t)
	first := domain.Subscription{BotID: 123, ChatID: 456, UserID: 42, Locale: "en-US", NextCheck: 100}
	other := first
	other.BotID = 999
	require.NoError(t, s.Subscribe(first))
	require.NoError(t, s.Subscribe(other))
	due, err := s.Due(123, 99, 5)
	require.NoError(t, err)
	require.Empty(t, due)
	rebound := first
	rebound.UserID = 57
	require.NoError(t, s.Subscribe(rebound))
	first.NextCheck = 300
	require.NoError(t, s.Reschedule(first))
	due, err = s.Due(123, 100, 5)
	require.NoError(t, err)
	require.Equal(t, []domain.Subscription{rebound}, due)
	require.NoError(t, s.Forget(123, 456))
	require.NoError(t, s.Reschedule(rebound))
	due, err = s.Due(123, 100, 5)
	require.NoError(t, err)
	require.Empty(t, due)
	due, err = s.Due(999, 100, 5)
	require.NoError(t, err)
	require.Equal(t, []domain.Subscription{other}, due)
}
