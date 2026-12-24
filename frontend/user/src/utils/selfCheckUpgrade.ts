import type { DirectSkuSpecOption, HostedSkuChoice } from './directPurchase.ts'

export interface CurrentSubscriptionTierOption {
  key: string
  label: string
  rank: number
  planValue?: string
}

export interface LockedRegionSelection {
  key: string
  label: string
}

export function resolveSubscriptionTierRank(
  plan: Pick<DirectSkuSpecOption, 'value' | 'label' | 'defaultLabel'>,
  fallbackIndex = 0,
): number {
  const value = String(plan.value || '').trim().toLowerCase()
  const text = `${value} ${plan.defaultLabel || ''} ${plan.label || ''}`.toLowerCase()

  if (value === 'go' || /\bgo\b/.test(text)) return 10
  if (/\bplus\b/.test(text)) return 20
  if (/\b(team|business)\b/.test(text)) return 30

  const proMultiplier = text.match(/\bpro[\s_-]*(\d+)\s*x\b/)
  if (proMultiplier) {
    return 100 + Number(proMultiplier[1]) * 10
  }

  const proNumber = text.match(/\bpro[\s_-]*(\d+)\b/)
  if (proNumber) {
    return 100 + Number(proNumber[1])
  }

  if (/\bpro\b/.test(text)) return 200
  return 1000 + fallbackIndex
}

export function buildCurrentSubscriptionTiers(
  subscriptionPlans: readonly DirectSkuSpecOption[],
): CurrentSubscriptionTierOption[] {
  const tiers: CurrentSubscriptionTierOption[] = subscriptionPlans.map((plan, index) => ({
    key: plan.value,
    label: plan.label,
    rank: resolveSubscriptionTierRank(plan, index),
    planValue: plan.value,
  }))

  const hasGo = tiers.some(tier => tier.rank === 10)
  const hasHigherChatGptTier = tiers.some(tier => tier.rank >= 20 && tier.rank < 1000)
  if (!hasGo && hasHigherChatGptTier) {
    tiers.unshift({
      key: '__virtual_go__',
      label: 'Go',
      rank: 10,
    })
  }

  return tiers.sort((a, b) => a.rank - b.rank)
}

export function filterHigherUpgradePlans(
  subscriptionPlans: readonly DirectSkuSpecOption[],
  currentTier: Pick<CurrentSubscriptionTierOption, 'key' | 'rank'> | null,
): DirectSkuSpecOption[] {
  if (!currentTier) return [...subscriptionPlans]
  return subscriptionPlans.filter((plan, index) => {
    if (plan.value === currentTier.key) return false
    return resolveSubscriptionTierRank(plan, index) > currentTier.rank
  })
}

export function getRegionSelectionKey(option: Pick<HostedSkuChoice, 'region' | 'label'>): string {
  const code = String(option.region || '').trim().toUpperCase()
  return code || String(option.label || '').trim()
}

export function buildUniqueRegionChoices(
  regions: readonly HostedSkuChoice[],
): LockedRegionSelection[] {
  const seen = new Set<string>()
  const out: LockedRegionSelection[] = []
  for (const option of regions) {
    const key = getRegionSelectionKey(option)
    if (!key || seen.has(key)) continue
    seen.add(key)
    out.push({ key, label: option.label })
  }
  return out
}

export function matchesLockedRegion(
  option: Pick<HostedSkuChoice, 'region' | 'label'>,
  locked: LockedRegionSelection | null,
): boolean {
  if (!locked) return true
  const optionKey = getRegionSelectionKey(option)
  return optionKey === locked.key || option.label === locked.label
}

export function filterSelectableRegions(
  regions: readonly HostedSkuChoice[],
  locked: LockedRegionSelection | null,
): HostedSkuChoice[] {
  return regions.filter(option => option.available && matchesLockedRegion(option, locked))
}
