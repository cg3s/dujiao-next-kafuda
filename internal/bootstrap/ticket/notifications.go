package ticket

import (
	"context"

	"github.com/dujiao-next/internal/i18n"
	notification "github.com/dujiao-next/internal/modules/notification/application"
	app "github.com/dujiao-next/internal/modules/ticket/application"
)

func OperatorNotifier(service *notification.Service) func(context.Context, app.OperatorNotice, []string) ([]string, error) {
	return func(ctx context.Context, n app.OperatorNotice, done []string) ([]string, error) {
		return service.DispatchTicketActivity(ctx, n.TicketID, n.TicketNo, func(locale string) string {
			return i18n.T(locale, "ticket.ops."+n.Kind)
		}, done)
	}
}
