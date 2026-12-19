package integrationtest

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/i18n"
	settings "github.com/dujiao-next/internal/modules/settings/contract"
	app "github.com/dujiao-next/internal/modules/shopbot/application"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
	"github.com/dujiao-next/internal/modules/shopbot/infrastructure/gormstore"
	"github.com/stretchr/testify/require"
)

// Each poll blocks until the test supplies a batch. Waiting for the next
// offset synchronizes with the end of all sends and subscription writes.
type scriptedBot struct {
	inspectBot
	polls    chan int64
	batches  chan []contract.Update
	sent     []contract.Message
	commands []contract.Command
}

func (b *scriptedBot) Updates(ctx context.Context, _ string, offset int64, _ int) ([]contract.Update, error) {
	select {
	case b.polls <- offset:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case batch := <-b.batches:
		return batch, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (b *scriptedBot) Send(_ context.Context, _ string, m contract.Message) error {
	b.sent = append(b.sent, m)
	return nil
}
func (b *scriptedBot) SetCommands(_ context.Context, _, _ string, cmds []contract.Command) error {
	b.commands = cmds
	return nil
}
func (b *scriptedBot) next(t *testing.T, offset int64) {
	t.Helper()
	select {
	case n := <-b.polls:
		require.Equal(t, offset, n)
	case <-time.After(5 * time.Second):
		t.Fatal("no poll")
	}
}
func (b *scriptedBot) batch(t *testing.T, batch []contract.Update, offset int64) {
	t.Helper()
	select {
	case b.batches <- batch:
	case <-time.After(5 * time.Second):
		t.Fatal("poll stopped")
	}
	b.next(t, offset)
}

type accounts struct {
	opens, replies []string
}

func (*accounts) User(id int64) (uint, error) {
	if id == 321 {
		return 88, nil
	}
	return 0, nil
}
func (*accounts) Products(_ string, _ int) ([]contract.Product, bool, error) {
	return []contract.Product{{Title: "Demo", Path: "/products/demo", Price: "12 CNY"}, {Title: "Bad link", Path: "//wrong.example/"}}, true, nil
}
func (*accounts) Balance(uint) (string, error) { return "33.50 CNY", nil }
func (*accounts) Orders(_ uint, n string) ([]contract.Record, error) {
	if n != "" && n != "DJ1" {
		return nil, nil
	}
	return []contract.Record{{Number: "DJ1", Status: "paid", Path: "/orders/DJ1", Amount: "20 CNY"}}, nil
}
func (*accounts) Tickets(uint, string) ([]contract.Record, error) {
	return []contract.Record{{Number: "TK1", Status: "pending", Path: "/me/tickets?ticket_no=TK1", Revision: 2}}, nil
}
func (*accounts) Affiliate(uint) (*contract.Affiliate, error) {
	return &contract.Affiliate{Available: "5 CNY", Pending: "3 CNY", LinkPath: "/?aff=A1"}, nil
}
func (a *accounts) OpenConsult(_ uint, k, _ string) (string, error) {
	a.opens = append(a.opens, k)
	if len(a.opens) > 1 {
		return "TK1", contract.ErrDuplicate
	}
	return "TK1", nil
}
func (a *accounts) Reply(_ uint, k, n, _ string) error {
	a.replies = append(a.replies, k+":"+n)
	return nil
}
func launch(t *testing.T, s *gormstore.Store, content ...func() (settings.TelegramContent, error)) (*scriptedBot, *accounts, *app.Service) {
	t.Helper()
	b := &scriptedBot{polls: make(chan int64), batches: make(chan []contract.Update)}
	data := &accounts{}
	svc := app.New(s, b, data, "local-test-secret", i18n.T)
	if len(content) > 0 {
		svc.AttachContent(content[0])
	}
	ctx, cancel := context.WithCancel(t.Context())
	worker := app.NewWorker(svc)
	done := make(chan error, 1)
	go func() { done <- worker.Start(ctx) }()
	t.Cleanup(func() {
		cancel()
		stop, end := context.WithTimeout(context.Background(), 5*time.Second)
		defer end()
		require.NoError(t, worker.Stop(stop))
		require.NoError(t, <-done)
	})
	b.next(t, 0)
	return b, data, svc
}
func active(t *testing.T) *gormstore.Store {
	s, r, _ := setup(t)
	request(t, r, "PUT", `{"enabled":true,"bot_token":"`+testToken+`","site_url":"https://shop.example.test","welcome":{"zh-CN":"欢迎使用测试商城"},"notifications_enabled":true}`, true)
	return s
}
func TestWorkerPrivateCommandFlow(t *testing.T) {
	store := active(t)
	bot, data, _ := launch(t, store)
	now := time.Now().Unix()
	from := func(n int64, text string) contract.Update {
		return contract.Update{ID: n, FromID: 321, SentAt: now, Language: "zh-Hans", Text: text}
	}
	batch := []contract.Update{
		{ID: 1, FromID: 321, SentAt: now - 7200, Text: "/support stale attempt"},
		{ID: 2}, from(3, "/orders@unrelated_bot"),
		{ID: 4, FromID: 322, SentAt: now, Language: "en", Text: "/balance"},
		from(5, "/start"), from(6, "/products 2"), from(7, "/balance@shop_test_bot"),
		from(8, "/orders DJ1"), from(9, "/tickets TK1"), from(10, "/affiliate"),
		from(11, "/support Could you help me?"), from(11, "/support Could you help me?"),
		from(12, "/support Please add another"), from(13, "/reply TK1 More details"),
		from(14, "/notify"), from(15, "/support "+testToken),
		{ID: 16, FromID: 321, SentAt: now, Language: "zh-Hant", Text: "/balance"},
	}
	bot.batch(t, batch, 17)
	require.Len(t, bot.commands, 11)
	require.Equal(t, "Open the store assistant", bot.commands[0].Description)
	require.Equal(t, []string{"tg:987:11", "tg:987:12"}, data.opens)
	require.Equal(t, []string{"tg:987:13:TK1"}, data.replies)
	expected := []string{"Sign in", "欢迎使用测试商城", "/products 3", "33.50 CNY", "DJ1 · 已支付", "TK1 · 待处理", "https://shop.example.test/?aff=A1", "已提交", "本条内容未提交", "已提交", "已订阅", "敏感", "餘額"}
	require.Len(t, bot.sent, len(expected))
	for i, m := range bot.sent {
		require.Contains(t, m.Text, expected[i])
		require.NotContains(t, m.Text, testToken)
		require.NotContains(t, m.Text, "More details")
		for _, b := range m.Buttons {
			require.True(t, strings.HasPrefix(b.URL, "https://shop.example.test/"))
		}
	}
	rows, err := store.Due(987, now+3600, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, uint(88), rows[0].UserID)
	bot.batch(t, []contract.Update{from(17, "/stop")}, 18)
	rows, err = store.Due(987, now+3600, 10)
	require.NoError(t, err)
	require.Empty(t, rows)
}
func TestWorkerAlertsRecheckAccountAndOmitBodies(t *testing.T) {
	store := active(t)
	for _, chat := range []int64{321, 322} {
		require.NoError(t, store.Subscribe(domain.Subscription{BotID: 987, ChatID: chat, UserID: 88, Locale: "en-US"}))
	}
	b, _, _ := launch(t, store)
	b.batch(t, nil, 0)
	require.Len(t, b.sent, 1)
	require.Equal(t, int64(321), b.sent[0].ChatID)
	require.Len(t, b.sent[0].Buttons, 2)
	require.NotContains(t, b.sent[0].Text, "DJ1")
	require.NotContains(t, b.sent[0].Text, "TK1")
	rows, err := store.Due(987, time.Now().Unix()+3600, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.NotEmpty(t, rows[0].Orders)
	require.NotEmpty(t, rows[0].Tickets)
}
func TestDisablingFencesPendingBatch(t *testing.T) {
	store := active(t)
	b, data, service := launch(t, store)
	_, err := service.Save(t.Context(), app.Input{})
	require.NoError(t, err)
	select {
	case b.batches <- []contract.Update{{ID: 9, FromID: 321, SentAt: time.Now().Unix(), Text: "/support This must be ignored"}}:
	case <-time.After(3 * time.Second):
		t.Fatal("no pending poll")
	}
	// A new revision wakes the worker immediately. Nothing from the pending
	// poll is allowed to reach a ticket or the outgoing message channel.
	_, err = service.Save(t.Context(), app.Input{Preferences: app.Preferences{Enabled: true, SiteURL: "https://shop.example.test"}})
	require.NoError(t, err)
	b.next(t, 0)
	require.Empty(t, b.sent)
	require.Empty(t, b.commands)
	require.Empty(t, data.opens)
}

func TestAssistantUsesSavedContentAndIsolatesMenuCallbacks(t *testing.T) {
	store := active(t)
	// Simulate a row saved before the assistant owned welcome overrides.
	cfg, err := store.Config()
	require.NoError(t, err)
	cfg.WelcomeSet = false
	require.NoError(t, store.Save(cfg, cfg.Version, false))
	load := func() (settings.TelegramContent, error) {
		var p settings.TelegramContent
		err := json.Unmarshal([]byte(`{
 "Basic":{"display_name":"Demo","support_url":"https://example.test/support","cover_url":"/uploads/cover.jpg"},
 "Welcome":{"enabled":true,"message":{"zh-CN":"old","en-US":"Legacy hello"}},
 "Menu":{"items":[
 {"key":"my_orders","order":2,"enabled":true,"label":{"zh-CN":"Orders"},"action":{"type":"builtin"}},
 {"key":"support","order":1,"enabled":true,"label":{"zh-CN":"FAQ"},"action":{"type":"command","value":"/help"}},
 {"key":"bad","enabled":true,"label":{"zh-CN":"Bad"},"action":{"type":"web_app","value":"https://other.example.test"}},
 {"key":"app","order":3,"enabled":true,"label":{"zh-CN":"Mini"},"action":{"type":"web_app","value":"https://shop.example.test/me/wallet"}},
 {"key":"off","enabled":false,"label":{"zh-CN":"Hidden"},"action":{"type":"url","value":"https://example.test"}}]},
 "Help":{"enabled":true,"intro":{"zh-CN":"How can we help?"},"items":[
 {"key":"a","enabled":true,"summary":{"zh-CN":"Payment"},"content":{"zh-CN":"Check your order"},"show_support_link":true}]}
 }`), &p)
		return p, err
	}
	bot, accounts, svc := launch(t, store, load)
	view, err := svc.Settings()
	require.NoError(t, err)
	require.Equal(t, "Legacy hello", view.Welcome["en-US"])
	require.Equal(t, "欢迎使用测试商城", view.Welcome["zh-CN"])
	botID, token, err := svc.ActiveBroadcastBot()
	require.NoError(t, err)
	require.Equal(t, int64(987), botID)
	require.Equal(t, testToken, token)
	send := func(id int64, text, callback string) {
		u := contract.Update{ID: id, FromID: 321, SentAt: time.Now().Unix(), Language: "zh-Hans", Text: text, CallbackData: callback}
		if callback != "" {
			u.CallbackID = "demo"
		}
		bot.batch(t, []contract.Update{u}, id+1)
	}
	send(1, "/start", "")
	require.Len(t, bot.sent, 1)
	start := bot.sent[0]
	require.Contains(t, start.Text, "Demo")
	require.Equal(t, "https://shop.example.test/uploads/cover.jpg", start.CoverURL)
	require.Len(t, start.Buttons, 5)
	require.Equal(t, "shop:help", start.Buttons[0].Data)
	require.Equal(t, "shop:orders", start.Buttons[1].Data)
	require.True(t, start.Buttons[2].WebApp)
	send(2, "", start.Buttons[0].Data)
	require.Contains(t, bot.sent[1].Text, "How can we help?")
	require.Equal(t, "https://example.test/support", bot.sent[1].Buttons[1].URL)
	send(3, "", bot.sent[1].Buttons[0].Data)
	require.Contains(t, bot.sent[2].Text, "Check your order")
	require.Equal(t, "https://example.test/support", bot.sent[2].Buttons[0].URL)
	send(4, "", "shop:lang:en-US")
	send(5, "/start", "")
	require.Contains(t, bot.sent[4].Text, "Legacy hello")
	send(6, "", "shop:support injected message")
	send(7, "", "shop:reply TK1 injected")
	send(8, "", "shop:notify")
	require.Empty(t, accounts.opens)
	require.Empty(t, accounts.replies)
	subs, err := store.Due(987, time.Now().Unix()+3600, 10)
	require.NoError(t, err)
	require.Empty(t, subs)
}

func TestHelpCenterUsesSingleSupportEntry(t *testing.T) {
	const support = "https://example.test/support"
	var content settings.TelegramContent
	require.NoError(t, json.Unmarshal([]byte(`{
		"Basic":{"support_url":"https://example.test/support"},
		"Help":{"enabled":true,"support_hint":{"zh-CN":"No link"},"items":[
			{"key":"support","enabled":true,"summary":{"zh-CN":"💬 联系客服","zh-TW":"💬 聯繫客服","en-US":"💬 Contact support"},
			 "content":{"zh-CN":"Support instructions"},"show_support_link":true}
		]}
	}`), &content))
	bot, _, _ := launch(t, active(t), func() (settings.TelegramContent, error) { return content, nil })
	send := func(lang, callback string) contract.Message {
		t.Helper()
		id := int64(len(bot.sent) + 1)
		u := contract.Update{ID: id, FromID: 321, SentAt: time.Now().Unix(), Language: lang, Text: "/help"}
		if callback != "" {
			u.Text, u.CallbackID, u.CallbackData = "", "demo", callback
		}
		bot.batch(t, []contract.Update{u}, id+1)
		require.Len(t, bot.sent, int(id))
		return bot.sent[id-1]
	}
	for _, lang := range []string{"zh-CN", "zh-TW", "en-US"} {
		home := send(lang, "")
		require.Equal(t, content.Help.Items[0].Summary[lang], home.Buttons[0].Text)
		require.True(t, strings.HasPrefix(home.Buttons[0].Data, "shop:faq:"))
		for _, button := range home.Buttons {
			require.NotEqual(t, support, button.URL)
		}
		detail := send(lang, home.Buttons[0].Data)
		require.Contains(t, detail.Text, "Support instructions")
		require.Equal(t, support, detail.Buttons[0].URL)
		require.Equal(t, "shop:help", detail.Buttons[1].Data)
	}

	item := &content.Help.Items[0]
	item.Enabled = false
	require.Equal(t, support, send("zh-CN", "").Buttons[0].URL)
	item.Enabled, item.ShowSupportLink = true, false
	require.Equal(t, support, send("zh-CN", "").Buttons[1].URL)
	item.ShowSupportLink, item.Summary = true, nil
	require.Equal(t, support, send("zh-CN", "").Buttons[0].URL)
	item.Title = content.Help.SupportHint
	content.Basic.SupportURL = "javascript:invalid"
	require.Contains(t, send("zh-CN", "").Text, "No link")
}
