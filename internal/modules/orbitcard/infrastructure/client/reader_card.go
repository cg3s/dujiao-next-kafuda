package client

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"time"

	"github.com/dujiao-next/internal/modules/orbitcard/domain"
)

var (
	readerLastFour = regexp.MustCompile(`^[0-9]{4}$`)
	readerMasked   = regexp.MustCompile(`^[0-9]{0,8}[*xX•]+([0-9]{4})$`)
	readerCurrency = regexp.MustCompile(`^[A-Z]{3}$`)
)

func (r *reader) Balance(ctx context.Context) (domain.Balance, error) {
	var balance domain.Balance
	if err := r.read(ctx, "getAccountBalance", readInput{}, &balance); err != nil {
		return domain.Balance{}, err
	}
	if !balance.AvailableBalance.IsSet() || !balance.FrozenBalance.IsSet() || !balance.TotalBalance.IsSet() ||
		!balance.PendingDepositAmount.IsSet() || !balance.EstimatedCardBalance.IsSet() {
		return domain.Balance{}, invalidData()
	}
	if balance.UpdatedAt != "" {
		if _, err := time.Parse(time.RFC3339, balance.UpdatedAt); err != nil {
			if _, err = time.Parse(time.DateTime, balance.UpdatedAt); err != nil {
				return domain.Balance{}, invalidData()
			}
		}
	}
	return balance, nil
}

func (r *reader) Products(ctx context.Context) ([]domain.CardProduct, error) {
	var data struct {
		List []domain.CardProduct `json:"list"`
	}
	if err := r.read(ctx, "getProductCode", readInput{}, &data); err != nil {
		return nil, err
	}
	if data.List == nil {
		return nil, invalidData()
	}
	seen := make(map[string]bool)
	for _, p := range data.List {
		if !readerID.MatchString(p.ProductCode) || seen[p.ProductCode] ||
			(p.Currency != "" && p.Currency != "USDT" && !readerCurrency.MatchString(p.Currency)) ||
			!validLabel(p.CardType) || !validLabel(p.Network) || !validLabel(p.IssuingArea) ||
			(p.OpenCardInventoryMode != "" && !readerID.MatchString(p.OpenCardInventoryMode)) ||
			(p.RemainingOpenCardNum != nil && *p.RemainingOpenCardNum < 0) {
			return nil, invalidData()
		}
		seen[p.ProductCode] = true
	}
	return data.List, nil
}

type readCard struct {
	domain.Card
	Masked string `json:"masked_card_number"`
}

func (row readCard) project() (domain.Card, error) {
	c := row.Card
	if c.CardID <= 0 || !readerID.MatchString(c.Status) ||
		(c.ProductCode != "" && !readerID.MatchString(c.ProductCode)) ||
		(c.LastFour != "" && !readerLastFour.MatchString(c.LastFour)) {
		return domain.Card{}, invalidData()
	}
	// Only a masked representation can supplement the tail. Ignore all
	// unrecognised values, even if a supplier returns full card fields.
	if match := readerMasked.FindStringSubmatch(row.Masked); match != nil {
		if c.LastFour != "" && c.LastFour != match[1] {
			return domain.Card{}, invalidData()
		}
		c.LastFour = match[1]
	}
	return c, nil
}

func (r *reader) Cards(ctx context.Context, page int) ([]domain.Card, error) {
	if !validPage(page) {
		return nil, invalidRead()
	}
	var data struct {
		readPage
		List []readCard `json:"list"`
	}
	if err := r.read(ctx, "getCardList", readInput{Page: page, PageSize: readerPageSize}, &data); err != nil {
		return nil, err
	}
	if data.List == nil || !data.valid(page, len(data.List)) {
		return nil, invalidData()
	}
	out := make([]domain.Card, 0, len(data.List))
	seen := make(map[int64]bool)
	for _, row := range data.List {
		card, err := row.project()
		if err != nil || seen[card.CardID] {
			return nil, invalidData()
		}
		seen[card.CardID] = true
		out = append(out, card)
	}
	return out, nil
}

func (r *reader) Card(ctx context.Context, id int64) (domain.Card, error) {
	if id <= 0 {
		return domain.Card{}, invalidRead()
	}
	var data readCard
	if err := r.read(ctx, "cardDetail", readInput{CardID: id}, &data); err != nil {
		return domain.Card{}, err
	}
	if data.CardID != id {
		return domain.Card{}, invalidData()
	}
	return data.project()
}

// String and integer IDs are both kept as exact text. Never use a float
// when matching large supplier identifiers.
func readTransactionID(raw json.RawMessage) string {
	var id string
	if json.Unmarshal(raw, &id) == nil && readerID.MatchString(id) {
		return id
	}
	if n, err := strconv.ParseUint(string(raw), 10, 64); err == nil && n > 0 {
		return string(raw)
	}
	return ""
}

func (r *reader) Transactions(ctx context.Context, cardID int64, page int) ([]domain.Transaction, error) {
	if cardID <= 0 || !validPage(page) {
		return nil, invalidRead()
	}
	var data struct {
		readPage
		List []struct {
			domain.Transaction
			ID json.RawMessage `json:"transaction_id"`
		} `json:"list"`
	}
	in := readInput{CardID: cardID, Page: page, PageSize: readerPageSize}
	if err := r.read(ctx, "cardTransaction", in, &data); err != nil {
		return nil, err
	}
	if data.List == nil || !data.valid(page, len(data.List)) {
		return nil, invalidData()
	}
	out := make([]domain.Transaction, 0, len(data.List))
	seen := make(map[string]bool)
	for _, row := range data.List {
		tx := row.Transaction
		tx.TransactionID = readTransactionID(row.ID)
		if tx.CardID != cardID || tx.TransactionID == "" || seen[tx.TransactionID] ||
			!readerID.MatchString(tx.TransactionType) || !readerID.MatchString(tx.Status) ||
			((tx.AuthorizationCurrency != "" || tx.AuthorizationAmount != nil) && !readerCurrency.MatchString(tx.AuthorizationCurrency)) ||
			((tx.SettlementCurrency != "" || tx.SettlementAmount != nil) && !readerCurrency.MatchString(tx.SettlementCurrency)) {
			return nil, invalidData()
		}
		seen[tx.TransactionID] = true
		out = append(out, tx)
	}
	return out, nil
}

func (r *reader) Flows(ctx context.Context, cardID int64, kind string, page int) ([]domain.Flow, error) {
	if cardID <= 0 || !validPage(page) || (kind != "recharge" && kind != "refund") {
		return nil, invalidRead()
	}
	var data struct {
		readPage
		CardID int64         `json:"card_id"`
		Type   string        `json:"type"`
		List   []domain.Flow `json:"list"`
	}
	in := readInput{CardID: cardID, Type: kind, Page: page, PageSize: readerPageSize}
	if err := r.read(ctx, "getCardFlow", in, &data); err != nil {
		return nil, err
	}
	if data.CardID != cardID || data.Type != kind || data.List == nil || !data.valid(page, len(data.List)) {
		return nil, invalidData()
	}
	seen := make(map[string]bool)
	for _, flow := range data.List {
		if !readerID.MatchString(flow.OrderNo) || seen[flow.OrderNo] || !readerID.MatchString(flow.Status) || flow.Amount == nil {
			return nil, invalidData()
		}
		seen[flow.OrderNo] = true
	}
	return data.List, nil
}
