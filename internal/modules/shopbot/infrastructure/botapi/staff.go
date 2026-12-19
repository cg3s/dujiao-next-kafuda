package botapi

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
)

// Pair only adjacent callback buttons. Website links keep their full row.
func keyboard(buttons []contract.Button) ([][]map[string]any, error) {
	rows := make([][]map[string]any, 0, len(buttons))
	half := false
	for _, b := range buttons {
		if strings.TrimSpace(b.Text) == "" {
			return nil, contract.ErrInvalidInput
		}
		if b.Data != "" {
			if b.WebApp || b.URL != "" || !validData(b.Data) {
				return nil, contract.ErrInvalidInput
			}
			item := map[string]any{"text": b.Text, "callback_data": b.Data}
			if half {
				rows[len(rows)-1] = append(rows[len(rows)-1], item)
			} else {
				rows = append(rows, []map[string]any{item})
			}
			half = !half
			continue
		}
		u, err := url.Parse(b.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return nil, contract.ErrInvalidInput
		}
		item := map[string]any{"text": b.Text}
		if b.WebApp {
			item["web_app"] = map[string]string{"url": b.URL}
		} else {
			item["url"] = b.URL
		}
		rows = append(rows, []map[string]any{item})
		half = false
	}
	return rows, nil
}

// Only a positive message ID can identify the prompt in a later reply.
func (c *Client) SendTracked(ctx context.Context, token string, m contract.Message) (int64, error) {
	m.Protect = true
	id, err := c.sendText(ctx, token, m)
	if err == nil && id <= 0 {
		return 0, contract.ErrNetwork
	}
	return id, err
}

func (c *Client) sendText(ctx context.Context, token string, m contract.Message) (int64, error) {
	if m.ChatID <= 0 || strings.TrimSpace(m.Text) == "" || utf8.RuneCountInString(m.Text) > 4096 || m.ForceReply && len(m.Buttons) > 0 {
		return 0, contract.ErrInvalidInput
	}
	payload := map[string]any{"chat_id": m.ChatID, "text": m.Text, "link_preview_options": map[string]bool{"is_disabled": true}}
	if m.Protect {
		payload["protect_content"] = true
	}
	if m.ForceReply {
		payload["reply_markup"] = map[string]bool{"force_reply": true}
	} else if len(m.Buttons) > 0 {
		rows, err := keyboard(m.Buttons)
		if err != nil {
			return 0, err
		}
		payload["reply_markup"] = map[string]any{"inline_keyboard": rows}
	}
	var sent struct {
		ID int64 `json:"message_id"`
	}
	if err := c.call(ctx, token, "sendMessage", payload, &sent, 0); err != nil {
		return 0, err
	}
	return sent.ID, nil
}

func (c *Client) AnswerCallback(ctx context.Context, token, callbackID string) error {
	if !validCallbackID(callbackID) {
		return contract.ErrInvalidInput
	}
	var ok bool
	if err := c.call(ctx, token, "answerCallbackQuery", map[string]string{"callback_query_id": callbackID}, &ok, 0); err != nil {
		return err
	}
	if !ok {
		return contract.ErrNetwork
	}
	return nil
}

// Upload only the ticket service's re-encoded image bytes. Never hand
// Telegram a download link, client filename, or filesystem path.
func (c *Client) SendImage(ctx context.Context, token string, chatID int64, data []byte, mime string) error {
	if chatID <= 0 || len(data) == 0 || len(data) > 5<<20 || (mime != "image/jpeg" && mime != "image/png") {
		return contract.ErrInvalidInput
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || mime != "image/"+kind || cfg.Width <= 0 || cfg.Height <= 0 {
		return contract.ErrInvalidInput
	}
	method, field := "sendPhoto", "photo"
	// Telegram rejects photos with extreme aspect ratios. Preserve a long
	// screenshot as a protected, uploaded file in that case.
	if cfg.Width+cfg.Height > 10000 || max(cfg.Width, cfg.Height) > 20*min(cfg.Width, cfg.Height) {
		method, field = "sendDocument", "document"
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if w.WriteField("chat_id", strconv.FormatInt(chatID, 10)) != nil || w.WriteField("protect_content", "true") != nil {
		return contract.ErrNetwork
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Type", mime)
	h.Set("Content-Disposition", `form-data; name="`+field+`"; filename="ticket.`+kind+`"`)
	part, err := w.CreatePart(h)
	if err != nil {
		return contract.ErrNetwork
	}
	if _, err = part.Write(data); err != nil || w.Close() != nil {
		return contract.ErrNetwork
	}
	return c.request(ctx, token, method, w.FormDataContentType(), body.Bytes(), &struct{}{}, 0)
}
