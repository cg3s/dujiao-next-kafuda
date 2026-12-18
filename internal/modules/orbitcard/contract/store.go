package contract

import (
	"context"

	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

// Records is bound to the transaction owning the configuration row.
// All callbacks must be local and must not invoke the merchant reader.
type Records interface {
	Workspace(actor uint) (*d.Workspace, error)
	SaveWorkspace(*d.Workspace) error
	Binding(scope, task string) (*d.Binding, error)
	SaveBinding(*d.Binding) error
	Snapshot(d.SnapshotKey) (*d.StoredSnapshot, error)
	SaveSnapshot(*d.StoredSnapshot) error
	Audit(*d.Audit) error
}

type Store interface {
	Settings(context.Context) (d.Settings, error)
	Snapshot(context.Context, d.SnapshotKey) (*d.StoredSnapshot, error)
	Workspace(context.Context, uint) (*d.Workspace, error)
	Change(context.Context, func(Records, *d.Settings) error) error
}
