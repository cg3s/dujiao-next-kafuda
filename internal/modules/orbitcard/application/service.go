package application

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

// Reading, potentially billable order verification and card operations
// have independent controls. No subscription account credentials are accepted.
type Live struct {
	Reader         c.Reader
	Scope          string
	AllowDetails   bool
	Operator       c.Operator
	AllowedActions []string
	MaxAmount      string
}

type Service struct {
	fx       c.FXRateProvider
	syncing  atomic.Bool
	store    c.Store
	mock     c.Simulation
	fixed    Live
	merchant *merchantSettings
	now      func() time.Time
}

func New(store c.Store, sim c.Simulation, live Live) *Service {
	live.AllowedActions = validGrants(live)
	if len(live.AllowedActions) == 0 {
		live.MaxAmount = ""
	}
	return &Service{store: store, mock: sim, fixed: live, now: func() time.Time { return time.Now().UTC() }}
}

type ConfigInput struct {
	Version                uint64   `json:"version"`
	Enabled                bool     `json:"enabled"`
	Mode                   string   `json:"mode"`
	DetailReconcileEnabled bool     `json:"detail_reconcile_enabled"`
	CardOperationsEnabled  bool     `json:"card_operations_enabled"`
	APIKey                 string   `json:"api_key"`
	APISecret              string   `json:"api_secret"`
	ClearCredentials       bool     `json:"clear_credentials"`
	AllowedActions         []string `json:"allowed_actions"`
	MaxAmount              *string  `json:"max_amount"`
	ConfirmCardOperations  bool     `json:"confirm_card_operations"`
}

// Never embed the write DTO: neither merchant credential is returned.
type Status struct {
	Version                uint64   `json:"version"`
	Enabled                bool     `json:"enabled"`
	Mode                   string   `json:"mode"`
	DetailReconcileEnabled bool     `json:"detail_reconcile_enabled"`
	CardOperationsEnabled  bool     `json:"card_operations_enabled"`
	CredentialsConfigured  bool     `json:"credentials_configured"`
	KeyReady               bool     `json:"key_ready"`
	ReadReady              bool     `json:"read_ready"`
	DetailReady            bool     `json:"detail_ready"`
	LiveWrites             bool     `json:"live_writes"`
	CardOperationsReady    bool     `json:"card_operations_ready"`
	AllowedActions         []string `json:"allowed_actions"`
	MaxAmount              string   `json:"max_amount"`
	SalesEnabled           bool     `json:"sales_enabled"`
	Blockers               []string `json:"blockers"`
}

func (s connection) ready() bool { return s.live.Reader != nil && s.live.Scope != "" }
func (s connection) status(cfg d.Settings) Status {
	ready := s.ready()
	// Never imply that a rotated key inherits an earlier merchant's consent.
	isLive := cfg.Mode == d.ModeProduction || cfg.Mode == d.ModeReadOnly
	active := cfg.Enabled && ((cfg.Mode == d.ModeMock && s.mock.Reader != nil) || (isLive && ready && cfg.Scope == s.live.Scope))
	mode := cfg.Mode
	if s.mock.Reader == nil {
		mode = d.ModeProduction
	}
	cardReady := ready && s.live.Operator != nil && len(s.live.AllowedActions) > 0
	writes := cardReady && active && cfg.Mode == d.ModeProduction && cfg.CardOperationsEnabled && cfg.CardPolicy == s.live.cardPolicy()
	return Status{
		Version: cfg.Version, Enabled: active, Mode: mode,
		DetailReconcileEnabled: active && isLive && cfg.DetailReconcileEnabled && s.live.AllowDetails,
		CardOperationsEnabled:  writes,
		CredentialsConfigured:  cfg.EncryptedCredentials != "" || ready,
		KeyReady:               s.merchant != nil && len(s.merchant.key) != 0,
		CardOperationsReady:    cardReady, AllowedActions: append([]string{}, s.live.AllowedActions...), MaxAmount: s.live.MaxAmount, LiveWrites: writes,
		ReadReady: ready, DetailReady: ready && s.live.AllowDetails,
		Blockers: []string{"scoped_authorization", "card_spend_cap", "regional_quote"},
	}
}

func (s *Service) Config(ctx context.Context) (Status, error) {
	cfg, err := s.store.Settings(ctx)
	if err != nil {
		return Status{}, err
	}
	return s.forSettings(cfg).status(cfg), nil
}

func (s *Service) audit(r c.Records, actor uint, action, ref string, version uint64) error {
	return r.Audit(&d.Audit{Actor: actor, Action: action, Reference: ref, Version: version, CreatedAt: s.now()})
}

