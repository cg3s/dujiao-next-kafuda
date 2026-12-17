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

// Keep the request key only for the current draft. Identical retries after a timeout must be safe.
export function ticketRequestKey() {
  let last = ''
  let key = ''
  return (payload: object) => {
    const content = JSON.stringify(payload)
    if (content !== last) {
      key = newTicketRequestID()
      last = content
    }
    return key
  }
}

// The server might have accepted a reply even when the browser lost its response.
// Keep retrying the same command (including the original version) across background refreshes.
export function ticketReplyDraft() {
  let pending: { request_id: string; body: string; version: number } | undefined
  return {
    prepare(body: string, version: number) {
      if (!pending || pending.body !== body) {
        pending = { request_id: newTicketRequestID(), body, version }
      }
      return pending
    },
    clear() { pending = undefined },
  }
}
