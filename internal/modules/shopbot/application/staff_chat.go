package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
)

// The 41-byte signed payload fits Telegram's 64-byte callback_data limit.
// Action IDs are part of the wire format; never reuse a retired number.
const (
	desk byte = iota + 1
	pending
	mine
	overdue
	stats
	templates
	preferences
	ticket
	claim
	reply
	waitCustomer
	resolve
	history
	order
	image
	agents
	chooseAgent
	transfer
	previewTemplate
	sendTemplate
	changeCreated
	changeReply
	changeOverdue
)

type intent struct {
	op               byte
	id, version, arg uint
}
type staffChat struct {
	*Service
	c     domain.Config
	b     domain.StaffBinding
	actor contract.StaffIdentity
	lang  string
}

func (d staffChat) t(key string) string { return d.translate(d.lang, "shopstaff."+key) }
func (d staffChat) msg(text string) contract.Message {
	return contract.Message{ChatID: d.b.ChatID, Text: text, Protect: true}
}
func (d staffChat) sign(raw []byte) []byte {
	h := hmac.New(sha256.New, d.key)
	fmt.Fprintf(h, "shopstaff:%d:%d:%d:%d:%d:%s:", d.c.BotID, d.c.Version, d.b.ID, d.b.AdminID, d.b.ChatID, d.b.Nonce)
	h.Write(raw)
	return h.Sum(nil)[:12]
}
func (d staffChat) button(m *contract.Message, label string, a intent) {
	raw := make([]byte, 29, 41)
	raw[0] = a.op
	binary.BigEndian.PutUint32(raw[1:], uint32(time.Now().Add(24*time.Hour).Unix()))
	binary.BigEndian.PutUint64(raw[5:], uint64(a.id))
	binary.BigEndian.PutUint64(raw[13:], uint64(a.version))
	binary.BigEndian.PutUint64(raw[21:], uint64(a.arg))
	data := base64.RawURLEncoding.EncodeToString(append(raw, d.sign(raw)...))
	m.Buttons = append(m.Buttons, contract.Button{Text: short(label, 56), Data: data})
}
func (d staffChat) decode(data string) (intent, error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(data)
	if err != nil || len(raw) != 41 || !hmac.Equal(raw[29:], d.sign(raw[:29])) || int64(binary.BigEndian.Uint32(raw[1:])) <= time.Now().Unix() {
		return intent{}, contract.ErrStale
	}
	return intent{raw[0], uint(binary.BigEndian.Uint64(raw[5:])), uint(binary.BigEndian.Uint64(raw[13:])), uint(binary.BigEndian.Uint64(raw[21:]))}, nil
}

func (s *Service) staffChat(c domain.Config, chatID int64, lang string) (staffChat, error) {
	var d staffChat
	if !staffOn(c) || chatID <= 0 || len(s.key) == 0 {
		return d, contract.ErrDenied
	}
	b, err := s.store.BoundChat(c.BotID, chatID)
	if err != nil {
		return d, ErrStorage
	}
	if b == nil {
		return d, contract.ErrDenied
	}
	actor, err := s.validateBinding(*b)
	if err != nil {
		return d, err
	}
	if lang == "" {
		lang = b.Locale
	}
	return staffChat{Service: s, c: c, b: *b, actor: actor, lang: locale(lang)}, nil
}

// Recheck following a potentially long read and immediately before sending
// private content. Role and version checks are also applied by each adapter.
func (d staffChat) current() error {
	c, err := d.store.Config()
	if err != nil {
		return ErrStorage
	}
	if c.Version != d.c.Version || !staffOn(c) || c.BotID != d.c.BotID {
		return contract.ErrStale
	}
	b, err := d.store.BoundChat(c.BotID, d.b.ChatID)
	if err != nil {
		return ErrStorage
	}
	if b == nil || b.ID != d.b.ID || b.Nonce != d.b.Nonce {
		return contract.ErrDenied
	}
	_, err = d.validateBinding(*b)
	return err
}
func staffError(err error) string {
	switch {
	case errors.Is(err, contract.ErrDenied):
		return "denied"
	case errors.Is(err, contract.ErrStale), errors.Is(err, contract.ErrTicketChanged):
		return "stale"
	case errors.Is(err, contract.ErrTaken):
		return "taken"
	case errors.Is(err, contract.ErrSensitive):
		return "sensitive"
	case errors.Is(err, contract.ErrInvalidInput):
		return "invalid"
	default:
		return "unavailable"
	}
}

var staffCommands = map[string]byte{"/admin": desk, "/pending": pending, "/mine": mine, "/overdue": overdue, "/stats": stats, "/quick": templates}

