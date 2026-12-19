package botapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/stretchr/testify/require"
)

const token = "123:mock_Bot-only"

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(status int, text string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(text))}
}

// All requests terminate here, including redirects. Tests never use live credentials.
func fake(t *testing.T, serve func(method, body string) string) *Client {
	t.Helper()
	c := New()
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "https", r.URL.Scheme)
		require.Equal(t, "api.telegram.org", r.URL.Host)
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		method, found := strings.CutPrefix(r.URL.Path, "/bot"+token+"/")
		require.True(t, found)
		require.Empty(t, r.URL.RawQuery)
		deadline, ok := r.Context().Deadline()
		require.True(t, ok)
		require.LessOrEqual(t, time.Until(deadline), 58*time.Second)
		b, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, r.Body.Close())
		require.NotContains(t, string(b), token)
		return response(200, serve(method, string(b))), nil
	})
	return c
}

func TestInspectOnlyChecksIdentityAndWebhook(t *testing.T) {
	for _, value := range []string{"", "https://shop.example.test/secrets"} {
		var calls []string
		c := fake(t, func(method, body string) string {
			calls = append(calls, method)
			require.JSONEq(t, `{}`, body)
			if method == "getMe" {
				return `{"ok":true,"result":{"is_bot":true,"id":123,"username":"test_bot"}}`
			}
			return `{"ok":true,"result":{"url":"` + value + `"}}`
		})
		bot, err := c.Inspect(t.Context(), token)
		require.NoError(t, err)
		require.Equal(t, contract.Identity{ID: 123, Username: "test_bot", WebhookActive: value != ""}, bot)
		require.Equal(t, []string{"getMe", "getWebhookInfo"}, calls)
	}
	c := fake(t, func(method, _ string) string {
		if method == "getMe" {
			return `{"ok":true,"result":{"is_bot":true,"id":123,"username":"test_bot"}}`
		}
		return `{"ok":true,"result":{}}`
	})
	_, err := c.Inspect(t.Context(), token)
	require.ErrorIs(t, err, contract.ErrNetwork)
}

func TestUpdatesOnlyReturnsDirectPrivateText(t *testing.T) {
	const private = `"chat":{"id":4294967333,"type":"private"},"from":{"id":4294967333,"is_bot":false,"language_code":"zh-Hant"},"date":1717171717,"text":"/balance"`
	c := fake(t, func(method, body string) string {
		require.Equal(t, "getUpdates", method)
		require.JSONEq(t, `{"offset":800,"limit":25,"timeout":20,"allowed_updates":["message","callback_query"]}`, body)
		return `{"ok":true,"result":[
			{"update_id":800,"message":{` + private + `}},
			{"update_id":801,"message":{"date":1,"chat":{"id":7,"type":"group"},"from":{"id":7,"is_bot":false},"text":"group"}},
			{"update_id":802,"message":{"date":1,"chat":{"id":6,"type":"private"},"from":{"id":7,"is_bot":false},"text":"mismatch"}},
			{"update_id":803,"message":{"date":1,"chat":{"id":7,"type":"private"},"from":{"id":7,"is_bot":true},"text":"bot"}},
			{"update_id":804,"message":{` + private + `,"via_bot":{"id":8}}},
			{"update_id":805,"message":{` + private + `,"sender_chat":{"id":-5}}},
			{"update_id":806,"message":{` + private + `,"forward_origin":{"type":"user"}}},
			{"update_id":807,"message":{` + private + `,"business_connection_id":"hidden"}},
			{"update_id":808,"message":{` + private + `,"guest_query_id":"hidden"}},
			{"update_id":809,"edited_message":{` + private + `}},
			{"update_id":810,"message":{"date":1,"chat":{"id":7,"type":"private"},"from":{"id":7,"is_bot":false},"pinned_message":{"text":"pinned"}}},
			{"update_id":811,"channel_post":{"text":"private data"}}
		]}`
	})
	rows, err := c.Updates(t.Context(), token, 800, 20)
	require.NoError(t, err)
	require.Len(t, rows, 12)
	require.Equal(t, contract.Update{ID: 800, FromID: 4294967333, SentAt: 1717171717, Language: "zh-Hant", Text: "/balance"}, rows[0])
	for i := 1; i < len(rows); i++ {
		require.Equal(t, contract.Update{ID: int64(800 + i)}, rows[i])
	}
}

func TestPlainTextButtonsAndPrivateCommands(t *testing.T) {
	c := fake(t, func(method, body string) string {
		switch method {
		case "setMyCommands":
			require.JSONEq(t, `{"commands":[{"command":"help","description":"Help"}],"scope":{"type":"all_private_chats"},"language_code":"en"}`, body)
			return `{"ok":true,"result":true}`
		case "sendMessage":
			require.JSONEq(t, `{
				"chat_id":777,"text":"<b>Plain & simple</b>",
				"link_preview_options":{"is_disabled":true},
				"reply_markup":{"inline_keyboard":[
					[{"text":"Shop","url":"https://shop.example.test/products"}],
					[{"text":"Tickets","url":"https://shop.example.test/me/tickets?ticket_no=TK1"}]
				]}}`, body)
			return `{"ok":true,"result":{"message_id":2}}`
		default:
			t.Fatal(method)
			return ""
		}
	})
	require.NoError(t, c.SetCommands(t.Context(), token, "en", []contract.Command{{Command: "help", Description: "Help"}}))
	m := contract.Message{ChatID: 777, Text: "<b>Plain & simple</b>", Buttons: []contract.Button{
		{Text: "Shop", URL: "https://shop.example.test/products"},
		{Text: "Tickets", URL: "https://shop.example.test/me/tickets?ticket_no=TK1"},
	}}
	require.NoError(t, c.Send(t.Context(), token, m))
}

