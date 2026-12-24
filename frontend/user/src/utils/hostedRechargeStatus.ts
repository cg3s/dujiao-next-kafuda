import { isHostedRechargeType } from './directPurchase.ts'

export const HOSTED_RECHARGE_STAGES = [
  'waiting_payment',
  'waiting_procurement',
  'procurement_blocked',
  'waiting_submit',
  'recharging',
  'resubmit_required',
  'manual_review',
  'refunding',
  'succeeded',
  'closed',
  'refunded',
] as const

export type HostedRechargeStage = typeof HOSTED_RECHARGE_STAGES[number]
export type TerminalHostedRechargeStage = Extract<HostedRechargeStage, 'succeeded' | 'closed' | 'refunded'>

// Only animate work in progress. Completed orders always show the static steps.
export function hostedRechargeScene(stage: HostedRechargeStage, paused = false, unavailable = false) {
  if (paused || unavailable) return null
  switch (stage) {
    case 'waiting_procurement':
    case 'waiting_submit':
    case 'resubmit_required':
      return 'walk'
    case 'recharging':
      return 'seek'
    default:
      return null
  }
}

export function hostedRechargeSteps(stage: HostedRechargeStage) {
  const paid = stage !== 'waiting_payment' && stage !== 'closed'
  const confirming = stage === 'waiting_submit' || stage === 'resubmit_required'
  const processing = stage === 'recharging' || stage === 'manual_review' || stage === 'refunding'
  const succeeded = stage === 'succeeded'
  return [
    { key: 'payment', state: paid ? 'done' : stage === 'waiting_payment' ? 'active' : 'pending' },
    { key: 'account', state: confirming ? 'active' : processing || succeeded || stage === 'refunded' ? 'done' : 'pending' },
    { key: 'fulfillment', state: succeeded ? 'done' : processing ? 'active' : 'pending' },
  ] as const
}

export interface HostedRechargeStatus {
  stage: HostedRechargeStage
  progress_stage?: string
  progress_message?: string
  progress_updated_at?: string
  account_email_masked?: string
  attempt_no?: number
  paused?: boolean
  retry_allowed?: boolean
  next_action?: string
  error_category?: string
  failure_code?: string
  can_submit_redemption: boolean
  can_open_fulfillment: boolean
  has_hosted_entry?: boolean
  price_adjustment_amount?: string
  price_adjustment_currency?: string
  price_adjustment_synced_at?: string
  updated_at: string
  completed_at?: string
}

type OrderItemFulfillment = { fulfillment_type?: string }

type HostedRechargeOrderCandidate = {
  order_no?: string
  status?: string
  items?: OrderItemFulfillment[]
  children?: { items?: OrderItemFulfillment[] }[]
}

export function isHostedRechargeOrderFulfillment(
  items?: readonly OrderItemFulfillment[],
  fulfillmentType?: string,
): boolean {
  return isHostedRechargeType(fulfillmentType)
    || Boolean(items?.some((item) => isHostedRechargeType(item?.fulfillment_type)))
}

export function isHostedRechargeOrder(order: HostedRechargeOrderCandidate | null | undefined): boolean {
  if (!order) return false
  if (isHostedRechargeOrderFulfillment(order.items)) return true
  return Boolean(order.children?.some((child) => isHostedRechargeOrderFulfillment(child?.items)))
}

function hostedRechargeParentOrderNo(order: HostedRechargeOrderCandidate): string {
  const child = order.children?.length === 1 ? order.children[0] : undefined
  if (isHostedRechargeOrderFulfillment(child?.items) || isHostedRechargeOrderFulfillment(order.items)) {
    return order.order_no || ''
  }
  return ''
}

export function hostedRechargeStatusOrderNo(order: HostedRechargeOrderCandidate | null): string {
  if (!order || !['paid', 'fulfilling', 'completed', 'refunded', 'canceled', 'expired'].includes(order.status ?? '')) {
    return ''
  }
  return hostedRechargeParentOrderNo(order)
}

export const HOSTED_SESSION_MAX_BYTES = 256 * 1024

export type HostedSessionValidationStatus =
  | 'empty'
  | 'too_large'
  | 'invalid_syntax'
  | 'not_object'
  | 'empty_session'
  | 'valid'

export interface HostedSessionValidationResult {
  valid: boolean
  status: HostedSessionValidationStatus
  errorKey: string
  email: string
}

