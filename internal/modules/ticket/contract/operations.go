package contract

import (
	"time"

	"github.com/dujiao-next/internal/modules/ticket/domain"
)

type Cutoffs struct{ Normal, Urgent time.Time }

type Activity struct {
	Category                    string
	Status                      string
	CreatedAt                   time.Time
	FirstResponseAt, ResolvedAt *time.Time
	Waiting, Overdue, Reopened  bool
}

type OperationsStore interface {
	Activity(site string, from, to time.Time, cutoffs Cutoffs) ([]Activity, error)
	ScheduleOverdue(site string, now time.Time, cutoffs Cutoffs, limit int, routes uint8) error
	QueueAlert(*domain.OperatorAlert) error
	ClaimAlert(now, leaseUntil time.Time) (*domain.OperatorAlert, error)
	FinishAlert(*domain.OperatorAlert) error
}
