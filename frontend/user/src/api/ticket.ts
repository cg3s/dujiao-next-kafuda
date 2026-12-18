import { userApi } from './client'
import { withGuestAuth } from './order'
import type { BusinessOptions, ServiceRequest, TicketBusiness, TicketSourceType } from '../utils/ticket'
import { ticketMessagePayload, type TicketCategory, type TicketFilter, type TicketHours, type TicketStatus, type TicketTarget, type TicketTargetOption } from '../utils/ticket'

export type TicketScope = {
  orderNo: string
  guest?: { email: string; order_password: string }
}

export interface Ticket extends TicketTarget {
  business?: TicketBusiness
  reference_type?: TicketSourceType
  reference_no?: string
  ticket_no: string
  order_no: string
  category: TicketCategory
  product: string
  status: TicketStatus
  version: number
  last_seq: number
  unread: boolean
  last_message_at: string
  created_at: string
  close_due_at?: string
  closed_at?: string
  close_reason?: string
  related_ticket_no?: string
}

export interface TicketMessage {
  seq: number
  role: 'user' | 'staff' | 'system'
  body: string
  created_at: string
  attachments?: { id: number; mime: string; size: number; width: number; height: number }[]
}

interface TicketOptions {
  attachments_enabled?: boolean
  hours?: TicketHours
}

export interface TicketPage extends TicketOptions {
  businesses?: BusinessOptions
  counts?: Partial<Record<TicketFilter, number>>
  items: Ticket[]
  total: number
  unread_count: number
  can_create: boolean
  categories: TicketCategory[]
  targets?: TicketTargetOption[]
}

interface MessagePage {
  messages: TicketMessage[]
  has_more: boolean
}

export interface TicketDetail extends MessagePage, TicketOptions {
  ticket: Ticket
  source?: TicketSource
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

export interface TicketSource {
  type: TicketSourceType
  reference: string
  title: string
  fields: { key: string; value: string }[]
}

type TicketCreation = (TicketTarget | ServiceRequest) & {
  request_id: string
  category: TicketCategory
  body: string
  related_ticket_no?: string
}

export const ticketPageSize = 10

export function ticketAPI(scope?: TicketScope) {
  const listPath = scope ? `${scope.guest ? '/guest' : ''}/orders/${encodeURIComponent(scope.orderNo)}/tickets` : '/tickets'
  const path = (no: string) => `${scope?.guest ? listPath : '/tickets'}/${encodeURIComponent(no)}`
  const options = () => ({
    ...(scope?.guest ? withGuestAuth(scope.guest).options : {}),
    silentBusinessError: true,
    sensitiveBody: true,
  })
  async function get<T>(url: string, params?: Record<string, unknown>): Promise<T> {
    const response = await userApi.get(url, { ...options(), params })
    return response.data.data
  }
  async function post<T = void>(url: string, payload: object): Promise<T> {
    const response = await userApi.post(url, payload, options())
    return response.data.data
  }
  return {
    list: (page = 1, status: TicketFilter = 'all', pageSize = ticketPageSize, query?: {
      business?: TicketBusiness; reference_type?: TicketSourceType; reference_no?: string
    }) => get<TicketPage>(listPath, { page, page_size: pageSize, status: status === 'all' ? undefined : status, ...query }),
    sources: (type: TicketSourceType, page: number, reference?: string) =>
      get<{ items: TicketSource[]; total: number }>('/ticket-sources', {
        reference_type: type, reference_no: reference || undefined, page, page_size: ticketPageSize,
      }),
    create: (payload: TicketCreation, images: File[] = []) =>
      post<{ ticket_no: string; duplicate: boolean }>(listPath, ticketMessagePayload(payload, images)),
    detail: (no: string) => get<TicketDetail>(path(no)),
    older: (no: string, before: number) => get<MessagePage>(path(no) + '/messages', { before_seq: before }),
    read: (no: string, seq: number) => post(path(no) + '/read', { seq }),
    reply: (no: string, payload: { request_id: string; version: number; body: string }, images: File[] = []) =>
      post(path(no) + '/messages', ticketMessagePayload(payload, images)),
    attachment: async (no: string, id: number): Promise<Blob> =>
      (await userApi.get(path(no) + '/attachments/' + id, { ...options(), blob: true })).data,
    close: (no: string, payload: { request_id: string; version: number }) => post(path(no) + '/close', payload),
  }
}
