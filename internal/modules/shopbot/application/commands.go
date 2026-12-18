package application

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
)

var reference = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
var commands = []string{"start", "products", "balance", "orders", "tickets", "support", "reply", "affiliate", "notify", "stop", "help"}

func locale(lang string) string {
	l := strings.ToLower(strings.ReplaceAll(lang, "_", "-"))
	switch {
	case strings.HasPrefix(l, "zh-hant"), strings.HasPrefix(l, "zh-hk"), strings.HasPrefix(l, "zh-mo"), strings.HasPrefix(l, "zh-tw"):
		return "zh-TW"
	case strings.HasPrefix(l, "zh"), l == "":
		return "zh-CN"
	default:
		return "en-US"
	}
}
func (s *Service) menu(lang string) []contract.Command {
	var out []contract.Command
	for _, cmd := range commands {
		out = append(out, contract.Command{Command: cmd, Description: s.translate(lang, "shopbot.cmd."+cmd)})
	}
	return out
}
func split(text string) (string, string) {
	text = strings.TrimSpace(text)
	i := strings.IndexFunc(text, unicode.IsSpace)
	if i < 0 {
		return text, ""
	}
	return text[:i], strings.TrimSpace(text[i:])
}

func safeURL(site, path string) string {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\\\r\n") {
		return ""
	}
	u, err := url.Parse(path)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil {
		return ""
	}
	return site + u.String()
}
func short(value string, n int) string {
	v := strings.Join(strings.Fields(value), " ")
	if utf8.RuneCountInString(v) > n {
		return string([]rune(v)[:n-1]) + "…"
	}
	return v
}

