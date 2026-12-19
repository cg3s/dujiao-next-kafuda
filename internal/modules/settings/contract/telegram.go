package contract

import messaging "github.com/dujiao-next/internal/modules/settings/schema/messaging"

// TelegramContent exposes presentation only. Credentials, activation and
// runtime status belong to the store assistant.
type TelegramContent struct {
	DefaultLocale string
	Basic         messaging.TelegramBotBasicConfig
	Welcome       messaging.TelegramBotWelcomeConfig
	Menu          messaging.TelegramBotMenuConfig
	Help          messaging.TelegramBotHelpConfig
}
