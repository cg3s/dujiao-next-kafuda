import { formatDirectSkuRegionLabel, getDirectSkuRegion, isDirectCreditSku, isHostedRechargeType, isSingleItemDirectType, UNKNOWN_DIRECT_SKU_REGION } from './directPurchase.ts'
import { resolveLocalizedSpecName } from './sku.ts'
import { amountToCents } from './money.ts'
import type { InvoiceBreakdown } from './invoiceFee.ts'
import {
  formatHostedPlanLabel,
  getHostedRechargeSkuPlan,
  hostedPlanLabelKey,
  UNKNOWN_HOSTED_PLAN,
  type HostedRechargeSkuLike,
} from '../../../shared/hostedPlans.ts'

export interface OrderDisplayItem {
  title?: Record<string, string>
  sku_snapshot?: HostedRechargeSkuLike & { delivery_ui_module?: string }
  fulfillment_type: string
  quantity?: number
  tags?: string[]
  original_unit_price?: string
  original_total_price?: string
  total_price?: string
  coupon_discount_amount?: string
  promotion_discount_amount?: string
  wholesale_discount_amount?: string
  member_discount_amount?: string
  enterprise_discount_amount?: string
  manual_form_submission?: unknown
  manual_form_schema_snapshot?: unknown
  instructions?: Record<string, string>
}

export interface OrderAssistPreview {
  group_buy?: any
  reviews?: any
  lottery_chances?: number
  tickets?: any
  self_refund?: any
  invoice_reissue?: Record<string, any>
}

export interface OrderDisplayData {
  assist_preview?: OrderAssistPreview
  group_buy?: { verifying?: boolean; [key: string]: unknown }
  group_buy_role?: 'leader' | 'member' | string
  payment_review_pending?: boolean
  payment_awaiting_closure?: boolean
  payment_deadline?: string
  order_no: string
  status: string
  currency?: string
  created_at?: string
  paid_at?: string
  expires_at?: string
  canceled_at?: string
  original_amount?: string
  discount_amount?: string
  promotion_discount_amount?: string
  wholesale_discount_amount?: string
  member_discount_amount?: string
  enterprise_discount_amount?: string
  total_amount?: string
  wallet_paid_amount?: string
  online_paid_amount?: string
  refunded_amount?: string
  invoice_requested?: boolean
  invoice_reissue_no?: string
  invoice_reissue_fee_amount?: string
  invoice_reissue_fee_rate_percent?: string
  chatgpt_billing_enabled?: boolean
  invoice_fee_rate_percent?: string
  invoice_fee_amount?: string
  invoice_status?: string
  invoice_info?: InvoiceBreakdown & { invoice_type?: 'normal' | 'special' | string; title?: string; email?: string; has_file?: boolean; file_name?: string; admin_order_id?: number }
  items?: OrderDisplayItem[]
  children?: OrderDisplayData[]
  fulfillment?: {
    type: string
    status: string
    payload?: string
    payload_line_count?: number
    delivery_data?: unknown
    logistics?: unknown
  }
}

export function invoiceDownloadState(order: OrderDisplayData, adminAssist = false) {
  if (!order.invoice_requested || order.invoice_status !== 'issued') return 'hidden'
  if (!order.invoice_info?.has_file) return 'missing'
  if (adminAssist && !order.invoice_info.admin_order_id) return 'hidden'
  return 'ready'
}

// Parent items normally mirror the children. Keep the original delivery owner for downloads.
export function orderProductGroups(order: OrderDisplayData) {
  const children = order.children ?? []
  const split = children.length > 1
  const sources = children.length ? children : [order]
  return sources.map(source => {
    const items = source.items?.length ? source.items : (!split ? order.items ?? [] : [])
    const delivery = !split && !source.fulfillment ? order : source
    const direct = items.some(item => isSingleItemDirectType(item.fulfillment_type))
      || isSingleItemDirectType(delivery.fulfillment?.type)
    return {
      child: split ? source : undefined,
      items,
      currency: source.currency || order.currency,
      deliveryOrderNo: delivery.order_no || order.order_no,
      fulfillment: direct ? undefined : delivery.fulfillment,
    }
  })
}