/**
 * Validates raw text pasted into the ChatGPT Session JSON textarea before submission.
 * Checks byte size, strict JSON syntax, non-null plain object root, and non-empty object
 * (catching `{}` returned when the user is not yet signed in to chatgpt.com).
 */
export function validateHostedSessionJson(rawInput: string | null | undefined): HostedSessionValidationResult {
  const raw = String(rawInput ?? '').trim()
  if (!raw) {
    return { valid: false, status: 'empty', errorKey: '', email: '' }
  }
  if (new TextEncoder().encode(raw).length > HOSTED_SESSION_MAX_BYTES) {
    return { valid: false, status: 'too_large', errorKey: 'hostedRecharge.submit.tooLarge', email: '' }
  }

  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return { valid: false, status: 'invalid_syntax', errorKey: 'hostedRecharge.submit.invalidJsonSyntax', email: '' }
  }

  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
    return { valid: false, status: 'not_object', errorKey: 'hostedRecharge.submit.invalidJsonObject', email: '' }
  }

  const record = parsed as Record<string, any>
  if (Object.keys(record).length === 0) {
    return { valid: false, status: 'empty_session', errorKey: 'hostedRecharge.submit.emptySessionObject', email: '' }
  }

  const rawEmail = record?.user?.email || record?.email || ''
  const email = typeof rawEmail === 'string' && rawEmail.includes('@') ? rawEmail.trim() : ''

  return { valid: true, status: 'valid', errorKey: '', email }
}

export function isTerminalHostedRechargeStage(stage?: string): stage is TerminalHostedRechargeStage {
  return stage === 'succeeded' || stage === 'closed' || stage === 'refunded'
}

export function parseHostedRechargeStatus(input: unknown): HostedRechargeStatus | null {
  if (!input || typeof input !== 'object') return null
  const raw = input as Partial<HostedRechargeStatus>
  const stage = HOSTED_RECHARGE_STAGES.find((candidate) => candidate === raw.stage)
  if (!stage) return null
  if (typeof raw.updated_at !== 'string' || !Number.isFinite(Date.parse(raw.updated_at))) return null
  const rawAdjustment = typeof raw.price_adjustment_amount === 'string' ? raw.price_adjustment_amount.trim() : ''
  const parsedAdjustmentNum = rawAdjustment ? Number(rawAdjustment) : NaN
  const priceAdjustmentAmount = rawAdjustment && Number.isFinite(parsedAdjustmentNum) && parsedAdjustmentNum > 0
    ? rawAdjustment
    : undefined
  const priceAdjustmentCurrency = priceAdjustmentAmount
    ? (typeof raw.price_adjustment_currency === 'string' && raw.price_adjustment_currency.trim()
      ? raw.price_adjustment_currency.trim().toUpperCase()
      : 'CNY')
    : undefined
  const priceAdjustmentSyncedAt = priceAdjustmentAmount
    && typeof raw.price_adjustment_synced_at === 'string'
    && Number.isFinite(Date.parse(raw.price_adjustment_synced_at))
    ? raw.price_adjustment_synced_at
    : undefined
  return {
    stage,
    progress_stage: typeof raw.progress_stage === 'string' && raw.progress_stage ? raw.progress_stage : undefined,
    progress_message: typeof raw.progress_message === 'string' && raw.progress_message ? raw.progress_message : undefined,
    progress_updated_at: typeof raw.progress_updated_at === 'string' && Number.isFinite(Date.parse(raw.progress_updated_at))
      ? raw.progress_updated_at
      : undefined,
    account_email_masked: typeof raw.account_email_masked === 'string' && raw.account_email_masked ? raw.account_email_masked : undefined,
    attempt_no: typeof raw.attempt_no === 'number' && Number.isFinite(raw.attempt_no) && raw.attempt_no > 0 ? Math.floor(raw.attempt_no) : undefined,
    paused: Boolean(raw.paused),
    retry_allowed: Boolean(raw.retry_allowed),
    next_action: typeof raw.next_action === 'string' && raw.next_action ? raw.next_action : undefined,
    error_category: typeof raw.error_category === 'string' && raw.error_category ? raw.error_category : undefined,
    failure_code: typeof raw.failure_code === 'string' && raw.failure_code ? raw.failure_code : undefined,
    can_submit_redemption: Boolean(raw.can_submit_redemption),
    can_open_fulfillment: Boolean(raw.can_open_fulfillment),
    has_hosted_entry: Boolean(raw.has_hosted_entry),
    price_adjustment_amount: priceAdjustmentAmount,
    price_adjustment_currency: priceAdjustmentCurrency,
    price_adjustment_synced_at: priceAdjustmentSyncedAt,
    updated_at: raw.updated_at,
    completed_at: typeof raw.completed_at === 'string' && Number.isFinite(Date.parse(raw.completed_at))
      ? raw.completed_at
      : undefined,
  }
}

