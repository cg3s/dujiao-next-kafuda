import type { UserPersonalCouponData } from '../api/types'

export type PersonalCouponSourceKind = 'lottery_reward' | 'enterprise_monthly' | 'other'

export const COUPON_SOURCE_ENTERPRISE_MONTHLY = 'enterprise_monthly'
export const COUPON_SOURCE_LOTTERY_REWARD = 'lottery_reward'

export function couponSourceKind(sourceType?: string | null): PersonalCouponSourceKind {
  const normalized = String(sourceType || '').trim()
  if (normalized === COUPON_SOURCE_LOTTERY_REWARD) return 'lottery_reward'
  if (normalized === COUPON_SOURCE_ENTERPRISE_MONTHLY) return 'enterprise_monthly'
  return 'other'
}

export function couponSourceLabelKey(sourceType?: string | null): string {
  return `personalCenter.coupons.sources.${couponSourceKind(sourceType)}`
}

export function couponSourceShortKey(sourceType?: string | null): string {
  return `personalCenter.coupons.shortSources.${couponSourceKind(sourceType)}`
}

export function resolveLocalizedCouponMap(map: Record<string, string> | null | undefined, locale: string): string {
  if (!map) return ''
  return map[locale] || map['zh-CN'] || map['en-US'] || map['zh-TW'] || Object.values(map)[0] || ''
}

export function resolveCouponTitle(
  coupon: Pick<UserPersonalCouponData, 'rule_name' | 'source_type'>,
  locale: string,
  t: (key: string) => string,
): string {
  const named = resolveLocalizedCouponMap(coupon.rule_name, locale)
  if (named) return named
  return t(`personalCenter.coupons.defaultTitle.${couponSourceKind(coupon.source_type)}`)
}
