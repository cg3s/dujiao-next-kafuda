package integrationtest

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ticket "github.com/dujiao-next/internal/bootstrap/ticket"
	"github.com/dujiao-next/internal/constants"
	fulfillment "github.com/dujiao-next/internal/modules/fulfillment/domain"
	admin "github.com/dujiao-next/internal/modules/identity/admin/domain"
	adminstore "github.com/dujiao-next/internal/modules/identity/admin/infrastructure/gormstore"
	user "github.com/dujiao-next/internal/modules/identity/user/domain"
	userstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	order "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	settingsstore "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	app "github.com/dujiao-next/internal/modules/ticket/application"
	"github.com/dujiao-next/internal/modules/ticket/contract"
	d "github.com/dujiao-next/internal/modules/ticket/domain"
	ticketstore "github.com/dujiao-next/internal/modules/ticket/infrastructure/gormstore"
	tickethttp "github.com/dujiao-next/internal/modules/ticket/transport/http"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/mailbrand"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type mailer struct {
	to, subject, body string
	bodies            []string
	calls             int
	fail              bool
}

func (m *mailer) SendCustomEmail(to, subject, body string) error {
	m.calls++
	if m.fail {
		return errors.New("test transport unavailable")
	}
	m.to, m.subject, m.body = to, subject, body
	m.bodies = append(m.bodies, body)
	return nil
}
func (m *mailer) ResolveEmailBrand(context.Context, mailbrand.Scope) (mailbrand.Brand, error) {
	return mailbrand.Brand{SiteURL: "https://store.example.test"}, nil
}

func setup(t *testing.T) (*gorm.DB, *ticket.Module, *mailer) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, db.AutoMigrate(&settingsstore.SettingRecord{}, &admin.Admin{}, &order.Order{}, &order.OrderItem{}, &fulfillment.Fulfillment{},
		&d.OperatorAlert{}, &d.Attachment{}, &d.Ticket{}, &d.Active{}, &d.Event{}, &d.Message{}, &d.Note{}, &d.Read{}, &d.Request{}, &d.Outbox{}))
	orders := orderstore.New(db, "test-order-secret")
	station := uint(14)
	parent := uint(1)
	records := []order.Order{
		{ID: 1, OrderNo: "GUEST-1"}, {ID: 2, OrderNo: "GUEST-2"},
		{ID: 3, OrderNo: "MEMBER-1", UserID: 9}, {ID: 4, OrderNo: "STATION", UserID: 9, ResellerID: &station},
		{ID: 5, OrderNo: "GUEST-CHILD", ParentID: &parent},
	}
	for i := range records {
		o := &records[i]
		if o.UserID == 0 {
			o.GuestEmail = "test@example.test"
			o.GuestPassword = "guest-test"
			o.GuestLocale = "en-US"
		}
		o.Status = "pending_payment"
		expired := time.Now().Add(-time.Hour)
		o.ExpiresAt = &expired
		var items []order.OrderItem
		if o.ID == 5 {
			items = []order.OrderItem{{ID: 33, FulfillmentType: constants.FulfillmentTypeQuefaHosted, TitleJSON: jsonmap.JSON{"zh-CN": "Test Product"}, SKUSnapshotJSON: jsonmap.JSON{"spec_values": map[string]any{"country": "ph"}}}}
		}
		require.NoError(t, orders.Create(o, items))
	}
	for _, name := range []string{"agent-one", "agent-two"} {
		require.NoError(t, db.Create(&admin.Admin{Username: name, IsSuper: true}).Error)
	}
	mail := &mailer{}
	m := ticket.New(ticket.Dependencies{DB: db, Settings: settingsstore.New(db), Orders: orders, Admins: adminstore.New(db), Users: userstore.New(db), Sender: mail, Brand: mail})
	return db, m, mail
}
func enable(t *testing.T, s *app.Service) app.Config {
	cfg, err := s.Config()
	require.NoError(t, err)
	require.Equal(t, "off", cfg.Mode)
	require.False(t, cfg.GuestEnabled)
	cfg.Mode = "open"
	cfg.GuestEnabled = true
	cfg.EmailEnabled = true
	require.NoError(t, s.SaveConfig(cfg))
	return cfg
}
func guest(no string) app.Actor {
	return app.Actor{OrderNo: no, Email: "test@example.test", Password: "guest-test"}
}
func createCommand() app.Command {
	return app.Command{RequestID: "create-request", TargetType: "order", Category: "payment", Body: "Please check my payment DJ20261212123456000001"}
}

