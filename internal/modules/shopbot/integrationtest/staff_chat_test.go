package integrationtest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/i18n"
	app "github.com/dujiao-next/internal/modules/shopbot/application"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/stretchr/testify/require"
)

type deskBot struct {
	scriptedBot
	latest    int64
	callbacks int
	images    int
}

func (b *deskBot) SendTracked(ctx context.Context, token string, m contract.Message) (int64, error) {
	b.latest++
	return b.latest, b.Send(ctx, token, m)
}
func (b *deskBot) AnswerCallback(context.Context, string, string) error { b.callbacks++; return nil }
func (b *deskBot) SendImage(context.Context, string, int64, []byte, string) error {
	b.images++
	return nil
}

type deskData struct {
	contract.Staff
	revoked   bool
	writes    []contract.StaffAction
	revisions map[uint]uint
}

func (d *deskData) Identity(id uint) (contract.StaffIdentity, error) {
	if d.revoked {
		return contract.StaffIdentity{}, contract.ErrDenied
	}
	return contract.StaffIdentity{ID: id, Name: "Operator", Version: 2}, nil
}
func (d *deskData) Ticket(_ context.Context, _ contract.StaffIdentity, id uint) (contract.StaffTicket, error) {
	return contract.StaffTicket{ID: id, Number: fmt.Sprintf("TK%d", id), Business: "consult", Status: "pending", Preview: "please help", Version: d.revisions[id], CanClaim: true, CanHistory: true, CanAttach: true, CanAssign: true, CanReply: true, CanOrder: true, Overdue: true}, nil
}
func (d *deskData) Queue(a contract.StaffIdentity, _ string, _ int) (contract.StaffQueue, error) {
	one, _ := d.Ticket(context.Background(), a, 1)
	two, _ := d.Ticket(context.Background(), a, 2)
	return contract.StaffQueue{Pending: 2, Total: 2, CanStats: true, Items: []contract.StaffTicket{one, two}}, nil
}
func (d *deskData) Execute(_ contract.StaffIdentity, v contract.StaffAction) error {
	if d.revisions[v.TicketID] != v.Version {
		return contract.ErrTicketChanged
	}
	d.revisions[v.TicketID]++
	d.writes = append(d.writes, v)
	return nil
}
func (*deskData) Templates(contract.StaffIdentity) ([]contract.StaffTemplate, error) {
	return []contract.StaffTemplate{{Title: "Checking", Body: "Let me check."}}, nil
}
func (*deskData) Agents(contract.StaffIdentity) ([]contract.StaffIdentity, error) {
	return []contract.StaffIdentity{{ID: 8, Name: "Agent B"}}, nil
}
func (*deskData) History(contract.StaffIdentity, uint, uint) (contract.StaffHistory, error) {
	return contract.StaffHistory{Lines: []contract.StaffLine{{Seq: 1, Body: "Hello", Images: []uint{99}}}}, nil
}
func (*deskData) Attachment(contract.StaffIdentity, uint, uint) ([]byte, string, error) {
	return []byte("image"), "image/png", nil
}
func (*deskData) Order(context.Context, contract.StaffIdentity, uint) (contract.StaffOrder, error) {
	return contract.StaffOrder{Number: "ORDER1", Status: "paid", Amount: "100 CNY"}, nil
}

type staffFixture struct {
	t    *testing.T
	b    *deskBot
	data *deskData
	s    *app.Service
	seq  int64
}