func TestInvalidRequestsFailLocally(t *testing.T) {
	c := fake(t, func(string, string) string {
		t.Fatal("invalid request escaped")
		return ""
	})
	for _, bad := range []string{"", "123:path/../../escape", "123:id?exec", "123:abc#f"} {
		_, err := c.Inspect(t.Context(), bad)
		require.ErrorIs(t, err, contract.ErrToken)
	}
	for _, bad := range []string{"javascript:alert(1)", "http://store.example.test", "https://user@store.example.test"} {
		err := c.Send(t.Context(), token, contract.Message{ChatID: 2, Text: "link", Buttons: []contract.Button{{Text: "no", URL: bad}}})
		require.Error(t, err)
	}
	require.Error(t, c.Send(t.Context(), token, contract.Message{ChatID: -99, Text: "group"}))
	require.Error(t, c.Send(t.Context(), token, contract.Message{ChatID: 7, Text: strings.Repeat("x", 4097)}))
	_, err := c.Updates(t.Context(), token, -1, 0)
	require.Error(t, err)
}

func TestSafeAPIErrors(t *testing.T) {
	for _, test := range []struct {
		status   int
		reply    string
		expected error
	}{
		{401, "invalid " + token, contract.ErrToken},
		{403, "blocked", contract.ErrBlocked},
		{409, "other service", contract.ErrConflict},
		{500, "private details", contract.ErrNetwork},
		{200, `{"ok":false,"error_code":409,"description":"` + token + `"}`, contract.ErrConflict},
		{429, `{"ok":false,"error_code":429,"parameters":{"retry_after":13}}`, contract.ErrLimited},
		{200, `{"ok":true,"result":null}`, contract.ErrNetwork},
		{200, `{"ok":true,"result":[]}` + strings.Repeat(" ", maxResponse), contract.ErrNetwork},
	} {
		c := New()
		c.http.Transport = transport(func(*http.Request) (*http.Response, error) {
			return response(test.status, test.reply), nil
		})
		_, err := c.Updates(t.Context(), token, 0, 0)
		require.ErrorIs(t, err, test.expected)
		require.EqualError(t, err, test.expected.Error())
		if errors.Is(err, contract.ErrLimited) {
			var retry *contract.RetryError
			require.ErrorAs(t, err, &retry)
			require.Equal(t, 13*time.Second, retry.After)
		}
	}
}

func TestNoRedirectOrTransportDetails(t *testing.T) {
	c := New()
	count := 0
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		count++
		if count > 1 {
			t.Fatal("followed a redirect")
		}
		resp := response(http.StatusTemporaryRedirect, "")
		resp.Header.Set("Location", "https://redirect.example.test/")
		return resp, nil
	})
	_, err := c.Inspect(t.Context(), token)
	require.Equal(t, contract.ErrNetwork, err)
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("echoed " + r.URL.String())
	})
	_, err = c.Inspect(t.Context(), token)
	require.Equal(t, contract.ErrNetwork, err)
}

func TestPollHonorsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c := New()
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		var body struct {
			Timeout int `json:"timeout"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, 20, body.Timeout)
		until, ok := r.Context().Deadline()
		require.True(t, ok)
		require.Greater(t, time.Until(until), 20*time.Second)
		cancel()
		return nil, r.Context().Err()
	})
	_, err := c.Updates(ctx, token, 15, 20)
	require.ErrorIs(t, err, context.Canceled)
}

func TestCoverFailureStillDeliversWebAppMenu(t *testing.T) {
	var methods []string
	c := fake(t, func(method, body string) string {
		methods = append(methods, method)
		if method == "sendPhoto" {
			require.JSONEq(t, `{"chat_id":7,"photo":"https://example.test/cover.jpg"}`, body)
			return `{"ok":false,"error_code":400}`
		}
		require.JSONEq(t, `{"chat_id":7,"text":"Home","link_preview_options":{"is_disabled":true},"reply_markup":{"inline_keyboard":[[{"text":"Open","web_app":{"url":"https://example.test/app"}}]]}}`, body)
		return `{"ok":true,"result":{"message_id":2}}`
	})
	err := c.Send(t.Context(), token, contract.Message{ChatID: 7, Text: "Home", CoverURL: "https://example.test/cover.jpg", Buttons: []contract.Button{{Text: "Open", URL: "https://example.test/app", WebApp: true}}})
	require.NoError(t, err)
	require.Equal(t, []string{"sendPhoto", "sendMessage"}, methods)
}