func (s *Service) Configure(ctx context.Context, actor uint, in ConfigInput) (Status, error) {
	if actor == 0 {
		return Status{}, d.ErrForbidden
	}
	if in.Mode != d.ModeProduction && (s.mock.Reader == nil || in.Mode != d.ModeMock && in.Mode != d.ModeReadOnly) {
		return Status{}, d.ErrInvalid
	}
	var out Status
	err := s.store.Change(ctx, func(r c.Records, cfg *d.Settings) error {
		if in.Version != cfg.Version {
			return d.ErrConflict
		}
		if err := s.updateMerchant(cfg, in); err != nil {
			return err
		}
		conn := s.forSettings(*cfg)
		if in.Enabled && in.Mode != d.ModeMock && !conn.ready() ||
			in.DetailReconcileEnabled && (!in.Enabled || in.Mode == d.ModeMock || !conn.live.AllowDetails) ||
			in.CardOperationsEnabled && (!in.Enabled || in.Mode != d.ModeProduction || conn.live.Operator == nil || len(conn.live.AllowedActions) == 0) {
			return d.ErrBlocked
		}
		// Compare the proposed permissions with the previously approved policy.
		if s.merchant != nil && in.CardOperationsEnabled && !in.ConfirmCardOperations && !conn.status(*cfg).LiveWrites {
			return d.ErrBlocked
		}
		previousScope, previousMode := cfg.Scope, cfg.Mode
		cfg.Enabled, cfg.Mode, cfg.DetailReconcileEnabled = in.Enabled, in.Mode, in.DetailReconcileEnabled
		cfg.CardOperationsEnabled, cfg.CardPolicy = in.CardOperationsEnabled, ""
		if cfg.CardOperationsEnabled {
			cfg.CardPolicy = conn.live.cardPolicy()
		}
		if cfg.Mode == d.ModeMock && cfg.Book.Mode == "" {
			cfg.Book = d.NewCardBook()
		}
		cfg.Scope = ""
		if cfg.Enabled && cfg.Mode != d.ModeMock {
			cfg.Scope = conn.live.Scope
		}
		// A credential or scope change must never inherit automatic access.
		if previousScope != cfg.Scope || previousMode != cfg.Mode || in.ClearCredentials || in.APIKey != "" {
			cfg.CatalogRefresh = d.CatalogRefresh{}
			if cfg.Pricing.Version != 0 || previousScope != "" {
				policy := d.Defaults().PricingPolicy()
				policy.Version = cfg.PricingPolicy().Version + 1
				cfg.Pricing = policy
			}
		} else {
			// Connection changes invalidate the versioned snapshots, not a
			// previously saved schedule or an outstanding upstream cooldown.
			p := catalogPolicy(*cfg)
			cfg.CatalogRefresh = d.CatalogRefresh{CachePolicy: p.CachePolicy, ChangedAt: new(s.now().Truncate(time.Microsecond)), RetryAt: p.RetryAt}
		}
		cfg.Version++
		out = conn.status(*cfg)
		return s.audit(r, actor, "configure", cfg.Mode, cfg.Version)
	})
	return out, err
}

// Requests are pinned to the configuration displayed in the browser.
// A stale mock tab may not silently become a merchant API request.
func (s connection) selectReader(cfg d.Settings, version uint64) (c.Reader, string, error) {
	if cfg.Version != version {
		return nil, "", d.ErrConflict
	}
	if !s.status(cfg).Enabled {
		return nil, "", d.ErrBlocked
	}
	if cfg.Mode == d.ModeMock {
		if s.mock.Reader == nil {
			return nil, "", d.ErrBlocked
		}
		return s.mock.Reader, d.ModeMock, nil
	}
	return s.live.Reader, cfg.Scope, nil
}

type Query struct {
	Version  uint64
	Resource string
	Page     int
	PlanType string
	CardID   int64
	Kind     string
}

