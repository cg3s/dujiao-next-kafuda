package gormstore

import (
	"context"
	"errors"

	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"gorm.io/gorm"
)

func (s *Store) Operations(ctx context.Context, scope string, page int) ([]d.Operation, error) {
	out := []d.Operation{}
	err := s.db.WithContext(ctx).Where("scope = ?", scope).Order("id DESC").Limit(20).Offset((page - 1) * 20).Find(&out).Error
	return out, err
}

func (s *Store) Operation(ctx context.Context, scope string, id uint) (*d.Operation, error) {
	return records{s.db.WithContext(ctx)}.Operation(scope, id)
}

func (r records) Operation(scope string, id uint) (*d.Operation, error) {
	return oneOperation(r.tx.Where("scope = ? AND id = ?", scope, id))
}

func (r records) ByRequest(scope, request string) (*d.Operation, error) {
	return oneOperation(r.tx.Where("scope = ? AND request_id = ?", scope, request))
}

func oneOperation(db *gorm.DB) (*d.Operation, error) {
	var op d.Operation
	err := db.Take(&op).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &op, err
}

func (r records) SaveOperation(op *d.Operation) error {
	if op.ID == 0 {
		return r.tx.Create(op).Error
	}
	return r.tx.Save(op).Error
}

func (r records) InFlight(scope string, card int64) (bool, error) {
	var n int64
	err := r.tx.Model(&d.Operation{}).Where("scope = ? AND card_id = ? AND status NOT IN ?", scope, card, []string{d.Rejected, d.OperationFailed, d.OperationSucceeded}).Count(&n).Error
	return n != 0, err
}

func (r records) OrderOwner(scope, action, orderNo string) (uint, error) {
	var id uint
	err := r.tx.Model(&d.Operation{}).Select("id").Where("scope = ? AND action = ? AND order_no = ?", scope, action, orderNo).Limit(1).Scan(&id).Error
	return id, err
}

func (r records) CardIssued(scope string, cardID int64) (bool, error) {
	var n int64
	err := r.tx.Model(&d.Operation{}).Where("scope = ? AND card_id = ? AND action = ? AND status = ?", scope, cardID, "create", d.OperationSucceeded).Count(&n).Error
	return n > 0, err
}
