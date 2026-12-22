package review

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	product "github.com/dujiao-next/internal/modules/catalog/product/contract"
	lottery "github.com/dujiao-next/internal/modules/lottery/infrastructure/gormstore"
	orders "github.com/dujiao-next/internal/modules/order/contract"
	od "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	app "github.com/dujiao-next/internal/modules/review/application"
	"github.com/dujiao-next/internal/modules/review/contract"
	"github.com/dujiao-next/internal/modules/review/infrastructure/gormstore"
	reviewhttp "github.com/dujiao-next/internal/modules/review/transport/http"
	settings "github.com/dujiao-next/internal/modules/settings/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"gorm.io/gorm"
)

type Module struct {
	Handler *reviewhttp.Handler
}

// PreviewOrder returns the read-only buyer review view for an already authorized parent order.
func (m *Module) PreviewOrder(parent *od.Order) (app.OrderView, error) {
	if m == nil || m.Handler == nil || m.Handler.Service == nil ||
		parent == nil || parent.ParentID != nil || parent.ResellerID != nil || parent.DeletedAt != nil {
		return app.OrderView{Items: []app.OrderItem{}}, nil
	}
	return m.Handler.Service.OrderFor(projectParent(parent), parent.UserID == 0)
}

func New(db *gorm.DB, settings settings.Store, products product.Repository, secret string) *Module {
	store := &gormstore.Store{DB: db,
		Resolve: func(db *gorm.DB, a contract.Actor) (*contract.Order, error) {
			return resolve(orderstore.New(db, secret), a)
		},
		Campaign: func(db *gorm.DB, now time.Time) (bool, error) { return lottery.New(db).ReviewCampaignAvailable(now) },
		Award: func(db *gorm.DB, o *contract.Order, n int, now time.Time) (bool, error) {
			return lottery.New(db).GrantReview(o.ID, o.UserID, o.No, n, now)
		},
	}
	service := &app.Service{Store: store, Settings: settings, ProductActive: func(id uint) (bool, error) {
		p, err := products.GetByID(strconv.FormatUint(uint64(id), 10))
		return p != nil && p.IsActive && p.Category.IsActive, err
	}}
	return &Module{Handler: &reviewhttp.Handler{Service: service}}
}

// Authenticate against the parent in the main storefront scope. Never accept a
// client-provided account, order ID, SKU, timestamp or delivery state.
func resolve(store orders.Store, a contract.Actor) (*contract.Order, error) {
	var parent *od.Order
	var err error
	scope := orders.TenantScope{}
	if a.UserID != 0 {
		parent, err = store.GetByOrderNoAndUserScoped(a.OrderNo, a.UserID, scope)
	} else if a.Email != "" && a.Password != "" {
		parent, err = store.GetByOrderNoAndGuestScoped(a.OrderNo, strings.ToLower(strings.TrimSpace(a.Email)), strings.TrimSpace(a.Password), scope)
	}
	if err != nil {
		return nil, err
	}
	if parent == nil || parent.ParentID != nil || parent.ResellerID != nil || parent.DeletedAt != nil || parent.UserID != a.UserID {
		return nil, contract.ErrMissing
	}
	return projectParent(parent), nil
}

func projectParent(parent *od.Order) *contract.Order {
	// Ownership authorizes the review, but only the original buyer can earn
	// a lottery grant. Claiming a guest purchase never adds reward eligibility.
	out := &contract.Order{ID: parent.ID, No: parent.OrderNo, UserID: parent.PurchaseUserID()}
	if !delivered(parent) || parent.PaidAt == nil || parent.RefundedAmount.IsPositive() {
		return out
	}
	seen := make(map[uint]bool)
	collect := func(o *od.Order) {
		if !delivered(o) || o.UserID != parent.UserID || o.ResellerID != nil || o.DeletedAt != nil || o.RefundedAmount.IsPositive() {
			return
		}
		// Some older orders have no fulfillment timestamp. Use the stable payment
		// time, never UpdatedAt (an invoice edit must not reopen the review window).
		at := *parent.PaidAt
		if o.Fulfillment != nil && o.Fulfillment.DeliveredAt != nil {
			at = *o.Fulfillment.DeliveredAt
		}
		for _, item := range o.Items {
			if item.DeletedAt != nil || item.OrderID != o.ID || item.ProductID == 0 || seen[item.ProductID] {
				continue
			}
			seen[item.ProductID] = true
			label, group := sku(item.SKUSnapshotJSON)
			out.Items = append(out.Items, contract.Item{ProductID: item.ProductID, Title: item.TitleJSON, SKULabel: label, Group: group, DeliveredAt: at})
		}
	}
	if len(parent.Children) == 0 {
		collect(parent)
	}
	for i := range parent.Children {
		child := &parent.Children[i]
		if child.ParentID != nil && *child.ParentID == parent.ID {
			collect(child)
		}
	}
	return out
}

func delivered(o *od.Order) bool {
	return o.Status == constants.OrderStatusCompleted || o.Status == constants.OrderStatusDelivered
}

var tierPattern = regexp.MustCompile(`(?i)(?:^|[ _-])(plus|pro|go|codex|credits?)(?:[ _-]*([0-9]+)x?)?(?:$|[ _-])`)

// Only retain a public label. For legacy codes use the first recognizable tier
// so the channel suffix in plus_pro20x cannot turn a Plus order into Pro.
func sku(snapshot jsonmap.JSON) (string, string) {
	values, _ := snapshot["spec_values"].(map[string]any)
	if spec, ok := snapshot["spec_values"].(jsonmap.JSON); ok {
		values = spec
	}
	var label string
	for _, key := range []string{"plan_label_zh-CN", "plan_label_zh-TW", "plan_label_en-US", "zh-CN", "zh-TW", "en-US"} {
		if v, ok := values[key].(string); ok && strings.TrimSpace(v) != "" {
			label, _, _ = strings.Cut(strings.TrimSpace(v), " · ")
			break
		}
	}
	plan, _ := values["plan"].(string)
	code, _ := snapshot["sku_code"].(string)
	for _, raw := range []string{plan, code, label} {
		match := tierPattern.FindStringSubmatch(strings.TrimSpace(raw))
		if match == nil {
			continue
		}
		tier, amount := strings.ToLower(match[1]), match[2]
		switch tier {
		case "codex", "credit", "credits":
			if label == "" {
				label = strings.TrimSpace("Codex " + amount)
			}
			return label, "codex"
		case "plus":
			if label == "" {
				label = "Plus"
			}
		case "pro":
			if label == "" {
				switch amount {
				case "5":
					amount = "100"
				case "20":
					amount = "200"
				case "50":
					amount = "500"
				}
				label = strings.TrimSpace("Pro " + amount)
			}
		case "go":
			if label == "" {
				label = "Go"
			}
			return label, ""
		}
		return label, tier
	}
	return label, ""
}
