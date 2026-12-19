package integrationtest

import (
	"github.com/dujiao-next/internal/i18n"
	app "github.com/dujiao-next/internal/modules/shopbot/application"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestGroupBuyNoticesRequirePrivateSubscriptionAndCurrentBinding(t *testing.T) {
	store := active(t)
	bot := &scriptedBot{}
	svc := app.New(store, bot, &accounts{}, "local-test-secret", i18n.T)
	send := func() { t.Helper(); require.NoError(t, svc.NotifyGroupBuy(t.Context(), 88, "rewarded")) }
	send()
	for _, sub := range []domain.Subscription{
		{BotID: 987, ChatID: -321, UserID: 88},
		{BotID: 987, ChatID: 123, UserID: 88},
		{BotID: 989, ChatID: 321, UserID: 88},
		{BotID: 987, ChatID: 321, UserID: 99},
	} {
		require.NoError(t, store.Subscribe(sub))
	}
	send()
	require.Empty(t, bot.sent)
	require.NoError(t, store.Subscribe(domain.Subscription{BotID: 987, ChatID: 321, UserID: 88, Locale: "en-US"}))
	send()
	require.Len(t, bot.sent, 1)
	msg := bot.sent[0]
	require.Equal(t, int64(321), msg.ChatID)
	require.Equal(t, i18n.T("en-US", "shopbot.groupbuy.rewarded"), msg.Text)
	require.NotContains(t, msg.Text, "88")
	require.Len(t, msg.Buttons, 1)
	require.Equal(t, "https://shop.example.test/me/group-buys", msg.Buttons[0].URL)
	require.NoError(t, store.Forget(987, 321))
	send()
	require.Len(t, bot.sent, 1)
}
