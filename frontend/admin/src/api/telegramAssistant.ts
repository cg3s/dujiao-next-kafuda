import { api } from './client'

export const assistantLocales = ['zh-CN', 'zh-TW', 'en-US'] as const
export type AssistantLocale = typeof assistantLocales[number]

interface AssistantConfig {
  enabled: boolean
  site_url: string
  notifications_enabled: boolean
  welcome: Record<AssistantLocale, string>
}

export interface AssistantSettings extends AssistantConfig {
  bot_token_configured: boolean
  bot_username: string
  status: 'disabled' | 'starting' | 'running' | 'error'
  last_seen_at?: string
  last_error?: string
}

export interface AssistantCheck {
  bot_username: string
  webhook_active: boolean
}

const path = '/admin/settings/telegram-assistant'

export const telegramAssistantAPI = {
  get: async (): Promise<AssistantSettings> => (await api.get(path)).data.data,
  save: async (input: AssistantConfig & { bot_token: string }): Promise<AssistantSettings> =>
    (await api.put(path, input)).data.data,
  test: async (bot_token: string): Promise<AssistantCheck> =>
    (await api.post(path + '/test', { bot_token })).data.data,
}
