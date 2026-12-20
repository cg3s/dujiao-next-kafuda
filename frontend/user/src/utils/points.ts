import type { PointsCampaign, PointsName, PointsSummary } from '../api/points'

export function pointsVisible(summary?: PointsSummary) {
  return summary?.enabled === true || summary?.has_history === true
}

export function registrationBonus(summary: PointsSummary | undefined, signupEnabled: boolean, verificationEnabled: boolean) {
  return signupEnabled && verificationEnabled && summary?.enabled && summary.registration_enabled
    && summary.registration_points > 0 ? summary.registration_points : 0
}

export function pointsName(name: PointsName | undefined, locale: string) {
  return name?.[locale] || name?.['zh-CN'] || name?.['en-US'] || name?.['zh-TW'] || ''
}

// Per-account quotas apply to all successful redemptions in this campaign, including earlier batches.
export function redemptionLimit(campaign: PointsCampaign, balance: number) {
  if (!campaign.enabled || campaign.status !== 'active' || campaign.cost <= 0) return 0
  const max = Math.min(100, campaign.per_user_limit - campaign.claimed, campaign.remaining_stock, Math.floor(balance / campaign.cost))
  return Number.isSafeInteger(max) && max > 0 ? max : 0
}

export function pointsPeriod(campaign: PointsCampaign, locale: string) {
  const start = Date.parse(campaign.starts_at)
  const end = Date.parse(campaign.ends_at)
  if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start) return ''
  const fmt = new Intl.DateTimeFormat(locale, { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit' })
  const first = fmt.format(start)
  const last = fmt.format(end - 1)
  return first === last ? first : `${first} – ${last}`
}

export function pointsRequestId() {
  // randomUUID can be absent on HTTP development hosts.
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6]! & 15) | 64
  bytes[8] = (bytes[8]! & 63) | 128
  return Array.from(bytes, (n, i) => ([4, 6, 8, 10].includes(i) ? '-' : '') + n.toString(16).padStart(2, '0')).join('')
}
