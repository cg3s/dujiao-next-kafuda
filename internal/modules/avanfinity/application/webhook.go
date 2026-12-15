package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/crypto"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/google/uuid"
)

const HookPath = "/webhooks/avanfinity/default"

var (
	hookID   = regexp.MustCompile("^evt_[0-9a-f]{8}(_[0-9a-f]{8}){3}$")
	hookKey  = regexp.MustCompile("^whsec_[0-9a-f]{64}$")
	hookSig  = regexp.MustCompile("^v1=[0-9a-f]{64}$")
	hookTime = regexp.MustCompile("^[0-9]{10,19}$")
)

type HookStatus struct {
	Path       string `json:"path"`
	Enabled    bool   `json:"enabled"`
	Configured bool   `json:"configured"`
	Readable   bool   `json:"readable"`
}

func (r *ReadOnly) signingSecret(cfg d.LiveConfig) (string, error) {
	if cfg.WebhookEncrypted == "" || len(r.webhookKey) == 0 {
		return "", d.ErrLiveKey
	}
	key, err := crypto.Decrypt(r.webhookKey, cfg.WebhookEncrypted)
	if err != nil || !hookKey.MatchString(key) {
		return "", d.ErrLiveKey
	}
	return key, nil
}

func (r *ReadOnly) hookStatus(cfg d.LiveConfig) HookStatus {
	_, err := r.signingSecret(cfg)
	return HookStatus{Path: "/api/v1" + HookPath, Enabled: cfg.WebhookEnabled, Configured: cfg.WebhookEncrypted != "", Readable: err == nil}
}

type HookInput struct {
	Version *uint64 `json:"version"`
	Action  string  `json:"action"`
	Secret  string  `json:"webhook_secret"`
}

func (r *ReadOnly) ConfigureHook(ctx context.Context, actor uint, in HookInput) error {
	cfg, err := r.current(ctx, actor, in.Version)
	if err != nil {
		return err
	}
	if in.Action != "save" && in.Action != "replace" && in.Secret != "" {
		return d.ErrInvalid
	}
	switch in.Action {
	case "clear":
		cfg.WebhookEncrypted = ""
		cfg.WebhookEnabled = false
	case "disable":
		cfg.WebhookEnabled = false
	case "enable":
		if !cfg.Enabled {
			return d.ErrLiveOff
		}
		if _, _, err := r.credentials(cfg); err != nil {
			return err
		}
		if _, err := r.signingSecret(cfg); err != nil {
			return err
		}
		cfg.WebhookEnabled = true
	case "save", "replace":
		if !hookKey.MatchString(in.Secret) || (in.Action == "replace") != (cfg.WebhookEncrypted != "") {
			return d.ErrInvalid
		}
		if _, _, err := r.credentials(cfg); err != nil {
			return err
		}
		// Rotation revokes the old secret immediately. A previous in-flight
		// delivery may retry with a new timestamp and signature.
		cfg.WebhookEncrypted, err = crypto.Encrypt(r.webhookKey, in.Secret)
		if err != nil {
			return d.ErrLiveKey
		}
	default:
		return d.ErrInvalid
	}
	cfg.UpdatedBy = actor
	if err := r.store.SaveConnection(ctx, cfg); err != nil {
		return err
	}
	if cfg.WebhookEnabled {
		r.signal()
	}
	return nil
}

func merchantScope(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}

type Delivery struct {
	ID, Timestamp, Signature string
	Body                     []byte
}

func (msg Delivery) verify(secret string, now int64) bool {
	if !hookID.MatchString(msg.ID) || !hookTime.MatchString(msg.Timestamp) || !hookSig.MatchString(msg.Signature) {
		return false
	}
	ts, err := strconv.ParseInt(msg.Timestamp, 10, 64)
	if err != nil || ts < now-300 || ts > now+300 {
		return false
	}
	sig, err := hex.DecodeString(msg.Signature[3:])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(msg.Timestamp + "."))
	mac.Write(msg.Body)
	return hmac.Equal(mac.Sum(nil), sig)
}

func canonicalUUID(raw string) string {
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil || !strings.EqualFold(raw, id.String()) {
		return ""
	}
	return id.String()
}

