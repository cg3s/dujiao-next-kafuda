package integrationtest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	user "github.com/dujiao-next/internal/modules/identity/user/domain"
	app "github.com/dujiao-next/internal/modules/ticket/application"
	"github.com/dujiao-next/internal/modules/ticket/contract"
	d "github.com/dujiao-next/internal/modules/ticket/domain"
	tickethttp "github.com/dujiao-next/internal/modules/ticket/transport/http"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func serviceRequest(business, category, kind, number string) app.Command {
	return app.Command{RequestID: "request-" + business + "-" + category, Business: business, Category: category, ReferenceType: kind, ReferenceNo: number, Body: "Please help with my request"}
}

func TestLegacyBusinessSettingsAndIndependentSwitches(t *testing.T) {
	_, m, _ := setup(t)
	s := m.Service
	_, err := s.Settings.Upsert(constants.SettingKeyTickets, jsonmap.JSON{
		"mode": "open", "categories": []string{"payment"}, "member_enabled": true, "guest_enabled": true,
	})
	require.NoError(t, err)
	cfg, err := s.Config()
	require.NoError(t, err)
	require.Equal(t, app.Businesses{Order: true}, cfg.Businesses)
	a := app.Actor{UserID: 9}
	cmd := serviceRequest("consult", "account", "", "")
	_, err = s.Execute(a, app.Ref{}, "create", cmd)
	require.ErrorIs(t, err, app.ErrUnavailable)
	order, err := s.Execute(guest("GUEST-1"), app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	cfg.Businesses = app.Businesses{Consult: true}
	cfg.Categories = []string{}
	require.NoError(t, s.SaveConfig(cfg))
	_, err = s.Execute(guest("GUEST-2"), app.Ref{}, "create", createCommand())
	require.ErrorIs(t, err, app.ErrUnavailable)
	_, err = s.Execute(guest("GUEST-2"), app.Ref{}, "create", cmd)
	require.ErrorIs(t, err, app.ErrInvalid)
	_, err = s.Execute(guest("GUEST-1"), app.Ref{No: order.TicketNo}, "messages", app.Command{RequestID: "still-working", Version: 1, Body: "More details"})
	require.NoError(t, err)
	result, err := s.Execute(a, app.Ref{}, "create", cmd)
	require.NoError(t, err)
	cfg.Businesses = app.Businesses{SMS: true}
	require.NoError(t, s.SaveConfig(cfg))
	detail, err := s.Detail(t.Context(), a, app.Ref{No: result.TicketNo})
	require.NoError(t, err)
	require.Equal(t, "consult", detail.Ticket.Business)
	require.Nil(t, detail.Order)
	require.Nil(t, detail.Source)
	require.Empty(t, detail.Ticket.OrderNo)
	_, err = s.Execute(a, app.Ref{No: result.TicketNo}, "messages", app.Command{RequestID: "more-details", Body: "More", Version: 1})
	require.NoError(t, err)
	cfg.MemberEnabled = false
	require.ErrorIs(t, s.SaveConfig(cfg), app.ErrInvalid)
	cfg.MemberEnabled = true
	cfg.Gray = true
	cfg.OrderNos = []string{"GUEST-1"}
	require.NoError(t, s.SaveConfig(cfg))
	page, err := s.List(a, contract.Filter{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Zero(t, page.Total)
	require.False(t, page.CanCreate)
	_, err = s.Detail(t.Context(), a, app.Ref{No: result.TicketNo})
	require.ErrorIs(t, err, app.ErrMissing)
}

func TestMemberTicketIsolationAndEmail(t *testing.T) {
	db, m, mail := setup(t)
	s := m.Service
	cfg := enable(t, s)
	cfg.Businesses.Consult = true
	cfg.AttachmentsEnabled = true
	require.NoError(t, s.SaveConfig(cfg))
	require.NoError(t, db.AutoMigrate(&user.User{}))
	now := time.Now().UTC()
	require.NoError(t, db.Create(&user.User{ID: 9, Email: "member@example.test", EmailVerifiedAt: &now}).Error)
	member := app.Actor{UserID: 9}
	other := app.Actor{UserID: 10}
	staff := app.Actor{AdminID: 1}
	cmd := serviceRequest("consult", "account", "", "")
	image, _ := samples(t)
	created, err := s.ExecuteWithImages(member, app.Ref{}, "create", func() (app.Command, [][]byte, error) {
		return cmd, [][]byte{image}, nil
	})
	require.NoError(t, err)
	different, err := s.Execute(other, app.Ref{}, "create", cmd)
	require.NoError(t, err)
	require.False(t, different.Duplicate)
	require.NotEqual(t, created.TicketNo, different.TicketNo)
	ref := app.Ref{No: created.TicketNo}
	detail, err := s.Detail(t.Context(), member, ref)
	require.NoError(t, err)
	require.Len(t, detail.Messages[0].Attachments, 1)
	imageID := detail.Messages[0].Attachments[0].ID
	for _, stranger := range []app.Actor{other, guest("GUEST-1")} {
		_, err = s.Attachment(stranger, ref, imageID)
		require.ErrorIs(t, err, app.ErrMissing)
		_, err = s.Execute(stranger, ref, "messages", app.Command{Version: 1, Body: "not mine", RequestID: "stranger"})
		require.ErrorIs(t, err, app.ErrMissing)
	}
	list, err := s.List(staff, contract.Filter{Page: 1, PageSize: 10, MemberID: 9, Business: "consult"})
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	id := app.Ref{ID: list.Items[0].ID}
	_, err = s.Execute(staff, id, "messages", app.Command{Version: 1, RequestID: "staff-wait", Action: "waiting_customer", Body: "Please explain"})
	require.NoError(t, err)
	require.NoError(t, m.Tick(t.Context()))
	require.Equal(t, "member@example.test", mail.to)
	require.Contains(t, mail.body, "/me/tickets?ticket_no="+ref.No)
	require.NotContains(t, mail.body, "Please explain")
	page, err := s.List(member, contract.Filter{Page: 1, PageSize: 10, MemberID: 10, Status: "active"})
	require.NoError(t, err)
	require.Zero(t, page.Total)
	require.EqualValues(t, 1, page.Counts["all"])
	require.EqualValues(t, 1, page.Counts["waiting_customer"])
	require.EqualValues(t, 1, page.Unread)
}

func TestBusinessRecordBinding(t *testing.T) {
	db, m, _ := setup(t)
	s := m.Service
	cfg := enable(t, s)
	cfg.Businesses = app.Businesses{Order: true, Consult: true, Wallet: true, SMS: true, Lottery: true, Affiliate: true}
	require.NoError(t, s.SaveConfig(cfg))
	member := app.Actor{UserID: 9}
	staff := app.Actor{AdminID: 1}
	s.Sources = func(q contract.SourceQuery) (contract.SourcePage, error) {
		if q.UserID != 9 || q.Reference != "" && q.Reference != "88" || q.ID != 0 && q.ID != 88 {
			return contract.SourcePage{}, nil
		}
		r := contract.Source{Type: q.Type, ID: 88, Reference: "88", Title: "Sample"}
		if q.IncludeFinance {
			r.Fields = []contract.SourceField{{Key: "rate_percent", Value: "1%"}}
		}
		return contract.SourcePage{Items: []contract.Source{r}, Total: 1}, nil
	}
	commands := []app.Command{
		serviceRequest("wallet", "recharge_amount", "recharge", "88"),
		serviceRequest("sms", "sms_refund", "sms_order", "88"),
		serviceRequest("lottery", "prize_missing", "draw", "88"),
		serviceRequest("lottery", "chances_wrong", "grant", "88"),
		serviceRequest("lottery", "chances_missing", "lottery_order", "88"),
		serviceRequest("affiliate", "commission_amount", "commission", "88"),
		serviceRequest("affiliate", "withdraw_issue", "withdraw", "88"),
		serviceRequest("affiliate", "invite_missing", "profile", "88"),
		serviceRequest("affiliate", "commission_missing", "", ""),
	}
	for _, cmd := range commands {
		result, err := s.Execute(member, app.Ref{}, "create", cmd)
		require.NoError(t, err)
		require.False(t, result.Duplicate)
		repeat, err := s.Execute(member, app.Ref{}, "create", cmd)
		require.NoError(t, err)
		require.Equal(t, result, repeat)
		cmd.RequestID += "-2"
		duplicate, err := s.Execute(member, app.Ref{}, "create", cmd)
		require.NoError(t, err)
		require.True(t, duplicate.Duplicate)
		require.Equal(t, result.TicketNo, duplicate.TicketNo)
		row, err := s.Detail(t.Context(), member, app.Ref{No: result.TicketNo})
		require.NoError(t, err)
		require.Equal(t, cmd.Business, row.Ticket.Business)
		require.Equal(t, cmd.ReferenceNo, row.Ticket.ReferenceNo)
		require.Nil(t, row.Order)
		if cmd.ReferenceType != "" {
			require.NotNil(t, row.Source)
			require.Empty(t, row.Source.Fields)
			require.Equal(t, cmd.ReferenceType, row.Source.Type)
		}
	}
	page, err := s.List(staff, contract.Filter{Page: 1, PageSize: 10, Business: "affiliate", ReferenceType: "commission", ReferenceNo: "88"})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.EqualValues(t, 1, page.Total)
	id := app.Ref{ID: page.Items[0].ID}
	// A super admin still needs the pre-existing payment compliance acknowledgement.
	detail, err := s.Detail(t.Context(), staff, id)
	require.NoError(t, err)
	require.Nil(t, detail.Source)
	s.SourcePermission = func(id uint, kind string) bool { return id == 1 && kind == "commission" }
	detail, err = s.Detail(t.Context(), staff, id)
	require.NoError(t, err)
	require.NotNil(t, detail.Source)
	require.Len(t, detail.Source.Fields, 1)
	for _, cmd := range []app.Command{
		serviceRequest("wallet", "other", "", ""),
		serviceRequest("consult", "account", "commission", "88"),
		serviceRequest("sms", "sms_charge", "recharge", "88"),
		serviceRequest("affiliate", "withdraw_issue", "commission", "88"),
		serviceRequest("lottery", "prize_missing", "grant", "88"),
	} {
		cmd.RequestID += "invalid"
		_, err = s.Execute(member, app.Ref{}, "create", cmd)
		require.ErrorIs(t, err, app.ErrInvalid)
	}
	_, err = s.Execute(app.Actor{UserID: 8}, app.Ref{}, "create", commands[0])
	require.ErrorIs(t, err, app.ErrSourceMissing)
	var count int64
	require.NoError(t, db.Model(&d.Ticket{}).Count(&count).Error)
	require.EqualValues(t, len(commands), count)
	summary, err := s.Statistics(staff, "", "")
	require.NoError(t, err)
	total := 0
	for _, r := range summary.Items {
		total += r.Total
	}
	require.Equal(t, summary.Total.Total, total)
}

func TestMemberRateLimitDoesNotShareZeroOrderID(t *testing.T) {
	_, m, _ := setup(t)
	s := m.Service
	cfg := enable(t, s)
	cfg.Businesses.Consult = true
	require.NoError(t, s.SaveConfig(cfg))
	a := app.Actor{UserID: 9}
	first, err := s.Execute(a, app.Ref{}, "create", serviceRequest("consult", "account", "", ""))
	require.NoError(t, err)
	for i := uint(1); i < 10; i++ {
		_, err = s.Execute(a, app.Ref{No: first.TicketNo}, "messages", app.Command{
			Version: i, Body: "More information", RequestID: fmt.Sprintf("followup-%d", i),
		})
		require.NoError(t, err)
	}
	next := serviceRequest("consult", "feedback", "", "")
	_, err = s.Execute(a, app.Ref{}, "create", next)
	require.ErrorIs(t, err, app.ErrLimited)
	_, err = s.Execute(app.Actor{UserID: 10}, app.Ref{}, "create", next)
	require.NoError(t, err)
}

func TestTicketSourceHTTPUsesLoggedInMember(t *testing.T) {
	_, m, _ := setup(t)
	cfg := enable(t, m.Service)
	cfg.Businesses.Wallet = true
	require.NoError(t, m.Service.SaveConfig(cfg))
	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("/api/v1", func(c *gin.Context) { c.Set("user_id", uint(9)) })
	tickethttp.RegisterUserRoutes(group, group, m.Handler)
	m.Service.Sources = func(q contract.SourceQuery) (contract.SourcePage, error) {
		require.Equal(t, uint(9), q.UserID)
		require.False(t, q.IncludeFinance)
		require.Equal(t, "recharge", q.Type)
		return contract.SourcePage{Total: 1, Items: []contract.Source{{Type: "recharge", Reference: "R-111", ID: 45}}}, nil
	}
	call := func(verb, path, body string) map[string]any {
		req := httptest.NewRequest(verb, "/api/v1"+path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Contains(t, rec.Header().Get("Cache-Control"), "no-store")
		var out struct {
			Code int            `json:"status_code"`
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		require.Zero(t, out.Code, rec.Body.String())
		return out.Data
	}
	page := call(http.MethodGet, "/ticket-sources?reference_type=recharge&user_id=8&include_finance=true", "")
	require.Len(t, page["items"], 1)
	require.NotContains(t, page["items"].([]any)[0].(map[string]any), "id")
	result := call(http.MethodPost, "/tickets", `{"business":"wallet","reference_type":"recharge","reference_no":"R-111","user_id":8,"category":"recharge_missing","request_id":"api-create","body":"Please check"}`)
	item := call(http.MethodGet, fmt.Sprint("/tickets/", result["ticket_no"]), "")
	require.Equal(t, "R-111", item["source"].(map[string]any)["reference"])
	require.NotContains(t, item, "order")
}
