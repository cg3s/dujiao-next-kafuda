package application

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strings"
	"unicode/utf8"

	settings "github.com/dujiao-next/internal/modules/settings/contract"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
)

// AttachContent is called once at bootstrap. Read once per nonempty batch so
// a menu edit doesn't restart polling or invalidate pending staff prompts.
func (s *Service) AttachContent(load func() (settings.TelegramContent, error)) { s.content = load }

func applyWelcome(c *domain.Config, p settings.TelegramContent) {
	if c.WelcomeSet || !p.Welcome.Enabled {
		return
	}
	for lang, dst := range map[string]*string{"zh-CN": &c.WelcomeCN, "zh-TW": &c.WelcomeTW, "en-US": &c.WelcomeEN} {
		if msg := strings.TrimSpace(p.Welcome.Message[lang]); *dst == "" && utf8.RuneCountInString(msg) <= 600 && safeCopy(msg) {
			*dst = msg
		}
	}
}

func safeCopy(v string) bool { return !strings.ContainsRune(v, 0) && !tokenInText.MatchString(v) }

func localized(values map[string]string, lang, fallback string) string {
	for _, key := range []string{lang, fallback, "zh-CN", "en-US", "zh-TW"} {
		if v := strings.TrimSpace(values[key]); v != "" && safeCopy(v) {
			return v
		}
	}
	return ""
}

func publicLink(site, raw string, local bool) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 || !safeCopy(raw) || strings.ContainsAny(raw, "\\ \r\n\t") {
		return ""
	}
	if strings.HasPrefix(raw, "/") {
		return safeURL(site, raw)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || (local && !strings.EqualFold("https://"+u.Host, site)) {
		return ""
	}
	return u.String()
}

func menuButton(site, label, kind, value string) contract.Button {
	b := contract.Button{Text: short(label, 56)}
	switch kind {
	case "web_app", "url":
		b.WebApp = kind == "web_app"
		b.URL = publicLink(site, value, b.WebApp)
	case "builtin", "command":
		if kind == "builtin" {
			switch value {
			case "shop_home":
				value = "products"
			case "my_orders":
				value = "orders"
			case "my_wallet":
				value = "balance"
			case "gift_card":
				b.URL = safeURL(site, "/me/gift-cards")
			case "switch_language":
				value = "language"
			case "contact_support":
				value = "help"
			}
		}
		switch cmd := strings.TrimPrefix(value, "/"); cmd {
		case "start", "help", "language", "products", "orders", "balance", "affiliate", "tickets", "notify", "stop", "support", "reply":
			b.Data = "shop:" + cmd
		}
	}
	return b
}

func appendText(m *contract.Message, text string) {
	if text == "" || !safeCopy(text) {
		return
	}
	if m.Text != "" {
		m.Text += "\n\n"
	}
	m.Text += text
	if r := []rune(m.Text); len(r) > 4096 {
		m.Text = string(r[:4095]) + "…"
	}
}

func faqID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "shop:faq:" + hex.EncodeToString(sum[:10])
}

