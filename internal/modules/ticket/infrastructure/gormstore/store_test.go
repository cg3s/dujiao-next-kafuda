package gormstore

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
	"github.com/glebarez/sqlite"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func testStore(t *testing.T, dsn string) *Store {
	t.Helper()
	var dialect gorm.Dialector = sqlite.Open(":memory:")
	if dsn != "" {
		config, err := pgx.ParseConfig(dsn)
		if err != nil {
			t.Fatal("invalid test PostgreSQL DSN")
		}
		admin := stdlib.OpenDB(*config)
		t.Cleanup(func() { _ = admin.Close() })
		schema := pgx.Identifier{fmt.Sprintf("ticket_test_%d", time.Now().UnixNano())}
		_, err = admin.ExecContext(t.Context(), "CREATE SCHEMA "+schema.Sanitize())
		must(t, err)
		t.Cleanup(func() {
			if _, err := admin.Exec("DROP SCHEMA " + schema.Sanitize() + " CASCADE"); err != nil {
				t.Error(err)
			}
		})
		config = config.Copy()
		config.RuntimeParams["search_path"] = schema[0]
		conn := stdlib.OpenDB(*config)
		t.Cleanup(func() { _ = conn.Close() })
		dialect = postgres.New(postgres.Config{Conn: conn})
	}
	db, err := gorm.Open(dialect, &gorm.Config{NowFunc: func() time.Time { return time.Now().UTC() }})
	must(t, err)
	if dsn == "" {
		conn, err := db.DB()
		must(t, err)
		conn.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = conn.Close() })
	}
	for range 2 {
		must(t, db.AutoMigrate(&domain.Attachment{}, &domain.Ticket{}, &domain.Active{}, &domain.Message{}, &domain.Note{},
			&domain.Event{}, &domain.Read{}, &domain.Request{}, &domain.Outbox{}, &domain.OperatorAlert{}))
	}
	must(t, db.Exec("CREATE TABLE orders (id INTEGER PRIMARY KEY, order_no TEXT, user_id INTEGER, parent_id INTEGER, reseller_id INTEGER, deleted_at TIMESTAMP, guest_claimed_at TIMESTAMP)").Error)
	must(t, db.Exec("INSERT INTO orders (id, order_no, user_id) VALUES (3, 'DJ3', 0), (20, 'DJ20', 0)").Error)
	return New(db)
}

func testTicket(orderID, userID uint) domain.Ticket {
	now := time.Now().UTC().Truncate(time.Second)
	return domain.Ticket{
		Site: "main", TicketNo: fmt.Sprintf("TK%d", orderID), OrderID: orderID, OrderNo: fmt.Sprintf("DJ%d", orderID),
		TargetType: "order", TargetID: orderID, Category: "payment", UserID: userID,
		Priority: "normal", Status: domain.StatusPending, LastMessageAt: now, WaitingSince: &now, CreatedAt: now,
		LastSeq: 1, LastUserSeq: 1, PublicVersion: 1,
	}
}

func TestTicketStore(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			dsn := ""
			if driver == "postgres" {
				dsn = strings.TrimSpace(os.Getenv("TEST_POSTGRES_DSN"))
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not set")
				}
			}
			s := testStore(t, dsn)
			t.Run("scope_and_queue", func(t *testing.T) { checkScope(t, s) })
			t.Run("atomic_creation_and_assignment", func(t *testing.T) { checkWrites(t, s) })
			t.Run("private_notes_and_history", func(t *testing.T) { checkHistory(t, s) })
			t.Run("private_attachments", func(t *testing.T) { checkAttachments(t, s) })
			t.Run("notification_lease", func(t *testing.T) { checkOutbox(t, s) })
			t.Run("overdue_and_activity", func(t *testing.T) { checkOperations(t, s) })
			t.Run("legacy_order_upgrade", func(t *testing.T) { checkLegacyOrderUpgrade(t, s) })
		})
	}
}

// Recreate the pre-service-center schema inside the disposable test database.
func checkLegacyOrderUpgrade(t *testing.T, s *Store) {
	tx := s.db.Begin()
	must(t, tx.Error)
	defer tx.Rollback()
	row := testTicket(84376, 1008)
	must(t, tx.Create(&row).Error)
	must(t, tx.Migrator().DropIndex(&domain.Ticket{}, "idx_st_business"))
	must(t, tx.Exec("ALTER TABLE support_tickets DROP COLUMN reference_no").Error)
	must(t, tx.Exec("ALTER TABLE support_tickets DROP COLUMN business").Error)
	for range 2 {
		must(t, tx.AutoMigrate(&domain.Ticket{}))
	}
	got, err := New(tx).ByNo(contract.Scope{Site: row.Site, UserID: row.UserID}, row.TicketNo)
	must(t, err)
	if got == nil || got.Business != "order" || got.ReferenceNo != "" || got.OrderNo != row.OrderNo || got.TargetID != row.TargetID {
		t.Fatalf("legacy order was not preserved: %+v", got)
	}
}

