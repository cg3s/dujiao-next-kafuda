import { api } from './client'

export const assistantLocales = ['zh-CN', 'zh-TW', 'en-US'] as const
export type AssistantLocale = typeof assistantLocales[number]

export const staffDefaults = {
  staff_enabled: false, staff_attachments: false,
  staff_created: true, staff_reply: true, staff_overdue: true,
}
export const staffEvents = ['created', 'reply', 'overdue'] as const
export type StaffPreferences = Record<typeof staffEvents[number], boolean>

interface AssistantConfig extends Record<keyof typeof staffDefaults, boolean> {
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

interface StaffIdentity {
  id: number
  telegram_id: string
  telegram_username: string
}

export interface StaffBinding extends StaffIdentity, StaffPreferences {
  admin_id: number
  admin_name: string
  created_at: string
}

export interface StaffLink {
  id: number
  url: string
  expires_at: string
}

export interface StaffStatus {
  enabled: boolean
  can_bind: boolean
  bot_username: string
  pending?: StaffIdentity & { expires_at: string }
  binding?: StaffBinding
}

export interface StaffActivity {
  bindings: StaffBinding[]
  logs: {
    id: number
    admin_id: number
    admin_name: string
    action: string
    ticket_no: string
    target_admin_id?: number
    created_at: string
  }[]
  total: number
}

const path = '/admin/settings/telegram-assistant'
const personal = '/admin/telegram-staff'

export const telegramAssistantAPI = {
  get: async (): Promise<AssistantSettings> => (await api.get(path)).data.data,
  save: async (input: AssistantConfig & { bot_token: string }): Promise<AssistantSettings> =>
    (await api.put(path, input)).data.data,
  test: async (bot_token: string): Promise<AssistantCheck> =>
    (await api.post(path + '/test', { bot_token })).data.data,
}

export const staffAPI = {
  status: async (): Promise<StaffStatus> => (await api.get(personal)).data.data,
  link: async (): Promise<StaffLink> => (await api.post(personal + '/link', {})).data.data,
  confirm: (id: number, telegram_id: string) => api.post(personal + '/confirm', { id, telegram_id }),
  preferences: (events: StaffPreferences) => api.put(personal, events),
  unlink: () => api.delete(personal),
  activity: async (page: number, size: number): Promise<StaffActivity> =>
    (await api.get(path + '/staff', { params: { page, page_size: size } })).data.data,
  revoke: (id: number) => api.delete(path + '/staff/' + id),
}
