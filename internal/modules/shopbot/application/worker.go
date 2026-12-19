package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
)

// Exactly one HTTP instance polls a bot. The database lease also fences
// responses from an old configuration when an operator changes the token.
type Worker struct {
	s         *Service
	owner     string
	done      chan struct{}
	prepared  uint
	lastCheck int64
	window    int64
	requests  map[int64]int
}

func NewWorker(s *Service) *Worker {
	var id [16]byte
	rand.Read(id[:])
	return &Worker{s: s, owner: hex.EncodeToString(id[:]), done: make(chan struct{})}
}
func (*Worker) Name() string { return "telegram-store-assistant" }
func (w *Worker) Stop(ctx context.Context) error {
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *Worker) Start(ctx context.Context) error {
	defer close(w.done)
	var version uint
	defer func() {
		if version != 0 {
			_ = w.s.store.Release(version, w.owner)
		}
	}()
	for ctx.Err() == nil {
		c, err := w.s.store.Config()
		delay := 15 * time.Second
		if err == nil && c.Enabled {
			now := time.Now().Unix()
			if c.Worker != "" && c.Worker != w.owner && c.LeaseUntil > now {
				delay = 10 * time.Second
			} else if err = w.s.store.Lease(c.Version, w.owner, now); err == nil {
				version = c.Version
				c.Worker = w.owner
				delay = 0
				err = w.poll(ctx, c)
				if err != nil && ctx.Err() == nil {
					if errors.Is(err, contract.ErrStale) {
						continue
					}
					w.prepared = 0
					problem, pause := failure(err)
					delay = pause
					_ = w.s.store.Report(c.Version, w.owner, 0, problem)
				}
			}
		}
		if delay == 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-w.s.wake:
		case <-time.After(delay):
		}
	}
	return nil
}

func failure(err error) (string, time.Duration) {
	var retry *contract.RetryError
	switch {
	case errors.Is(err, contract.ErrToken):
		return "token_invalid", time.Minute
	case errors.Is(err, ErrWebhook):
		return "webhook_active", time.Minute
	case errors.Is(err, contract.ErrConflict):
		return "conflict", time.Minute
	case errors.Is(err, ErrStorage):
		return "storage", 15 * time.Second
	case errors.As(err, &retry):
		return "network", max(time.Second, retry.After)
	default:
		return "network", 10 * time.Second
	}
}

func (w *Worker) poll(ctx context.Context, c domain.Config) error {
	s := w.s
	token, err := s.token(c, "")
	if err != nil {
		return err
	}
	// Bound the whole iteration below the lease lifetime, including long poll
	// and replies. An unprocessed tail is redelivered on the next iteration.
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	timeout := 12
	if w.prepared != c.Version {
		info, err := s.telegram.Inspect(ctx, token)
		if err != nil {
			return err
		}
		if info.WebhookActive {
			return ErrWebhook
		}
		if info.ID != c.BotID || c.BotID <= 0 {
			return contract.ErrToken
		}
		// Detect a polling conflict before publishing the private command menu.
		timeout = 0
	}
	// Telegram can randomize update IDs after a week without new messages.
	if c.LastUpdateAt > 0 && c.LastUpdateAt < time.Now().Unix()-7*86400 {
		c.NextOffset = 0
	}
	batch, err := s.telegram.Updates(ctx, token, c.NextOffset, timeout)
	if err != nil {
		return err
	}
	if err = s.store.Report(c.Version, w.owner, time.Now().Unix(), ""); err != nil {
		if errors.Is(err, contract.ErrStale) {
			return err
		}
		return ErrStorage
	}
	if w.prepared != c.Version {
		if err = s.telegram.SetCommands(ctx, token, "", s.menu("zh-CN")); err != nil {
			return err
		}
		if err = s.telegram.SetCommands(ctx, token, "en", s.menu("en-US")); err != nil {
			return err
		}
		w.prepared = c.Version
	}
	if len(batch) == 0 {
		return w.notifications(ctx, c, token)
	}
	content := s.loadContent(&c)
	for _, u := range batch {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if u.ID < c.NextOffset {
			continue
		}
		now := time.Now().Unix()
		// Claim a Telegram update before performing any side effects. A crashed
		// process cannot replay a support message or a subscription command.
		if err = s.store.Advance(c.Version, w.owner, now, u.ID+1); err != nil {
			if errors.Is(err, contract.ErrStale) {
				return err
			}
			return ErrStorage
		}
		c.NextOffset = u.ID + 1
		if u.FromID <= 0 || u.SentAt < c.ActivatedAt || (strings.TrimSpace(u.Text) == "" && u.CallbackID == "") {
			continue
		}
		if w.window != now/60 {
			w.window = now / 60
			w.requests = map[int64]int{}
		}
		cmd, _ := split(u.Text)
		stop := strings.EqualFold(cmd, "/stop") || strings.EqualFold(cmd, "/stop@"+c.BotUsername)
		if !stop && w.requests[u.FromID] >= 20 {
			continue
		}
		w.requests[u.FromID]++
		if u.CallbackID != "" && strings.HasPrefix(u.CallbackData, "shop:") {
			if api, ok := s.telegram.(contract.StaffTelegram); ok {
				_ = api.AnswerCallback(ctx, token, u.CallbackID)
			}
		} else if handled, staffErr := s.handleStaff(ctx, c, token, u); handled {
			if staffErr != nil && !errors.Is(staffErr, contract.ErrBlocked) {
				return staffErr
			}
			continue
		}
		m := s.customerReply(c, content, u, now)
		if m.Text == "" {
			continue
		}
		if err = s.telegram.Send(ctx, token, m); errors.Is(err, contract.ErrBlocked) {
			if err = s.store.Forget(c.BotID, u.FromID); err != nil {
				return ErrStorage
			}
		} else if err != nil {
			return err
		}
	}
	return w.notifications(ctx, c, token)
}

func (w *Worker) notifications(ctx context.Context, c domain.Config, token string) error {
	s := w.s
	now := time.Now().Unix()
	if c.NotificationsEnabled && w.lastCheck+10 <= now {
		w.lastCheck = now
		return s.notify(ctx, c, token, now)
	}
	return nil
}
