package broadcastcontract

import (
	"time"

	broadcastdomain "github.com/dujiao-next/internal/modules/telegram/broadcast/domain"
)

type ListFilter struct {
	Page                           int
	PageSize                       int
	Keyword, RecipientType, Status string
	CreatedFrom, CreatedTo         *time.Time
}

type Store interface {
	Create(broadcast *broadcastdomain.Broadcast) error
	GetByID(id uint) (*broadcastdomain.Broadcast, error)
	List(filter ListFilter) ([]broadcastdomain.Broadcast, int64, error)
	DeleteFinished(id uint) (bool, error)
	Update(broadcast *broadcastdomain.Broadcast) error
}