// Only a single recharge can be represented completely by the order header.
export function singleRechargeItem(order: OrderDisplayData, groups: ReturnType<typeof orderProductGroups>) {
  const group = groups[0]
  if (groups.length !== 1 || !group || group.items.length !== 1 || group.currency !== order.currency) return
  const item = group.items[0]
  if (!item || item.quantity !== 1 || !isSingleItemDirectType(item.fulfillment_type)) return
  if (item.manual_form_submission && Object.keys(item.manual_form_submission).length) return
  return item
}

// Use server-provided values. A sole payment covering the full total needs only its method label.
export function orderReceipt(order: OrderDisplayData, item?: OrderDisplayItem) {
  const total = amountToCents(order.total_amount)
  const positive = (value?: string) => (amountToCents(value) ?? 0) > 0
  const amounts: { label: string; value: string; discount: boolean }[] = []
  const original = order.original_amount ?? item?.original_unit_price
  if (original && amountToCents(original) !== total) {
    amounts.push({ label: 'orderDetail.amountOriginal', value: original, discount: false })
  }
  const discounts = [
    ['checkout.previewCoupon', order.discount_amount, item?.coupon_discount_amount],
    ['checkout.previewPromotion', order.promotion_discount_amount, item?.promotion_discount_amount],
    ['orderDetail.amountMemberDiscount', order.member_discount_amount, item?.member_discount_amount],
    ['orderDetail.amountEnterpriseDiscount', order.enterprise_discount_amount, item?.enterprise_discount_amount],
    ['orderDetail.amountWholesaleDiscount', order.wholesale_discount_amount, item?.wholesale_discount_amount],
  ] as const
  for (const [label, aggregate, allocated] of discounts) {
    const value = positive(aggregate) ? aggregate : allocated
    if (value && positive(value)) amounts.push({ label, value, discount: true })
  }
  const payments = [
    { label: 'orderDetail.amountWalletPaid', value: order.wallet_paid_amount },
    { label: 'orderDetail.amountOnlinePaid', value: order.online_paid_amount },
  ].filter(payment => positive(payment.value))
  let method = ''
  for (const { label, value } of payments) {
    if (!value) continue
    if (payments.length === 1 && amountToCents(value) === total) method = label
    else amounts.push({ label, value, discount: false })
  }

  const times = []
  if (order.created_at) times.push({ label: 'orderDetail.createdAtLabel', value: order.created_at })
  if (order.paid_at) times.push({ label: 'orderDetail.paidAtLabel', value: order.paid_at })
  else if (order.status === 'pending_payment' && order.payment_awaiting_closure && order.payment_deadline) {
    times.push({ label: 'orderDetail.paymentDeadline', value: order.payment_deadline })
  } else if (order.expires_at && ['pending_payment', 'expired'].includes(order.status)) {
    times.push({ label: 'orderDetail.expiresAtLabel', value: order.expires_at })
  }
  if (order.canceled_at) times.push({ label: 'orderDetail.canceledAtLabel', value: order.canceled_at })
  return { method, amounts, times }
}

export type HostedRechargeTier = 'Plus' | 'Pro' | 'Go' | 'credits' | ''

// Only the purchased SKU records the region. A plan or SKU code alone is ambiguous.
export function orderRechargeRegion(item: OrderDisplayItem, locale: string): string {
  if (!isSingleItemDirectType(item.fulfillment_type)) return ''
  const region = getDirectSkuRegion(item.sku_snapshot)
  return region.toLowerCase() === UNKNOWN_DIRECT_SKU_REGION ? '' : formatDirectSkuRegionLabel(region, locale, '')
}

// Display the actual selection. Merchant labels may omit the period, and a
// delivery channel marker is not part of the subscription the buyer receives.
export function rechargeSelectionLabel(item: OrderDisplayItem, locale: string, oneMonth: string): string {
  const sku = item.sku_snapshot
  if (!sku || !isSingleItemDirectType(item.fulfillment_type)) return ''
  const label = orderPlanLabel(item, locale, oneMonth)
  const region = orderRechargeRegion(item, locale)
  const monthly = /(?:^|_)1m$/.test(getHostedRechargeSkuPlan(sku)) && !isDirectCreditSku(sku, label)
  const period = monthly ? oneMonth : ''
  const parts = label.split(/\s+·\s+/).filter(part => part !== region && !/^(?:渠道|通道|通路|channel)\s*[a-z\d一二三四五六七八九十]+$|^(?:免预检|免預檢)$/i.test(part))
  const name = parts.join(' · ').replace(/(?:\s+·)?\s+(?:1\s*(?:[个個]月|month|m)|一[个個]月)$/i, match => monthly ? '' : match)
  const hasPeriod = /[月季年]|\b(?:month|monthly|year|yearly|\d+[my])\b/i.test(name)
  return [name, region, !hasPeriod && period].filter(Boolean).join(' · ')
}

