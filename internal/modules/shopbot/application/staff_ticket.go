package application

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
)

func (d staffChat) card(t contract.StaffTicket) contract.Message {
	m := d.msg(t.Number + " · " + d.translate(d.lang, "ticket.status."+t.Status))
	name := t.Customer
	if name == "" {
		name = d.t("guest")
	}
	m.Text += "\n" + d.t("business."+t.Business) + " · " + name
	if t.Product != "" {
		m.Text += "\n" + short(t.Product, 100)
	}
	if t.CanOrder && t.Amount != "" {
		m.Text += " · " + short(t.Amount, 64)
	}
	if t.CanHistory && t.Preview != "" {
		m.Text += "\n\n" + d.t("latest") + "\n" + short(t.Preview, 800)
	}
	add := func(label string, op byte) { d.button(&m, d.t(label), intent{op: op, id: t.ID, version: t.Version}) }
	if t.CanClaim {
		add("claim", claim)
	}
	if t.CanReply {
		add("reply", reply)
	}
	if t.CanOrder {
		add("order", order)
	}
	if t.CanHistory {
		add("history", history)
	}
	if t.CanAssign {
		add("agents", agents)
	}
	if t.CanReply {
		add("resolve", resolve)
		add("wait", waitCustomer)
		add("templates", templates)
	}
	d.button(&m, d.t("desk"), intent{op: desk})
	return m
}

func (d staffChat) detail(ctx context.Context, u contract.Update, a intent) (contract.Message, error) {
	m := d.msg("")
	t, err := d.staff.Ticket(ctx, d.actor, a.id)
	if err != nil {
		return m, err
	}
	if a.op == ticket {
		return d.card(t), nil
	}
	if t.Version != a.version {
		m = d.card(t)
		m.Text = d.t("changed") + "\n\n" + m.Text
		return m, nil
	}
	switch a.op {
	case claim:
		if !t.CanClaim {
			return m, contract.ErrTaken
		}
		return d.write(ctx, u, t, "claim", "", 0)
	case reply, waitCustomer, resolve:
		if !t.CanReply {
			return m, contract.ErrDenied
		}
		label := map[byte]string{reply: "reply", waitCustomer: "wait", resolve: "resolve"}[a.op]
		m.Text = d.t(label) + " · " + t.Number + "\n\n" + d.t("prompt")
		m.ForceReply = true
		return m, nil
	case order:
		if !t.CanOrder {
			return m, contract.ErrDenied
		}
		row, err := d.staff.Order(ctx, d.actor, t.ID)
		if err != nil {
			return m, err
		}
		m.Text = d.t("order") + " · " + row.Number + "\n" + d.translate(d.lang, "order.status."+row.Status) + " · " + row.Amount
		if row.Product != "" {
			m.Text += "\n" + short(row.Product, 100)
		}
		if row.Region != "" {
			m.Text += "\n" + short(row.Region, 80)
		}
		if err = d.store.Log(audit(d.actor, "order", t.Number)); err != nil {
			return m, ErrStorage
		}
	case history:
		if !t.CanHistory {
			return m, contract.ErrDenied
		}
		h, err := d.staff.History(d.actor, t.ID, a.arg)
		if err != nil {
			return m, err
		}
		m.Text = d.t("history") + " · " + t.Number
		for _, line := range h.Lines {
			role := d.t("customer")
			if line.Staff {
				role = d.t("agent")
			}
			m.Text += fmt.Sprintf("\n\n#%d · %s\n%s", line.Seq, role, short(line.Body, 590))
			if d.c.StaffAttachments && t.CanAttach {
				for i, img := range line.Images {
					d.button(&m, fmt.Sprintf("📎 #%d · %d", line.Seq, i+1), intent{image, t.ID, t.Version, img})
				}
			}
		}
		if h.Before != 0 {
			d.button(&m, d.t("older"), intent{history, t.ID, t.Version, h.Before})
		}
		if err = d.store.Log(audit(d.actor, "history", t.Number)); err != nil {
			return m, ErrStorage
		}
	case image:
		if !d.c.StaffAttachments || !t.CanAttach {
			return m, contract.ErrDenied
		}
		bytes, mime, err := d.staff.Attachment(d.actor, t.ID, a.arg)
		if err != nil {
			return m, err
		}
		if err = d.current(); err != nil {
			return m, err
		}
		if err = d.store.Log(audit(d.actor, "attachment", t.Number)); err != nil {
			return m, ErrStorage
		}
		api, ok := d.telegram.(contract.StaffTelegram)
		if !ok {
			return m, contract.ErrUnavailable
		}
		token, err := d.token(d.c, "")
		if err != nil {
			return m, err
		}
		return m, api.SendImage(ctx, token, d.b.ChatID, bytes, mime)
	case agents, chooseAgent, transfer:
		if !t.CanAssign {
			return m, contract.ErrDenied
		}
		candidates, err := d.staff.Agents(d.actor)
		if err != nil {
			return m, err
		}
		if a.op == agents {
			m.Text = d.t("agents") + " · " + t.Number
			if len(candidates) == 0 {
				m.Text += "\n" + d.t("empty")
			}
			offset := min(int(a.arg), len(candidates))
			for _, candidate := range candidates[offset:min(offset+8, len(candidates))] {
				if candidate.ID != t.AssigneeID {
					d.button(&m, candidate.Name, intent{chooseAgent, t.ID, t.Version, candidate.ID})
				}
			}
			if offset+8 < len(candidates) {
				d.button(&m, d.t("next"), intent{agents, t.ID, t.Version, uint(offset + 8)})
			}
		} else {
			var name string
			for _, candidate := range candidates {
				if candidate.ID == a.arg {
					name = candidate.Name
				}
			}
			if name == "" || a.arg == t.AssigneeID {
				return m, contract.ErrStale
			}
			if a.op == transfer {
				return d.write(ctx, u, t, "assign", d.t("assign_reason"), a.arg)
			}
			m.Text = fmt.Sprintf(d.t("confirm_transfer"), t.Number, name)
			d.button(&m, d.t("transfer"), intent{transfer, t.ID, t.Version, a.arg})
		}
	case templates, previewTemplate, sendTemplate:
		if !t.CanReply {
			return m, contract.ErrDenied
		}
		if a.op != sendTemplate {
			return d.quick(a)
		}
		item, err := d.template(a.arg)
		if err != nil {
			return m, err
		}
		return d.write(ctx, u, t, "processing", item.Body, 0)
	default:
		return m, contract.ErrStale
	}
	d.button(&m, d.t("back"), intent{op: ticket, id: t.ID})
	return m, nil
}

