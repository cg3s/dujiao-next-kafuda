package contract

import (
	"context"
	"errors"
	"time"
)

// All identifiers come from Telegram updates received by this application's
// private polling session. A zero FromID is an ignored update.
type Update struct {
	ID           int64
	FromID       int64
	SentAt       int64
	Text         string
	Language     string
	Username     string
	MessageID    int64
	ReplyTo      int64 // Only populated for a verified reply to this bot in the same private chat.
	CallbackID   string
	CallbackData string // Untrusted action payload. Resolve against the current binding and server-side state.
}
type Identity struct {
	ID            int64
	Username      string
	WebhookActive bool
}
type Button struct {
	Text, URL, Data string
	WebApp          bool
}
type Message struct {
	CoverURL   string
	ChatID     int64
	Text       string
	Buttons    []Button
	ForceReply bool
	Protect    bool
}
type Command struct{ Command, Description string }

var (
	ErrToken        = errors.New("token_invalid")
	ErrConflict     = errors.New("conflict")
	ErrBlocked      = errors.New("blocked")
	ErrNetwork      = errors.New("network")
	ErrLimited      = errors.New("rate_limited")
	ErrUnavailable  = errors.New("unavailable")
	ErrSensitive    = errors.New("sensitive")
	ErrInvalidInput = errors.New("invalid_input")
	ErrDuplicate    = errors.New("duplicate")
)

type RetryError struct{ After time.Duration }

func (e *RetryError) Error() string { return ErrLimited.Error() }
func (e *RetryError) Unwrap() error { return ErrLimited }

type Telegram interface {
	Inspect(ctx context.Context, token string) (Identity, error)
	Updates(ctx context.Context, token string, offset int64, timeout int) ([]Update, error)
	Send(ctx context.Context, token string, m Message) error
	SetCommands(ctx context.Context, token, language string, commands []Command) error
}

type StaffTelegram interface {
	SendTracked(ctx context.Context, token string, message Message) (int64, error)
	AnswerCallback(ctx context.Context, token, callbackID string) error
	SendImage(ctx context.Context, token string, chatID int64, data []byte, mime string) error
}

type Product struct{ Title, Price, Path string }
type Record struct {
	Number, Status, Amount, Path string
	// Revision changes for a customer-visible event only, e.g. a staff reply.
	Revision uint
}
type Affiliate struct{ Available, Pending, LinkPath string }
type Data interface {
	// User returns zero when unbound, suspended or not a main-store member.
	User(telegramID int64) (uint, error)
	Products(locale string, page int) (items []Product, more bool, err error)
	Balance(userID uint) (string, error)
	Orders(userID uint, number string) ([]Record, error)
	Tickets(userID uint, number string) ([]Record, error)
	Affiliate(userID uint) (*Affiliate, error)
	OpenConsult(userID uint, requestID, body string) (string, error)
	Reply(userID uint, requestID, number, body string) error
}