export function hostedRechargeTier(item: OrderDisplayItem | undefined, locale: string): HostedRechargeTier {
  return isHostedRechargeType(item?.fulfillment_type) ? rechargeTier(item, locale) : ''
}

export function showChatGPTBilling(order: OrderDisplayData | null, item: OrderDisplayItem | undefined, locale: string) {
  if (order?.status !== 'completed' || order.chatgpt_billing_enabled !== true) return false
  const tier = rechargeTier(item, locale)
  return tier === 'Go' || tier === 'Plus' || tier === 'Pro'
}

export function showCheckoutChatGPTBilling(
  enabled: boolean | undefined,
  item: { fulfillmentType?: string; skuCode?: string; skuSpecValues?: Record<string, unknown> } | undefined,
  locale: string,
) {
  if (enabled !== true || !item) return false
  const tier = rechargeTier({
    fulfillment_type: item.fulfillmentType || '',
    sku_snapshot: {
      sku_code: item.skuCode || '',
      spec_values: item.skuSpecValues,
    },
  }, locale)
  return tier === 'Go' || tier === 'Plus' || tier === 'Pro'
}

// Identify the subscription from the purchased SKU, including older localized snapshots.
export function rechargeTier(item: OrderDisplayItem | undefined, locale: string): HostedRechargeTier {
  if (!item?.sku_snapshot || !isSingleItemDirectType(item.fulfillment_type)) return ''
  const sku = item.sku_snapshot
  const plan = getHostedRechargeSkuPlan(sku)
  const name = resolveLocalizedSpecName(sku.spec_values, locale)
  if (isDirectCreditSku(sku, `${plan} ${name}`)) return 'credits'
  const tier = /^(plus|pro|go)(?:_|$)/.exec(plan)?.[1]
    ?? /^(?:chatgpt\s+)?(plus|pro|go)\b/i.exec(name)?.[1]?.toLowerCase()
  if (tier === 'plus') return 'Plus'
  if (tier === 'pro') return 'Pro'
  if (tier === 'go') return 'Go'
  return ''
}

// Use the purchased plan, never a live catalog lookup.
export function orderPlanLabel(item: OrderDisplayItem, locale: string, oneMonth: string): string {
  const sku = item.sku_snapshot
  if (!sku || !isSingleItemDirectType(item.fulfillment_type)) return ''
  const spec = sku.spec_values
  const label = spec?.[hostedPlanLabelKey(locale)]
  if (typeof label === 'string' && label.trim()) return label.trim()

  const localName = resolveLocalizedSpecName(spec, locale)
  const plan = getHostedRechargeSkuPlan(sku)
  if (plan !== UNKNOWN_HOSTED_PLAN) {
    if (isHostedRechargeType(item.fulfillment_type) && plan === 'go_1m' && !localName) {
      return `${formatHostedPlanLabel('go')} ${oneMonth}`
    }
    const formatted = formatHostedPlanLabel(plan, oneMonth)
    if (isHostedRechargeType(item.fulfillment_type) && formatted !== formatHostedPlanLabel(plan)) return formatted
    if (!localName && (spec?.plan || isDirectCreditSku(sku, plan))) return formatted
  }
  // Legacy names can include "plan · country · channel". Keep meaningful plan separators.
  const segments = localName.split(/\s+·\s+/)
  if (segments.length < 2) return localName
  const channel = /^(?:渠道|通道|通路|channel)\s*[a-z\d一二三四五六七八九十]+$/i.test(segments[segments.length - 1] || '')
  if (channel) segments.pop()
  const region = getDirectSkuRegion(sku)
  const suffix = segments[segments.length - 1]
  if (segments.length > 1 && (channel || suffix === region || suffix === formatDirectSkuRegionLabel(region, locale, ''))) {
    segments.pop()
  }
  return segments.join(' · ')
}
