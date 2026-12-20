package contract

import (
	"errors"
	"time"

	"github.com/dujiao-next/internal/modules/points/domain"
)

var (
	ErrInvalid  = errors.New("invalid points input")
	ErrImage    = errors.New("invalid campaign image path")
	ErrMissing  = errors.New("points resource not found")
	ErrDisabled = errors.New("points unavailable")
	ErrConflict = errors.New("points version or preview conflict")
	ErrLimit    = errors.New("campaign allowance exceeded")
	ErrStock    = errors.New("insufficient points inventory")
	ErrBalance  = errors.New("insufficient points")
	ErrEmail    = errors.New("points account requires email")
	ErrKey      = errors.New("missing points encryption key")
	ErrStorage  = errors.New("points storage failure")
)

type Filter struct {
	UserID, CampaignID uint
	Page, Size         int
}
type Stock struct {
	CampaignID uint
	Total      int64
	Issued     int64
	Claimed    int64
}

type Redemption struct {
	ID         uint              `json:"id"`
	CampaignID uint              `json:"campaign_id"`
	UserID     uint              `json:"user_id"`
	Name       map[string]string `gorm:"serializer:json;type:text" json:"name"`
	Cost       int64             `json:"cost"`
	CreatedAt  time.Time         `json:"created_at"`
}

type Store interface {
	Transaction(func(Store) error) error
	Settings() (domain.Settings, error)
	SaveSettings(*domain.Settings) error
	Revisions() ([]domain.Revision, error)
	Sources(kind string, uid, after uint, limit int, since time.Time) ([]Source, error)
	Source(kind string, id uint) (Source, error)
	Allocations(kinds []string, uid, after uint, limit int) ([]domain.Allocation, error)
	SaveAllocation(*domain.Allocation) error
	Campaigns(bool) ([]domain.Campaign, error)
	Campaign(uint) (domain.Campaign, error)
	SaveCampaign(*domain.Campaign) error
	Stock(uint, uint) ([]Stock, error)
	Import(*domain.Batch, []domain.Card) error
	// Account locks the user before reading the balance on a transaction store.
	Account(uint) (domain.Account, bool, error)
	Candidates(int) ([]uint, error)
	Entry(uint, string) (*domain.Entry, error)
	Record(*domain.Account, *domain.Entry) error
	Available(uint, int) ([]domain.Card, error)
	Assign([]uint, *domain.Entry) error
	IssuedIDs(uint, uint) ([]uint, error)
	OwnedCard(uint, uint) (domain.Card, error)
	Batches(Filter) ([]domain.Batch, int64, error)
	Redemptions(Filter) ([]Redemption, int64, error)
	Ledger(Filter) ([]domain.Entry, int64, error)
}
