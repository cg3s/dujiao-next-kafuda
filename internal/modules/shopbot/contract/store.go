package contract

import (
	"errors"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
)

var ErrStale = errors.New("bot configuration or lease changed")

type Store interface {
	StaffStore
	Config() (domain.Config, error)
	Save(next domain.Config, expected uint, resetOffset bool) error
	Lease(version uint, worker string, now int64) error
	Release(version uint, worker string) error
	Report(version uint, worker string, seen int64, problem string) error
	Advance(version uint, worker string, now, next int64) error
	Language(botID, chatID int64) (string, error)
	SetLanguage(botID, chatID int64, lang string) error
	Subscribe(sub domain.Subscription) error
	Subscriptions(botID int64, userID uint) ([]domain.Subscription, error)
	Forget(botID, chatID int64) error
	Due(botID, now int64, limit int) ([]domain.Subscription, error)
	Reschedule(sub domain.Subscription) error
}