func TestGuestLifecycle(t *testing.T) {
	db, m, mail := setup(t)
	s := m.Service
	ctx := t.Context()
	buyer := guest("GUEST-1")
	staff := app.Actor{AdminID: 1}
	second := app.Actor{AdminID: 2}
	cmd := createCommand()
	_, err := s.Execute(buyer, app.Ref{}, "create", cmd)
	require.ErrorIs(t, err, app.ErrUnavailable)
	cfg := enable(t, s)
	cmd.TargetType, cmd.TargetID, cmd.Category = "item", 33, "direct"
	created, err := s.Execute(guest("GUEST-CHILD"), app.Ref{}, "create", cmd)
	require.NoError(t, err)
	ref := app.Ref{No: created.TicketNo}
	repeat, err := s.Execute(buyer, app.Ref{}, "create", cmd)
	require.NoError(t, err)
	require.Equal(t, created, repeat)
	cmd.Body = "Different issue"
	_, err = s.Execute(buyer, app.Ref{}, "create", cmd)
	require.ErrorIs(t, err, contract.ErrConflict)
	cmd.RequestID = "new-attempt"
	dupe, err := s.Execute(buyer, app.Ref{}, "create", cmd)
	require.NoError(t, err)
	require.True(t, dupe.Duplicate)
	require.Equal(t, ref.No, dupe.TicketNo)
	for _, other := range []app.Actor{guest("GUEST-2"), {UserID: 9}, {OrderNo: "GUEST-1", Email: buyer.Email, Password: "no"}} {
		_, err = s.Detail(ctx, other, ref)
		require.ErrorIs(t, err, app.ErrMissing)
		require.ErrorIs(t, s.MarkRead(other, ref, 1), app.ErrMissing)
	}
	f := contract.Filter{Page: 1, PageSize: 10}
	page, err := s.List(staff, f)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, "GUEST-1", page.Items[0].OrderNo)
	require.True(t, page.Items[0].Unread)
	id := app.Ref{ID: page.Items[0].ID}
	send := func(a app.Actor, r app.Ref, op string, c app.Command) {
		t.Helper()
		_, err := s.Execute(a, r, op, c)
		require.NoError(t, err)
	}
	claim := app.Command{Version: 1, RequestID: "assign-first"}
	send(staff, id, "claim", claim)
	_, err = s.Execute(second, id, "claim", claim)
	require.ErrorIs(t, err, contract.ErrConflict)
	send(second, id, "notes", app.Command{RequestID: "private-note", Version: 2, Body: "staff only"})
	detail, err := s.Detail(ctx, buyer, ref)
	require.NoError(t, err)
	require.Equal(t, "PH", detail.Order.Region)
	require.Equal(t, uint(2), detail.Ticket.Version)
	require.False(t, detail.Ticket.Unread)
	raw, err := json.Marshal(detail)
	require.NoError(t, err)
	for _, key := range []string{"staff only", "assignee_id", "actor_id", "notes", "events", "priority", "staff_id", buyer.Email, buyer.Password} {
		require.NotContains(t, string(raw), key)
	}
	reply := app.Command{RequestID: "public-reply", Action: "waiting_customer", Version: 3, Body: "Explain the problem"}
	_, err = s.Execute(second, id, "messages", reply)
	require.ErrorIs(t, err, app.ErrOwner)
	send(staff, id, "messages", reply)
	send(staff, id, "messages", reply)
	detail, err = s.Detail(ctx, buyer, ref)
	require.NoError(t, err)
	require.True(t, detail.Ticket.Unread)
	require.Len(t, detail.Messages, 2)
	require.NoError(t, s.MarkRead(buyer, ref, 2))
	require.NoError(t, s.Deliver(ctx))
	require.NoError(t, s.Deliver(ctx))
	require.Equal(t, 1, mail.calls)
	require.Equal(t, buyer.Email, mail.to)
	require.Contains(t, mail.body, "https://store.example.test/guest/orders")
	require.Contains(t, mail.body, ref.No)
	require.NotContains(t, mail.body, reply.Body)
	require.NotContains(t, mail.body, "staff only")
	cfg.Mode = "paused"
	require.NoError(t, s.SaveConfig(cfg))
	pausedRequest := createCommand()
	pausedRequest.RequestID = "paused-request"
	_, err = s.Execute(buyer, app.Ref{}, "create", pausedRequest)
	require.ErrorIs(t, err, app.ErrUnavailable)
	send(buyer, ref, "messages", app.Command{Version: 3, RequestID: "more-details", Body: "Payment confirmed"})
	send(staff, id, "assign", app.Command{Version: 5, RequestID: "transfer-case", AssigneeID: 2, Reason: "Shift change"})
	send(second, id, "messages", app.Command{Version: 6, RequestID: "resolve-case", Action: "resolved", Body: "Checked"})
	detail, err = s.Detail(ctx, buyer, ref)
	require.NoError(t, err)
	require.NotNil(t, detail.Ticket.CloseDueAt)
	send(buyer, ref, "messages", app.Command{Version: detail.Ticket.Version, RequestID: "reopen-case", Body: "Still waiting"})
	info, err := s.Detail(ctx, second, id)
	require.NoError(t, err)
	require.Equal(t, "processing", info.Ticket.Status)
	require.NotNil(t, info.Ticket.WaitingSince)
	require.Nil(t, info.Ticket.CloseDueAt)
	require.Len(t, info.Notes, 1)
	send(second, id, "messages", app.Command{Version: 8, RequestID: "resolved-now", Action: "resolved", Body: "Done"})
	send(buyer, ref, "close", app.Command{Version: 7, RequestID: "confirmation"})
	info, err = s.Detail(ctx, second, id)
	require.NoError(t, err)
	require.Equal(t, "confirmed", info.Ticket.CloseReason)
	var o order.Order
	require.NoError(t, db.First(&o, 1).Error)
	require.Equal(t, "pending_payment", o.Status)
}