func (s *Service) handleStaff(ctx context.Context, c domain.Config, token string, u contract.Update) (bool, error) {
	raw, arg := split(u.Text)
	cmd, to, at := strings.Cut(strings.ToLower(raw), "@")
	if at && !strings.EqualFold(to, c.BotUsername) && u.ReplyTo == 0 {
		return false, nil
	}
	op := staffCommands[cmd]
	linking := cmd == "/start" && strings.HasPrefix(arg, "staff_")
	if !linking && op == 0 && u.CallbackID == "" && u.ReplyTo == 0 {
		return false, nil
	}
	if u.ReplyTo > 0 && op == 0 && u.CallbackID == "" && !linking {
		// Ordinary customers can still quote a message when using member
		// commands. A staff prompt may never fall through to a buyer write.
		if cmd == "/stop" || !staffOn(c) {
			return false, nil
		}
		b, err := s.store.BoundChat(c.BotID, u.FromID)
		if err != nil {
			return true, ErrStorage
		}
		if b == nil {
			return false, nil
		}
	}
	api, ok := s.telegram.(contract.StaffTelegram)
	if !ok {
		return true, nil
	}
	if u.CallbackID != "" {
		// Expired callback acknowledgements must not invalidate the action.
		_ = api.AnswerCallback(ctx, token, u.CallbackID)
	}
	send := func(key string) error {
		return s.telegram.Send(ctx, token, contract.Message{ChatID: u.FromID, Protect: true, Text: s.translate(locale(u.Language), "shopstaff."+key)})
	}
	if linking {
		if s.openStaffLink(c, u, arg) {
			return true, send("confirm")
		}
		return true, send("bad_link")
	}
	d, err := s.staffChat(c, u.FromID, u.Language)
	if err != nil {
		return true, send(staffError(err))
	}
	a := intent{op: op}
	if u.CallbackID != "" {
		a, err = d.decode(u.CallbackData)
		if err != nil {
			return true, send("stale")
		}
	}
	var m contract.Message
	switch {
	case u.ReplyTo > 0:
		m, err = d.answerPrompt(ctx, u)
	case a.id != 0:
		m, err = d.detail(ctx, u, a)
	default:
		m, err = d.home(a)
	}
	if err != nil {
		return true, send(staffError(err))
	}
	if err = d.current(); err != nil {
		return true, send(staffError(err))
	}
	if m.ForceReply {
		mid, err := api.SendTracked(ctx, token, m)
		if err != nil {
			return true, err
		}
		action := map[byte]string{reply: "processing", waitCustomer: "waiting_customer", resolve: "resolved"}[a.op]
		if mid <= 0 || action == "" {
			return true, send("stale")
		}
		p := domain.StaffPrompt{BindingID: d.b.ID, MessageID: mid, ConfigVersion: c.Version, TicketID: a.id, Version: a.version, Action: action, ExpiresAt: time.Now().UTC().Add(10 * time.Minute)}
		if err = s.store.Remember(p); err != nil {
			return true, send("stale")
		}
		return true, nil
	}
	if m.Text == "" {
		return true, nil
	}
	return true, s.telegram.Send(ctx, token, m)
}

func (d staffChat) home(a intent) (contract.Message, error) {
	m := d.msg("")
	page := max(1, int(a.arg))
	switch a.op {
	case desk, stats:
		q, err := d.staff.Queue(d.actor, "all", 1)
		if err != nil {
			return m, err
		}
		if a.op == stats && !q.CanStats {
			return m, contract.ErrDenied
		}
		m.Text = d.t("desk") + "\n\n" + fmt.Sprintf(d.t("counts"), q.Pending, q.Processing, q.Mine, q.Overdue)
		if q.CanStats {
			m.Text += "\n" + fmt.Sprintf(d.t("resolved_today"), q.ResolvedToday)
		}
		d.button(&m, d.t("pending"), intent{op: pending})
		d.button(&m, d.t("mine"), intent{op: mine})
		d.button(&m, d.t("overdue"), intent{op: overdue})
		if q.CanStats {
			d.button(&m, d.t("stats"), intent{op: stats})
		}
		d.button(&m, d.t("templates"), intent{op: templates})
		d.button(&m, d.t("preferences"), intent{op: preferences})
		return m, nil
	case pending, mine, overdue:
		name := map[byte]string{pending: "pending", mine: "mine", overdue: "overdue"}[a.op]
		q, err := d.staff.Queue(d.actor, name, page)
		if err != nil {
			return m, err
		}
		m.Text = fmt.Sprintf("%s · %d", d.t(name), q.Total)
		if len(q.Items) == 0 {
			m.Text += "\n" + d.t("empty")
		}
		for _, row := range q.Items {
			label := row.Number
			if row.Overdue {
				label = "🔴 " + label
			}
			m.Text += "\n\n" + label + "\n" + d.t("business."+row.Business) + " · " + d.translate(d.lang, "ticket.status."+row.Status)
			d.button(&m, label, intent{op: ticket, id: row.ID})
		}
		if page > 1 {
			d.button(&m, d.t("prev"), intent{op: a.op, arg: uint(page - 1)})
		}
		if int64(page*5) < q.Total {
			d.button(&m, d.t("next"), intent{op: a.op, arg: uint(page + 1)})
		}
	case templates, previewTemplate:
		return d.quick(a)
	case preferences, changeCreated, changeReply, changeOverdue:
		p := d.b.StaffPreferences
		if a.op != preferences {
			if err := d.current(); err != nil {
				return m, err
			}
			value := a.arg == 1
			switch a.op {
			case changeCreated:
				p.Created = value
			case changeReply:
				p.Reply = value
			case changeOverdue:
				p.Overdue = value
			}
			if err := d.store.ChangePreferences(d.b.ID, p, audit(d.actor, "preferences", "")); err != nil {
				return m, err
			}
		}
		m.Text = d.t("preferences") + "\n" + d.t("prefs_hint")
		for _, row := range []struct {
			op    byte
			label string
			on    bool
		}{{changeCreated, "created", p.Created}, {changeReply, "replied", p.Reply}, {changeOverdue, "overdue", p.Overdue}} {
			prefix, next := "○ ", uint(1)
			if row.on {
				prefix, next = "✓ ", 0
			}
			d.button(&m, prefix+d.t(row.label), intent{op: row.op, arg: next})
		}
	default:
		return m, contract.ErrStale
	}
	d.button(&m, d.t("desk"), intent{op: desk})
	return m, nil
}