func (msg Delivery) event() (*d.WebhookEvent, error) {
	var envelope struct {
		ID        string    `json:"id"`
		Type      string    `json:"type"`
		Version   string    `json:"apiVersion"`
		CreatedAt time.Time `json:"createdAt"`
		Data      struct {
			Object json.RawMessage `json:"object"`
		} `json:"data"`
	}
	if json.Unmarshal(msg.Body, &envelope) != nil || envelope.ID != msg.ID || envelope.Version != "2026-08-01" ||
		envelope.CreatedAt.IsZero() || envelope.Type == "" || len(envelope.Data.Object) == 0 {
		return nil, d.ErrInvalid
	}
	e := &d.WebhookEvent{EventID: msg.ID, Topic: envelope.Type}
	switch envelope.Type {
	case "webhook.test":
		var test map[string]bool
		if json.Unmarshal(envelope.Data.Object, &test) != nil || len(test) != 1 || !test["test"] {
			return nil, d.ErrInvalid
		}
		e.State = d.HookTest
		return e, nil
	case "openai.direct.updated", "openai.direct.progress", "openai.direct.completed", "openai.direct.failed", "openai.direct.cancelled":
	default:
		// A merchant key can also receive unrelated wallet, card or CDK events.
		return nil, nil
	}
	var obj struct {
		EventID  string `json:"eventId"`
		OrderID  string `json:"orderId"`
		Revision *int64 `json:"revision"`
		Order    *struct {
			ID       string `json:"id"`
			Revision *int64 `json:"revision"`
		} `json:"order"`
	}
	if json.Unmarshal(envelope.Data.Object, &obj) != nil || canonicalUUID(obj.EventID) == "" {
		return nil, d.ErrInvalid
	}
	if obj.Order != nil {
		if obj.OrderID != "" && obj.Order.ID != "" && !strings.EqualFold(obj.OrderID, obj.Order.ID) {
			return nil, d.ErrInvalid
		}
		if obj.OrderID == "" {
			obj.OrderID = obj.Order.ID
		}
		if obj.Revision != nil && obj.Order.Revision != nil && *obj.Revision != *obj.Order.Revision {
			return nil, d.ErrInvalid
		}
		if obj.Revision == nil {
			obj.Revision = obj.Order.Revision
		}
	}
	if obj.Revision != nil && *obj.Revision < 0 {
		return nil, d.ErrInvalid
	}
	e.Revision = obj.Revision
	if obj.OrderID == "" {
		e.State = d.HookUnlinked
	} else {
		e.OrderID = canonicalUUID(obj.OrderID)
		if e.OrderID == "" {
			return nil, d.ErrInvalid
		}
		e.State = d.HookPending
	}
	return e, nil
}

func (r *ReadOnly) Receive(ctx context.Context, msg Delivery) error {
	if r == nil {
		return d.ErrLiveOff
	}
	cfg, err := r.store.Connection(ctx)
	if err != nil {
		return err
	}
	if !cfg.Enabled || !cfg.WebhookEnabled {
		return d.ErrLiveOff
	}
	secret, err := r.signingSecret(cfg)
	if err != nil {
		return err
	}
	if !msg.verify(secret, time.Now().Unix()) {
		return d.ErrSignature
	}
	e, err := msg.event()
	if err != nil || e == nil {
		return err
	}
	id, _, err := r.credentials(cfg)
	if err != nil {
		return err
	}
	e.Merchant = merchantScope(id)
	if err := r.store.RecordEvent(ctx, cfg.Version, e); err != nil {
		return err
	}
	if e.State == d.HookPending {
		r.signal()
	}
	return nil
}

func (r *ReadOnly) Events(ctx context.Context, actor uint, version uint64) (d.WebhookHistory, error) {
	cfg, err := r.current(ctx, actor, &version)
	if err != nil {
		return d.WebhookHistory{}, err
	}
	id, _, err := r.credentials(cfg)
	if err != nil {
		return d.WebhookHistory{}, err
	}
	data, err := r.store.History(ctx, merchantScope(id))
	if err != nil {
		return d.WebhookHistory{}, err
	}
	if _, err := r.current(ctx, actor, &version); err != nil {
		return d.WebhookHistory{}, err
	}
	return data, nil
}

type RetryInput struct {
	Version *uint64 `json:"version"`
	EventID string  `json:"event_id"`
}

func (r *ReadOnly) Retry(ctx context.Context, actor uint, in RetryInput) error {
	cfg, err := r.current(ctx, actor, in.Version)
	if err != nil {
		return err
	}
	if !cfg.Enabled || !cfg.WebhookEnabled {
		return d.ErrLiveOff
	}
	if !hookID.MatchString(in.EventID) {
		return d.ErrInvalid
	}
	id, _, err := r.credentials(cfg)
	if err != nil {
		return err
	}
	if err := r.store.RetryEvent(ctx, cfg.Version, merchantScope(id), in.EventID); err != nil {
		return err
	}
	r.signal()
	return nil
}
