package application

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/dujiao-next/internal/crypto"
	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
)

var (
	appIDPattern  = regexp.MustCompile("^app_[a-fA-F0-9]{32}$")
	secretPattern = regexp.MustCompile("^sk_[a-fA-F0-9]{64}$")
)

type ReadOnly struct {
	store      c.LiveStore
	key        []byte
	webhookKey []byte
	wake       chan struct{}
	factory    c.ReaderFactory
}

func NewReadOnly(store c.LiveStore, appKey string, factory c.ReaderFactory) *ReadOnly {
	r := &ReadOnly{store: store, factory: factory, wake: make(chan struct{}, 1)}
	switch strings.TrimSpace(appKey) {
	case "", "change-me-32-byte-secret-key!!", "your-secret-key-change-in-production-please":
		// Leave the simulator and other plugins operational on unconfigured sites.
	default:
		r.key = crypto.DeriveKey("avanfinity/merchant/v1:" + appKey)
		r.webhookKey = crypto.DeriveKey("avanfinity/webhook/v1:" + appKey)
	}
	return r
}

type LiveStatus struct {
	Mode       string     `json:"mode"`
	Version    uint64     `json:"version"`
	Enabled    bool       `json:"enabled"`
	Configured bool       `json:"configured"`
	KeyReady   bool       `json:"key_ready"`
	Readable   bool       `json:"readable"`
	Suffix     string     `json:"app_id_suffix"`
	Sales      bool       `json:"sales_enabled"`
	Writes     bool       `json:"live_writes_enabled"`
	Webhook    HookStatus `json:"webhook"`
}

func (r *ReadOnly) credentials(cfg d.LiveConfig) (string, string, error) {
	if len(r.key) == 0 || cfg.Encrypted == "" {
		return "", "", d.ErrLiveKey
	}
	raw, err := crypto.Decrypt(r.key, cfg.Encrypted)
	id, secret, ok := strings.Cut(raw, ":")
	if err != nil || !ok || !appIDPattern.MatchString(id) || !secretPattern.MatchString(secret) {
		return "", "", d.ErrLiveKey
	}
	return id, secret, nil
}

func (r *ReadOnly) Status(ctx context.Context, actor uint) (LiveStatus, error) {
	if actor == 0 || r == nil {
		return LiveStatus{}, d.ErrLiveOff
	}
	cfg, err := r.store.Connection(ctx)
	if err != nil {
		return LiveStatus{}, err
	}
	view := LiveStatus{Mode: "read_only", Version: cfg.Version, Configured: cfg.Encrypted != "", Enabled: cfg.Enabled, KeyReady: len(r.key) > 0}
	view.Webhook = r.hookStatus(cfg)
	if id, _, err := r.credentials(cfg); err == nil {
		view.Readable = true
		view.Suffix = id[len(id)-6:]
	}
	return view, nil
}

type MerchantInput struct {
	Version *uint64 `json:"version"`
	Action  string  `json:"action"`
	AppID   string  `json:"app_id"`
	Secret  string  `json:"app_secret"`
}

type AccessInput struct {
	Version *uint64 `json:"version"`
	Enabled *bool   `json:"enabled"`
}

func (r *ReadOnly) current(ctx context.Context, actor uint, version *uint64) (d.LiveConfig, error) {
	if actor == 0 || r == nil {
		return d.LiveConfig{}, d.ErrLiveOff
	}
	if version == nil {
		return d.LiveConfig{}, d.ErrInvalid
	}
	cfg, err := r.store.Connection(ctx)
	if err != nil {
		return d.LiveConfig{}, err
	}
	if cfg.Version != *version {
		return d.LiveConfig{}, d.ErrLiveChanged
	}
	return cfg, nil
}

func (r *ReadOnly) SaveMerchant(ctx context.Context, actor uint, in MerchantInput) error {
	cfg, err := r.current(ctx, actor, in.Version)
	if err != nil {
		return err
	}
	switch in.Action {
	case "clear":
		if in.AppID != "" || in.Secret != "" {
			return d.ErrInvalid
		}
		cfg.Encrypted = ""
	case "save", "replace":
		if (in.Action == "replace") != (cfg.Encrypted != "") || !appIDPattern.MatchString(in.AppID) || !secretPattern.MatchString(in.Secret) {
			return d.ErrInvalid
		}
		if len(r.key) == 0 {
			return d.ErrLiveKey
		}
		cfg.Encrypted, err = crypto.Encrypt(r.key, in.AppID+":"+in.Secret)
		if err != nil {
			return d.ErrLiveKey
		}
	default:
		return d.ErrInvalid
	}
	cfg.Enabled = false
	cfg.WebhookEnabled = false
	cfg.WebhookEncrypted = ""
	cfg.UpdatedBy = actor
	return r.store.SaveConnection(ctx, cfg)
}

func (r *ReadOnly) SetAccess(ctx context.Context, actor uint, in AccessInput) error {
	if in.Enabled == nil {
		return d.ErrInvalid
	}
	cfg, err := r.current(ctx, actor, in.Version)
	if err != nil {
		return err
	}
	if *in.Enabled {
		if _, _, err := r.credentials(cfg); err != nil {
			return err
		}
	}
	cfg.Enabled = *in.Enabled
	if !cfg.Enabled {
		cfg.WebhookEnabled = false
	}
	cfg.UpdatedBy = actor
	return r.store.SaveConnection(ctx, cfg)
}

type Snapshot struct {
	AsOf time.Time `json:"as_of"`
	Data any       `json:"data"`
}

// Query does not persist responses or affect local order state. Check the
// version on both sides of the network call so an in-flight read cannot
// display old merchant data after key rotation or shutdown.
func (r *ReadOnly) Query(ctx context.Context, actor uint, version uint64, resource string, page int, orderID string) (Snapshot, error) {
	cfg, err := r.current(ctx, actor, &version)
	if err != nil {
		return Snapshot{}, err
	}
	if !cfg.Enabled {
		return Snapshot{}, d.ErrLiveOff
	}
	id, secret, err := r.credentials(cfg)
	if err != nil {
		return Snapshot{}, err
	}
	client := r.factory(id, secret)
	var data any
	switch resource {
	case "plans":
		data, err = client.Plans(ctx)
	case "products":
		data, err = client.Products(ctx)
	case "quotes":
		data, err = client.Quotes(ctx)
	case "balance":
		data, err = client.Balance(ctx)
	case "orders":
		data, err = client.Orders(ctx, page)
	case "order":
		data, err = client.Order(ctx, orderID)
	default:
		return Snapshot{}, d.ErrInvalid
	}
	if err != nil {
		return Snapshot{}, err
	}
	if _, err := r.current(ctx, actor, &version); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{AsOf: time.Now().UTC(), Data: data}, nil
}
