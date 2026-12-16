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
  dismissedReceivedOrderNo = '',
): boolean => {
  if (!order || sheetOpen) return false
  if (isSmsOrderLive(order.status)) return true
  if (order.status === 'received') {
    return order.order_no !== dismissedReceivedOrderNo
  }
  return false
}

export type MobileBottomBarMode = 'none' | 'live' | 'checkout'

export const resolveMobileBottomBarMode = (params: {
  order: SmsOrderViewLike | null | undefined
  sheetOpen: boolean
  mobileTab: 'buy' | 'orders'
  isAuthenticated: boolean
  dismissedReceivedOrderNo: string
}): MobileBottomBarMode => {
  if (params.sheetOpen) return 'none'
  if (params.isAuthenticated && params.mobileTab === 'orders') return 'none'
  if (shouldShowLiveMiniBar(params.order, params.sheetOpen, params.dismissedReceivedOrderNo)) {
    return 'live'
  }
  return 'checkout'
}

export const shouldShowDesktopDockedBar = (params: {
  order: SmsOrderViewLike | null | undefined
  cardScrolledPast: boolean
  dismissedReceivedOrderNo: string
}): boolean => {
  if (!params.order || !params.cardScrolledPast) return false
  if (isSmsOrderLive(params.order.status)) return true
  if (params.order.status === 'received') {
    return params.order.order_no !== params.dismissedReceivedOrderNo
  }
  return false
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

export interface SmsCouponPreviewLike {
  service_code: string
  country_code: string
  original_amount: string
  coupon_code?: string
  coupon_discount: string
  pay_amount: string
  currency: string
}

export interface SmsPayableSummary {
  originalAmount: string
  discountAmount: string
  payAmount: string
  currency: string
  appliedCode: string
  hasDiscount: boolean
  isZeroPayable: boolean
}

export const hasPositiveMoneyValue = (raw?: string | number | null): boolean => {
  const num = Number(raw ?? 0)
  return Number.isFinite(num) && num > 0
}

export const resolveSmsPayableSummary = (params: {
  selectedServiceCode?: string | null
  selectedCountry?: { country_code: string; sale_amount: string; currency: string } | null
  couponPreview?: SmsCouponPreviewLike | null
  fallbackCurrency?: string
}): SmsPayableSummary | null => {
  const country = params.selectedCountry
  if (!country) return null
  const preview = params.couponPreview
  const previewMatches =
    Boolean(preview) &&
    String(preview!.service_code || '').toLowerCase() === String(params.selectedServiceCode || '').toLowerCase() &&
    String(preview!.country_code || '').toLowerCase() === String(country.country_code || '').toLowerCase()

  const originalAmount = previewMatches ? preview!.original_amount : country.sale_amount
  const discountAmount = previewMatches ? preview!.coupon_discount : '0.00'
  const payAmount = previewMatches ? preview!.pay_amount : country.sale_amount
  const currency = (previewMatches ? preview!.currency : country.currency) || params.fallbackCurrency || 'CNY'
  const appliedCode = previewMatches ? String(preview!.coupon_code || '').trim() : ''
  const hasDiscount = hasPositiveMoneyValue(discountAmount)
  const isZeroPayable = Number(payAmount) <= 0

  return {
    originalAmount,
    discountAmount,
    payAmount,
    currency,
    appliedCode,
    hasDiscount,
    isZeroPayable,
  }
}
