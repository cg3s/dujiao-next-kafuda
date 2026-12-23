import test from 'node:test'
import assert from 'node:assert/strict'
import {
  COUPON_SOURCE_ENTERPRISE_MONTHLY,
  COUPON_SOURCE_LOTTERY_REWARD,
  couponSourceKind,
  couponSourceLabelKey,
  couponSourceShortKey,
  resolveCouponTitle,
} from '../src/utils/personalCoupon.ts'
import { filterVisiblePersonalSections } from '../src/utils/tenantFeature.ts'

test('personalCoupon classifies lottery, enterprise, and fallback sources cleanly', () => {
  assert.equal(couponSourceKind(COUPON_SOURCE_LOTTERY_REWARD), 'lottery_reward')
  assert.equal(couponSourceKind(COUPON_SOURCE_ENTERPRISE_MONTHLY), 'enterprise_monthly')
  assert.equal(couponSourceKind(''), 'other')
  assert.equal(couponSourceKind(undefined), 'other')
  assert.equal(couponSourceKind('manual_grant'), 'other')

  assert.equal(couponSourceLabelKey(COUPON_SOURCE_LOTTERY_REWARD), 'personalCenter.coupons.sources.lottery_reward')
  assert.equal(couponSourceShortKey(COUPON_SOURCE_ENTERPRISE_MONTHLY), 'personalCenter.coupons.shortSources.enterprise_monthly')
})

test('resolveCouponTitle uses localized rule_name when present and source-specific fallback otherwise', () => {
  const t = (key: string) => key

  assert.equal(
    resolveCouponTitle({ source_type: COUPON_SOURCE_LOTTERY_REWARD, rule_name: { 'zh-CN': '5 元无门槛券', 'en-US': '¥5 Off' } }, 'zh-CN', t),
    '5 元无门槛券',
  )
  assert.equal(
    resolveCouponTitle({ source_type: COUPON_SOURCE_LOTTERY_REWARD, rule_name: undefined }, 'zh-CN', t),
    'personalCenter.coupons.defaultTitle.lottery_reward',
  )
  assert.equal(
    resolveCouponTitle({ source_type: COUPON_SOURCE_ENTERPRISE_MONTHLY, rule_name: undefined }, 'zh-CN', t),
    'personalCenter.coupons.defaultTitle.enterprise_monthly',
  )
  assert.equal(
    resolveCouponTitle({ source_type: '', rule_name: undefined }, 'zh-CN', t),
    'personalCenter.coupons.defaultTitle.other',
  )
})

test('coupons personal section is visible on main site and hidden on reseller subsite', () => {
  const items = [{ key: 'wallet' }, { key: 'coupons' }, { key: 'enterprise' }]
  assert.deepEqual(
    filterVisiblePersonalSections(items, { isResellerTenant: false, canAccessResellerConsole: false }).map(i => i.key),
    ['wallet', 'coupons', 'enterprise'],
  )
  assert.deepEqual(
    filterVisiblePersonalSections(items, { isResellerTenant: true, canAccessResellerConsole: false }).map(i => i.key),
    ['wallet'],
  )
})
