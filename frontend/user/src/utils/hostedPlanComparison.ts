import {
  getHostedRechargeSkuPlan,
  isDirectCreditPlanOption,
  isDirectSkuAvailable,
  type DirectSkuSpecOption,
} from './directPurchase.ts'
import { amountToCents } from './money.ts'

export type ChatGptPlanTierKey = 'go' | 'plus' | 'pro100' | 'pro200' | 'pro500'

export interface PlanComparisonTierEntry {
  tierKey: ChatGptPlanTierKey
  planValue: string
  label: string
  officialUsd: string
  proCode?: '100' | '200' | '500'
  priceText?: string
  isPro: boolean
}

export interface HostedPlanComparisonModel {
  activeTier: PlanComparisonTierEntry | null
  leftTier: PlanComparisonTierEntry | null
  rightTiers: PlanComparisonTierEntry[]
  canCompare: boolean
}

export interface PlanComparisonRowSpec {
  key: 'model' | 'quota' | 'speed' | 'dots' | 'storage' | 'early' | 'codex' | 'ads'
  isDiff: boolean
  highlight?: boolean
  proDynamic?: boolean
}

export const CHATGPT_PLAN_COMPARE_ROWS: readonly PlanComparisonRowSpec[] = [
  { key: 'model', isDiff: true },
  { key: 'quota', isDiff: true, highlight: true, proDynamic: true },
  { key: 'speed', isDiff: true, proDynamic: true },
  { key: 'dots', isDiff: true, proDynamic: true },
  { key: 'storage', isDiff: true },
  { key: 'early', isDiff: true, proDynamic: true },
  { key: 'codex', isDiff: false, proDynamic: true },
  { key: 'ads', isDiff: false },
] as const

export const CHATGPT_TIER_CHIP_KEYS: Record<ChatGptPlanTierKey, readonly string[]> = {
  go: ['moreMessages', 'moreImages', 'moreMemory', 'moreVoice', 'withAds'],
  plus: ['advancedModel', 'dotsAssistant', 'codexAuto', 'storage20g', 'noAds'],
  pro100: ['proModel', 'fastResponse', 'quota5x', 'storage100g', 'earlyAccess'],
  pro200: ['proModel', 'prioritySpeed', 'quota20x', 'storage100g', 'earlyAccess'],
  pro500: ['proModel', 'topSpeed', 'quotaMax', 'storage100g', 'earlyAccess'],
}

const OFFICIAL_USD_BY_TIER: Record<ChatGptPlanTierKey, string> = {
  go: '$8',
  plus: '$20',
  pro100: '$100',
  pro200: '$200',
  pro500: '$500',
}

const PRO_CODE_BY_TIER: Partial<Record<ChatGptPlanTierKey, '100' | '200' | '500'>> = {
  pro100: '100',
  pro200: '200',
  pro500: '500',
}

const PRO_TIER_ORDER: readonly ChatGptPlanTierKey[] = ['pro100', 'pro200', 'pro500']

export function resolveChatGptPlanTier(
  plan: Pick<DirectSkuSpecOption, 'value' | 'label' | 'defaultLabel' | 'group'>,
): ChatGptPlanTierKey | null {
  if (isDirectCreditPlanOption(plan as DirectSkuSpecOption)) return null
  const value = String(plan.value || '').trim().toLowerCase()
  const text = `${value} ${plan.defaultLabel || ''} ${plan.label || ''}`.toLowerCase()

  if (/\bpro[\s_-]*(?:50\s*x|500)\b/.test(text)) return 'pro500'
  if (/\bpro[\s_-]*(?:20\s*x|200)\b/.test(text)) return 'pro200'
  if (/\bpro[\s_-]*(?:5\s*x|100)\b/.test(text)) return 'pro100'
  if (/\bplus\b/.test(text)) return 'plus'
  if (value === 'go' || /^go(?:[_-]|$)/.test(value) || /\bgo\b/.test(text)) return 'go'
  if (/\bpro\b/.test(text)) return 'pro200'
  return null
}

export function buildHostedPlanComparisonModel(
  plans: readonly DirectSkuSpecOption[],
  activePlan: string,
  planPrices?: Record<string, string> | null,
): HostedPlanComparisonModel {
  const byTier = new Map<ChatGptPlanTierKey, PlanComparisonTierEntry>()
  let activeTier: PlanComparisonTierEntry | null = null

  for (const plan of plans) {
    const tierKey = resolveChatGptPlanTier(plan)
    if (!tierKey) continue
    const entry: PlanComparisonTierEntry = {
      tierKey,
      planValue: plan.value,
      label: plan.label,
      officialUsd: OFFICIAL_USD_BY_TIER[tierKey],
      proCode: PRO_CODE_BY_TIER[tierKey],
      priceText: planPrices?.[plan.value] || undefined,
      isPro: tierKey === 'pro100' || tierKey === 'pro200' || tierKey === 'pro500',
    }
    if (!byTier.has(tierKey)) {
      byTier.set(tierKey, entry)
    }
    if (plan.value === activePlan) {
      activeTier = entry
    }
  }

  const proTiers = PRO_TIER_ORDER
    .map(key => byTier.get(key))
    .filter((entry): entry is PlanComparisonTierEntry => Boolean(entry))

  const plusTier = byTier.get('plus') ?? null
  const goTier = byTier.get('go') ?? null

  if (plusTier && proTiers.length > 0) {
    return {
      activeTier,
      leftTier: plusTier,
      rightTiers: proTiers,
      canCompare: true,
    }
  }

  if (goTier && proTiers.length > 0) {
    return {
      activeTier,
      leftTier: goTier,
      rightTiers: proTiers,
      canCompare: true,
    }
  }

  if (goTier && plusTier) {
    return {
      activeTier,
      leftTier: goTier,
      rightTiers: [plusTier],
      canCompare: true,
    }
  }

  return {
    activeTier,
    leftTier: plusTier ?? goTier,
    rightTiers: proTiers,
    canCompare: false,
  }
}

export function buildPlanMinPriceMap<T extends {
  id?: unknown
  sku_code?: unknown
  is_active?: boolean
  is_sold_out?: boolean
  stock_status?: string
  price_amount?: unknown
  spec_values?: Record<string, unknown> | null
}>(
  skus: readonly T[],
  options: {
    isHostedRecharge: boolean
    getSpecName: (sku: T) => string
    getPriceCents?: (sku: T) => number | null
    formatPrice: (amount: number) => string
  },
): Record<string, string> {
  const minByPlan = new Map<string, { availMin: number; anyMin: number }>()
  for (const sku of skus) {
    const planKey = options.isHostedRecharge
      ? getHostedRechargeSkuPlan(sku)
      : options.getSpecName(sku).trim()
    if (!planKey) continue
    const cents = options.getPriceCents ? options.getPriceCents(sku) : amountToCents(sku.price_amount)
    if (cents === null || cents < 0) continue
    const available = isDirectSkuAvailable(sku)
    const existing = minByPlan.get(planKey)
    if (existing) {
      if (available && cents < existing.availMin) existing.availMin = cents
      if (cents < existing.anyMin) existing.anyMin = cents
    } else {
      minByPlan.set(planKey, {
        availMin: available ? cents : Number.POSITIVE_INFINITY,
        anyMin: cents,
      })
    }
  }

  const result: Record<string, string> = {}
  for (const [planKey, prices] of minByPlan.entries()) {
    const resolved = Number.isFinite(prices.availMin) ? prices.availMin : prices.anyMin
    if (Number.isFinite(resolved)) {
      result[planKey] = options.formatPrice(resolved / 100)
    }
  }
  return result
}
