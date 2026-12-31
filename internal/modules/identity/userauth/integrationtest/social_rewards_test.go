package integrationtest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	telegramauthapp "github.com/dujiao-next/internal/modules/identity/telegramauth/application"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	userauthapp "github.com/dujiao-next/internal/modules/identity/userauth/application"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type signupHooks struct {
	t      *testing.T
	db     *gorm.DB
	grants []uint
}

func (h *signupHooks) RewardVerifiedUser(id uint) error {
	// One SQLite connection also catches calls made before the signup commits.
	var count int64
	require.NoError(h.t, h.db.Table("user_oauth_identities").Where("user_id = ?", id).Count(&count).Error)
	require.EqualValues(h.t, 1, count)
	h.grants = append(h.grants, id)
	return errors.New("points temporarily unavailable")
}

func (h *signupHooks) ClaimVerifiedGuestOrders(resellercontract.TenantContext, uint, string) (int, error) {
	h.t.Fatal("external login must not claim guest orders")
	return 0, nil
}

func watchSignupHooks(t *testing.T, svc *userauthapp.Service, db *gorm.DB) *signupHooks {
	t.Helper()
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	hooks := &signupHooks{t: t, db: db}
	svc.SetVerifiedUserRewarder(hooks)
	svc.SetVerifiedGuestOrderClaimer(hooks)
	return hooks
}

func TestSocialSignupRewardsInviteCompletion(t *testing.T) {
	svc, db := setupInviteOnlyService(t)
	createInviteCode(t, db, "BONUS", 2)
	hooks := watchSignupHooks(t, svc, db)
	ctx := resellercontract.WithTenantContext(t.Context(), resellercontract.MainTenantContext("main.test"))

	google, err := svc.LoginVerifiedGoogle(verifiedGoogleIdentity("new@gmail.com", "google-signup", true))
	require.NoError(t, err)
	telegram, err := svc.LoginVerifiedTelegram(tgIdentity("70101"))
	require.NoError(t, err)
	require.Empty(t, hooks.grants)
	var expected []uint
	for _, ticket := range []*userauthapp.UserLoginResult{google, telegram} {
		require.True(t, ticket.InviteRequired)
		_, err = svc.CompleteInviteRegistration(ctx, ticket.InviteTicket, "BAD")
		require.ErrorIs(t, err, userauthapp.ErrInviteCodeInvalid)
		require.Equal(t, expected, hooks.grants)
		done, err := svc.CompleteInviteRegistration(ctx, ticket.InviteTicket, "BONUS")
		require.NoError(t, err)
		require.NotEmpty(t, done.Token)
		expected = append(expected, done.User.ID)
		_, err = svc.CompleteInviteRegistration(ctx, ticket.InviteTicket, "BONUS")
		require.ErrorIs(t, err, userauthapp.ErrInviteTicketInvalid)
		require.Equal(t, expected, hooks.grants)
	}
}

type signupGoogleRedirect struct {
	userauthapp.GoogleRedirectStore
	identity *userauthapp.GoogleRedirectHandoff
}

func (stub *signupGoogleRedirect) TakeHandoff(context.Context, string) (*userauthapp.GoogleRedirectHandoff, error) {
	handoff := stub.identity
	stub.identity = nil
	return handoff, nil
}