func (s *Service) Read(ctx context.Context, actor uint, q Query) (any, error) {
	if actor == 0 {
		return nil, d.ErrForbidden
	}
	cfg, err := s.store.Settings(ctx)
	if err != nil {
		return nil, err
	}
	reader, scope, err := s.forSettings(cfg).selectReader(cfg, q.Version)
	if err != nil {
		return nil, err
	}
	var data any
	switch q.Resource {
	case "balance", "plans", "products", "regions":
		data, err = s.refreshSnapshot(ctx, reader, cfg.Mode, scope, q)
	case "cards":
		data, err = reader.Cards(ctx, q.Page)
	case "card":
		data, err = reader.Card(ctx, q.CardID)
	case "transactions":
		data, err = reader.Transactions(ctx, q.CardID, q.Page)
	case "flows":
		data, err = reader.Flows(ctx, q.CardID, q.Kind, q.Page)
	case "orders":
		var rows []d.Summary
		rows, err = reader.Orders(ctx, q.Page)
		if err == nil && len(rows) > 0 {
			err = s.bind(ctx, scope, cfg.Version, rows)
		}
		data = rows
	default:
		return nil, d.ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	// Suppress results if the source was disabled or changed in flight.
	current, err := s.store.Settings(ctx)
	if err != nil {
		return nil, err
	}
	if current.Version != cfg.Version {
		return nil, d.ErrConflict
	}
	return data, nil
}

// Snapshot never contacts a merchant or falls back to a different plan or
// configuration. A disabled source loses access even to its previous results.
func (s *Service) Snapshot(ctx context.Context, actor uint, q Query) (d.Snapshot, error) {
	if actor == 0 {
		return d.Snapshot{}, d.ErrForbidden
	}
	cfg, err := s.store.Settings(ctx)
	if err != nil {
		return d.Snapshot{}, err
	}
	_, scope, err := s.forSettings(cfg).selectReader(cfg, q.Version)
	if err != nil {
		return d.Snapshot{}, err
	}
	key, err := d.NewSnapshotKey(scope, cfg.Mode, q.Resource, q.PlanType)
	if err != nil {
		return d.Snapshot{}, err
	}
	saved, err := s.store.Snapshot(ctx, key)
	if err != nil {
		return d.Snapshot{}, err
	}
	if saved == nil || saved.Version != q.Version {
		return d.Snapshot{}, d.ErrInvalid
	}
	current, err := s.store.Settings(ctx)
	if err != nil {
		return d.Snapshot{}, err
	}
	if current.Version != q.Version {
		return d.Snapshot{}, d.ErrConflict
	}
	return saved.View()
}

func (s *Service) refreshSnapshot(ctx context.Context, reader c.Reader, mode, scope string, q Query) (any, error) {
	key, err := d.NewSnapshotKey(scope, mode, q.Resource, q.PlanType)
	if err != nil {
		return nil, err
	}
	sequence, err := s.reserveSnapshot(ctx, q.Version)
	if err != nil {
		return nil, err
	}
	entry := d.StoredSnapshot{SnapshotKey: key, Version: q.Version, Sequence: sequence}
	view, err := s.fetchSnapshot(ctx, reader, &entry)
	if err != nil {
		return nil, err
	}
	if err := s.saveSnapshots(ctx, q.Version, []d.StoredSnapshot{entry}); err != nil {
		return nil, err
	}
	return view.Data, nil
}

func (s *Service) reserveSnapshot(ctx context.Context, version uint64) (uint64, error) {
	var seq uint64
	// Allocate before I/O. This orders attempts across processes without
	// relying on synchronized clocks or holding a lock during a request.
	err := s.store.Change(ctx, func(_ c.Records, cfg *d.Settings) error {
		if cfg.Version != version {
			return d.ErrConflict
		}
		cfg.NextSnapshot++
		seq = cfg.NextSnapshot
		return nil
	})
	return seq, err
}

func (s *Service) fetchSnapshot(ctx context.Context, reader c.Reader, entry *d.StoredSnapshot) (d.Snapshot, error) {
	var err error
	switch entry.Resource {
	case "balance":
		val, fetchErr := reader.Balance(ctx)
		entry.Content.Balance, err = &val, fetchErr
	case "plans":
		val, fetchErr := reader.Plans(ctx)
		entry.Content.Plans, err = &val, fetchErr
	case "products":
		val, fetchErr := reader.Products(ctx)
		entry.Content.Products, err = &val, fetchErr
	case "regions":
		val, fetchErr := reader.Regions(ctx, entry.PlanType)
		entry.Content.Regions, err = &val, fetchErr
	}
	if err != nil {
		return d.Snapshot{}, err
	}
	entry.FetchedAt = s.now().Truncate(time.Microsecond)
	view, err := entry.View()
	if err != nil {
		return d.Snapshot{}, d.ErrUpstream
	}
	return view, nil
}

func (s *Service) saveSnapshots(ctx context.Context, version uint64, entries []d.StoredSnapshot) error {
	return s.store.Change(ctx, func(r c.Records, cfg *d.Settings) error {
		if cfg.Version != version {
			return d.ErrConflict
		}
		return writeSnapshots(r, entries)
	})
}

func writeSnapshots(r c.Records, entries []d.StoredSnapshot) error {
	for i := range entries {
		entry := &entries[i]
		prev, err := r.Snapshot(entry.SnapshotKey)
		if err != nil {
			return err
		}
		if prev != nil {
			if prev.Sequence >= entry.Sequence {
				return d.ErrConflict
			}
			entry.ID = prev.ID
		}
		if err := r.SaveSnapshot(entry); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) bind(ctx context.Context, scope string, version uint64, orders []d.Summary) error {
	return s.store.Change(ctx, func(r c.Records, cfg *d.Settings) error {
		if cfg.Version != version {
			return d.ErrConflict
		}
		for _, row := range orders {
			ref := row.SubscriptionRef
			if ref.TaskNo == "" || ref.ClientOrderNo == "" || ref.PlanType == "" {
				continue
			}
			existing, err := r.Binding(scope, ref.TaskNo)
			if err != nil {
				return err
			}
			if existing != nil {
				if existing.Ref != ref {
					return d.ErrEvidenceMismatch
				}
				continue
			}
			if err := r.SaveBinding(&d.Binding{Scope: scope, TaskNo: ref.TaskNo, Ref: ref}); err != nil {
				return err
			}
		}
		return nil
	})
}

type VerifyInput struct {
	TaskNo    string `json:"task_no"`
	Confirmed bool   `json:"confirmed"`
}

func (s *Service) Verify(ctx context.Context, actor uint, version uint64, in VerifyInput) (d.Subscription, error) {
	var empty d.Subscription
	if actor == 0 || !in.Confirmed {
		return empty, d.ErrForbidden
	}
	if in.TaskNo == "" || len(in.TaskNo) > 128 {
		return empty, d.ErrInvalid
	}
	var reader c.Reader
	var saved d.Binding
	err := s.store.Change(ctx, func(r c.Records, cfg *d.Settings) error {
		conn := s.forSettings(*cfg)
		gateway, scope, err := conn.selectReader(*cfg, version)
		if err != nil {
			return err
		}
		if cfg.Mode != d.ModeMock && !conn.status(*cfg).DetailReconcileEnabled {
			return d.ErrBlocked
		}
		b, err := r.Binding(scope, in.TaskNo)
		if err != nil {
			return err
		}
		if b == nil || b.Ref.TaskNo != in.TaskNo {
			return d.ErrForbidden
		}
		now := s.now().Truncate(time.Microsecond)
		if now.Before(b.NextCheckAt) {
			return d.ErrBusy
		}
		b.NextCheckAt = now.Add(20 * time.Second)
		if err := r.SaveBinding(b); err != nil {
			return err
		}
		reader, saved = gateway, *b
		return s.audit(r, actor, "verify", b.TaskNo, cfg.Version)
	})
	if err != nil {
		return empty, err
	}
	// A detail lookup can have upstream fee consequences. Never retry it here.
	result, readErr := reader.Verify(ctx, saved.Ref)
	if readErr == nil && !result.Matches(saved.Ref) {
		readErr = d.ErrEvidenceMismatch
	}
	// Persist rate-limit hints even if the requesting client disconnected.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err = s.store.Change(finish, func(r c.Records, cfg *d.Settings) error {
		b, err := r.Binding(saved.Scope, saved.TaskNo)
		if err != nil {
			return err
		}
		if b == nil || !saved.NextCheckAt.Equal(b.NextCheckAt) {
			return d.ErrConflict
		}
		action := "verified"
		if readErr == nil {
			b.LastOutcome = result.Outcome
			b.LastFeeStatus = result.FeeStatus
			b.LastSource = result.QuerySource
			b.ReviewRequired = result.Outcome == d.Unknown || result.QuerySource != "upstream" ||
				result.Outcome == d.Succeeded && result.FeeStatus != d.FeeSettled && result.FeeStatus != d.FeeNone ||
				result.Outcome == d.Failed && result.FeeStatus != d.FeeReleased && result.FeeStatus != d.FeeNone
			if b.ReviewRequired {
				action = "verify_review"
			}
			if err := r.SaveBinding(b); err != nil {
				return err
			}
		}
		if readErr != nil {
			action = "verify_failed"
			var failure c.ReadError
			if errors.As(readErr, &failure) {
				if until := s.now().Add(failure.RetryDelay()); until.After(b.NextCheckAt) {
					b.NextCheckAt = until
					if err := r.SaveBinding(b); err != nil {
						return err
					}
				}
			}
		}
		return s.audit(r, actor, action, b.TaskNo, version)
	})
	if err != nil {
		return empty, err
	}
	if readErr != nil {
		return empty, readErr
	}
	current, err := s.store.Settings(ctx)
	if err != nil {
		return empty, err
	}
	if current.Version != version {
		return empty, d.ErrConflict
	}
	return result, nil
}
