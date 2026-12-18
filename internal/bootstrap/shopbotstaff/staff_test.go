package shopbotstaff

import (
	"testing"
	"time"

	"github.com/dujiao-next/internal/authz"
	ticketwiring "github.com/dujiao-next/internal/bootstrap/ticket"
	fulfillment "github.com/dujiao-next/internal/modules/fulfillment/domain"
	admin "github.com/dujiao-next/internal/modules/identity/admin/domain"
	adminstore "github.com/dujiao-next/internal/modules/identity/admin/infrastructure/gormstore"
	order "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	settingsstore "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	ticket "github.com/dujiao-next/internal/modules/ticket/application"
	d "github.com/dujiao-next/internal/modules/ticket/domain"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type fixture struct {
	db          *gorm.DB
	rbac        *authz.Service
	bot         contract.Staff
	tickets     *ticket.Service
	staff, root contract.StaffIdentity
	id          uint
}

func setup(t *testing.T) fixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sql, err := db.DB()
	require.NoError(t, err)
	sql.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sql.Close() })
	require.NoError(t, db.AutoMigrate(&admin.Admin{}, &settingsstore.SettingRecord{},
		&d.OperatorAlert{}, &d.Attachment{}, &d.Ticket{}, &d.Active{}, &d.Event{}, &d.Message{}, &d.Note{}, &d.Read{}, &d.Request{}, &d.Outbox{},
		&order.Order{}, &order.OrderItem{}, &fulfillment.Fulfillment{}))
	rbac, err := authz.NewService(db)
	require.NoError(t, err)
	admins := adminstore.New(db)
	require.NoError(t, admins.Create(&admin.Admin{ID: 1, Username: "root", IsSuper: true}))
	require.NoError(t, admins.Create(&admin.Admin{ID: 2, Username: "helper", TokenVersion: 3}))
	require.NoError(t, admins.Create(&admin.Admin{ID: 3, Username: "not-support"}))
	for _, path := range []string{listPath, ticketPath, messagePath} {
		require.NoError(t, rbac.GrantRolePolicy("test_support", path, "GET"))
	}
	require.NoError(t, rbac.SetAdminRoles(2, []string{"test_support"}))
	service := ticketwiring.New(ticketwiring.Dependencies{
		DB: db, Admins: admins, Settings: settingsstore.New(db), Authz: rbac, Orders: orderstore.New(db, "test-key"),
	}).Service
	cfg, err := service.Config()
	require.NoError(t, err)
	cfg.Mode = "open"
	cfg.AttachmentsEnabled = true
	cfg.Businesses.Consult = true
	cfg.QuickReplies = []ticket.QuickReply{{Title: "Support", Body: "How can we help?"}}
	require.NoError(t, service.SaveConfig(cfg))
	created, err := service.Execute(ticket.Actor{UserID: 12456}, ticket.Ref{}, "create", ticket.Command{
		Business: "consult", Category: "account", RequestID: "fixture-create", Body: "Please contact customer@example.test or +1234567890",
	})
	require.NoError(t, err)
	var row d.Ticket
	require.NoError(t, db.Where("ticket_no = ?", created.TicketNo).First(&row).Error)
	bot := New(Dependencies{Admins: admins, Authz: rbac, Tickets: service})
	root, err := bot.Identity(1)
	require.NoError(t, err)
	helper, err := bot.Identity(2)
	require.NoError(t, err)
	return fixture{db: db, rbac: rbac, bot: bot, tickets: service, root: root, staff: helper, id: row.ID}
}

func TestPrivateMessageProjection(t *testing.T) {
	for _, raw := range []string{
		"customer@example.test", "+1 (555) 010-1234", "https://shop.example.test/claim?code=private",
		"pass\u200bword: private", "12345:fake-do-not-send-credential",
	} {
		require.Equal(t, "***", safe(raw))
	}
	require.Equal(t, "Please check my payment.", safe("Please check my payment."))
}