func TestSocialSignupRewardsGoogleRedirect(t *testing.T) {
	svc, settings, db := setupTelegramOAuthTestService(t)
	_, err := settings.Update(constants.SettingKeyRegistrationConfig, map[string]interface{}{
		constants.SettingFieldAutoClaimGuestOrdersEnabled: true,
	})
	require.NoError(t, err)
	hooks := watchSignupHooks(t, svc, db)
	ctx := resellercontract.WithTenantContext(t.Context(), resellercontract.MainTenantContext("main.test"))
	tenant := userauthapp.GoogleRedirectTenant{Host: "main.test", IsMain: true}
	login := func(email, sub string) *userauthapp.UserLoginResult {
		t.Helper()
		verified := verifiedGoogleIdentity(email, sub, true)
		verified.ClientID = "google-client-id"
		svc.SetGoogleRedirectStore(&signupGoogleRedirect{identity: &userauthapp.GoogleRedirectHandoff{
			Tenant: tenant, Flow: userauthapp.GoogleRedirectFlowLogin, Identity: *verified,
		}})
		res, err := svc.ExchangeGoogleRedirectLogin(ctx, strings.Repeat("A", 43), tenant)
		require.NoError(t, err)
		return res
	}

	first := login("new@gmail.com", "google-1")
	require.NotEmpty(t, first.Token)
	require.Equal(t, []uint{first.User.ID}, hooks.grants)
	require.Equal(t, first.User.ID, login("new@gmail.com", "google-1").User.ID)
	now := time.Now()
	existing := userdomain.User{Email: "existing@gmail.com", Status: "active", TOTPEnabledAt: &now}
	require.NoError(t, db.Create(&existing).Error)
	challenge := login(existing.Email, "google-2")
	require.True(t, challenge.RequiresTOTP)
	require.Empty(t, challenge.Token)
	_, err = svc.LoginVerifiedGoogle(verifiedGoogleIdentity("nocontext@gmail.com", "google-3", true))
	require.NoError(t, err)
	require.Equal(t, []uint{first.User.ID}, hooks.grants)
}

func TestSocialSignupRewardsTelegram(t *testing.T) {
	const bot = "test-bot-token"
	verifier := telegramauthapp.NewService(config.TelegramAuthConfig{Enabled: true, BotToken: bot},
		telegramauthapp.WithReplaySetNX(func(context.Context, string, interface{}, time.Duration) (bool, error) { return true, nil }))
	svc, settings, db := setupTelegramOAuthTestService(t, verifier)
	_, err := settings.Update(constants.SettingKeyRegistrationConfig, map[string]interface{}{
		constants.SettingFieldAutoClaimGuestOrdersEnabled: true,
	})
	require.NoError(t, err)
	hooks := watchSignupHooks(t, svc, db)
	main := resellercontract.WithTenantContext(t.Context(), resellercontract.MainTenantContext("main.test"))
	other := resellercontract.WithTenantContext(t.Context(), resellercontract.ResellerTenantContext("other.test", 1, 2, "other.test"))
	login := func(ctx context.Context, id int) *userauthapp.UserLoginResult {
		t.Helper()
		payload := buildUserAuthTestTelegramMiniAppInitData(t, bot, time.Now().Unix(), fmt.Sprintf(`{"id":%d,"first_name":"Demo"}`, id))
		res, err := svc.LoginWithTelegramMiniApp(userauthapp.LoginWithTelegramMiniAppInput{Context: ctx, InitData: payload})
		require.NoError(t, err)
		require.NotEmpty(t, res.Token)
		return res
	}
	first := login(main, 71001)
	require.Nil(t, first.User.EmailVerifiedAt)
	require.Equal(t, []uint{first.User.ID}, hooks.grants)
	require.Equal(t, first.User.ID, login(main, 71001).User.ID)
	login(other, 71002)
	login(main, 71002)
	login(nil, 71003)
	_, err = svc.LoginVerifiedTelegram(tgIdentity("71004"))
	require.NoError(t, err)
	_, _, _, err = svc.ProvisionTelegramChannelIdentity(userauthapp.TelegramChannelIdentityInput{ChannelUserID: "71005"})
	require.NoError(t, err)
	login(main, 71005)
	existing := userdomain.User{Email: "telegram_71006@login.local", Status: "active"}
	require.NoError(t, db.Create(&existing).Error)
	require.Equal(t, existing.ID, login(main, 71006).User.ID)
	// Another account wins the provider ID after lookup but before identity insertion.
	winner := userdomain.User{Email: "winner@example.test", Status: "active"}
	require.NoError(t, db.Create(&winner).Error)
	require.NoError(t, db.Exec(`CREATE TRIGGER bind_concurrently AFTER INSERT ON users WHEN NEW.email='telegram_71007@login.local'
		BEGIN INSERT INTO user_oauth_identities(user_id,provider,provider_user_id) VALUES((SELECT id FROM users WHERE email='winner@example.test'), 'telegram','71007'); END`).Error)
	require.Equal(t, winner.ID, login(main, 71007).User.ID)
	require.Equal(t, []uint{first.User.ID}, hooks.grants)
}
