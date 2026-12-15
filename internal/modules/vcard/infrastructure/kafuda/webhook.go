package kafuda

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"strconv"
	"strings"
	"time"
)

// Verify only returns the routing information needed to trigger a fresh read.
// A valid notification is never evidence of a payment or a wallet credit.
func Verify(secret, header string, body []byte, now time.Time) (d.Hook, error) {
	var hook d.Hook
	a, b, ok := strings.Cut(header, ",")
	if secret == "" || !ok || !strings.HasPrefix(a, "t=") || !strings.HasPrefix(b, "v1=") {
		return hook, d.ErrInvalid
	}
	stamp := a[2:]
	ts, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || ts < now.Unix()-300 || ts > now.Unix()+300 {
		return hook, d.ErrInvalid
	}
	sig, err := hex.DecodeString(b[3:])
	if err != nil {
		return hook, d.ErrInvalid
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stamp + "."))
	mac.Write(body)
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return hook, d.ErrInvalid
	}
	var v struct {
		ID   string
		Type string
		Data struct {
			Card string `json:"card_id"`
		}
	}
	if json.Unmarshal(body, &v) != nil || v.ID == "" || len(v.ID) > 256 {
		return hook, d.ErrInvalid
	}
	switch v.Type {
	case "card.opened", "card.status_changed", "card.transaction", "balance.changed", "card.operation":
		if !validID(v.Data.Card) {
			return hook, nil
		}
	default:
		return hook, nil
	}
	digest := sha256.Sum256([]byte(v.ID))
	return d.Hook{ID: hex.EncodeToString(digest[:]), Kind: v.Type, CardID: v.Data.Card}, nil
}