func TestLivePermissionsAndAccountVersion(t *testing.T) {
	f := setup(t)
	require.Equal(t, uint64(3), f.staff.Version)
	_, err := f.bot.Identity(3)
	require.ErrorIs(t, err, contract.ErrDenied)
	_, err = f.bot.Identity(0)
	require.ErrorIs(t, err, contract.ErrDenied)
	detail, err := f.bot.Ticket(t.Context(), f.staff, f.id)
	require.NoError(t, err)
	require.True(t, detail.CanHistory)
	require.False(t, detail.CanReply)
	require.False(t, detail.CanClaim)
	require.False(t, detail.CanOrder)
	require.NotContains(t, detail.Preview, "customer")
	require.NotContains(t, detail.Preview, "1234567890")
	require.NotContains(t, detail.Customer, "12456")
	require.NotEmpty(t, detail.Customer)
	_, err = f.bot.Templates(f.staff)
	require.ErrorIs(t, err, contract.ErrDenied)
	_, err = f.bot.Agents(f.staff)
	require.ErrorIs(t, err, contract.ErrDenied)
	action := contract.StaffAction{Action: "claim", TicketID: f.id, Version: 1, RequestID: "claim-request"}
	require.ErrorIs(t, f.bot.Execute(f.staff, action), contract.ErrDenied)
	require.NoError(t, f.rbac.GrantRolePolicy("test_support", claimPath, "POST"))
	require.NoError(t, f.bot.Execute(f.staff, action))
	require.NoError(t, f.rbac.RevokeRolePolicy("test_support", messagePath, "GET"))
	_, err = f.bot.History(f.staff, f.id, 0)
	require.ErrorIs(t, err, contract.ErrDenied)
	detail, err = f.bot.Ticket(t.Context(), f.staff, f.id)
	require.NoError(t, err)
	require.Empty(t, detail.Preview)
	require.NoError(t, f.rbac.SetAdminRoles(2, nil))
	_, err = f.bot.Queue(f.staff, "all", 1)
	require.ErrorIs(t, err, contract.ErrDenied)
	require.NoError(t, f.db.Model(&admin.Admin{}).Where("id = ?", 1).Update("token_version", 1).Error)
	_, err = f.bot.Ticket(t.Context(), f.root, f.id)
	require.ErrorIs(t, err, contract.ErrDenied)
	fresh, err := f.bot.Identity(1)
	require.NoError(t, err)
	require.NoError(t, adminstore.New(f.db).Delete(1))
	_, err = f.bot.Ticket(t.Context(), fresh, f.id)
	require.ErrorIs(t, err, contract.ErrDenied)
}

