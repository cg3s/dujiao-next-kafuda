export const ticketCategories = ['payment', 'direct', 'delivery', 'invoice', 'refund', 'other'] as const
export type TicketCategory = typeof ticketCategories[number]
export type TicketStatus = 'pending' | 'processing' | 'waiting_customer' | 'resolved' | 'closed'
export const ticketFilters = ['all', 'waiting_customer', 'resolved', 'active', 'closed'] as const
export type TicketFilter = typeof ticketFilters[number]

export function ticketEnabled(mode: unknown, reseller: boolean) {
  return !reseller && (mode === 'open' || mode === 'paused')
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
