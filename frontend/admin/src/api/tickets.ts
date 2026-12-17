import { api } from './client'

export const ticketCategories = ['payment', 'direct', 'delivery', 'invoice', 'refund', 'other'] as const
export const ticketStates = ['pending', 'processing', 'waiting_customer', 'resolved', 'closed'] as const
export const ticketQueues = ['pending', 'mine', 'waiting_customer', 'resolved', 'closed', 'all'] as const
export type TicketQueue = typeof ticketQueues[number]
type Category = typeof ticketCategories[number]
type Mode = 'off' | 'open' | 'paused'

export interface TicketSettings {
  mode: Mode
  member_enabled: boolean
  guest_enabled: boolean
  categories: Category[]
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
  order_id: number
  order_no: string
  user_id: number
  target_type: 'order' | 'child' | 'item'
  target_id: number
  category: Category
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
  first_response_at?: string
  close_due_at?: string
  closed_at?: string
  close_reason?: string
}

export interface TicketList {
  mode: Mode
  items: Ticket[]
  total: number
  counts: Record<TicketQueue, number>
  admin_id: number
  agents: { id: number; username: string }[]
}

export interface TicketMessage {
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

export interface TicketDetail extends MessagePage {
  mode: Mode
  ticket: Ticket
  notes: { body: string; actor_id: number; created_at: string }[]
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
  submit: (id: number, action: TicketAction, body: Record<string, string | number>) =>
    api.post(base + '/' + id + '/' + action, body),
  read: (id: number, seq: number) => api.post(base + '/' + id + '/read', { seq }),
  retry: (id: number) => api.post(base + '/' + id + '/retry'),
  settings: async (): Promise<TicketSettings> => (await api.get(settings)).data.data,
  saveSettings: async (data: TicketSettings): Promise<TicketSettings> =>
    (await api.put(settings, data)).data.data,
}
