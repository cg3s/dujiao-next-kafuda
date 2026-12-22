package contract

import (
	"errors"
	"time"
)

var (
	ErrGuestClaimRejected = errors.New("guest order claim rejected")
	ErrGuestClaimStatus   = errors.New("guest order status does not allow claiming")
)

// ListFilter 查询订单列表的过滤条件。
type ListFilter struct {
	CountOnly         bool
	InvoiceActionable bool

	Page           int
	PageSize       int
	UserID         uint
	UserKeyword    string
	Status         string
	InvoiceStatus  string
	OrderNo        string
	GuestEmail     string
	ProductKeyword string
	SourceDomain   string
	CreatedFrom    *time.Time
	CreatedTo      *time.Time
	SortBy         string
	SortOrder      string
	DirectReview   bool
}

// TenantScope 表示前台订单查询的分销租户范围。
//
// ResellerID == nil 明确表示主站范围: orders.reseller_id IS NULL。
// 后台列表不要使用该结构，后台 nil 语义是“不按分销商过滤”。
type TenantScope struct {
	ResellerID *uint
}

// RefundRecordListFilter 查询订单退款记录的过滤条件。
type RefundRecordListFilter struct {
	Page           int
	PageSize       int
	UserID         uint
	UserKeyword    string
	OrderNo        string
	GuestEmail     string
	ProductKeyword string
	CreatedFrom    *time.Time
	CreatedTo      *time.Time
}
