// Package shopbotdata projects main-store data into the small, user-facing
// records consumed by the private Telegram assistant.
package shopbotdata

import (
	"net/url"
	"strconv"
	"strings"

	avanfinitywiring "github.com/dujiao-next/internal/bootstrap/avanfinity"
	kafudawiring "github.com/dujiao-next/internal/bootstrap/kafudagpt"
	quefawiring "github.com/dujiao-next/internal/bootstrap/quefa"
	smswiring "github.com/dujiao-next/internal/bootstrap/smsverify"
	"github.com/dujiao-next/internal/constants"
	affiliateapp "github.com/dujiao-next/internal/modules/affiliate/application"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	identitycontract "github.com/dujiao-next/internal/modules/identity/externalidentity/contract"
	usercontract "github.com/dujiao-next/internal/modules/identity/user/contract"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	ticketapp "github.com/dujiao-next/internal/modules/ticket/application"
	walletcontract "github.com/dujiao-next/internal/modules/wallet/contract"
	"github.com/dujiao-next/internal/shared/money"
)

const pageSize = 5

type Dependencies struct {
	Identities identitycontract.Store
	Users      usercontract.Store
	Wallet     walletcontract.Repository
	Orders     ordercontract.Store
	Tickets    *ticketapp.Service
	Affiliate  interface {
		GetUserDashboard(uint) (affiliateapp.Dashboard, error)
	}
	Products interface {
		ListPublic(category, search string, page, size int) ([]productdomain.Product, int64, error)
		ApplyAutoStockCounts([]productdomain.Product) error
	}
	Settings interface {
		GetSiteCurrency(string) (string, error)
		GetAffiliateSetting() (settingsintegration.AffiliateSetting, error)
		GetWalletOnlyPayment() bool
	}
	Kafuda     *kafudawiring.Module
	Avanfinity *avanfinitywiring.Module
	Quefa      *quefawiring.Module
	SMS        *smswiring.Module
}

type data struct{ d Dependencies }

func New(d Dependencies) contract.Data { return &data{d: d} }

// Use the exact provider identity. Login/provisioning services could create a
// member or change the bound profile simply because an update was received.
func (s *data) User(telegramID int64) (uint, error) {
	if telegramID <= 0 {
		return 0, nil
	}
	id := strconv.FormatInt(telegramID, 10)
	binding, err := s.d.Identities.GetByProviderUserID(constants.UserOAuthProviderTelegram, id)
	if err != nil {
		return 0, contract.ErrUnavailable
	}
	if binding == nil || binding.UserID == 0 || binding.Provider != constants.UserOAuthProviderTelegram || binding.ProviderUserID != id {
		return 0, nil
	}
	user, err := s.d.Users.GetByID(binding.UserID)
	if err != nil {
		return 0, contract.ErrUnavailable
	}
	if user == nil || user.ID != binding.UserID || user.DeletedAt != nil || user.Status != constants.UserStatusActive {
		return 0, nil
	}
	return user.ID, nil
}

func amount(value money.Amount, currency string) string {
	return strings.TrimSpace(value.String() + " " + currency)
}

func (s *data) Balance(userID uint) (string, error) {
	if userID == 0 {
		return "", contract.ErrUnavailable
	}
	// The wallet application service opens an account on first use. Reading
	// through the repository keeps this operation strictly read-only.
	account, err := s.d.Wallet.GetAccountByUserID(userID)
	if err != nil {
		return "", contract.ErrUnavailable
	}
	currency, err := s.d.Settings.GetSiteCurrency(constants.SiteCurrencyDefault)
	if err != nil {
		return "", contract.ErrUnavailable
	}
	var balance money.Amount
	if account != nil {
		if account.UserID != userID || account.DeletedAt != nil {
			return "", contract.ErrUnavailable
		}
		balance = account.Balance
	}
	return amount(balance, currency), nil
}

func (s *data) Orders(userID uint, number string) ([]contract.Record, error) {
	if userID == 0 || len(number) > 128 {
		return nil, contract.ErrInvalidInput
	}
	scope := ordercontract.TenantScope{}
	var rows []orderdomain.Order
	if number != "" {
		// ListByUserScoped uses LIKE for OrderNo. Use exact matching here.
		row, err := s.d.Orders.GetByOrderNoAndUserScoped(number, userID, scope)
		if err != nil {
			return nil, contract.ErrUnavailable
		}
		if row == nil || row.OrderNo != number {
			return nil, nil
		}
		rows = []orderdomain.Order{*row}
	} else {
		filter := ordercontract.ListFilter{UserID: userID, Page: 1, PageSize: pageSize}
		var err error
		rows, _, err = s.d.Orders.ListByUserScoped(filter, scope)
		if err != nil {
			return nil, contract.ErrUnavailable
		}
	}
	records := make([]contract.Record, 0, len(rows))
	for _, o := range rows {
		if o.UserID != userID || o.ParentID != nil || o.ResellerID != nil || o.DeletedAt != nil {
			continue
		}
		records = append(records, contract.Record{
			Number: o.OrderNo, Status: o.Status, Amount: amount(o.TotalAmount, o.Currency),
			Path: "/orders/" + url.PathEscape(o.OrderNo),
		})
	}
	return records, nil
}

func (s *data) Affiliate(userID uint) (*contract.Affiliate, error) {
	if userID == 0 {
		return nil, contract.ErrUnavailable
	}
	cfg, err := s.d.Settings.GetAffiliateSetting()
	if err != nil {
		return nil, contract.ErrUnavailable
	}
	if !cfg.Enabled {
		return nil, nil
	}
	dashboard, err := s.d.Affiliate.GetUserDashboard(userID)
	if err != nil {
		return nil, contract.ErrUnavailable
	}
	if !dashboard.Opened || dashboard.Status != constants.AffiliateProfileStatusActive || strings.TrimSpace(dashboard.AffiliateCode) == "" {
		return nil, nil
	}
	currency, err := s.d.Settings.GetSiteCurrency(constants.SiteCurrencyDefault)
	if err != nil {
		return nil, contract.ErrUnavailable
	}
	return &contract.Affiliate{
		Available: amount(dashboard.AvailableCommission, currency),
		Pending:   amount(dashboard.PendingCommission, currency),
		LinkPath:  "/?aff=" + url.QueryEscape(dashboard.AffiliateCode),
	}, nil
}
