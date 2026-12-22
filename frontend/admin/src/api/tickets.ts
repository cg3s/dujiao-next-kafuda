import { api } from './client'

export const ticketCategories = ['payment', 'direct', 'delivery', 'invoice', 'refund', 'other'] as const
export const ticketBusinesses = ['order', 'consult', 'wallet', 'sms', 'lottery', 'affiliate'] as const
export type TicketBusiness = typeof ticketBusinesses[number]
export const ticketRecordTypes: Record<TicketBusiness, readonly string[]> = {
  order: [], consult: [], wallet: ['recharge'], sms: ['sms_order'],
  lottery: ['draw', 'grant', 'lottery_order'], affiliate: ['commission', 'withdraw', 'profile'],
}
export const ticketIssues = {
  order: ticketCategories,
  consult: ['account', 'purchase', 'balance', 'affiliate', 'enterprise', 'feedback', 'other'],
  wallet: ['recharge_missing', 'recharge_amount', 'recharge_duplicate', 'other'],
  sms: ['sms_timeout', 'sms_unusable', 'sms_refund', 'sms_charge', 'other'],
  lottery: ['chances_missing', 'chances_wrong', 'prize_missing', 'coupon_issue', 'other'],
  affiliate: ['invite_missing', 'commission_missing', 'commission_amount', 'withdraw_issue', 'other'],
} as const satisfies Record<TicketBusiness, readonly string[]>
export const allTicketIssues = [...new Set(Object.values(ticketIssues).flat())]
export const ticketStates = ['pending', 'processing', 'waiting_customer', 'resolved', 'closed'] as const
export const ticketQueues = ['pending', 'mine', 'overdue', 'waiting_customer', 'resolved', 'closed', 'all'] as const
export type TicketQueue = typeof ticketQueues[number]
export type TicketCategory = typeof allTicketIssues[number]
type Mode = 'off' | 'open' | 'paused'

export interface TicketImage {
  id: number
  mime: 'image/png' | 'image/jpeg'
  size: number
  width: number
  height: number
}

export interface QuickReply {
  title: string
  category: TicketCategory | ''
  body: string
}

export interface TicketHours {
  enabled: boolean
  timezone: string
  weekdays: number[]
  start: string
  end: string
}

export const ticketEvents = ['created', 'reply', 'overdue'] as const
export interface TicketServiceSettings {
  attachments_enabled: boolean
  attachment_retention_days: number
  hours: TicketHours
  response_minutes: number
  urgent_minutes: number
  ops_events: (typeof ticketEvents[number])[]
  quick_replies: QuickReply[]
}

interface TicketOptions {
  attachments_enabled?: boolean
  quick_replies?: QuickReply[]
  hours?: TicketHours & { open: boolean; next_open_at?: string }
}

export interface TicketMetric {
  total: number
  waiting: number
  overdue: number
  resolved: number
  reopened: number
  first_response_minutes: number | null
  resolution_minutes: number | null
}

export interface TicketStatistics {
  from: string
  to: string
  timezone: string
  total: TicketMetric
  items: (TicketMetric & { category: TicketCategory })[]
}

export interface TicketSettings extends TicketServiceSettings {
  mode: Mode
  member_enabled: boolean
  guest_enabled: boolean
  categories: (typeof ticketCategories[number])[]
  businesses?: Record<TicketBusiness, boolean>
  auto_close_hours: number
  email_enabled: boolean
  gray: boolean
  user_ids: number[]
  order_nos: string[]
}

export interface Ticket {
  id: number
  ticket_no: string
  related_ticket_no?: string
  business?: TicketBusiness
  reference_type?: string
  reference_no?: string
  order_id: number
  order_no: string
  user_id: number
  target_type: string
  target_id: number
  category: TicketCategory
  product: string
  status: typeof ticketStates[number]
  priority: 'normal' | 'urgent'
  assignee_id: number
  version: number
  last_seq: number
  unread: boolean
  last_message_at: string
  created_at: string
  waiting_since?: string
  due_at?: string
  overdue?: boolean
  first_response_at?: string
  close_due_at?: string
  closed_at?: string
  close_reason?: string
}

export interface TicketList extends TicketOptions {
  mode: Mode
  items: Ticket[]
  total: number
  counts: Record<TicketQueue, number>
  admin_id: number
  agents: { id: number; username: string }[]
}

export interface TicketMessage {
  attachments?: TicketImage[]
  seq: number
  body: string
  role: 'user' | 'staff' | 'system'
  actor_id: number
  created_at: string
}

interface MessagePage {
  messages: TicketMessage[]
  has_more: boolean
}

export interface TicketDetail extends MessagePage, TicketOptions {
  mode: Mode
  email_enabled: boolean
  ticket: Ticket
  source?: {
    type: string
    reference: string
    title: string
    fields: { key: string; value: string }[]
  }
  notes: { body: string; actor_id: number; created_at: string; attachments?: TicketImage[] }[]
  events: { action: string; role: TicketMessage['role']; actor_id: number; reason?: string; created_at: string; from?: string; to?: string }[]
  failed_notifications: number
  order?: {
    status: string
    amount: string
    currency: string
    paid_at?: string
    region?: string
    direct_status?: string
    invoice_status?: string
  }
}

export type TicketAction = 'claim' | 'assign' | 'priority' | 'messages' | 'notes' | 'close'

const base = '/admin/tickets'
const settings = '/admin/settings/tickets'
export const ticketAPI = {
  list: async (params: Record<string, string | number | undefined>): Promise<TicketList> =>
    (await api.get(base, { params })).data.data,
  detail: async (id: number): Promise<TicketDetail> =>
    (await api.get(base + '/' + id)).data.data,
  earlier: async (id: number, before_seq: number): Promise<MessagePage> =>
    (await api.get(base + '/' + id + '/messages', { params: { before_seq } })).data.data,
  submit: (id: number, action: TicketAction, body: Record<string, string | number | boolean>, images: File[] = []) => {
    const url = base + '/' + id + '/' + action
    if (!images.length) return api.post(url, body)
    const form = new FormData()
    form.append('payload', JSON.stringify(body))
    for (const file of images) form.append('images', file, file.type === 'image/png' ? 'image.png' : 'image.jpg')
    return api.post(url, form)
  },
  image: async (id: number, imageID: number): Promise<Blob> =>
    (await api.get(base + '/' + id + '/attachments/' + imageID, { blob: true })).data,
  statistics: async (params: { from?: string; to?: string }): Promise<TicketStatistics> =>
    (await api.get('/admin/ticket-statistics', { params })).data.data,
  read: (id: number, seq: number) => api.post(base + '/' + id + '/read', { seq }),
  retry: (id: number) => api.post(base + '/' + id + '/retry'),
  settings: async (): Promise<TicketSettings> => (await api.get(settings)).data.data,
  saveSettings: async (data: TicketSettings): Promise<TicketSettings> =>
    (await api.put(settings, data)).data.data,
}
