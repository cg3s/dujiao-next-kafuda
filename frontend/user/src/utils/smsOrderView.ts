export interface SmsOrderViewLike {
  order_no: string
  status: string
  sms_code?: string
  expires_at?: string
  cancel_after_at?: string
}

export const SMS_LIVE_STATUSES = new Set(['acquiring', 'waiting_code'])

export const isSmsOrderLive = (status?: string | null): boolean => {
  return Boolean(status && SMS_LIVE_STATUSES.has(status))
}

export const findActiveWaitingOrder = <T extends SmsOrderViewLike>(orders: readonly T[]): T | null => {
  for (const item of orders) {
    if (isSmsOrderLive(item.status)) {
      return item
    }
  }
  return null
}

export const countLiveSmsOrders = (orders: readonly SmsOrderViewLike[]): number => {
  let count = 0
  for (const item of orders) {
    if (isSmsOrderLive(item.status)) {
      count += 1
    }
  }
  return count
}

export const shouldAutoOpenMobileSheet = (
  order: SmsOrderViewLike | null | undefined,
  dismissedOrderNo: string,
): boolean => {
  if (!order || !isSmsOrderLive(order.status)) return false
  return order.order_no !== dismissedOrderNo
}

export const shouldShowLiveMiniBar = (
  order: SmsOrderViewLike | null | undefined,
  sheetOpen: boolean,
): boolean => {
  if (!order || sheetOpen) return false
  return isSmsOrderLive(order.status) || order.status === 'received'
}

export const formatSmsCountdown = (seconds: number): string => {
  const s = Math.max(0, Math.floor(seconds))
  const m = Math.floor(s / 60)
  const rem = s % 60
  return `${String(m).padStart(2, '0')}:${String(rem).padStart(2, '0')}`
}

export const computeRemainingSeconds = (targetIso: string | undefined, nowMs: number): number => {
  if (!targetIso) return 0
  const targetMs = new Date(targetIso).getTime()
  if (!Number.isFinite(targetMs)) return 0
  return Math.max(0, Math.ceil((targetMs - nowMs) / 1000))
}

export const computeExpiryProgressPercent = (
  remainingSeconds: number,
  totalWindowSeconds = 900,
): number => {
  if (totalWindowSeconds <= 0) return 0
  if (remainingSeconds <= 0) return 0
  const pct = Math.round((remainingSeconds / totalWindowSeconds) * 100)
  return Math.min(100, Math.max(4, pct))
}

export const normalizeSmsCopyValue = (raw?: string | null): string => {
  return String(raw || '').trim()
}
