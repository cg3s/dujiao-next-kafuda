package ticket

import (
	"context"
	"errors"
	"net/url"

	"github.com/dujiao-next/internal/authz"
	"github.com/dujiao-next/internal/i18n"
	av "github.com/dujiao-next/internal/modules/avanfinity/contract"
	admin "github.com/dujiao-next/internal/modules/identity/admin/contract"
	user "github.com/dujiao-next/internal/modules/identity/user/contract"
	kf "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	order "github.com/dujiao-next/internal/modules/order/contract"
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
	DB       *gorm.DB
	Settings settings.Store
	Orders   order.Store
	Users    user.Store
	Admins   admin.Store
	Authz    *authz.Service
	Sender   interface {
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

func New(d Dependencies) *Module {
	s := app.New(app.Dependencies{
		Store: gormstore.New(d.DB), Settings: d.Settings, Order: d.order, Progress: d.progress,
		Agents: d.agents, Notify: d.notify, NotifyOperators: d.NotifyOperators,
	})
	return &Module{Service: s, Handler: tickethttp.New(s)}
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
// No conversation text, guest credentials or user-provided URL enters the email.
func (d Dependencies) notify(ctx context.Context, t domain.Ticket, status string) error {
	o, err := d.Orders.GetByOrderNo(t.OrderNo)
	if err != nil {
		return err
	}
	if o == nil || o.DeletedAt != nil || o.ID != t.OrderID || o.UserID != t.UserID || o.ResellerID != nil {
		return nil
	}
	email, locale, path := o.GuestEmail, o.GuestLocale, "/guest/orders"
	if o.UserID != 0 {
		u, e := d.Users.GetByID(o.UserID)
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
	return d.Sender.SendCustomEmail(email, i18n.T(locale, "ticket.mail_subject"), i18n.Sprintf(locale, "ticket.mail_body", t.TicketNo, i18n.T(locale, "ticket.status."+status), link))
}
