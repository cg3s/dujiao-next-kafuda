export interface Tier {
  size: number
  leader_reward: string
  member_reward: string
}

export interface Offer {
  campaign_id: number
  rule_version: number
  name: string
  names?: Record<string, string>
  poster?: Record<string, string>
  terms?: Record<string, string>
  product_id: number
  product_slug: string
  sku_ids: number[]
  leader_reward: string
  member_reward: string
  ends_at: string
  open_hours: number
  invite_hours: number
  confirm_hours: number
  allow_public: boolean
  allow_existing_unpaid?: boolean
  allow_existing_paid?: boolean
  tiers?: Tier[]
}

export const groupStatuses = [
  'open', 'reserved', 'payment_verifying', 'awaiting_delivery', 'confirming',
  'review', 'rewarded', 'review_closed', 'expired', 'void',
] as const

export interface Group {
  id: string
  status: typeof groupStatuses[number]
  role?: 'leader' | 'member'
  size: number
  count: number
  paid_count?: number
  delivered_count?: number
  expires_at: string
  confirm_at?: string
  reward?: string
  order_no?: string
  share_token?: string
  offer: Offer
  public: boolean
  previous_rules?: boolean
  reason?: string
  intent?: string
}

export interface GroupOrder {
  intent: string
  userId: number
  productId: number
  skuId: number
}

export interface GroupQuote {
  eligible: boolean
  reason?: string
  mode: string
  quote_id: string
  rule_version: number
  currency: string
  total: string
  ordinary: { wallet: string; online: string }
  team: { wallet: string; online: string; reward: string }
  expires_at: string
}

export function activeIntent(order: GroupOrder | null, userId: number, item?: {
  productId: number; skuId?: number; quantity: number
}) {
  return order && userId && order.userId === userId && order.productId === item?.productId
    && order.skuId === item.skuId && item.quantity === 1 ? order.intent : ''
}

type GroupEntryState = { enabled?: boolean; total: number; mine_menu_visible?: boolean }

// Direct access remains available for existing participants, even if the menu is hidden.
export function showGroupEntry(result: GroupEntryState) {
  return result.mine_menu_visible === true || result.enabled === true || result.total > 0
}

export function showGroupMenu(result: GroupEntryState) {
  // Older API responses do not have an explicit menu preference.
  return result.mine_menu_visible ?? showGroupEntry(result)
}

export function canJoin(group: Group, now: number) {
  return group.status === 'open' && group.count < group.size && Date.parse(group.expires_at) > now + 120000
}

// Older team snapshots omit both flags and still require registration through this invitation.
export function joinRuleKey(offer: Pick<Offer, 'allow_existing_unpaid' | 'allow_existing_paid'>) {
  if (offer.allow_existing_unpaid) return offer.allow_existing_paid ? 'groupBuy.allNote' : 'groupBuy.unpaidNote'
  return offer.allow_existing_paid ? 'groupBuy.paidNote' : 'groupBuy.publicNote'
}

export function parsePlazaId(value: unknown) {
  if (value === undefined) return undefined
  if (typeof value !== 'string' || !/^[1-9]\d*$/.test(value) || Number(value) > 0xffffffff) return null
  return Number(value)
}

export function publicSeat(group: Group, now: number, campaign?: number) {
  return !!group.id && group.public && group.offer?.allow_public
    && (campaign === undefined || group.offer.campaign_id === campaign) && canJoin(group, now)
}

// A team can outlive its original offer. Only share a product picker and reward
// estimate across teams when they are on the same campaign revision.
export function campaignTeams(active: Offer | undefined, teams: Group[]) {
  const offer = active ?? teams[0]?.offer
  const mixed = teams.some(team => team.offer.rule_version !== offer?.rule_version
    || team.offer.product_id !== offer?.product_id || (active && team.previous_rules))
  return { offer: mixed ? active : offer, mixed }
}

export function rewardTiers(offer: Offer): Tier[] {
  return offer.tiers?.length ? offer.tiers : [{ size: 2, leader_reward: offer.leader_reward, member_reward: offer.member_reward }]
}

export function teamSize(offer: Offer) {
  return Math.max(...rewardTiers(offer).map(tier => tier.size))
}

// A four-person group may still be on the two-person tier. Match Rules.Rewards on the server.
export function rewardsAt(offer: Offer, people: number) {
  return rewardTiers(offer).filter(tier => tier.size <= people).pop()
}

export function maxReward(offer: Offer, role: 'leader' | 'member') {
  const key = role === 'leader' ? 'leader_reward' : 'member_reward'
  return rewardTiers(offer).reduce((best, tier) => Number(tier[key]) > Number(best) ? tier[key] : best, '0')
}

export interface ActiveGroupDeal {
  count: number
  campaignId: number
  maxSaving: string
}

export function resolveActiveGroupDeal(matchingOffers: Offer[], joinOnly?: Offer): ActiveGroupDeal | null {
  if (matchingOffers.length) {
    const bestReward = (item: Offer) => {
      const leader = maxReward(item, 'leader')
      const member = maxReward(item, 'member')
      return Number(leader) >= Number(member) ? leader : member
    }
    let best = matchingOffers[0]!
    let maxSaving = bestReward(best)
    for (const row of matchingOffers.slice(1)) {
      const candidate = bestReward(row)
      if (Number(candidate) > Number(maxSaving)) {
        best = row
        maxSaving = candidate
      }
    }
    return { count: matchingOffers.length, campaignId: best.campaign_id, maxSaving }
  }
  if (joinOnly) {
    return { count: 1, campaignId: joinOnly.campaign_id, maxSaving: maxReward(joinOnly, 'member') }
  }
  return null
}

// Product-page join reminders must only reflect open public group invitations
// for the currently selected SKU, using the joining member's reward.
export function resolvePublicGroupJoinBanner(groups: Group[], total?: number): ActiveGroupDeal | null {
  if (!groups.length) return null
  let best = groups[0]!
  let maxSaving = maxReward(best.offer, 'member')
  for (const group of groups.slice(1)) {
    const candidate = maxReward(group.offer, 'member')
    if (Number(candidate) > Number(maxSaving)) {
      best = group
      maxSaving = candidate
    }
  }
  const reported = Number(total) || 0
  return {
    count: Math.max(groups.length, reported),
    campaignId: best.offer.campaign_id,
    maxSaving,
  }
}

export function timeLeft(deadline: string, now: number) {
  const seconds = Math.max(Math.floor((Date.parse(deadline) - now) / 1000), 0)
  if (!Number.isFinite(seconds)) return '—'
  return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
    .map(n => String(n).padStart(2, '0')).join(':')
}

export function quoteValid(quote: GroupQuote | null, now: number) {
  if (!quote?.eligible || !quote.quote_id || !(Date.parse(quote.expires_at) > now)) return false
  return [quote.total, quote.team?.online, quote.team?.wallet, quote.team?.reward,
    quote.ordinary?.online, quote.ordinary?.wallet].every(value => /^\d+(?:\.\d{1,2})?$/.test(value))
}

export function groupKey() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, '0')).join('')
}