const ACTIVE_POLL_INTERVAL = 5_000
const SLOW_POLL_INTERVAL = 25_000

type HostedRechargeConnectivity = {
  isOnline: () => boolean
  events: Pick<EventTarget, 'addEventListener' | 'removeEventListener'>
}

export function startHostedRechargePolling(
  fetchStatus: () => Promise<unknown>,
  onUpdate: (status: HostedRechargeStatus | null) => void,
  page: Pick<Document, 'visibilityState' | 'addEventListener' | 'removeEventListener'>,
  syncTerminalOrder?: (stage: TerminalHostedRechargeStage) => Promise<boolean>,
  connectivity?: HostedRechargeConnectivity,
): () => void {
  let stopped = false
  let inFlight = false
  let reconnectedWhileInFlight = false
  let lastStage: HostedRechargeStage | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  const isOnline = () => connectivity?.isOnline() ?? true
  const terminalStage = () => (isTerminalHostedRechargeStage(lastStage) ? lastStage : undefined)

  const stop = () => {
    stopped = true
    clearTimeout(timer)
    page.removeEventListener('visibilitychange', onVisibilityChange)
    connectivity?.events.removeEventListener('online', onOnline)
    connectivity?.events.removeEventListener('offline', onOffline)
    connectivity?.events.removeEventListener('pageshow', onPageShow)
  }

  const schedule = (interval: number, retryAfterReconnect: boolean) => {
    if (stopped || page.visibilityState !== 'visible' || !isOnline()) return
    if (retryAfterReconnect && reconnectedWhileInFlight) void refresh()
    else timer = setTimeout(refresh, interval)
  }

  const refresh = async () => {
    if (stopped || inFlight || page.visibilityState === 'hidden') return
    if (!isOnline()) {
      if (!terminalStage()) onUpdate(null)
      return
    }
    inFlight = true
    reconnectedWhileInFlight = false
    const confirmedStage = terminalStage()
    if (confirmedStage && syncTerminalOrder) {
      try {
        if (await syncTerminalOrder(confirmedStage)) stop()
      } catch {
        // Keep last confirmed stage while order detail catches up.
      } finally {
        inFlight = false
      }
      schedule(ACTIVE_POLL_INTERVAL, true)
      return
    }
    let status: HostedRechargeStatus | null = null
    try {
      status = parseHostedRechargeStatus(await fetchStatus())
    } catch {
      // Keep last confirmed stage on transient network errors.
    } finally {
      inFlight = false
    }
    if (stopped) return
    if (status) lastStage = status.stage
    onUpdate(status)
    if (terminalStage()) {
      if (!syncTerminalOrder) {
        stop()
        return
      }
      void refresh()
    } else {
      if (status && !isOnline()) onUpdate(null)
      const slow = lastStage === 'manual_review' || lastStage === 'procurement_blocked'
      schedule(slow ? SLOW_POLL_INTERVAL : ACTIVE_POLL_INTERVAL, status === null)
    }
  }

  const onVisibilityChange = () => {
    clearTimeout(timer)
    void refresh()
  }
  const onPageShow = (event: Event) => {
    if ((event as PageTransitionEvent).persisted) onVisibilityChange()
  }
  const onOffline = () => {
    clearTimeout(timer)
    if (!terminalStage()) onUpdate(null)
  }
  const onOnline = () => {
    clearTimeout(timer)
    if (page.visibilityState !== 'visible') return
    if (inFlight) reconnectedWhileInFlight = true
    else void refresh()
  }

  page.addEventListener('visibilitychange', onVisibilityChange)
  connectivity?.events.addEventListener('online', onOnline)
  connectivity?.events.addEventListener('offline', onOffline)
  connectivity?.events.addEventListener('pageshow', onPageShow)
  void refresh()
  return stop
}
