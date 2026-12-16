package gormstore

import (
	"github.com/dujiao-next/internal/persistence/gormutil"
	"strings"
	"time"

	couponcontract "github.com/dujiao-next/internal/modules/coupon/contract"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"

	"gorm.io/gorm"
)

// UsageStore GORM 优惠券使用记录存储。
type UsageStore struct {
	db *gorm.DB
}

func NewUsageStore(db *gorm.DB) *UsageStore {
	return &UsageStore{db: db}
}

// WithTx 绑定事务
func (r *UsageStore) WithTx(tx *gorm.DB) couponcontract.UsageRepository {
	if tx == nil {
		return r
	}
	return &UsageStore{db: tx}
}

// Create 创建使用记录
func (r *UsageStore) Create(usage *coupondomain.CouponUsage) error {
	return r.db.Create(usage).Error
}

// CountByUser 获取用户使用次数
func (r *UsageStore) CountByUser(couponID, userID uint) (int64, error) {
	var count int64
	if err := r.db.Model(&coupondomain.CouponUsage{}).
		Where("deleted_at IS NULL AND coupon_id = ? AND user_id = ?", couponID, userID).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// ListByOrderID 获取订单使用记录
func (r *UsageStore) ListByOrderID(orderID uint) ([]coupondomain.CouponUsage, error) {
	if orderID == 0 {
		return []coupondomain.CouponUsage{}, nil
	}
	var usages []coupondomain.CouponUsage
	if err := r.db.Where("deleted_at IS NULL AND order_id = ? AND (reference = '' OR reference IS NULL)", orderID).Find(&usages).Error; err != nil {
		return nil, err
	}
	return usages, nil
}

// ListByReference 按扩展业务单号引用获取使用记录（如接码订单 sms_verify:<order_no>）
func (r *UsageStore) ListByReference(reference string) ([]coupondomain.CouponUsage, error) {
	ref := strings.TrimSpace(reference)
	if ref == "" {
		return []coupondomain.CouponUsage{}, nil
	}
	var usages []coupondomain.CouponUsage
	if err := r.db.Where("deleted_at IS NULL AND reference = ?", ref).Find(&usages).Error; err != nil {
		return nil, err
	}
	return usages, nil
}

// ListByUser 获取用户使用记录
func (r *UsageStore) ListByUser(filter couponcontract.UsageListFilter) ([]coupondomain.CouponUsage, int64, error) {
	query := r.db.Model(&coupondomain.CouponUsage{}).Where("deleted_at IS NULL AND user_id = ?", filter.UserID)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = gormutil.ApplyPagination(query, filter.Page, filter.PageSize)

	var usages []coupondomain.CouponUsage
	if err := query.Order("id desc").Find(&usages).Error; err != nil {
		return nil, 0, err
	}
	return usages, total, nil
}

// DeleteByOrderID 删除订单使用记录
func (r *UsageStore) DeleteByOrderID(orderID uint) error {
	if orderID == 0 {
		return nil
	}
	return r.db.Model(&coupondomain.CouponUsage{}).
		Where("order_id = ? AND (reference = '' OR reference IS NULL) AND deleted_at IS NULL", orderID).
		Update("deleted_at", time.Now()).Error
}

// DeleteByReference 按扩展业务单号引用软删除使用记录
func (r *UsageStore) DeleteByReference(reference string) error {
	ref := strings.TrimSpace(reference)
	if ref == "" {
		return nil
	}
	return r.db.Model(&coupondomain.CouponUsage{}).
		Where("reference = ? AND deleted_at IS NULL", ref).
		Update("deleted_at", time.Now()).Error
}

var _ couponcontract.UsageRepository = (*UsageStore)(nil)
