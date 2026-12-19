package memberview

import (
	"fmt"
	"time"

	"github.com/dujiao-next/internal/authz"
	auditlog "github.com/dujiao-next/internal/modules/auditlog/application"
	admincontract "github.com/dujiao-next/internal/modules/identity/admin/contract"
	app "github.com/dujiao-next/internal/modules/identity/memberview/application"
	"github.com/dujiao-next/internal/modules/identity/memberview/domain"
	"github.com/dujiao-next/internal/modules/identity/memberview/infrastructure/gormstore"
	transport "github.com/dujiao-next/internal/modules/identity/memberview/transport/http"
	usercontract "github.com/dujiao-next/internal/modules/identity/user/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"gorm.io/gorm"
)

func New(db *gorm.DB, admins admincontract.Store, users usercontract.Store, roles *authz.Service, audit *auditlog.AuthzService) *transport.Handler {
	if db == nil || admins == nil || users == nil || roles == nil || audit == nil {
		return nil
	}
	service := &app.Service{
		Store: gormstore.New(db), Admins: admins, Users: users, Now: time.Now,
		Allow: func(adminID, userID uint) bool {
			path := fmt.Sprintf("/admin/users/%d", userID)
			if allowed, err := roles.EnforceAdmin(adminID, path, "GET"); err != nil || !allowed {
				return false
			}
			allowed, err := roles.EnforceAdmin(adminID, path+"/storefront-session", "POST")
			return err == nil && allowed
		},
		Audit: func(row *domain.Session, username, requestID string, start bool) error {
			action, method := "storefront_session_end", "DELETE"
			if start {
				action, method = "storefront_session_start", "POST"
			}
			return audit.Record(auditlog.AuthzRecord{
				OperatorAdminID: row.AdminID, OperatorUsername: username, Action: action, Method: method,
				Object: fmt.Sprintf("/admin/users/%d/storefront-session", row.UserID), RequestID: requestID,
				Detail: jsonmap.JSON{"user_id": row.UserID, "session_id": row.ID, "expires_at": row.ExpiresAt},
			})
		},
	}
	return &transport.Handler{Service: service}
}