func (s *Service) storefront(c domain.Config, p settings.TelegramContent, u contract.Update, cmd string) contract.Message {
	lang := locale(u.Language)
	t := func(key string) string { return s.translate(lang, "shopbot."+key) }
	text := func(values map[string]string) string { return localized(values, lang, p.DefaultLocale) }
	m := contract.Message{ChatID: u.FromID}
	link := func(label, target string) {
		if target != "" {
			m.Buttons = append(m.Buttons, contract.Button{Text: label, URL: target})
		}
	}
	action := func(label, data string) {
		if label != "" {
			m.Buttons = append(m.Buttons, contract.Button{Text: short(label, 56), Data: data})
		}
	}
	support := publicLink(c.SiteURL, p.Basic.SupportURL, false)
	contact := func() {
		if support != "" {
			link(t("contact"), support)
		} else {
			appendText(&m, text(p.Help.SupportHint))
		}
	}
	if cmd == "language" {
		m.Text = t("language")
		for _, code := range []string{"zh-CN", "zh-TW", "en-US"} {
			action(s.translate(code, "shopbot.language_name"), "shop:lang:"+code)
		}
		return m
	}
	if cmd == "start" {
		welcome := map[string]string{"zh-CN": c.WelcomeCN, "zh-TW": c.WelcomeTW, "en-US": c.WelcomeEN}[lang]
		if welcome == "" {
			welcome = t("welcome")
		}
		if safeCopy(p.Basic.DisplayName) {
			appendText(&m, short(p.Basic.DisplayName, 100))
		}
		appendText(&m, text(p.Basic.Description))
		appendText(&m, welcome)
		appendText(&m, t("help"))
		cover := strings.TrimSpace(p.Basic.CoverURL)
		if strings.HasPrefix(cover, "uploads/") {
			cover = "/" + cover
		}
		m.CoverURL = publicLink(c.SiteURL, cover, false)
		for _, item := range p.Menu.Items {
			if !item.Enabled {
				continue
			}
			v := item.Action.Value
			if v == "" && item.Action.Type == "builtin" {
				v = item.Key
			}
			b := menuButton(c.SiteURL, text(item.Label), item.Action.Type, v)
			if b.Text != "" && (b.Data != "" || b.URL != "") {
				m.Buttons = append(m.Buttons, b)
			}
		}
	} else {
		if p.Help.Enabled {
			hasSupportTopic := false
			for _, item := range p.Help.Items {
				if !item.Enabled {
					continue
				}
				id := faqID(item.Key)
				if "shop:"+cmd == id {
					m.Buttons = nil
					appendText(&m, text(item.Title))
					appendText(&m, text(item.Content))
					if item.ShowSupportLink {
						contact()
					}
					action(t("cmd.help"), "shop:help")
					action(t("cmd.start"), "shop:start")
					if m.Text == "" {
						m.Text = t("help")
					}
					return m
				}
				label := text(item.Summary)
				if label == "" {
					label = text(item.Title)
				}
				action(label, id)
				// Only the dedicated support topic replaces the standalone
				// link. Other FAQs may also offer support after their answer.
				if item.Key == "support" && label != "" && item.ShowSupportLink {
					hasSupportTopic = true
				}
			}
			appendText(&m, text(p.Help.Title))
			appendText(&m, text(p.Help.Intro))
			appendText(&m, text(p.Help.CenterHint))
			if !hasSupportTopic || support == "" {
				contact()
			}
		} else {
			link(t("contact"), support)
		}
		appendText(&m, t("help"))
		action(t("cmd.start"), "shop:start")
	}
	if staffOn(c) {
		if d, err := s.staffChat(c, u.FromID, u.Language); err == nil {
			d.button(&m, d.t("desk"), intent{op: desk})
			m.Protect = true
		}
	}
	link(t("shop"), safeURL(c.SiteURL, "/"))
	link(t("bind"), safeURL(c.SiteURL, "/me/security"))
	return m
}

func (s *Service) loadContent(c *domain.Config) settings.TelegramContent {
	if s.content == nil {
		return settings.TelegramContent{}
	}
	p, err := s.content()
	if err != nil {
		return settings.TelegramContent{}
	}
	applyWelcome(c, p)
	sort.SliceStable(p.Menu.Items, func(i, j int) bool { return p.Menu.Items[i].Order < p.Menu.Items[j].Order })
	sort.SliceStable(p.Help.Items, func(i, j int) bool { return p.Help.Items[i].Order < p.Help.Items[j].Order })
	return p
}

// Customer callbacks never pass arbitrary text or arguments into a command.
// Account reads still check the live binding. Writes require a typed command.
func (s *Service) customerReply(c domain.Config, p settings.TelegramContent, u contract.Update, now int64) contract.Message {
	if lang, err := s.store.Language(c.BotID, u.FromID); err == nil && lang != "" {
		u.Language = lang
	} else if u.Language == "" {
		u.Language = p.DefaultLocale
	}
	if u.CallbackID != "" {
		cmd := strings.TrimPrefix(u.CallbackData, "shop:")
		switch cmd {
		case "lang:zh-CN", "lang:zh-TW", "lang:en-US":
			u.Language = strings.TrimPrefix(cmd, "lang:")
			if err := s.store.SetLanguage(c.BotID, u.FromID, u.Language); err != nil {
				return contract.Message{ChatID: u.FromID, Text: s.translate(locale(u.Language), "shopbot.try_again")}
			}
			cmd = "start"
		case "products", "orders", "balance", "tickets", "affiliate", "start", "help", "language":
		case "notify", "stop", "reply", "support":
			return contract.Message{ChatID: u.FromID, Text: "/" + cmd + " · " + s.translate(locale(u.Language), "shopbot.cmd."+cmd)}
		default:
			if strings.HasPrefix(cmd, "faq:") {
				return s.storefront(c, p, u, cmd)
			}
			return contract.Message{}
		}
		u.Text = "/" + cmd
	}
	return s.answer(c, p, u, now)
}
