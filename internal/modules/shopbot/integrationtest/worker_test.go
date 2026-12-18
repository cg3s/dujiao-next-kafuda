package integrationtest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/i18n"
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
func launch(t *testing.T, s *gormstore.Store) (*scriptedBot, *accounts, *app.Service) {
	t.Helper()
	b := &scriptedBot{polls: make(chan int64), batches: make(chan []contract.Update)}
	data := &accounts{}
	svc := app.New(s, b, data, "local-test-secret", i18n.T)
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