func TestLifecycleUsesExistingOwnershipAndOptimisticVersion(t *testing.T) {
	f := setup(t)
	for _, path := range []string{claimPath, assignPath, messagePath} {
		require.NoError(t, f.rbac.GrantRolePolicy("test_support", path, "POST"))
	}
	agents, err := f.bot.Agents(f.staff)
	require.NoError(t, err)
	require.Equal(t, []contract.StaffIdentity{f.root}, agents)
	templates, err := f.bot.Templates(f.staff)
	require.NoError(t, err)
	require.Equal(t, []contract.StaffTemplate{{Title: "Support", Body: "How can we help?"}}, templates)
	claim := contract.StaffAction{Action: "claim", TicketID: f.id, Version: 1, RequestID: "claim-request"}
	require.NoError(t, f.bot.Execute(f.staff, claim))
	require.NoError(t, f.bot.Execute(f.staff, claim))
	require.ErrorIs(t, f.bot.Execute(f.root, claim), contract.ErrTicketChanged)
	queue, err := f.bot.Queue(f.staff, "mine", 1)
	require.NoError(t, err)
	require.EqualValues(t, 1, queue.Mine)
	require.EqualValues(t, 1, queue.Total)
	require.False(t, queue.CanStats)
	reply := contract.StaffAction{Action: "processing", TicketID: f.id, Version: 2, RequestID: "process-request", Body: "We are checking"}
	require.ErrorIs(t, f.bot.Execute(f.root, reply), contract.ErrTaken)
	require.NoError(t, f.bot.Execute(f.staff, reply))
	require.NoError(t, f.bot.Execute(f.staff, reply))
	assign := contract.StaffAction{Action: "assign", TicketID: f.id, Version: 3, RequestID: "transfer-request", Body: "Hand over", AssigneeID: 3}
	require.ErrorIs(t, f.bot.Execute(f.staff, assign), contract.ErrDenied)
	assign.AssigneeID = 1
	require.NoError(t, f.bot.Execute(f.staff, assign))
	wait := contract.StaffAction{Action: "waiting_customer", TicketID: f.id, Version: 4, RequestID: "waiting-request", Body: "Please share what happened."}
	require.ErrorIs(t, f.bot.Execute(f.staff, wait), contract.ErrTaken)
	require.NoError(t, f.bot.Execute(f.root, wait))
	resolve := contract.StaffAction{Action: "resolved", TicketID: f.id, Version: 5, RequestID: "resolve-request", Body: "password: unsafe"}
	require.ErrorIs(t, f.bot.Execute(f.root, resolve), contract.ErrSensitive)
	resolve.Body = "All done."
	require.NoError(t, f.bot.Execute(f.root, resolve))
	customer, err := f.tickets.Detail(t.Context(), ticket.Actor{UserID: 12456}, ticket.Ref{No: queue.Items[0].Number})
	require.NoError(t, err)
	require.Equal(t, d.StatusResolved, customer.Ticket.Status)
	require.Len(t, customer.Messages, 4)
	require.Equal(t, "All done.", customer.Messages[3].Body)
	require.ErrorIs(t, f.bot.Execute(f.root, contract.StaffAction{TicketID: f.id, Action: "close", Version: 6, RequestID: "unsupported"}), contract.ErrInvalidInput)
}

func TestHistoryPaginationAndAttachmentIsolation(t *testing.T) {
	f := setup(t)
	for i := uint(2); i < 8; i++ {
		require.NoError(t, f.db.Create(&d.Message{TicketID: f.id, Seq: i, Role: d.RoleUser, Body: "Follow-up"}).Error)
	}
	require.NoError(t, f.db.Model(&d.Ticket{}).Where("id = ?", f.id).Update("last_seq", 7).Error)
	require.NoError(t, f.db.Create(&d.Note{ID: 30, TicketID: f.id, Body: "Internal staff note"}).Error)
	for _, img := range []*d.Attachment{
		{AttachmentInfo: d.AttachmentInfo{ID: 20, MIME: "image/png"}, TicketID: f.id, MessageSeq: 7, Data: []byte("image")},
		{AttachmentInfo: d.AttachmentInfo{ID: 21, MIME: "image/png"}, TicketID: f.id, NoteID: 30, Data: []byte("private image")},
	} {
		require.NoError(t, f.db.Create(img).Error)
	}
	history, err := f.bot.History(f.staff, f.id, 0)
	require.NoError(t, err)
	require.Len(t, history.Lines, 5)
	require.Empty(t, history.Lines[4].Images)
	require.Equal(t, uint(3), history.Before)
	older, err := f.bot.History(f.staff, f.id, history.Before)
	require.NoError(t, err)
	require.Len(t, older.Lines, 2)
	require.Zero(t, older.Before)
	require.NotContains(t, older.Lines[0].Body, "customer@example.test")
	_, _, err = f.bot.Attachment(f.staff, f.id, 20)
	require.ErrorIs(t, err, contract.ErrDenied)
	require.NoError(t, f.rbac.GrantRolePolicy("test_support", imagePath, "GET"))
	history, err = f.bot.History(f.staff, f.id, 0)
	require.NoError(t, err)
	require.Equal(t, []uint{20}, history.Lines[4].Images)
	img, mime, err := f.bot.Attachment(f.staff, f.id, 20)
	require.NoError(t, err)
	require.Equal(t, "image/png", mime)
	require.Equal(t, []byte("image"), img)
	for _, id := range []uint{f.id, f.id + 1} {
		b, _, err := f.bot.Attachment(f.root, id, 21)
		require.ErrorIs(t, err, contract.ErrUnavailable)
		require.Empty(t, b)
	}
	cfg, err := f.tickets.Config()
	require.NoError(t, err)
	cfg.AttachmentsEnabled = false
	require.NoError(t, f.tickets.SaveConfig(cfg))
	_, _, err = f.bot.Attachment(f.root, f.id, 20)
	require.ErrorIs(t, err, contract.ErrUnavailable)
}

