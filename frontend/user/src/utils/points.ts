import type { EarningKind, PointsCampaign, PointsName, PointsSummary } from '../api/points'
import { uploadedImagePath } from './image.ts'

const earningKinds: EarningKind[] = [
  'order', 'recharge', 'commission', 'checkin', 'first_order', 'first_recharge', 'review', 'group_buy', 'enterprise', 'lottery',
]

export function earningRules(summary?: PointsSummary) {
  if (!summary?.enabled) return []
  return earningKinds.flatMap(kind => {
    const rule = summary.earning_rules?.[kind]
    if (!rule?.enabled || !Number.isSafeInteger(rule.points) || rule.points < 1) return []
    const byAmount = kind === 'order' || kind === 'recharge' || kind === 'commission'
    if (byAmount && (!Number.isSafeInteger(rule.unit) || rule.unit < 1)) return []
    return [{ kind, points: rule.points, unit: byAmount ? rule.unit : undefined }]
  })
}

export function pointsVisible(summary?: PointsSummary) {
  return summary?.enabled === true || summary?.has_history === true
}

interface SignupConfig {
  registration_enabled?: boolean
  email_verification_enabled?: boolean
  google_auth?: { enabled?: boolean; client_id?: string }
  telegram_auth?: { enabled?: boolean; bot_username?: string; mode?: string }
}

// Email signup earns points only with OTP. Social signups verify identity separately.
export function bonusMethods(config?: SignupConfig | null, googleAvailable = true) {
  const methods: ('email' | 'google' | 'telegram')[] = []
  if (!config || config.registration_enabled === false) return methods
  if (config.email_verification_enabled !== false) methods.push('email')
  const google = config.google_auth
  if (googleAvailable && google?.enabled && google.client_id?.trim()) methods.push('google')
  const telegram = config.telegram_auth
  if (telegram?.enabled && telegram.bot_username?.trim() && ['', 'widget', 'oidc'].includes(telegram.mode?.trim() || '')) {
    methods.push('telegram')
  }
  return methods
}

export function registrationBonus(summary: PointsSummary | undefined, methods: ReturnType<typeof bonusMethods>) {
  return methods.length && summary?.enabled && summary.registration_enabled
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

// Keep each button, stock bar and redemption tied to the same campaign snapshot.
export function campaignOffer(campaign: PointsCampaign, viewer: Pick<PointsSummary, 'verified' | 'balance'>, preview: boolean, readOnly = false) {
  const { claimed, status, total_stock, remaining_stock } = campaign
  const stock = total_stock > 0 ? Math.min(100, Math.max(0, remaining_stock / total_stock * 100)) : 0
  const limit = redemptionLimit(campaign, viewer.balance ?? 0)
  let action: string
  if (!preview && claimed && !limit) action = 'viewAll'
  else if (status !== 'active') action = status
  else if (!remaining_stock) action = 'sold_out'
  else if (preview) action = 'login'
  else if (!viewer.verified) action = 'verifyAction'
  else if (!limit) action = 'insufficient'
  else action = claimed ? 'again' : 'redeem'
  const canAct = action === 'viewAll' || (!readOnly && ['redeem', 'again', 'login', 'verifyAction'].includes(action))
  return { campaign, action, canAct, stock, image: uploadedImagePath(campaign.image_url) }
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
