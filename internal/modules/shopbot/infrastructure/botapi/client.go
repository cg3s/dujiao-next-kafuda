package botapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
)

const (
	maxResponse = 4 << 20
	batchSize   = 25
)

var (
	_               contract.Telegram      = (*Client)(nil)
	_               contract.StaffTelegram = (*Client)(nil)
	tokenPattern                           = regexp.MustCompile(`^[0-9]+:[a-zA-Z0-9_-]+$`)
	usernamePattern                        = regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)
)

type Client struct {
	http *http.Client
}

func New() *Client {
	return &Client{http: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// The token is part of the request URL. Never propagate transport errors,
// message bodies, Telegram descriptions or webhook URLs to logs or callers.
func (c *Client) call(ctx context.Context, token, method string, payload any, result any, pollSeconds int) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return contract.ErrNetwork
	}
	return c.request(ctx, token, method, "application/json", body, result, pollSeconds)
}

func (c *Client) request(ctx context.Context, token, method, contentType string, body []byte, result any, pollSeconds int) error {
	if len(token) > 256 || !tokenPattern.MatchString(token) {
		return contract.ErrToken
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(pollSeconds+8)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return contract.ErrNetwork
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return contract.ErrNetwork
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse {
		return contract.ErrNetwork
	}
	var reply struct {
		OK         bool            `json:"ok"`
		Code       int             `json:"error_code"`
		Result     json.RawMessage `json:"result"`
		Parameters struct {
			After int `json:"retry_after"`
		} `json:"parameters"`
	}
	err = json.Unmarshal(data, &reply)
	if resp.StatusCode != http.StatusOK {
		return apiError(resp.StatusCode, reply.Parameters.After)
	}
	if err != nil {
		return contract.ErrNetwork
	}
	if !reply.OK {
		return apiError(reply.Code, reply.Parameters.After)
	}
	if bytes.Equal(reply.Result, []byte("null")) || json.Unmarshal(reply.Result, result) != nil {
		return contract.ErrNetwork
	}
	return nil
}

func apiError(code, after int) error {
	switch code {
	case http.StatusUnauthorized, http.StatusNotFound:
		return contract.ErrToken
	case http.StatusForbidden:
		return contract.ErrBlocked
	case http.StatusConflict:
		return contract.ErrConflict
	case http.StatusTooManyRequests:
		return &contract.RetryError{After: time.Duration(max(1, min(after, 86400))) * time.Second}
	}
	return contract.ErrNetwork
}

func (c *Client) Inspect(ctx context.Context, token string) (contract.Identity, error) {
	var bot struct {
		ID       int64  `json:"id"`
		IsBot    bool   `json:"is_bot"`
		Username string `json:"username"`
	}
	if err := c.call(ctx, token, "getMe", struct{}{}, &bot, 0); err != nil {
		return contract.Identity{}, err
	}
	if !bot.IsBot || bot.ID <= 0 || !usernamePattern.MatchString(bot.Username) {
		return contract.Identity{}, contract.ErrToken
	}
	var hook struct {
		URL *string `json:"url"`
	}
	if err := c.call(ctx, token, "getWebhookInfo", struct{}{}, &hook, 0); err != nil {
		return contract.Identity{}, err
	}
	if hook.URL == nil {
		return contract.Identity{}, contract.ErrNetwork
	}
	return contract.Identity{ID: bot.ID, Username: bot.Username, WebhookActive: *hook.URL != ""}, nil
}

type sender struct {
	ID       int64  `json:"id"`
	Bot      *bool  `json:"is_bot"`
	Language string `json:"language_code"`
	Username string `json:"username"`
}

type origin struct {
	ID   int64 `json:"message_id"`
	Chat struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	From          sender    `json:"from"`
	Date          int64     `json:"date"`
	Forward       *struct{} `json:"forward_origin"`
	ForwardDate   int64     `json:"forward_date"`
	AutoForward   bool      `json:"is_automatic_forward"`
	ViaBot        *struct{} `json:"via_bot"`
	SenderChat    *struct{} `json:"sender_chat"`
	BusinessBot   *struct{} `json:"sender_business_bot"`
	Business      string    `json:"business_connection_id"`
	GuestQuery    string    `json:"guest_query_id"`
	Offline       bool      `json:"is_from_offline"`
	ExternalReply *struct{} `json:"external_reply"`
}

func (m origin) direct(chatID int64) bool {
	return m.Chat.Type == "private" && chatID > 0 && m.Chat.ID == chatID && m.Date > 0 &&
		m.Forward == nil && m.ForwardDate == 0 && !m.AutoForward && m.ViaBot == nil && m.SenderChat == nil &&
		m.BusinessBot == nil && m.Business == "" && m.GuestQuery == "" && !m.Offline && m.ExternalReply == nil
}

func (m origin) fromBot(chatID, botID int64) bool {
	return m.direct(chatID) && m.ID > 0 && botID > 0 && m.From.ID == botID && m.From.Bot != nil && *m.From.Bot
}

type message struct {
	origin
	Text  string  `json:"text"`
	Reply *origin `json:"reply_to_message"`
}

type callback struct {
	ID      string `json:"id"`
	From    sender `json:"from"`
	Message origin `json:"message"`
	Data    string `json:"data"`
	Inline  string `json:"inline_message_id"`
	Game    string `json:"game_short_name"`
}

type event struct {
	ID       int64     `json:"update_id"`
	Message  *message  `json:"message"`
	Callback *callback `json:"callback_query"`
}

func (e event) update(botID int64) contract.Update {
	// Even ignored updates advance the cursor. Never treat a callback's
	// data, or the original bot message, as a user command.
	u := contract.Update{ID: e.ID}
	var from sender
	switch {
	case e.Message != nil && e.Callback == nil:
		m := e.Message
		from = m.From
		if !m.direct(from.ID) || from.Bot == nil || *from.Bot || strings.TrimSpace(m.Text) == "" {
			return u
		}
		if m.Reply != nil {
			if !m.Reply.fromBot(from.ID, botID) {
				return u
			}
			u.ReplyTo = m.Reply.ID
		}
		u.MessageID, u.SentAt, u.Text = m.ID, m.Date, m.Text
	case e.Callback != nil && e.Message == nil:
		q := e.Callback
		from = q.From
		if !q.Message.fromBot(from.ID, botID) || from.Bot == nil || *from.Bot || q.Inline != "" || q.Game != "" ||
			!validCallbackID(q.ID) || !validData(q.Data) {
			return u
		}
		u.CallbackID, u.CallbackData = q.ID, q.Data
		// Telegram provides the original message date, not the click time.
		u.MessageID, u.SentAt = q.Message.ID, q.Message.Date
	default:
		return u
	}
	u.FromID, u.Language = from.ID, from.Language
	if usernamePattern.MatchString(from.Username) {
		u.Username = from.Username
	}
	return u
}

func validCallbackID(id string) bool {
	return len(id) <= 256 && strings.TrimSpace(id) != "" && utf8.ValidString(id)
}
func validData(data string) bool {
	return len(data) <= 64 && strings.TrimSpace(data) != "" && utf8.ValidString(data)
}

func (c *Client) Updates(ctx context.Context, token string, offset int64, timeout int) ([]contract.Update, error) {
	if offset < 0 || timeout < 0 || timeout > 50 {
		return nil, contract.ErrNetwork
	}
	payload := map[string]any{
		"offset": offset, "timeout": timeout, "limit": batchSize, "allowed_updates": []string{"message", "callback_query"},
	}
	id, _, _ := strings.Cut(token, ":")
	botID, err := strconv.ParseInt(id, 10, 64)
	if err != nil || botID <= 0 {
		return nil, contract.ErrToken
	}
	var rows []event
	if err := c.call(ctx, token, "getUpdates", payload, &rows, timeout); err != nil {
		return nil, err
	}
	updates := make([]contract.Update, 0, len(rows))
	for _, row := range rows {
		updates = append(updates, row.update(botID))
	}
	return updates, nil
}

func (c *Client) Send(ctx context.Context, token string, m contract.Message) error {
	// A missing or unsupported cover must not prevent access to the menu.
	if m.CoverURL != "" && m.ChatID > 0 {
		var result struct{}
		if err := c.call(ctx, token, "sendPhoto", map[string]any{"chat_id": m.ChatID, "photo": m.CoverURL}, &result, 0); err != nil && (err != contract.ErrNetwork || ctx.Err() != nil) {
			return err
		}
	}
	_, err := c.sendText(ctx, token, m)
	return err
}

func (c *Client) SetCommands(ctx context.Context, token, language string, commands []contract.Command) error {
	items := make([]map[string]string, 0, len(commands))
	for _, cmd := range commands {
		items = append(items, map[string]string{"command": cmd.Command, "description": cmd.Description})
	}
	payload := map[string]any{"commands": items, "scope": map[string]string{"type": "all_private_chats"}}
	if language != "" {
		payload["language_code"] = language
	}
	var ok bool
	if err := c.call(ctx, token, "setMyCommands", payload, &ok, 0); err != nil {
		return err
	}
	if !ok {
		return contract.ErrNetwork
	}
	return nil
}
