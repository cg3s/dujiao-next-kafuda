import { formatDirectSkuRegionLabel, getDirectSkuRegion, isHostedRechargeType, isSingleItemDirectType } from './directPurchase.ts'
import { resolveLocalizedSpecName } from './sku.ts'
import {
  formatHostedPlanLabel,
  getHostedRechargeSkuPlan,
  hostedPlanLabelKey,
  UNKNOWN_HOSTED_PLAN,
  type HostedRechargeSkuLike,
} from '../../../shared/hostedPlans.ts'

export interface OrderDisplayItem {
  title?: Record<string, string>
  sku_snapshot?: HostedRechargeSkuLike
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
  manual_form_submission?: unknown
  manual_form_schema_snapshot?: unknown
  instructions?: Record<string, string>
}

export interface OrderDisplayData {
  order_no: string
  status: string
  currency?: string
  created_at?: string
  total_amount?: string
  refunded_amount?: string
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

// Use the purchased plan, never a live catalog lookup. Keep the full SKU in item details.
export function orderPlanLabel(item: OrderDisplayItem, locale: string, oneMonth: string): string {
  const sku = item.sku_snapshot
  if (!sku || !isSingleItemDirectType(item.fulfillment_type)) return ''
  const spec = sku.spec_values
  const label = spec?.[hostedPlanLabelKey(locale)]
  if (typeof label === 'string' && label.trim()) return label.trim()

  const localName = resolveLocalizedSpecName(spec, locale)
  const plan = getHostedRechargeSkuPlan(sku)
  if (plan !== UNKNOWN_HOSTED_PLAN) {
    const formatted = formatHostedPlanLabel(plan, oneMonth)
    if (isHostedRechargeType(item.fulfillment_type) && formatted !== formatHostedPlanLabel(plan)) return formatted
    if (!localName && (spec?.plan || /^codex_\d+$/.test(plan))) return formatted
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