func checkScope(t *testing.T, s *Store) {
	a, b, c, d, e := testTicket(1, 11), testTicket(2, 11), testTicket(3, 0), testTicket(4, 11), testTicket(5, 12)
	a.LastSeq, a.LastStaffSeq, a.AssigneeID, a.Status = 2, 2, 7, domain.StatusProcessing
	b.Priority = "urgent"
	c.LastSeq, c.LastStaffSeq = 2, 2
	d.Site = "different"
	e.Status, e.AssigneeID = domain.StatusProcessing, 8
	for _, row := range []*domain.Ticket{&a, &b, &c, &d, &e} {
		must(t, s.CreateTicket(row))
	}
	user := contract.Scope{Site: "main", UserID: 11}
	guest := contract.Scope{Site: "main", OrderID: 3}
	admin := contract.Scope{Site: "main", AdminID: 7}
	if _, err := s.List(contract.Filter{Scope: contract.Scope{Site: "main"}}); !errors.Is(err, contract.ErrScope) {
		t.Fatalf("unverified guest accepted: %v", err)
	}
	for _, tc := range []struct {
		scope contract.Scope
		no    string
	}{
		{user, c.TicketNo}, {user, d.TicketNo}, {user, e.TicketNo}, {guest, a.TicketNo}, {admin, d.TicketNo},
		{contract.Scope{Site: "main", UserID: 11, OrderNos: []string{}}, a.TicketNo},
	} {
		ticket, err := s.ByNo(tc.scope, tc.no)
		must(t, err)
		if ticket != nil {
			t.Fatal("scope violation")
		}
	}
	p, err := s.List(contract.Filter{Scope: user, Status: "active", PageSize: 1})
	must(t, err)
	if p.Total != 2 || len(p.Items) != 1 || p.Unread != 1 {
		t.Fatalf("member page: %+v", p)
	}
	gray := user
	gray.OrderNos = []string{"DJ2"}
	p, err = s.List(contract.Filter{Scope: gray})
	must(t, err)
	if p.Total != 1 || p.Items[0].ID != b.ID || p.Unread != 0 {
		t.Fatalf("restricted page: %+v", p)
	}
	p, err = s.List(contract.Filter{Scope: guest})
	must(t, err)
	if p.Total != 1 || p.Unread != 1 || p.Items[0].ID != c.ID {
		t.Fatalf("guest page: %+v", p)
	}
	must(t, s.MarkRead(c.ID, domain.RoleUser, 0, 2))
	must(t, s.MarkRead(c.ID, domain.RoleUser, 0, 1))
	read, err := s.ByNo(guest, c.TicketNo)
	must(t, err)
	if read == nil || read.ReadSeq != 2 {
		t.Fatal("guest read position regressed")
	}
	must(t, s.MarkRead(a.ID, domain.RoleUser, 11, 2))
	must(t, s.MarkRead(a.ID, domain.RoleStaff, 7, 1))
	p, err = s.List(contract.Filter{Scope: admin, Queue: "mine"})
	must(t, err)
	if p.Total != 1 || p.Unread != 3 || p.Counts["mine"] != 1 || p.Counts["all"] != 4 || p.Counts["pending"] != 2 ||
		len(p.Items) != 1 || p.Items[0].ID != a.ID || p.Items[0].ReadSeq != 1 {
		t.Fatalf("staff page: %+v", p)
	}
	p, err = s.List(contract.Filter{Scope: admin, Queue: "pending"})
	must(t, err)
	if p.Total != 2 || p.Items[0].ID != b.ID {
		t.Fatalf("priority order: %+v", p)
	}
	before := a.CreatedAt.Add(-time.Second)
	after := a.CreatedAt.Add(time.Second)
	p, err = s.List(contract.Filter{Scope: admin, Category: "payment", AssigneeID: 7, OrderNo: a.OrderNo, TicketNo: a.TicketNo, Priority: "normal", From: &before, To: &after})
	must(t, err)
	if p.Total != 1 || p.Items[0].ID != a.ID {
		t.Fatalf("filters: %+v", p)
	}
	rows, err := s.Unowned("main", []uint{7}, 20)
	must(t, err)
	if len(rows) != 1 || rows[0].ID != e.ID {
		t.Fatalf("unavailable staff: %+v", rows)
	}
	if err := ClaimGuestOrder(s.db, c.OrderID, user.UserID); !errors.Is(err, gorm.ErrInvalidTransaction) {
		t.Fatalf("claim outside order transaction: %v", err)
	}
	must(t, s.db.Transaction(func(tx *gorm.DB) error {
		if err := ClaimGuestOrder(tx, c.OrderID, user.UserID); !errors.Is(err, contract.ErrConflict) {
			return fmt.Errorf("unclaimed parent: %v", err)
		}
		if err := tx.Table("orders").Where("id = ?", c.OrderID).
			UpdateColumns(map[string]any{"user_id": user.UserID, "guest_claimed_at": time.Now().UTC()}).Error; err != nil {
			return err
		}
		if err := ClaimGuestOrder(tx, c.OrderID, 12); !errors.Is(err, contract.ErrConflict) {
			return fmt.Errorf("wrong owner: %v", err)
		}
		return ClaimGuestOrder(tx, c.OrderID, user.UserID)
	}))
	read, err = s.ByNo(user, c.TicketNo)
	must(t, err)
	if read == nil || read.ReadSeq != 2 || read.PublicVersion != c.PublicVersion {
		t.Fatalf("claimed ticket lost public history: %+v", read)
	}
}