func newStaffFixture(t *testing.T) *staffFixture {
	store := active(t)
	b := &deskBot{scriptedBot: scriptedBot{polls: make(chan int64), batches: make(chan []contract.Update)}, latest: 90}
	data := &deskData{revisions: map[uint]uint{1: 1, 2: 1}}
	s := app.New(store, b, &accounts{}, "local-test-secret", i18n.T)
	s.AttachStaff(data)
	v, err := s.Settings()
	require.NoError(t, err)
	require.False(t, v.StaffEnabled)
	v.StaffEnabled = true
	v.StaffAttachments = true
	_, err = s.Save(t.Context(), app.Input{Preferences: v.Preferences})
	require.NoError(t, err)
	w := app.NewWorker(s)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- w.Start(ctx) }()
	t.Cleanup(func() {
		cancel()
		stop, end := context.WithTimeout(context.Background(), 5*time.Second)
		defer end()
		require.NoError(t, w.Stop(stop))
		require.NoError(t, <-done)
	})
	b.next(t, 0)
	f := &staffFixture{t: t, b: b, data: data, s: s}
	f.pair(7, 700)
	return f
}
func (f *staffFixture) pair(id uint, chat int64) {
	t := f.t
	l, err := f.s.StaffLink(id)
	require.NoError(t, err)
	_, code, ok := strings.Cut(l.URL, "?start=")
	require.True(t, ok)
	m := f.send(chat, "/start "+code, "", 0)
	require.Contains(t, m.Text, "确认")
	m = f.send(chat, "/admin", "", 0)
	require.Contains(t, m.Text, "没有")
	require.NoError(t, f.s.ConfirmStaff(id, l.ID, fmt.Sprint(chat)))
}
func (f *staffFixture) send(chat int64, text, data string, replyTo int64) contract.Message {
	f.t.Helper()
	f.seq++
	u := contract.Update{ID: f.seq, FromID: chat, Text: text, SentAt: time.Now().Unix(), Language: "zh-CN", ReplyTo: replyTo, CallbackData: data}
	if data != "" {
		u.CallbackID = fmt.Sprint(f.seq)
		u.MessageID = 40
	}
	before := len(f.b.sent)
	f.b.batch(f.t, []contract.Update{u}, f.seq+1)
	if before == len(f.b.sent) {
		return contract.Message{}
	}
	result := f.b.sent[before]
	require.True(f.t, result.Protect)
	require.NotContains(f.t, result.Text, "shopstaff.")
	return result
}
func buttonFor(t *testing.T, m contract.Message, label string) string {
	t.Helper()
	for _, button := range m.Buttons {
		if strings.Contains(button.Text, label) {
			require.NotEmpty(t, button.Data)
			require.LessOrEqual(t, len(button.Data), 64)
			return button.Data
		}
	}
	t.Fatalf("button %q missing from %q", label, m.Text)
	return ""
}
func (f *staffFixture) tap(m contract.Message, label string) contract.Message {
	f.t.Helper()
	return f.send(700, "", buttonFor(f.t, m, label), 0)
}

func TestStaffPrivateRepliesBoundToTicketAndPrompt(t *testing.T) {
	f := newStaffFixture(t)
	home := f.tap(f.send(700, "/start", "", 0), "客服工作台")
	list := f.tap(home, "待接单")
	a, b := f.tap(list, "TK1"), f.tap(list, "TK2")
	first := f.tap(a, "回复用户")
	firstID := f.b.latest
	second := f.tap(b, "标记解决")
	secondID := f.b.latest
	require.True(t, first.ForceReply && second.ForceReply)
	require.Contains(t, first.Text, "TK1")
	require.Contains(t, second.Text, "TK2")
	f.send(700, "done", "", secondID)
	f.send(700, "wrong duplicate", "", secondID)
	f.send(700, "working", "", firstID)
	require.Len(t, f.data.writes, 2)
	require.Equal(t, "resolved", f.data.writes[0].Action)
	require.Equal(t, uint(2), f.data.writes[0].TicketID)
	require.Equal(t, "done", f.data.writes[0].Body)
	require.Equal(t, uint(1), f.data.writes[1].TicketID)
	require.Equal(t, "working", f.data.writes[1].Body)
	stale := f.tap(a, "接单")
	require.Contains(t, stale.Text, "已有更新")
	require.Len(t, f.data.writes, 2)
	f.tap(stale, "请用户补充")
	f.send(700, "/cancel", "", f.b.latest)
	require.Len(t, f.data.writes, 2)
	require.Positive(t, f.b.callbacks)
}

