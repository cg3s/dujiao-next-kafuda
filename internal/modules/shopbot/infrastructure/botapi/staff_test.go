package botapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/stretchr/testify/require"
)

const (
	agentUser   = `{"id":4294967333,"is_bot":false,"username":"operator_1","language_code":"en"}`
	privateChat = `{"id":4294967333,"type":"private"}`
	prompt      = `{"message_id":60,"date":100,"chat":` + privateChat + `,"from":{"id":123,"is_bot":true},"text":"private body"}`
	click       = `{"id":"Q1","from":` + agentUser + `,"message":` + prompt + `,"data":"action_1"}`
	reply       = `{"message_id":61,"date":105,"chat":` + privateChat + `,"from":` + agentUser + `,"text":"Reply","reply_to_message":` + prompt + `}`
)

func TestPrivateStaffCallbackAndReply(t *testing.T) {
	c := fake(t, func(method, body string) string {
		require.Equal(t, "getUpdates", method)
		require.Contains(t, body, `"callback_query"`)
		return `{"ok":true,"result":[
   {"update_id":85,"callback_query":` + click + `},
   {"update_id":86,"message":` + reply + `},
   {"update_id":87,"message":{"message_id":62,"date":106,"chat":` + privateChat + `,"from":` + agentUser + `,"text":"/admin"}}]}`
	})
	updates, err := c.Updates(t.Context(), token, 85, 0)
	require.NoError(t, err)
	require.Equal(t, []contract.Update{
		{ID: 85, FromID: 4294967333, Username: "operator_1", Language: "en", MessageID: 60, SentAt: 100, CallbackID: "Q1", CallbackData: "action_1"},
		{ID: 86, FromID: 4294967333, Username: "operator_1", Language: "en", MessageID: 61, SentAt: 105, ReplyTo: 60, Text: "Reply"},
		{ID: 87, FromID: 4294967333, Username: "operator_1", Language: "en", MessageID: 62, SentAt: 106, Text: "/admin"},
	}, updates)
}

func TestOnlyPrivateBotMessagesCanBeActionOrigins(t *testing.T) {
	invalid := []string{
		strings.Replace(prompt, `"type":"private"`, `"type":"group"`, 1),
		strings.Replace(prompt, `"id":4294967333`, `"id":7`, 1),
		strings.Replace(prompt, `"id":123`, `"id":999`, 1),
		strings.Replace(prompt, `"is_bot":true`, `"is_bot":false`, 1),
		strings.Replace(prompt, `"date":100`, `"date":0`, 1),
		strings.Replace(prompt, `"message_id":60`, `"message_id":0`, 1),
		strings.Replace(prompt, `"text":`, `"forward_origin":{"type":"hidden_user"},"text":`, 1),
		strings.Replace(prompt, `"text":`, `"sender_chat":{"id":-10},"text":`, 1),
		strings.Replace(prompt, `"text":`, `"business_connection_id":"biz","text":`, 1),
	}
	var batch []map[string]any
	add := func(key, value string) {
		batch = append(batch, map[string]any{"update_id": len(batch) + 1, key: json.RawMessage(value)})
	}
	for _, orig := range invalid {
		add("callback_query", strings.Replace(click, prompt, orig, 1))
		add("message", strings.Replace(reply, prompt, orig, 1))
	}
	for _, q := range []string{
		strings.Replace(click, agentUser, `{"id":4294967333,"is_bot":true}`, 1),
		strings.Replace(click, agentUser, `{"id":4294967333}`, 1),
		strings.Replace(click, `"data":`, `"inline_message_id":"inline","data":`, 1),
		strings.Replace(click, `"data":`, `"game_short_name":"other","data":`, 1),
		strings.Replace(click, "action_1", strings.Repeat("字", 22), 1),
		strings.Replace(click, "Q1", "", 1),
		strings.Replace(click, "action_1", "", 1),
	} {
		add("callback_query", q)
	}
	c := fake(t, func(string, string) string {
		data, err := json.Marshal(batch)
		require.NoError(t, err)
		return `{"ok":true,"result":` + string(data) + `}`
	})
	updates, err := c.Updates(t.Context(), token, 1, 0)
	require.NoError(t, err)
	require.Len(t, updates, len(batch))
	for i, u := range updates {
		require.Equal(t, contract.Update{ID: int64(i + 1)}, u)
	}
}

