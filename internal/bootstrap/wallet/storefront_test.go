package walletbootstrap

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	walletcontract "github.com/dujiao-next/internal/modules/wallet/contract"
	walletdomain "github.com/dujiao-next/internal/modules/wallet/domain"
	wallettransport "github.com/dujiao-next/internal/modules/wallet/transport/http"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type storefrontWalletStore struct {
	walletcontract.Repository
	account *walletdomain.Account
	creates int
}

func (s *storefrontWalletStore) GetAccountByUserID(userID uint) (*walletdomain.Account, error) {
	if userID != 3 {
		return nil, walletcontract.ErrAccountNotFound
	}
	return s.account, nil
}

func (s *storefrontWalletStore) CreateAccount(account *walletdomain.Account) error {
	s.account = account
	s.creates++
	return nil
}

func (s *storefrontWalletStore) ListTransactions(walletcontract.TransactionListFilter) ([]walletdomain.Transaction, int64, error) {
	return []walletdomain.Transaction{{Remark: "private"}}, 1, nil
}

func (s *storefrontWalletStore) ListRechargeOrdersAdmin(walletcontract.RechargeListFilter) ([]walletdomain.RechargeOrder, int64, error) {
	return []walletdomain.RechargeOrder{{Remark: "private"}}, 1, nil
}

func TestStorefrontWalletReadsWithoutOpeningAccount(t *testing.T) {
	store := &storefrontWalletStore{}
	wallets := walletTransportAdapter{wallets: walletapp.NewService(walletapp.Options{Repository: store})}
	handler := wallettransport.NewUserHandler(wallets, wallets, struct{ wallettransport.UserReader }{})
	check := func(storefront bool, wantBalance string, wantCreates int) {
		t.Helper()
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Set("user_id", uint(3))
		ctx.Set("storefront_session", storefront)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/wallet", nil)
		handler.GetWallet(ctx)
		var body struct{ Data struct{ Balance string } }
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if recorder.Code != http.StatusOK || body.Data.Balance != wantBalance || store.creates != wantCreates {
			t.Fatalf("storefront=%t: creates=%d body=%s", storefront, store.creates, recorder.Body.String())
		}
	}
	check(true, "0.00", 0)
	check(false, "0.00", 1)
	store.account.Balance = money.FromDecimal(decimal.NewFromInt(12))
	check(true, "12.00", 1)
	for _, list := range []gin.HandlerFunc{handler.GetTransactions, handler.ListRecharges} {
		for _, readOnly := range []bool{true, false} {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Set("user_id", uint(3))
			ctx.Set("storefront_session", readOnly)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/wallet", nil)
			list(ctx)
			var body struct{ Data []struct{ Remark string } }
			if json.Unmarshal(recorder.Body.Bytes(), &body) != nil || len(body.Data) != 1 ||
				(readOnly && body.Data[0].Remark != "") || (!readOnly && body.Data[0].Remark != "private") {
				t.Fatalf("unexpected wallet list response, view=%v: %s", readOnly, recorder.Body)
			}
		}
	}
}