func TestReplyEmailIsScopedToOnePublicMessage(t *testing.T) {
	_, m, mail := setup(t)
	s := m.Service
	enable(t, s)
	ctx := t.Context()
	buyer, staff := guest("GUEST-1"), app.Actor{AdminID: 1}
	created, err := s.Execute(buyer, app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	ref, id := app.Ref{No: created.TicketNo}, app.Ref{ID: 1}
	detail, err := s.Detail(ctx, staff, id)
	require.NoError(t, err)
	require.True(t, detail.EmailEnabled)

	_, err = s.Execute(buyer, ref, "messages", app.Command{RequestID: "buyer-message", Version: 1, Body: "Buyer follow-up", EmailReply: new(true)})
	require.NoError(t, err)
	_, err = s.Execute(staff, id, "notes", app.Command{RequestID: "staff-note", Version: 2, Body: "Internal note", EmailReply: new(true)})
	require.NoError(t, err)
	first := app.Command{RequestID: "first-reply", Version: 3, Action: "processing", Body: "First public reply", EmailReply: new(true)}
	second := app.Command{RequestID: "second-reply", Version: 4, Action: "waiting_customer", Body: "Second public reply", EmailReply: new(true)}
	silent := app.Command{RequestID: "silent-reply", Version: 5, Action: "processing", Body: "In-app only", EmailReply: new(false)}
	for _, cmd := range []app.Command{first, first, second, silent} {
		_, err = s.Execute(staff, id, "messages", cmd)
		require.NoError(t, err)
	}
	changed := silent
	changed.EmailReply = new(true)
	_, err = s.Execute(staff, id, "messages", changed)
	require.ErrorIs(t, err, contract.ErrConflict)
	detail, err = s.Detail(ctx, buyer, ref)
	require.NoError(t, err)
	require.Len(t, detail.Messages, 5)
	require.Equal(t, silent.Body, detail.Messages[4].Body)
	raw, err := json.Marshal(detail)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "email_enabled")

	// Deliver after newer messages exist, then poll again to catch duplicate sends.
	require.Zero(t, mail.calls)
	require.NoError(t, s.Deliver(ctx))
	require.NoError(t, s.Deliver(ctx))
	require.Equal(t, 2, mail.calls)
	require.Equal(t, buyer.Email, mail.to)
	require.Len(t, mail.bodies, 2)
	require.Contains(t, mail.bodies[0], first.Body)
	require.NotContains(t, mail.bodies[0], second.Body)
	require.Contains(t, mail.bodies[1], second.Body)
	require.NotContains(t, mail.bodies[1], first.Body)
	for _, body := range mail.bodies {
		require.Contains(t, body, "https://store.example.test/guest/orders")
		require.Contains(t, body, ref.No)
		for _, excluded := range []string{silent.Body, "Internal note", "Buyer follow-up", "Please check my payment", buyer.Password} {
			require.NotContains(t, body, excluded)
		}
	}
}