func TestStaffActionKeyboardAndPrompt(t *testing.T) {
	var sent int
	c := fake(t, func(method, body string) string {
		if method == "answerCallbackQuery" {
			require.JSONEq(t, `{"callback_query_id":"Q1"}`, body)
			return `{"ok":true,"result":true}`
		}
		require.Equal(t, "sendMessage", method)
		sent++
		if sent == 1 {
			require.JSONEq(t, `{
    "chat_id":5,"text":"Ticket","link_preview_options":{"is_disabled":true},"protect_content":true,
    "reply_markup":{"inline_keyboard":[
      [{"text":"Claim","callback_data":"a"},{"text":"Reply","callback_data":"b"}],
      [{"text":"Orders","callback_data":"c"}],
      [{"text":"Website","url":"https://shop.example.test/"}],
      [{"text":"History","callback_data":"d"}]
    ]}
   }`, body)
			return `{"ok":true,"result":{"message_id":20}}`
		}
		require.JSONEq(t, `{
   "chat_id":5,"text":"Reply to ticket","link_preview_options":{"is_disabled":true},"protect_content":true,
   "reply_markup":{"force_reply":true}
  }`, body)
		if sent == 2 {
			return `{"ok":true,"result":{"message_id":21}}`
		}
		return `{"ok":true,"result":{"message_id":0}}`
	})
	m := contract.Message{ChatID: 5, Text: "Ticket", Protect: true, Buttons: []contract.Button{
		{Text: "Claim", Data: "a"}, {Text: "Reply", Data: "b"}, {Text: "Orders", Data: "c"},
		{Text: "Website", URL: "https://shop.example.test/"}, {Text: "History", Data: "d"},
	}}
	require.NoError(t, c.Send(t.Context(), token, m))
	require.NoError(t, c.AnswerCallback(t.Context(), token, "Q1"))
	p := contract.Message{ChatID: 5, Text: "Reply to ticket", ForceReply: true}
	id, err := c.SendTracked(t.Context(), token, p)
	require.NoError(t, err)
	require.Equal(t, int64(21), id)
	_, err = c.SendTracked(t.Context(), token, p)
	require.ErrorIs(t, err, contract.ErrNetwork)
}

func TestStaffInvalidActionsStayLocal(t *testing.T) {
	c := fake(t, func(string, string) string { t.Fatal("unexpected request"); return "" })
	for _, b := range []contract.Button{
		{Text: "Click", Data: "a", URL: "https://shop.example.test/"},
		{Text: "Click", Data: strings.Repeat("字", 22)},
		{Text: "Click", Data: " "},
		{Text: "", Data: "a"},
	} {
		err := c.Send(t.Context(), token, contract.Message{ChatID: 1, Text: "Body", Buttons: []contract.Button{b}})
		require.ErrorIs(t, err, contract.ErrInvalidInput)
	}
	_, err := c.SendTracked(t.Context(), token, contract.Message{ChatID: 1, Text: "Body", ForceReply: true, Buttons: []contract.Button{{Text: "Click", Data: "action"}}})
	require.ErrorIs(t, err, contract.ErrInvalidInput)
	require.ErrorIs(t, c.AnswerCallback(t.Context(), token, ""), contract.ErrInvalidInput)
	require.ErrorIs(t, c.SendImage(t.Context(), token, -4, []byte{1}, "image/png"), contract.ErrInvalidInput)
	require.ErrorIs(t, c.SendImage(t.Context(), token, 4, []byte("https://shop.example.test/download"), "image/png"), contract.ErrInvalidInput)
	require.ErrorIs(t, c.SendImage(t.Context(), token, 4, []byte("x"), "image/gif"), contract.ErrInvalidInput)
	require.ErrorIs(t, c.SendImage(t.Context(), token, 4, make([]byte, (5<<20)+1), "image/jpeg"), contract.ErrInvalidInput)
}

func TestStaffImagesAreProtectedUploads(t *testing.T) {
	for _, tc := range []struct {
		kind, method, field string
		height              int
	}{
		{"png", "sendPhoto", "photo", 4}, {"jpeg", "sendPhoto", "photo", 4}, {"png", "sendDocument", "document", 300},
	} {
		t.Run(tc.method+"_"+tc.kind, func(t *testing.T) {
			img := image.NewGray(image.Rect(0, 0, 4, tc.height))
			var data bytes.Buffer
			if tc.kind == "png" {
				require.NoError(t, png.Encode(&data, img))
			} else {
				require.NoError(t, jpeg.Encode(&data, img, nil))
			}
			c := New()
			c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
				require.Equal(t, "https://api.telegram.org/bot"+token+"/"+tc.method, r.URL.String())
				reader, err := r.MultipartReader()
				require.NoError(t, err)
				fields := map[string]string{}
				for {
					part, err := reader.NextPart()
					if errors.Is(err, io.EOF) {
						break
					}
					require.NoError(t, err)
					body, err := io.ReadAll(part)
					require.NoError(t, err)
					if part.FormName() == tc.field {
						require.Equal(t, "ticket."+tc.kind, part.FileName())
						require.Equal(t, "image/"+tc.kind, part.Header.Get("Content-Type"))
						require.Equal(t, data.Bytes(), body)
						fields[tc.field] = "uploaded"
					} else {
						fields[part.FormName()] = string(body)
					}
				}
				require.Equal(t, map[string]string{"chat_id": "4294967333", "protect_content": "true", tc.field: "uploaded"}, fields)
				return response(200, `{"ok":true,"result":{"message_id":9}}`), nil
			})
			require.NoError(t, c.SendImage(t.Context(), token, 4294967333, data.Bytes(), "image/"+tc.kind))
			c.http.Transport = transport(func(r *http.Request) (*http.Response, error) { return nil, errors.New(r.URL.String() + " private") })
			require.Equal(t, contract.ErrNetwork, c.SendImage(context.Background(), token, 1, data.Bytes(), "image/"+tc.kind))
		})
	}
}