// Only typed, explicit private commands can write a ticket. Never echo an
// unknown incoming message: users may paste passwords or payment material.
func (s *Service) answer(c domain.Config, u contract.Update, now int64) contract.Message {
	m := contract.Message{ChatID: u.FromID}
	lang := locale(u.Language)
	t := func(key string) string { return s.translate(lang, "shopbot."+key) }
	button := func(label, path string) {
		if link := safeURL(c.SiteURL, path); link != "" {
			m.Buttons = append(m.Buttons, contract.Button{Text: short(label, 58), URL: link})
		}
	}
	fail := func(err error) contract.Message {
		key := "try_again"
		switch {
		case errors.Is(err, contract.ErrSensitive):
			key = "sensitive"
		case errors.Is(err, contract.ErrLimited):
			key = "limited"
		case errors.Is(err, contract.ErrInvalidInput):
			key = "bad_ticket"
		case errors.Is(err, contract.ErrUnavailable):
			key = "unavailable"
		}
		return contract.Message{ChatID: u.FromID, Text: t(key)}
	}
	raw, arg := split(u.Text)
	cmd, to, at := strings.Cut(strings.ToLower(raw), "@")
	if at && !strings.EqualFold(to, c.BotUsername) {
		return m
	}
	if !strings.HasPrefix(cmd, "/") {
		cmd = "/help"
	}
	cmd = strings.TrimPrefix(cmd, "/")
	switch cmd {
	case "start", "help":
		if cmd == "start" {
			welcome := map[string]string{"zh-CN": c.WelcomeCN, "zh-TW": c.WelcomeTW, "en-US": c.WelcomeEN}[lang]
			if welcome == "" {
				welcome = t("welcome")
			}
			m.Text = welcome + "\n\n"
		}
		m.Text += t("help")
		if staffOn(c) {
			if d, err := s.staffChat(c, u.FromID, u.Language); err == nil {
				d.button(&m, d.t("desk"), intent{op: desk})
				m.Protect = true
			}
		}
		button(t("shop"), "/")
		button(t("bind"), "/me/security")
		return m
	case "products":
		page := 1
		if arg != "" {
			p, err := strconv.Atoi(arg)
			if err != nil || p < 1 || p > 10000 {
				m.Text = t("page")
				return m
			}
			page = p
		}
		products, more, err := s.data.Products(lang, page)
		if err != nil {
			return fail(err)
		}
		m.Text = t("products")
		if len(products) == 0 {
			m.Text = t("none")
		}
		for _, item := range products {
			name := short(item.Title, 90)
			price := t("details")
			if item.Price != "" {
				price = fmt.Sprintf(t("price"), short(item.Price, 48))
			}
			m.Text += "\n\n" + name + " · " + price
			button(name, item.Path)
		}
		if more {
			m.Text += "\n\n" + fmt.Sprintf(t("next"), page+1)
		}
		button(t("shop"), "/")
		return m
	case "stop":
		if err := s.store.Forget(c.BotID, u.FromID); err != nil {
			return fail(err)
		}
		m.Text = t("stopped")
		return m
	case "balance", "orders", "tickets", "affiliate", "notify", "reply", "support":
	default:
		m.Text = t("help")
		return m
	}

	id, err := s.data.User(u.FromID)
	if err != nil {
		return fail(err)
	}
	if id == 0 {
		m.Text = t("unbound")
		button(t("bind"), "/me/security")
		return m
	}
	switch cmd {
	case "balance":
		amount, err := s.data.Balance(id)
		if err != nil {
			return fail(err)
		}
		m.Text = fmt.Sprintf(t("balance"), amount)
		button(t("wallet"), "/me/wallet")
	case "orders", "tickets":
		if arg != "" && !reference.MatchString(arg) {
			m.Text = t("invalid_number")
			return m
		}
		read, path, status := s.data.Orders, "/me/orders", "order.status."
		if cmd == "tickets" {
			read, path, status = s.data.Tickets, "/me/tickets", "ticket.status."
		}
		rows, err := read(id, arg)
		if err != nil {
			return fail(err)
		}
		m.Text = t(cmd)
		if len(rows) == 0 {
			m.Text = t("none")
		}
		for _, row := range rows {
			state := s.translate(lang, status+row.Status)
			if state == status+row.Status {
				state = t("details")
			}
			line := short(row.Number, 128) + " · " + state
			if row.Amount != "" {
				line += " · " + short(row.Amount, 48)
			}
			m.Text += "\n\n" + line
			button(row.Number, row.Path)
		}
		if cmd == "tickets" {
			m.Text += "\n\n" + t("ticket_tip")
		}
		button(t("cmd."+cmd), path)
	case "affiliate":
		a, err := s.data.Affiliate(id)
		if err != nil {
			return fail(err)
		}
		m.Text = t("no_affiliate")
		if a != nil {
			m.Text = fmt.Sprintf(t("affiliate"), a.Available, a.Pending)
			if link := safeURL(c.SiteURL, a.LinkPath); link != "" {
				m.Text += "\n\n" + t("link") + "\n" + link
			}
		}
		button(t("cmd.affiliate"), "/me/affiliate")
	case "notify":
		if !c.NotificationsEnabled {
			m.Text = t("off")
			return m
		}
		sub := domain.Subscription{BotID: c.BotID, ChatID: u.FromID, UserID: id, Locale: lang, NextCheck: now + 60}
		if err = s.snapshot(&sub); err != nil {
			return fail(err)
		}
		if err = s.store.Subscribe(sub); err != nil {
			return fail(err)
		}
		m.Text = t("subscribed")
	case "support", "reply":
		if tokenInText.MatchString(arg) {
			return fail(contract.ErrSensitive)
		}
		key := fmt.Sprintf("tg:%d:%d", c.BotID, u.ID)
		var no string
		if cmd == "support" {
			if utf8.RuneCountInString(arg) < 5 || utf8.RuneCountInString(arg) > 2000 {
				m.Text = t("ticket_tip")
				return m
			}
			no, err = s.data.OpenConsult(id, key, arg)
		} else {
			var body string
			no, body = split(arg)
			if !reference.MatchString(no) || body == "" || utf8.RuneCountInString(body) > 2000 {
				m.Text = t("ticket_tip")
				return m
			}
			err = s.data.Reply(id, key, no, body)
		}
		if errors.Is(err, contract.ErrDuplicate) {
			m.Text = fmt.Sprintf(t("duplicate"), no)
		} else if err != nil {
			return fail(err)
		} else {
			m.Text = fmt.Sprintf(t("submitted"), no)
		}
		button(t("cmd.tickets"), "/me/tickets?ticket_no="+url.QueryEscape(no))
	}
	return m
}
