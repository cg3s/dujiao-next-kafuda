// Both the product editor and the storefront must resolve the same plan across regions and channels.
export const UNKNOWN_DIRECT_SKU_REGION = '__unknown__'

export const getDirectSkuRegion = (sku?: {
  spec_values?: Record<string, unknown> | null
} | null): string => {
  const raw = typeof sku?.spec_values?.country === 'string' ? sku.spec_values.country.trim().toUpperCase() : ''
  return raw || UNKNOWN_DIRECT_SKU_REGION
}

export type HostedRechargeSkuLike = {
  id?: unknown
  sku_code?: unknown
  price_amount?: unknown
  is_active?: boolean
  is_sold_out?: boolean
  stock_status?: string
  sort_order?: number | string | null
  spec_values?: Record<string, unknown> | null
}

const getHostedProductCode = (sku?: HostedRechargeSkuLike | null): string => {
  const fromSpec = typeof sku?.spec_values?.product_code === 'string' ? sku.spec_values.product_code.trim() : ''
  if (fromSpec) return fromSpec.toLowerCase()
  return typeof sku?.sku_code === 'string' ? sku.sku_code.trim().toLowerCase() : ''
}

const hostedCodeWithoutPrefix = (code: string) =>
  code.replace(/^(?:chatgpt|gpt)[_-]+/, '').replace(/-/g, '_')

// Quefa appends the compact marker after the actual tier (e.g. pro_20x_pro20x).
const hostedChannel2Suffix = /^(plus|go|pro(?:_?\d+x)?)_pro20x(?=_|$)/

export const isHostedChannel2Sku = (sku?: HostedRechargeSkuLike | null): boolean => {
  const code = getHostedProductCode(sku)
  if (hostedChannel2Suffix.test(hostedCodeWithoutPrefix(code))) return true
  const mode = typeof sku?.spec_values?.fulfillment_mode === 'string' ? sku.spec_values.fulfillment_mode.trim().toLowerCase() : ''
  const region = getDirectSkuRegion(sku)
  return mode === 'direct' && region === 'PH' && !code.includes('codex')
}

export const UNKNOWN_HOSTED_PLAN = '__unknown__'

export const getHostedRechargeSkuPlan = (sku: HostedRechargeSkuLike): string => {
  const storedPlan = typeof sku.spec_values?.plan === 'string'
    ? sku.spec_values.plan.trim().toLowerCase().replace(/[\s_-]+/g, '_')
    : ''
  const country = getDirectSkuRegion(sku).toLowerCase()
  const regionTokens = ['ph', 'philippines', 'eg', 'egypt', 'us', country]
  const plan = storedPlan || hostedCodeWithoutPrefix(getHostedProductCode(sku))
    .split('_')
    .filter(part => part && !regionTokens.includes(part) && !/^(cdk|auto|recharge|direct|hosted|(?:channel|ch)\d+)$/.test(part))
    .join('_')
  return plan.replace(hostedChannel2Suffix, '$1').replace(/^pro_?(\d+x)(?=_|$)/, 'pro_$1') || UNKNOWN_HOSTED_PLAN
}

export const hostedPlanLabelKey = (locale: string) => 'plan_label_' + locale

const monthlyPlanTitles = new Map([
  ['plus_1m', 'Plus'],
  ['pro_5x_1m', 'Pro 100'],
  ['pro_20x_1m', 'Pro 200'],
  ['pro_50x_1m', 'Pro 500'],
])

export const formatHostedPlanLabel = (plan: string, oneMonth?: string): string => {
  const title = monthlyPlanTitles.get(plan)
  if (title && oneMonth) return title + ' ' + oneMonth
  return plan.replace(/[_-]+/g, ' ')
    .replace(/([a-z])(\d+x\b)/gi, '$1 $2')
    .replace(/\b(\d+[my]|[a-z])/gi, token => token.toUpperCase())
}

export const formatDirectCreditPlanLabel = (label: string): string => {
  const trimmed = label.trim()
  const stripped = trimmed
    .replace(/^codex(?:\s*(?:点数|點數|credits?))?(?:\s+|$)/i, '')
    .replace(/^credits?[_\-\s]*(?=\d)/i, '')
    .trim()
  return stripped || trimmed
}
