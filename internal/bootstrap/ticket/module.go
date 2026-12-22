package ticket

import (
	"context"
	"errors"
	"net/url"

	"github.com/dujiao-next/internal/authz"
	"github.com/dujiao-next/internal/bootstrap/ticketsources"
	"github.com/dujiao-next/internal/i18n"
	av "github.com/dujiao-next/internal/modules/avanfinity/contract"
	admin "github.com/dujiao-next/internal/modules/identity/admin/contract"
	user "github.com/dujiao-next/internal/modules/identity/user/contract"
	kf "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	order "github.com/dujiao-next/internal/modules/order/contract"
	od "github.com/dujiao-next/internal/modules/order/domain"
	quefa "github.com/dujiao-next/internal/modules/quefa/contract"
	settings "github.com/dujiao-next/internal/modules/settings/contract"
	app "github.com/dujiao-next/internal/modules/ticket/application"
	"github.com/dujiao-next/internal/modules/ticket/domain"
	"github.com/dujiao-next/internal/modules/ticket/infrastructure/gormstore"
	tickethttp "github.com/dujiao-next/internal/modules/ticket/transport/http"
	"github.com/dujiao-next/internal/shared/mailbrand"
	"gorm.io/gorm"
)

type Dependencies struct {
	DB                  *gorm.DB
	Settings            settings.Store
	Orders              order.Store
	Users               user.Store
	Admins              admin.Store
	Authz               *authz.Service
	PaymentAcknowledged func() bool
	Sender              interface {
		SendCustomEmail(string, string, string) error
	}
	Brand           mailbrand.Resolver
	NotifyOperators func(context.Context, app.OperatorNotice, []string) ([]string, error)
	Kafuda          kf.Store
	Avanfinity      av.DirectStore
	Quefa           quefa.Store
}

type Module struct {
	Service *app.Service
	Handler *tickethttp.Handler
}

// PreviewOrder returns the read-only buyer ticket state for an already authorized parent order.
func (m *Module) PreviewOrder(o *od.Order) (app.ListResult, error) {
	if m == nil || m.Service == nil || o == nil || o.ParentID != nil || o.ResellerID != nil || o.DeletedAt != nil {
		return app.ListResult{}, app.ErrUnavailable
	}
	return m.Service.PreviewOrder(project(o), o.UserID)
}

func New(d Dependencies) *Module {
	records := ticketsources.Reader{DB: d.DB, Orders: d.Orders}
	s := app.New(app.Dependencies{
		Sources: records.List, SourcePermission: d.allowSource,
		Store: gormstore.New(d.DB), Settings: d.Settings, Order: d.order, Progress: d.progress,
		Agents: d.agents, Notify: d.notify, NotifyOperators: d.NotifyOperators,
	})
	return &Module{Service: s, Handler: tickethttp.New(s)}
}

// The conversation remains accessible to support even when a linked record
// belongs to a more restricted department. Never inherit financial access
// from the ticket's owner or bypass payment compliance for super admins.
func (d Dependencies) allowSource(adminID uint, kind string) bool {
	var path string
	var financial bool
	switch kind {
	case "recharge":
		path, financial = "/admin/wallet/recharges/:id", true
	case "sms_order":
		path = "/admin/sms-verify/orders"
	case "commission":
		path, financial = "/admin/affiliates/commissions", true
	case "withdraw":
		path, financial = "/admin/affiliates/withdraws", true
	case "profile":
		path = "/admin/affiliates/users"
	case "lottery_order":
		path = "/admin/orders/:id"
	case "draw", "grant":
		// Only the member-facing, code-free award summary is exposed here.
		path = "/admin/tickets/:id"
	default:
		return false
	}
	if financial && (d.PaymentAcknowledged == nil || !d.PaymentAcknowledged()) {
		return false
	}
	admin, err := d.Admins.GetByID(adminID)
	if err != nil || admin == nil {
		return false
	}
	if admin.IsSuper {
		return true
	}
	allowed, err := d.Authz.EnforceAdmin(adminID, path, "GET")
	return err == nil && allowed
}

func (d Dependencies) agents() ([]app.Agent, error) {
	list, err := d.Admins.List()
	if err != nil {
		return nil, err
	}
	agents := []app.Agent{}
	for _, a := range list {
		if !a.IsSuper {
			allowed, e := d.Authz.EnforceAdmin(a.ID, "/admin/tickets/:id/messages", "POST")
			if e != nil {
				return nil, e
			}
			if !allowed {
				continue
			}
		}
		agents = append(agents, app.Agent{ID: a.ID, Username: a.Username})
	}
	return agents, nil
}

// Resolve the recipient from the original account or order at delivery time.
// Only the selected public reply can accompany the store's own ticket link.
func (d Dependencies) notify(ctx context.Context, t domain.Ticket, notice app.BuyerNotice) error {
	var email, locale, path string
	if t.Business == "order" || t.OrderID != 0 {
		o, err := d.Orders.GetByOrderNo(t.OrderNo)
		if err != nil {
			return err
		}
		if o == nil || o.DeletedAt != nil || o.ID != t.OrderID || o.UserID != t.UserID || o.ResellerID != nil {
			return nil
		}
		email, locale, path = o.GuestEmail, o.GuestLocale, "/guest/orders"
	}
	if t.UserID != 0 {
		u, e := d.Users.GetByID(t.UserID)
		if e != nil {
			return e
		}
		if u == nil || u.EmailVerifiedAt == nil {
			return nil
		}
		email, locale, path = u.Email, u.Locale, "/me/tickets?ticket_no="+url.QueryEscape(t.TicketNo)
	}
	if email == "" {
		return nil
	}
	brand, err := d.Brand.ResolveEmailBrand(ctx, mailbrand.Scope{})
	if err != nil {
		return err
	}
	base, err := url.Parse(brand.SiteURL)
	if err != nil || base.Host == "" || base.User != nil || (base.Scheme != "https" && base.Scheme != "http") {
		return errors.New("missing ticket site URL")
	}
	link := base.Scheme + "://" + base.Host + path
	status := i18n.T(locale, "ticket.status."+notice.Status)
	body := i18n.Sprintf(locale, "ticket.mail_body", t.TicketNo, status, link)
	if notice.Reply != "" {
		body = i18n.Sprintf(locale, "ticket.mail_reply_body", t.TicketNo, status, notice.Reply, link)
	}
	return d.Sender.SendCustomEmail(email, i18n.T(locale, "ticket.mail_subject"), body)
}