func TestQuotingMemberBotKeepsCustomerFlow(t *testing.T) {
	f := newStaffFixture(t)
	msg := contract.Update{ID: f.seq + 1, FromID: 321, Text: "/balance", ReplyTo: 19, SentAt: time.Now().Unix()}
	f.b.batch(t, []contract.Update{msg}, msg.ID+1)
	last := f.b.sent[len(f.b.sent)-1]
	require.Contains(t, last.Text, "33.50 CNY")
	require.False(t, last.Protect)
	require.Empty(t, f.data.writes)
}

func TestStaffCallbacksBoundToAccountAndPermissions(t *testing.T) {
	f := newStaffFixture(t)
	f.pair(8, 800)
	m := f.send(700, "/pending", "", 0)
	card := f.tap(m, "TK1")
	data := buttonFor(t, card, "接单")
	require.Contains(t, f.send(800, "", data, 0).Text, "过期")
	require.Contains(t, f.send(700, "", data[:4]+"_"+data[5:]+"x", 0).Text, "过期")
	require.Empty(t, f.data.writes)
	f.tap(card, "接单")
	f.tap(card, "接单")
	require.Len(t, f.data.writes, 1)
	require.Equal(t, "claim", f.data.writes[0].Action)
	f.data.revoked = true
	require.Contains(t, f.tap(m, "TK2").Text, "没有")
	f.data.revoked = false
	require.Contains(t, f.send(700, "/admin", "", 0).Text, "没有")
}

func TestStaffTemplatesTransfersAndPrivateDetails(t *testing.T) {
	f := newStaffFixture(t)
	card := f.tap(f.send(700, "/pending", "", 0), "TK1")
	require.Contains(t, f.tap(card, "查看订单").Text, "ORDER1")
	h := f.tap(card, "历史对话")
	f.tap(h, "📎")
	require.Equal(t, 1, f.b.images)
	preview := f.tap(f.tap(card, "快捷回复"), "Checking")
	require.Contains(t, preview.Text, "Let me check.")
	require.Empty(t, f.data.writes)
	updated := f.tap(preview, "确认发送")
	require.Len(t, f.data.writes, 1)
	confirm := f.tap(f.tap(updated, "转交客服"), "Agent B")
	require.Len(t, f.data.writes, 1)
	f.tap(confirm, "确认转交")
	require.Len(t, f.data.writes, 2)
	require.Equal(t, uint(8), f.data.writes[1].AssigneeID)
	overview, err := f.s.StaffOverview(1, 20)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(overview.Logs), 7)
	require.NotContains(t, fmt.Sprint(overview.Logs), "Let me check.")
}

func TestStaffAlertsUsePrivateCardAndRespectOptOut(t *testing.T) {
	f := newStaffFixture(t)
	base := len(f.b.sent)
	sent, err := f.s.NotifyStaff(t.Context(), 1, "created", []string{"center"})
	require.NoError(t, err)
	require.Len(t, sent, 2)
	require.Equal(t, "center", sent[0])
	require.Len(t, f.b.sent, base+1)
	m := f.b.sent[base]
	require.Equal(t, int64(700), m.ChatID)
	require.True(t, m.Protect)
	require.Contains(t, m.Text, "please help")
	require.NotEmpty(t, buttonFor(t, m, "回复用户"))
	_, err = f.s.NotifyStaff(t.Context(), 1, "created", sent)
	require.NoError(t, err)
	require.Len(t, f.b.sent, base+1)
	pref := f.tap(f.send(700, "/admin", "", 0), "提醒设置")
	f.tap(pref, "新建工单")
	base = len(f.b.sent)
	_, err = f.s.NotifyStaff(t.Context(), 1, "created", nil)
	require.NoError(t, err)
	require.Len(t, f.b.sent, base)
	require.NoError(t, f.s.UnbindStaff(7))
	require.Contains(t, f.tap(m, "回复用户").Text, "没有")
	require.Empty(t, f.data.writes)
}
