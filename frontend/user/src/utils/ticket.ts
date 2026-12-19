export const ticketCategories = ['payment', 'direct', 'delivery', 'invoice', 'refund', 'other'] as const
export const ticketBusinesses = ['order', 'consult', 'wallet', 'sms', 'lottery', 'affiliate'] as const
export type TicketBusiness = typeof ticketBusinesses[number]
export type ServiceBusiness = Exclude<TicketBusiness, 'order'>
export type BusinessOptions = Partial<Record<TicketBusiness, boolean>>

export const ticketSources = {
  consult: [],
  wallet: ['recharge'],
  sms: ['sms_order'],
  lottery: ['draw', 'grant', 'lottery_order'],
  affiliate: ['commission', 'withdraw', 'profile'],
} as const
export type TicketSourceType = typeof ticketSources[ServiceBusiness][number]
export const ticketReference = /^[a-zA-Z0-9_-]{1,128}$/
export interface ServiceRequest {
  business: ServiceBusiness
  reference_type?: TicketSourceType
  reference_no?: string
}

const topics = {
  consult: ['account', 'purchase', 'balance', 'affiliate', 'enterprise', 'feedback', 'other'],
  wallet: ['recharge_missing', 'recharge_amount', 'recharge_duplicate', 'other'],
  sms: ['sms_timeout', 'sms_unusable', 'sms_refund', 'sms_charge', 'other'],
  lottery: ['chances_missing', 'chances_wrong', 'prize_missing', 'coupon_issue', 'other'],
  affiliate: ['invite_missing', 'commission_missing', 'commission_amount', 'withdraw_issue', 'other'],
} as const
export type TicketCategory = typeof ticketCategories[number] | typeof topics[ServiceBusiness][number]

export function serviceCategories({ business, reference_type: type, reference_no: reference }: ServiceRequest): TicketCategory[] {
  if (!!type !== !!reference || (reference && !ticketReference.test(reference))) return []
  if (type && !(ticketSources[business] as readonly string[]).includes(type)) return []
  if (!type && (business === 'sms' || business === 'wallet')) return []
  if (business === 'lottery' && type !== 'draw') return ['chances_missing', 'chances_wrong', 'other']
  if (business === 'affiliate') {
    if (type === 'withdraw') return ['withdraw_issue', 'other']
    if (type === 'commission') return ['commission_missing', 'commission_amount', 'other']
    return ['invite_missing', 'commission_missing', 'other']
  }
  return [...topics[business]]
}

export function availableBusinesses(enabled?: BusinessOptions) {
  return ticketBusinesses.filter(key => enabled?.[key])
}

// Only these summary fields can appear in a ticket. Never render raw source
// properties or copy record data from the original business page.
export const sourceFields = [
  'created_at', 'status', 'amount', 'payable_amount', 'fee_amount', 'refunded_amount', 'channel', 'paid_at',
  'credited_amount', 'transaction_count', 'service', 'country', 'phone_masked', 'expires_at', 'received_at',
  'refunded_at', 'wait_seconds', 'campaign_id', 'prize_type', 'coupon_status', 'source', 'order_no',
  'total_chances', 'used_chances', 'revoked_chances', 'remaining_chances', 'confirm_at', 'available_at',
  'processed_at', 'click_count', 'valid_order_count',
] as const
export function visibleSourceFields(fields: { key: string; value: string }[]) {
  return fields.filter(({ key, value }) => (sourceFields as readonly string[]).includes(key) && !!value)
}

export type TicketStatus = 'pending' | 'processing' | 'waiting_customer' | 'resolved' | 'closed'
export const ticketFilters = ['all', 'waiting_customer', 'resolved', 'active', 'closed'] as const
export type TicketFilter = typeof ticketFilters[number]

export function ticketEnabled(mode: unknown, reseller: boolean) {
  return !reseller && (mode === 'open' || mode === 'paused')
}

const purchasedStatuses = new Set([
  'paid', 'fulfilling', 'partially_delivered', 'delivered', 'completed',
  'refund_pending', 'partially_refunded', 'refunded',
])

export function orderTicketLabels(order: { status: string; paid_at?: string | null }) {
  // A refund does not undo the purchase. Some order summaries omit paid_at.
  return order.paid_at || purchasedStatuses.has(order.status)
    ? { action: 'tickets.create', progress: 'tickets.orderProgress' }
    : { action: 'tickets.orderInquiry', progress: 'tickets.inquiryProgress' }
}

export function ticketTone(status: TicketStatus) {
  return ({
    pending: 'neutral', processing: 'info', waiting_customer: 'warning',
    resolved: 'success', closed: 'neutral',
  } as const)[status]
}

export interface TicketTarget {
  target_type: 'order' | 'child' | 'item'
  target_id: number
}

export const wholeOrder: TicketTarget = { target_type: 'order', target_id: 0 }

export interface TicketTargetOption extends TicketTarget {
  product: string
  order_no: string
  direct: boolean
}

