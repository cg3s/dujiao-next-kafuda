package ticket

import (
	"context"
	"strings"

	"github.com/dujiao-next/internal/constants"
	order "github.com/dujiao-next/internal/modules/order/contract"
	od "github.com/dujiao-next/internal/modules/order/domain"
	app "github.com/dujiao-next/internal/modules/ticket/application"
)

// Only use scoped repository reads here. The normal order-detail workflow
// may expire a payment or reconcile a refund while loading a page.
func (d Dependencies) order(a app.Actor) (*app.Order, error) {
	var o *od.Order
	var err error
	scope := order.TenantScope{}
	switch {
	case a.AdminID != 0:
		admin, e := d.Admins.GetByID(a.AdminID)
		if e != nil || admin == nil {
			return nil, e
		}
		if !admin.IsSuper {
			allowed, e := d.Authz.EnforceAdmin(a.AdminID, "/admin/orders/:id", "GET")
			if e != nil || !allowed {
				return nil, e
			}
		}
		o, err = d.Orders.GetByOrderNo(a.OrderNo)
	case a.UserID != 0:
		o, err = d.Orders.GetAnyByOrderNoAndUserScoped(a.OrderNo, a.UserID, scope)
		if err == nil && o != nil && o.ParentID != nil {
			o, err = d.Orders.GetByIDAndUserScoped(*o.ParentID, a.UserID, scope)
		}
	default:
		a.Email = strings.ToLower(strings.TrimSpace(a.Email))
		o, err = d.Orders.GetAnyByOrderNoAndGuestScoped(a.OrderNo, a.Email, a.Password, scope)
		if err == nil && o != nil && o.ParentID != nil {
			o, err = d.Orders.GetByIDAndGuestScoped(*o.ParentID, a.Email, a.Password, scope)
		}
	}
	if err != nil || o == nil || o.ParentID != nil || o.ResellerID != nil || o.DeletedAt != nil {
		return nil, err
	}
	return project(o), nil
}

func project(o *od.Order) *app.Order {
	out := &app.Order{ID: o.ID, No: o.OrderNo, Status: o.Status, Currency: o.Currency, Amount: o.TotalAmount.String(), PaidAt: o.PaidAt, InvoiceStatus: o.InvoiceStatus}
	if o.InvoiceRequested && out.InvoiceStatus == "" {
		out.InvoiceStatus = "pending"
	}
	parent := app.Target{Kind: "order", ID: o.ID, OrderNo: o.OrderNo}
	collect := func(row *od.Order, target *app.Target) {
		for _, item := range row.Items {
			if item.DeletedAt != nil || item.OrderID != row.ID {
				continue
			}
			entry := app.Target{Kind: "item", ID: item.ID, SourceID: row.ID, OrderNo: row.OrderNo}
			for _, lang := range []string{"zh-CN", "zh-TW", "en-US"} {
				if name, ok := item.TitleJSON[lang].(string); ok && name != "" {
					entry.Name = name
					break
				}
			}
			specs, _ := item.SKUSnapshotJSON["spec_values"].(map[string]any)
			if constants.IsDirectRechargeFulfillment(item.FulfillmentType) {
				entry.Direct = item.FulfillmentType
				country, _ := specs["country"].(string)
				entry.Region = strings.ToUpper(strings.TrimSpace(country))
				if entry.Region == "__UNKNOWN__" {
					entry.Region = ""
				}
			}
			if plan, ok := specs["plan"].(string); ok && plan != "" {
				entry.Name = strings.TrimSpace(entry.Name + " " + plan)
			}
			out.Targets = append(out.Targets, entry)
			merge(target, entry)
		}
	}
	collect(o, &parent)
	for i := range o.Children {
		child := &o.Children[i]
		if child.ParentID == nil || *child.ParentID != o.ID || child.ResellerID != nil || child.UserID != o.UserID || child.DeletedAt != nil {
			continue
		}
		entry := app.Target{Kind: "child", ID: child.ID, OrderNo: child.OrderNo}
		collect(child, &entry)
		out.Targets = append(out.Targets, entry)
		merge(&parent, entry)
	}
	out.Targets = append(out.Targets, parent)
	return out
}

func merge(dst *app.Target, src app.Target) {
	if src.Name != "" && dst.Name != src.Name {
		if dst.Name == "" {
			dst.Name = src.Name
		} else if len(dst.Name) < 180 {
			dst.Name += " · " + src.Name
		}
	}
	if src.Direct == "" {
		return
	}
	if dst.Direct == "" {
		dst.Direct, dst.Region, dst.SourceID = src.Direct, src.Region, src.SourceID
	} else if dst.SourceID != src.SourceID || dst.Region != src.Region || dst.Direct != src.Direct {
		// Do not attribute one child's region or status to a mixed basket.
		dst.SourceID = 0
		dst.Region = ""
	}
}

func (d Dependencies) progress(ctx context.Context, t app.Target) string {
	if t.SourceID == 0 {
		return ""
	}
	switch {
	case t.Direct == constants.FulfillmentTypeKafudaGPT && d.Kafuda != nil:
		if r, err := d.Kafuda.GetRecharge(ctx, t.SourceID); err == nil && r != nil {
			return string(r.Stage)
		}
	case t.Direct == constants.FulfillmentTypeAvanfinity && d.Avanfinity != nil:
		if r, err := d.Avanfinity.GetRecharge(ctx, t.SourceID); err == nil && r != nil {
			return string(r.Stage)
		}
	case t.Direct == constants.FulfillmentTypeQuefaHosted && d.Quefa != nil:
		if r, err := d.Quefa.GetOrderByOrderID(ctx, t.SourceID); err == nil && r != nil {
			return string(r.Stage)
		}
	}
	return ""
}