func TestReplyEmailRespectsTicketSettings(t *testing.T) {
	db, m, mail := setup(t)
	s := m.Service
	cfg := enable(t, s)
	cfg.EmailEnabled, cfg.AttachmentsEnabled = false, true
	require.NoError(t, s.SaveConfig(cfg))
	require.NoError(t, db.AutoMigrate(&user.User{}))
	now := time.Now().UTC()
	require.NoError(t, db.Create(&user.User{ID: 9, Email: "member@example.test", EmailVerifiedAt: &now}).Error)
	member, staff := app.Actor{UserID: 9, OrderNo: "MEMBER-1"}, app.Actor{AdminID: 1}
	created, err := s.Execute(member, app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	id := app.Ref{ID: 1}
	detail, err := s.Detail(t.Context(), staff, id)
	require.NoError(t, err)
	raw, err := json.Marshal(detail)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"email_enabled":false`)
	_, err = s.Execute(staff, id, "messages", app.Command{RequestID: "disabled-reply", Version: 1, Action: "processing", Body: "Disabled email", EmailReply: new(true)})
	require.NoError(t, err)
	cfg.EmailEnabled = true
	require.NoError(t, s.SaveConfig(cfg))
	require.NoError(t, s.Deliver(t.Context()))
	require.Zero(t, mail.calls)

	image, _ := samples(t)
	reply := app.Command{RequestID: "reply-with-image", Version: 2, Action: "resolved", Body: "See the screenshot", EmailReply: new(true)}
	_, err = s.ExecuteWithImages(staff, id, "messages", func() (app.Command, [][]byte, error) {
		return reply, [][]byte{image}, nil
	})
	require.NoError(t, err)
	require.NoError(t, s.Deliver(t.Context()))
	require.Equal(t, 1, mail.calls)
	require.Equal(t, "member@example.test", mail.to)
	require.Contains(t, mail.body, "/me/tickets?ticket_no="+created.TicketNo)
	require.Contains(t, mail.body, reply.Body)
	require.NotContains(t, mail.body, "Disabled email")
	require.NotContains(t, mail.body, "/attachments/")
	require.NotContains(t, mail.body, "data:image/")
}

func prepareGuestClaim(t *testing.T, db *gorm.DB) *orderstore.Store {
	t.Helper()
	verified := time.Now().UTC()
	require.NoError(t, db.AutoMigrate(&user.User{}))
	require.NoError(t, db.Create(&user.User{ID: 9, Email: guest("GUEST-1").Email, EmailVerifiedAt: &verified}).Error)
	require.NoError(t, db.Model(&order.Order{}).Where("id = ? OR parent_id = ?", 1, 1).
		UpdateColumns(map[string]any{"status": constants.OrderStatusPaid, "paid_at": verified}).Error)
	return orderstore.New(db, "test-order-secret").WithGuestTicketClaim(ticketstore.ClaimGuestOrder)
}

func claimFirstOrder(store *orderstore.Store) error {
	buyer := guest("GUEST-1")
	return store.ClaimGuestOrder(buyer.OrderNo, buyer.Email, buyer.Password, buyer.Email, 9, ordercontract.TenantScope{})
}

func TestGuestClaimPreservesTicketAndReadScope(t *testing.T) {
	db, m, mail := setup(t)
	orders := prepareGuestClaim(t, db)
	s := m.Service
	enable(t, s)
	buyer := guest("GUEST-CHILD")
	cmd := createCommand()
	cmd.TargetType, cmd.TargetID, cmd.Category = "item", 33, "direct"
	result, err := s.Execute(buyer, app.Ref{}, "create", cmd)
	require.NoError(t, err)
	ref := app.Ref{No: result.TicketNo}
	other, err := s.Execute(guest("GUEST-2"), app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	staff := app.Actor{AdminID: 1}
	var ticketRow d.Ticket
	require.NoError(t, db.Where("ticket_no = ?", ref.No).First(&ticketRow).Error)
	staffRef := app.Ref{ID: ticketRow.ID}
	for _, op := range []struct {
		name string
		cmd  app.Command
	}{
		{"claim", app.Command{RequestID: "staff-claim", Version: 1}},
		{"notes", app.Command{RequestID: "staff-note", Version: 2, Body: "private note"}},
		{"messages", app.Command{RequestID: "staff-message", Version: 3, Action: "waiting_customer", Body: "Checking payment"}},
	} {
		_, err = s.Execute(staff, staffRef, op.name, op.cmd)
		require.NoError(t, err)
	}
	require.NoError(t, s.MarkRead(buyer, ref, 2))
	rollback := errors.New("abort claim")
	orders.WithGuestTicketClaim(func(tx *gorm.DB, orderID, userID uint) error {
		if err := ticketstore.ClaimGuestOrder(tx, orderID, userID); err != nil {
			return err
		}
		return rollback
	})
	require.ErrorIs(t, claimFirstOrder(orders), rollback)
	original, err := s.Detail(t.Context(), buyer, ref)
	require.NoError(t, err)
	require.False(t, original.Ticket.Unread)
	require.NoError(t, claimFirstOrder(orders.WithGuestTicketClaim(ticketstore.ClaimGuestOrder)))
	require.NoError(t, s.Deliver(t.Context()))
	require.Equal(t, 1, mail.calls)
	require.Contains(t, mail.body, "/me/tickets?ticket_no="+ref.No)
	require.NotContains(t, mail.body, "/guest/orders")
	member := app.Actor{UserID: 9}
	detail, err := s.Detail(t.Context(), member, ref)
	require.NoError(t, err)
	require.Equal(t, original.Messages, detail.Messages)
	require.False(t, detail.Ticket.Unread)
	require.Nil(t, detail.StaffDetail)
	require.Equal(t, "GUEST-1", detail.Order.No)
	for _, a := range []app.Actor{buyer, guest("GUEST-1"), {UserID: 8}} {
		_, err = s.Detail(t.Context(), a, ref)
		require.ErrorIs(t, err, app.ErrMissing)
	}
	_, err = s.Detail(t.Context(), member, app.Ref{No: other.TicketNo})
	require.ErrorIs(t, err, app.ErrMissing)
	_, err = s.Detail(t.Context(), guest("GUEST-2"), app.Ref{No: other.TicketNo})
	require.NoError(t, err)
	info, err := s.Detail(t.Context(), staff, staffRef)
	require.NoError(t, err)
	require.Len(t, info.Notes, 1)
	require.Zero(t, info.Messages[0].ActorID)
	require.Equal(t, member.UserID, info.Ticket.UserID)
	require.ErrorIs(t, s.Store.MarkRead(info.Ticket.ID, d.RoleUser, 0, 2), contract.ErrConflict)
	seq, err := s.Store.ReadSeq(info.Ticket.ID, d.RoleUser, 0)
	require.NoError(t, err)
	require.Zero(t, seq)
	_, err = s.Execute(member, ref, "messages", app.Command{Version: detail.Ticket.Version, RequestID: "member-reply", Body: "Payment completed"})
	require.NoError(t, err)
}

func TestGuestCreateLosesRaceToClaim(t *testing.T) {
	db, m, _ := setup(t)
	orders := prepareGuestClaim(t, db)
	s := m.Service
	enable(t, s)
	// Inject a successful claim between password verification and the writer.
	resolve := s.Order
	s.Order = func(a app.Actor) (*app.Order, error) {
		o, err := resolve(a)
		require.NoError(t, err)
		require.NotNil(t, o)
		require.NoError(t, claimFirstOrder(orders))
		return o, nil
	}
	_, err := s.Execute(guest("GUEST-1"), app.Ref{}, "create", createCommand())
	require.ErrorIs(t, err, contract.ErrConflict)
	var total int64
	require.NoError(t, db.Model(&d.Ticket{}).Count(&total).Error)
	require.Zero(t, total)
}

func TestAccessTargetAndContent(t *testing.T) {
	_, m, _ := setup(t)
	s := m.Service
	cfg := enable(t, s)
	cfg.Gray = true
	cfg.OrderNos = []string{"MEMBER-1"}
	require.NoError(t, s.SaveConfig(cfg))
	require.NotContains(t, s.PublicConfig(), "order_nos")
	cmd := createCommand()
	_, err := s.Execute(guest("GUEST-1"), app.Ref{}, "create", cmd)
	require.ErrorIs(t, err, app.ErrMissing)
	cfg.UserIDs = []uint{9}
	require.NoError(t, s.SaveConfig(cfg))
	for _, a := range []app.Actor{{UserID: 9, OrderNo: "STATION"}, {UserID: 8, OrderNo: "MEMBER-1"}, {UserID: 9, OrderNo: "GUEST-1"}} {
		_, err = s.Execute(a, app.Ref{}, "create", cmd)
		require.ErrorIs(t, err, app.ErrMissing)
	}
	a := app.Actor{UserID: 9, OrderNo: "MEMBER-1"}
	cmd.TargetType, cmd.TargetID = "item", 33
	_, err = s.Execute(a, app.Ref{}, "create", cmd)
	require.ErrorIs(t, err, app.ErrInvalid)
	for _, body := range []string{`{"accessToken":"placeholder"}`, "password: example", "验证码 000000", "4111 1111 1111 1111"} {
		cmd = createCommand()
		cmd.Body = body
		_, err = s.Execute(a, app.Ref{}, "create", cmd)
		require.ErrorIs(t, err, app.ErrSensitive)
	}
	got, err := s.Execute(a, app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	a.OrderNo = ""
	detail, err := s.Detail(t.Context(), a, app.Ref{No: got.TicketNo})
	require.NoError(t, err)
	require.Equal(t, "MEMBER-1", detail.Ticket.OrderNo)
	_, err = s.Detail(t.Context(), app.Actor{UserID: 8}, app.Ref{No: got.TicketNo})
	require.ErrorIs(t, err, app.ErrMissing)
}

func TestGuestEndpointRequiresHeaderEveryTime(t *testing.T) {
	_, m, _ := setup(t)
	enable(t, m.Service)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	g := router.Group("/guest")
	tickethttp.RegisterGuestRoutes(g, g, m.Handler)
	call := func(method, path, body string, authorized bool) response {
		req := httptest.NewRequest(method, "/guest/orders/GUEST-1/tickets"+path, strings.NewReader(body))
		if authorized {
			req.Header.Set("Authorization", "Guest "+base64.RawURLEncoding.EncodeToString([]byte("Test@Example.Test\nguest-test")))
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var out response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		return out
	}
	require.NotZero(t, call(http.MethodGet, "?email=test@example.test&order_password=guest-test", "", false).Code)
	body, _ := json.Marshal(createCommand())
	created := call(http.MethodPost, "", string(body), true)
	require.Zero(t, created.Code)
	require.NotEmpty(t, created.Data.TicketNo)
	path := "/" + created.Data.TicketNo
	require.Zero(t, call(http.MethodGet, path, "", true).Code)
	for _, suffix := range []string{"", "/messages", "/close", "/read"} {
		method := http.MethodPost
		if suffix == "" {
			method = http.MethodGet
		}
		require.NotZero(t, call(method, path+suffix, "{}", false).Code)
	}
}

type response struct {
	Code int        `json:"status_code"`
	Data app.Result `json:"data"`
}

func TestRecoveryAndAutoClosure(t *testing.T) {
	db, m, mail := setup(t)
	s := m.Service
	cfg := enable(t, s)
	ctx := t.Context()
	buyer := guest("GUEST-1")
	staff := app.Actor{AdminID: 1}
	result, err := s.Execute(buyer, app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	ref := app.Ref{No: result.TicketNo}
	id := app.Ref{ID: 1}
	_, err = s.Execute(staff, id, "claim", app.Command{Version: 1, RequestID: "take-case"})
	require.NoError(t, err)
	require.NoError(t, db.Model(&admin.Admin{}).Where("id = ?", 1).Update("deleted_at", time.Now()).Error)
	require.NoError(t, s.Maintain(ctx))
	detail, err := s.Detail(ctx, buyer, ref)
	require.NoError(t, err)
	require.Equal(t, "pending", detail.Ticket.Status)
	staff.AdminID = 2
	_, err = s.Execute(staff, id, "messages", app.Command{Version: 3, Action: "resolved", Body: "Test solution", RequestID: "resolve-case"})
	require.NoError(t, err)
	cfg.Mode = "off"
	require.NoError(t, s.SaveConfig(cfg))
	require.NoError(t, m.Tick(ctx))
	require.Zero(t, mail.calls)
	_, err = s.Detail(ctx, buyer, ref)
	require.ErrorIs(t, err, app.ErrUnavailable)
	_, err = s.Execute(staff, id, "close", app.Command{Version: 4, Reason: "done", RequestID: "staff-close"})
	require.ErrorIs(t, err, app.ErrUnavailable)
	cfg.Mode = "open"
	require.NoError(t, s.SaveConfig(cfg))
	mail.fail = true
	for range 5 {
		require.NoError(t, db.Model(&d.Outbox{}).Where("ticket_id = ?", 1).Update("next_attempt_at", time.Now().UTC().Add(-time.Minute)).Error)
		require.NoError(t, s.Deliver(ctx))
	}
	detail, err = s.Detail(ctx, staff, id)
	require.NoError(t, err)
	require.Equal(t, int64(1), detail.Failed)
	require.NoError(t, s.Retry(staff, id))
	mail.fail = false
	require.NoError(t, m.Tick(ctx))
	require.Equal(t, 6, mail.calls)
	detail, err = s.Detail(ctx, staff, id)
	require.NoError(t, err)
	require.Zero(t, detail.Failed)
	require.Equal(t, "resolved", detail.Ticket.Status)
	require.NoError(t, db.Model(&d.Ticket{}).Where("id = ?", 1).Update("close_due_at", time.Now().UTC().Add(-time.Minute)).Error)
	require.NoError(t, s.Maintain(ctx))
	detail, err = s.Detail(ctx, buyer, ref)
	require.NoError(t, err)
	require.Equal(t, "timeout", detail.Ticket.CloseReason)
	cmd := createCommand()
	cmd.RequestID = "related-case"
	cmd.Related = result.TicketNo
	next, err := s.Execute(buyer, app.Ref{}, "create", cmd)
	require.NoError(t, err)
	require.NotEqual(t, result.TicketNo, next.TicketNo)
}
