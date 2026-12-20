package contract

import (
	"context"

	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

// Records is bound to the transaction owning the configuration row.
// All callbacks must be local and must not invoke the merchant reader.
type Records interface {
	Operation(scope string, id uint) (*d.Operation, error)
	ByRequest(scope, request string) (*d.Operation, error)
	InFlight(scope string, card int64) (bool, error)
	OrderOwner(scope, action, orderNo string) (uint, error)
	CardIssued(scope string, cardID int64) (bool, error)
	SaveOperation(*d.Operation) error
	Workspace(actor uint) (*d.Workspace, error)
	SaveWorkspace(*d.Workspace) error
	Binding(scope, task string) (*d.Binding, error)
	SaveBinding(*d.Binding) error
	Snapshot(d.SnapshotKey) (*d.StoredSnapshot, error)
	SaveSnapshot(*d.StoredSnapshot) error
	Audit(*d.Audit) error
}

type Store interface {
	ChangeCatalog(ctx context.Context, options []SKUOption, apply func(Records, *d.Settings) error) error
	CatalogForUpdate(tx any) (d.Settings, []d.StoredSnapshot, error)
	Operation(ctx context.Context, scope string, id uint) (*d.Operation, error)
	Operations(ctx context.Context, scope string, page int) ([]d.Operation, error)
	Settings(context.Context) (d.Settings, error)
	Snapshot(context.Context, d.SnapshotKey) (*d.StoredSnapshot, error)
	CatalogSnapshots(ctx context.Context, scope, mode string, version uint64) ([]d.StoredSnapshot, error)
	Workspace(context.Context, uint) (*d.Workspace, error)
	Change(context.Context, func(Records, *d.Settings) error) error
}
