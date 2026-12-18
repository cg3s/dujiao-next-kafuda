package botapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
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
	_               contract.Telegram = (*Client)(nil)
	tokenPattern                      = regexp.MustCompile(`^[0-9]+:[a-zA-Z0-9_-]+$`)
	usernamePattern                   = regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)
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
	if len(token) > 256 || !tokenPattern.MatchString(token) {
		return contract.ErrToken
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return contract.ErrNetwork
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(pollSeconds+8)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return contract.ErrNetwork
	}
	req.Header.Set("Content-Type", "application/json")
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

type message struct {
	Chat struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	From struct {
		ID       int64  `json:"id"`
		Bot      *bool  `json:"is_bot"`
		Language string `json:"language_code"`
	} `json:"from"`
	Text        string    `json:"text"`
	Date        int64     `json:"date"`
	Forward     *struct{} `json:"forward_origin"`
	ForwardDate int64     `json:"forward_date"`
	AutoForward bool      `json:"is_automatic_forward"`
	ViaBot      *struct{} `json:"via_bot"`
	SenderChat  *struct{} `json:"sender_chat"`
	BusinessBot *struct{} `json:"sender_business_bot"`
	Business    string    `json:"business_connection_id"`
	GuestQuery  string    `json:"guest_query_id"`
	Offline     bool      `json:"is_from_offline"`
}

func (m message) privateText() bool {
	return m.Chat.Type == "private" && m.From.ID > 0 && m.From.ID == m.Chat.ID &&
		m.From.Bot != nil && !*m.From.Bot && m.Date > 0 && strings.TrimSpace(m.Text) != "" &&
		m.Forward == nil && m.ForwardDate == 0 && !m.AutoForward && m.ViaBot == nil && m.SenderChat == nil &&
		m.BusinessBot == nil && m.Business == "" && m.GuestQuery == "" && !m.Offline
}

func (c *Client) Updates(ctx context.Context, token string, offset int64, timeout int) ([]contract.Update, error) {
	if offset < 0 || timeout < 0 || timeout > 50 {
		return nil, contract.ErrNetwork
	}
	payload := map[string]any{
		"offset": offset, "timeout": timeout, "limit": batchSize, "allowed_updates": []string{"message"},
	}
	var rows []struct {
		ID      int64   `json:"update_id"`
		Message message `json:"message"`
	}
	if err := c.call(ctx, token, "getUpdates", payload, &rows, timeout); err != nil {
		return nil, err
	}
	updates := make([]contract.Update, 0, len(rows))
	for _, row := range rows {
		// Pre-existing and non-private updates must also advance the cursor.
		update := contract.Update{ID: row.ID}
		if m := row.Message; m.privateText() {
			update.FromID, update.Text, update.Language, update.SentAt = m.From.ID, m.Text, m.From.Language, m.Date
		}
		updates = append(updates, update)
	}
	return updates, nil
}

func (c *Client) Send(ctx context.Context, token string, m contract.Message) error {
	if m.ChatID <= 0 || strings.TrimSpace(m.Text) == "" || utf8.RuneCountInString(m.Text) > 4096 {
		return contract.ErrNetwork
	}
	payload := map[string]any{
		"chat_id": m.ChatID, "text": m.Text, "link_preview_options": map[string]bool{"is_disabled": true},
	}
	if len(m.Buttons) != 0 {
		rows := make([][]map[string]string, 0, len(m.Buttons))
		for _, button := range m.Buttons {
			u, err := url.Parse(button.URL)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.TrimSpace(button.Text) == "" {
				return contract.ErrNetwork
			}
			rows = append(rows, []map[string]string{{"text": button.Text, "url": button.URL}})
		}
		payload["reply_markup"] = map[string]any{"inline_keyboard": rows}
	}
	var sent struct{}
	return c.call(ctx, token, "sendMessage", payload, &sent, 0)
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