func TestScopedOrderSummaryRequiresOrderPermission(t *testing.T) {
	f := setup(t)
	require.NoError(t, f.db.Create(&order.Order{ID: 7, OrderNo: "DJ7", UserID: 12456, Currency: "CNY", Status: "paid"}).Error)
	require.NoError(t, f.db.Model(&d.Ticket{}).Where("id = ?", f.id).Updates(map[string]any{
		"order_id": 7, "order_no": "DJ7", "business": "order", "target_id": 7, "target_type": "order",
	}).Error)
	_, err := f.bot.Order(t.Context(), f.staff, f.id)
	require.ErrorIs(t, err, contract.ErrDenied)
	row, err := f.bot.Ticket(t.Context(), f.staff, f.id)
	require.NoError(t, err)
	require.False(t, row.CanOrder)
	require.Empty(t, row.Amount)
	require.Empty(t, row.OrderNumber)
	require.NoError(t, f.rbac.GrantRolePolicy("test_support", orderPath, "GET"))
	row, err = f.bot.Ticket(t.Context(), f.staff, f.id)
	require.NoError(t, err)
	require.True(t, row.CanOrder)
	orderView, err := f.bot.Order(t.Context(), f.staff, f.id)
	require.NoError(t, err)
	require.Equal(t, "DJ7", orderView.Number)
	require.Equal(t, "paid", orderView.Status)
	require.NoError(t, f.db.Model(&order.Order{}).Where("id = ?", 7).Update("reseller_id", 1).Error)
	_, err = f.bot.Order(t.Context(), f.staff, f.id)
	require.ErrorIs(t, err, contract.ErrUnavailable)
}

func TestResolvedTodayUsesSupportLocalDayAndResolutionTime(t *testing.T) {
	f := setup(t)
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	n := time.Now().In(loc)
	day := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, loc)
	yesterday := day.Add(-time.Hour).UTC()
	yesterdayEnd := day.Add(-time.Second).UTC()
	start := day.UTC()
	beforeEnd := day.AddDate(0, 0, 1).Add(-time.Second).UTC()
	end := day.AddDate(0, 0, 1).UTC()
	rows := []d.Ticket{
		{Site: "main", TicketNo: "old", Status: d.StatusResolved, ResolvedAt: &yesterdayEnd},
		{Site: "main", TicketNo: "start", Status: d.StatusResolved, ResolvedAt: &start, CreatedAt: yesterday},
		{Site: "main", TicketNo: "last", Status: d.StatusClosed, ResolvedAt: &beforeEnd},
		{Site: "main", TicketNo: "new", Status: d.StatusResolved, ResolvedAt: &end},
		{Site: "other", TicketNo: "reseller", Status: d.StatusResolved, ResolvedAt: &start},
		{Site: "main", TicketNo: "closed", Status: d.StatusClosed},
	}
	require.NoError(t, f.db.Create(&rows).Error)
	q, err := f.bot.Queue(f.root, "all", 1)
	require.NoError(t, err)
	require.True(t, q.CanStats)
	require.EqualValues(t, 2, q.ResolvedToday)
	require.EqualValues(t, 6, q.Total)
	require.Len(t, q.Items, pageSize)
	q, err = f.bot.Queue(f.root, "all", 2)
	require.NoError(t, err)
	require.Len(t, q.Items, 1)
}