func checkWrites(t *testing.T, s *Store) {
	first := testTicket(12, 14)
	must(t, s.WithinTransaction(func(tx contract.Store) error {
		if err := tx.CreateTicket(&first); err != nil {
			return err
		}
		return tx.AddRequest(&domain.Request{Key: "unique", Hash: "original", TicketID: first.ID})
	}))
	must(t, s.WithinTransaction(func(tx contract.Store) error {
		row, err := tx.FindActive(&first)
		if err != nil {
			return err
		}
		if row == nil || row.ID != first.ID {
			return errors.New("missing reservation")
		}
		return nil
	}))
	dup := testTicket(12, 14)
	dup.TicketNo = "TK12-other"
	if err := s.CreateTicket(&dup); !errors.Is(err, contract.ErrActive) {
		t.Fatalf("duplicate: %v", err)
	}
	if row, err := s.ByNo(contract.Scope{Site: "main", UserID: 14}, dup.TicketNo); row != nil || err != nil {
		t.Fatal("duplicate write persisted")
	}
	if err := s.WithinTransaction(func(tx contract.Store) error {
		if err := tx.AddNote(&domain.Note{TicketID: first.ID, ActorID: 4, Body: "rollback"}); err != nil {
			return err
		}
		return tx.AddRequest(&domain.Request{Key: "unique", Hash: "second", TicketID: first.ID})
	}); !errors.Is(err, contract.ErrDuplicate) {
		t.Fatalf("idempotency: %v", err)
	}
	notes, err := s.Notes(first.ID)
	must(t, err)
	if len(notes) != 0 {
		t.Fatal("duplicate request did not roll back")
	}
	request, err := s.Request("unique")
	must(t, err)
	if request == nil || request.Hash != "original" {
		t.Fatal("original request changed")
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	for id := uint(7); id <= 8; id++ {
		go func() {
			r := first
			r.Status, r.AssigneeID = domain.StatusProcessing, id
			<-start
			results <- s.UpdateTicket(&r)
		}()
	}
	close(start)
	a, b := <-results, <-results
	if !(a == nil && errors.Is(b, contract.ErrConflict) || b == nil && errors.Is(a, contract.ErrConflict)) {
		t.Fatalf("claim results: %v %v", a, b)
	}
	winner, err := s.ByID("main", first.ID)
	must(t, err)
	if winner.Version != 2 || winner.AssigneeID == 0 {
		t.Fatalf("assignment: %+v", winner)
	}
	now := time.Now().UTC().Truncate(time.Second)
	winner.Status, winner.CloseDueAt, winner.WaitingSince = domain.StatusResolved, &now, nil
	must(t, s.UpdateTicket(winner))
	utc8 := now.In(time.FixedZone("UTC+8", 8*3600))
	due, err := s.DueTickets("main", utc8.Add(-time.Second), 20)
	must(t, err)
	if len(due) != 0 {
		t.Fatal("premature close")
	}
	due, err = s.DueTickets("main", utc8, 20)
	must(t, err)
	if len(due) != 1 || due[0].WaitingSince != nil {
		t.Fatalf("expected due ticket: %+v", due)
	}
	winner.Status, winner.CloseDueAt = domain.StatusProcessing, nil
	must(t, s.UpdateTicket(winner))
	due[0].Status = domain.StatusClosed
	if err := s.UpdateTicket(&due[0]); !errors.Is(err, contract.ErrConflict) {
		t.Fatal("stale close accepted")
	}
	winner.Status = domain.StatusClosed
	must(t, s.UpdateTicket(winner))
	another := testTicket(12, 14)
	another.TicketNo = dup.TicketNo
	must(t, s.CreateTicket(&another))
}

func checkHistory(t *testing.T, s *Store) {
	row := testTicket(20, 0)
	must(t, s.CreateTicket(&row))
	var buf bytes.Buffer
	trace := logger.New(log.New(&buf, "", 0), logger.Config{LogLevel: logger.Info})
	writer := New(s.db.Session(&gorm.Session{Logger: trace}))
	for seq, role := range []string{domain.RoleUser, domain.RoleStaff, domain.RoleUser} {
		must(t, writer.AddMessage(&domain.Message{TicketID: row.ID, Seq: uint(seq + 1), Role: role, Body: "private message"}))
	}
	must(t, writer.AddNote(&domain.Note{TicketID: row.ID, ActorID: 7, Body: "private note"}))
	must(t, writer.AddEvent(&domain.Event{TicketID: row.ID, ActorID: 7, Action: "claim", From: "pending", To: "processing", Reason: "private reason"}))
	if buf.Len() == 0 || strings.Contains(buf.String(), "private") {
		t.Fatal("expected SQL traces without private values")
	}
	msgs, err := s.Messages(row.ID, 0, 2)
	must(t, err)
	if len(msgs) != 2 || msgs[0].Seq != 2 || msgs[1].Seq != 3 {
		t.Fatalf("history order: %+v", msgs)
	}
	msgs, err = s.Messages(row.ID, msgs[0].Seq, 2)
	must(t, err)
	if len(msgs) != 1 || msgs[0].Seq != 1 {
		t.Fatalf("history before: %+v", msgs)
	}
	events, err := s.Events(row.ID)
	must(t, err)
	if len(events) != 1 || events[0].To != "processing" {
		t.Fatal("event missing")
	}
	n, err := s.CountRecentUserMessages("main", row.OrderID, row.UserID, row.CreatedAt)
	must(t, err)
	if n != 2 {
		t.Fatalf("user messages: %d", n)
	}
}

func checkOutbox(t *testing.T, s *Store) {
	now := time.Now().UTC().Truncate(time.Second)
	until := now.Add(time.Minute)
	for range 2 {
		must(t, s.Enqueue(&domain.Outbox{TicketID: 1, Seq: 2, Channel: "email", NextAttemptAt: &now}))
	}
	first, err := s.ClaimOutbox(now, until, 20)
	must(t, err)
	if len(first) != 1 || first[0].Attempts != 1 {
		t.Fatal("outbox deduplication failed")
	}
	rows, err := s.ClaimOutbox(now, until, 20)
	must(t, err)
	if len(rows) != 0 {
		t.Fatal("duplicate lease")
	}
	recovered, err := s.ClaimOutbox(until, until.Add(time.Minute), 20)
	must(t, err)
	if len(recovered) != 1 || recovered[0].Attempts != 2 {
		t.Fatal("expired lease not recovered")
	}
	first[0].SentAt = &until
	if err := s.FinishOutbox(&first[0]); !errors.Is(err, contract.ErrConflict) {
		t.Fatal("expired lease acknowledged")
	}
	recovered[0].NextAttemptAt = nil
	must(t, s.FinishOutbox(&recovered[0]))
	n, err := s.FailedCount(1)
	must(t, err)
	if n != 1 {
		t.Fatal("failed job missing")
	}
	must(t, s.RetryFailed(1, until))
	retry, err := s.ClaimOutbox(until, until.Add(time.Minute), 20)
	must(t, err)
	if len(retry) != 1 || retry[0].Attempts != 1 {
		t.Fatal("manual retry failed")
	}
	if err := s.FinishOutbox(&first[0]); !errors.Is(err, contract.ErrConflict) {
		t.Fatal("old generation acknowledged a new lease")
	}
	retry[0].SentAt = &until
	must(t, s.FinishOutbox(&retry[0]))
	must(t, s.RetryFailed(1, until))
	rows, err = s.ClaimOutbox(until.Add(time.Hour), until.Add(2*time.Hour), 20)
	must(t, err)
	if len(rows) != 0 {
		t.Fatal("successfully delivered event retried")
	}
}