export interface TicketHours {
  enabled: boolean
  timezone: string
  weekdays: number[]
  start: string
  end: string
  open: boolean
  next_open_at?: string
}

// Weekdays and opening hours are in the support team's timezone. The API
// determines whether the team is open, including shifts ending at 24:00.
export function ticketSchedule(hours: TicketHours, locale: string) {
  const weekday = new Intl.DateTimeFormat(locale, { weekday: 'short', timeZone: 'UTC' })
  const day = (i: number) => weekday.format(Date.UTC(2024, 0, i)) // January 1 was Monday.
  const days = [...new Set(hours.weekdays)].sort((a, b) => a - b)
  const ranges: string[] = []
  for (let i = 0; i < days.length; i++) {
    const start = days[i]!
    while (days[i + 1] === days[i]! + 1) i++
    ranges.push(start === days[i] ? day(start) : day(start) + '–' + day(days[i]!))
  }
  const next = Date.parse(hours.next_open_at || '')
  const nextOpen = !hours.open && Number.isFinite(next)
    ? new Intl.DateTimeFormat(locale, {
        timeZone: hours.timezone, month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
      }).format(next)
    : ''
  return { weekdays: ranges.join(locale.startsWith('zh') ? '、' : ', '), nextOpen }
}

export const ticketImageLimit = 3
export const ticketImageBytes = 5 * 1024 * 1024

export function ticketImageError(file: Blob) {
  if (!['image/png', 'image/jpeg'].includes(file.type) || file.size === 0) return 'format'
  return file.size > ticketImageBytes ? 'size' : ''
}

export function ticketImageDimensionsValid(width: number, height: number) {
  return width > 0 && height > 0 && width <= 8192 && height <= 8192 && width * height <= 8 * 1024 * 1024
}

export function ticketMessagePayload(payload: object, files: readonly File[]) {
  if (!files.length) return payload
  const data = new FormData()
  data.append('payload', JSON.stringify(payload))
  files.forEach((file, index) => {
    // Never send user-provided filenames. They may identify the account.
    data.append('images', file, 'image-' + (index + 1) + (file.type === 'image/png' ? '.png' : '.jpg'))
  })
  return data
}

export function ticketTargets(targets: TicketTargetOption[]) {
  const children = targets.filter(target => target.target_type === 'child')
  const items = targets.filter(target => target.target_type === 'item')
  if (children.length < 2) return items.length > 1 ? items : []
  return targets.filter(target => target.target_type !== 'order')
}

export function allowedCategories(categories: TicketCategory[], selected?: TicketTargetOption) {
  return ticketCategories.filter(category => categories.includes(category) &&
    (category !== 'direct' || !selected || selected.direct))
}

// A first line of defence for accidental credential pastes. The server validates every message again.
export function ticketTextError(body: string, creating: boolean) {
  const text = body.trim()
  const size = Array.from(text).length
  if (size < (creating ? 5 : 1) || size > 2000) return creating ? 'length' : 'replyLength'
  const sanitized = text.replace(/\bDJ[0-9]{16,24}\b/gi, '')
  const field = /(?:access[_-]?token|refresh[_-]?token|session[_-]?token|authorization|password|api[_-]?key|密码|密碼|验证码|驗證碼|口令|密钥|金鑰|cvv|cvc|otp|verification code)["'\s]*(?:[:=：是为為]|\s)\s*["']?\S+/i
  if (field.test(sanitized) || /bearer\s+\S+|eyJ[\w-]{15,}\.|sk-[a-z0-9_-]{15,}|(?:\d[ -]?){15}\d|(?:验证码|驗證碼)\d{4,8}/i.test(sanitized)) {
    return 'sensitive'
  }
  return ''
}

function newTicketRequestID() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, '0')).join('')
}

// File identity distinguishes edits even for two screenshots with identical names and sizes.
function sameFiles(a: readonly File[], b: readonly File[]) {
  return a.length === b.length && a.every((file, index) => file === b[index])
}

// Keep the request key only for the current draft. Identical retries after a timeout must be safe.
export function ticketRequestKey() {
  let last = ''
  let key = ''
  let images: readonly File[] = []
  return (payload: object, files: readonly File[] = []) => {
    const content = JSON.stringify(payload)
    if (content !== last || !sameFiles(images, files)) {
      key = newTicketRequestID()
      last = content
      images = [...files]
    }
    return key
  }
}

// The server might have accepted a reply even when the browser lost its response.
// Keep retrying the same command (including the original version) across background refreshes.
export function ticketReplyDraft() {
  let pending: { request_id: string; body: string; version: number } | undefined
  let images: readonly File[] = []
  return {
    prepare(body: string, version: number, files: readonly File[] = []) {
      if (!pending || pending.body !== body || !sameFiles(images, files)) {
        pending = { request_id: newTicketRequestID(), body, version }
        images = [...files]
      }
      return pending
    },
    clear() {
      pending = undefined
      images = []
    },
  }
}
