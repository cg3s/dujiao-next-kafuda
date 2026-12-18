package contract

import (
	"github.com/dujiao-next/internal/modules/shopbot/domain"
	"time"
)

type StaffStore interface {
	StaffLink(adminID uint) (*domain.StaffLink, error)
	StartLink(link *domain.StaffLink, log domain.StaffLog) error
	OpenLink(version uint, botID, chatID int64, digest, username, locale string, now time.Time) error
	ConfirmLink(link domain.StaffLink, b *domain.StaffBinding, now time.Time) error
	Binding(adminID uint) (*domain.StaffBinding, error)
	BoundChat(botID, chatID int64) (*domain.StaffBinding, error)
	Bindings() ([]domain.StaffBinding, error)
	ChangePreferences(id uint, p domain.StaffPreferences, log domain.StaffLog) error
	Unbind(adminID, bindingID uint, log domain.StaffLog) error
	Logs(page, size int) ([]domain.StaffLog, int64, error)
	Log(domain.StaffLog) error
	Remember(domain.StaffPrompt) error
	TakePrompt(bindingID, version uint, messageID int64, now time.Time) (domain.StaffPrompt, error)
}