func templateKey(item contract.StaffTemplate) uint {
	h := sha256.Sum256([]byte(item.Title + "\x00" + item.Body))
	return uint(binary.BigEndian.Uint64(h[:]))
}
func (d staffChat) template(key uint) (contract.StaffTemplate, error) {
	rows, err := d.staff.Templates(d.actor)
	if err != nil {
		return contract.StaffTemplate{}, err
	}
	for _, row := range rows {
		if templateKey(row) == key && !tokenInText.MatchString(row.Body) {
			return row, nil
		}
	}
	return contract.StaffTemplate{}, contract.ErrStale
}
func (d staffChat) quick(a intent) (contract.Message, error) {
	m := d.msg(d.t("templates"))
	if a.op == previewTemplate {
		r, err := d.template(a.arg)
		if err != nil {
			return m, err
		}
		m.Text += " · " + short(r.Title, 64) + "\n\n" + r.Body
		if a.id != 0 {
			d.button(&m, d.t("send"), intent{sendTemplate, a.id, a.version, a.arg})
		}
	} else {
		rows, err := d.staff.Templates(d.actor)
		if err != nil {
			return m, err
		}
		if a.id == 0 {
			m.Text += "\n" + d.t("template_hint")
		}
		if len(rows) == 0 {
			m.Text += "\n" + d.t("empty")
		}
		start := min(len(rows), int(a.arg))
		for _, row := range rows[start:min(start+8, len(rows))] {
			if tokenInText.MatchString(row.Body) || tokenInText.MatchString(row.Title) {
				continue
			}
			d.button(&m, row.Title, intent{previewTemplate, a.id, a.version, templateKey(row)})
		}
		if start > 0 {
			d.button(&m, d.t("prev"), intent{templates, a.id, a.version, uint(max(start-8, 0))})
		}
		if start+8 < len(rows) {
			d.button(&m, d.t("next"), intent{templates, a.id, a.version, uint(start + 8)})
		}
	}
	if a.op == previewTemplate {
		d.button(&m, d.t("templates"), intent{templates, a.id, a.version, 0})
	}
	if a.id != 0 {
		d.button(&m, d.t("back"), intent{op: ticket, id: a.id})
	} else {
		d.button(&m, d.t("desk"), intent{op: desk})
	}
	return m, nil
}
func (d staffChat) answerPrompt(ctx context.Context, u contract.Update) (contract.Message, error) {
	p, err := d.store.TakePrompt(d.b.ID, d.c.Version, u.ReplyTo, time.Now().UTC())
	if err != nil {
		return contract.Message{}, err
	}
	body := strings.TrimSpace(u.Text)
	if body == "" || strings.HasPrefix(body, "/") {
		return d.msg(d.t("cancel")), nil
	}
	t, err := d.staff.Ticket(ctx, d.actor, p.TicketID)
	if err != nil {
		return contract.Message{}, err
	}
	if t.Version != p.Version {
		return contract.Message{}, contract.ErrTicketChanged
	}
	if !t.CanReply {
		return contract.Message{}, contract.ErrDenied
	}
	return d.write(ctx, u, t, p.Action, body, 0)
}
func (d staffChat) write(ctx context.Context, u contract.Update, t contract.StaffTicket, action, body string, to uint) (contract.Message, error) {
	if tokenInText.MatchString(body) {
		return contract.Message{}, contract.ErrSensitive
	}
	if err := d.current(); err != nil {
		return contract.Message{}, err
	}
	req := contract.StaffAction{TicketID: t.ID, Version: t.Version, Action: action, Body: body, AssigneeID: to, RequestID: fmt.Sprintf("tgstaff:%d:%d", d.c.BotID, u.ID)}
	if err := d.staff.Execute(d.actor, req); err != nil {
		return contract.Message{}, err
	}
	if action == "processing" {
		action = "reply"
	}
	l := audit(d.actor, action, t.Number)
	l.TargetAdminID = to
	// The ticket event already records the transaction. A failed supplemental
	// channel log must not make a successful reply look safe to send again.
	warning := ""
	if err := d.store.Log(l); err != nil {
		warning = "\n" + d.t("audit_failed")
	}
	m := d.msg(d.t("success") + " · " + t.Number + warning)
	if updated, err := d.staff.Ticket(ctx, d.actor, t.ID); err == nil {
		m = d.card(updated)
		m.Text = d.t("success") + warning + "\n\n" + m.Text
	}
	return m, nil
}
