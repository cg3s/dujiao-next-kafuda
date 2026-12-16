import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, resolve } from 'node:path'
import {
  computeExpiryProgressPercent,
  computeRemainingSeconds,
  countLiveSmsOrders,
  findActiveWaitingOrder,
  formatSmsCountdown,
  hasPositiveMoneyValue,
  isSmsOrderLive,
  normalizeSmsCopyValue,
  resolveMobileBottomBarMode,
  resolveSmsPayableSummary,
  shouldAutoOpenMobileSheet,
  shouldShowDesktopDockedBar,
  shouldShowLiveMiniBar,
} from '../src/utils/smsOrderView.ts'

const __dirname = dirname(fileURLToPath(import.meta.url))

test('live order helpers identify acquiring and waiting_code orders cleanly', () => {
  assert.equal(isSmsOrderLive('acquiring'), true)
  assert.equal(isSmsOrderLive('waiting_code'), true)
  assert.equal(isSmsOrderLive('received'), false)
  assert.equal(isSmsOrderLive('refunded'), false)
  assert.equal(isSmsOrderLive(undefined), false)

  const orders = [
    { order_no: 'SMS-1', status: 'received' },
    { order_no: 'SMS-2', status: 'waiting_code' },
    { order_no: 'SMS-3', status: 'acquiring' },
    { order_no: 'SMS-4', status: 'cancelled' },
  ]
  assert.equal(findActiveWaitingOrder(orders)?.order_no, 'SMS-2')
  assert.equal(countLiveSmsOrders(orders), 2)
  assert.equal(findActiveWaitingOrder([{ order_no: 'SMS-1', status: 'received' }]), null)
})

test('mobile sheet auto-open and minimized live mini-bar transitions prevent losing active numbers', () => {
  const waiting = { order_no: 'SMS-LIVE', status: 'waiting_code' }
  const received = { order_no: 'SMS-LIVE', status: 'received', sms_code: '739104' }
  const refunded = { order_no: 'SMS-OLD', status: 'refunded' }

  // Auto-opens on initial resume when not dismissed
  assert.equal(shouldAutoOpenMobileSheet(waiting, ''), true)
  // Does not force-reopen if user explicitly minimized this same order
  assert.equal(shouldAutoOpenMobileSheet(waiting, 'SMS-LIVE'), false)
  // Auto-opens again if a brand-new order is created
  assert.equal(shouldAutoOpenMobileSheet({ order_no: 'SMS-NEW', status: 'waiting_code' }, 'SMS-LIVE'), true)
  // Completed orders never auto-pop unsolicited on load
  assert.equal(shouldAutoOpenMobileSheet(received, ''), false)

  // Minimized mini-bar stays visible when sheet is closed for live or freshly received orders
  assert.equal(shouldShowLiveMiniBar(waiting, false), true)
  assert.equal(shouldShowLiveMiniBar(received, false), true)
  assert.equal(shouldShowLiveMiniBar(received, false, 'SMS-LIVE'), false)
  assert.equal(shouldShowLiveMiniBar(waiting, true), false)
  assert.equal(shouldShowLiveMiniBar(refunded, false), false)
  assert.equal(shouldShowLiveMiniBar(null, false), false)

  // Option A single-slot bottom bar never stacks live bar and checkout bar together
  assert.equal(
    resolveMobileBottomBarMode({
      order: waiting,
      sheetOpen: false,
      mobileTab: 'buy',
      isAuthenticated: true,
      dismissedReceivedOrderNo: '',
    }),
    'live',
  )
  assert.equal(
    resolveMobileBottomBarMode({
      order: received,
      sheetOpen: false,
      mobileTab: 'buy',
      isAuthenticated: true,
      dismissedReceivedOrderNo: '',
    }),
    'live',
  )
  assert.equal(
    resolveMobileBottomBarMode({
      order: received,
      sheetOpen: false,
      mobileTab: 'buy',
      isAuthenticated: true,
      dismissedReceivedOrderNo: 'SMS-LIVE',
    }),
    'checkout',
  )
  assert.equal(
    resolveMobileBottomBarMode({
      order: waiting,
      sheetOpen: false,
      mobileTab: 'orders',
      isAuthenticated: true,
      dismissedReceivedOrderNo: '',
    }),
    'none',
  )
  assert.equal(
    resolveMobileBottomBarMode({
      order: waiting,
      sheetOpen: true,
      mobileTab: 'buy',
      isAuthenticated: true,
      dismissedReceivedOrderNo: '',
    }),
    'none',
  )
  assert.equal(
    resolveMobileBottomBarMode({
      order: null,
      sheetOpen: false,
      mobileTab: 'buy',
      isAuthenticated: false,
      dismissedReceivedOrderNo: '',
    }),
    'checkout',
  )

  // Desktop scroll-compact docked bar appears only after top card scrolls past for active/un-dismissed received orders
  assert.equal(
    shouldShowDesktopDockedBar({
      order: waiting,
      cardScrolledPast: false,
      dismissedReceivedOrderNo: '',
    }),
    false,
  )
  assert.equal(
    shouldShowDesktopDockedBar({
      order: waiting,
      cardScrolledPast: true,
      dismissedReceivedOrderNo: '',
    }),
    true,
  )
  assert.equal(
    shouldShowDesktopDockedBar({
      order: received,
      cardScrolledPast: true,
      dismissedReceivedOrderNo: '',
    }),
    true,
  )
  assert.equal(
    shouldShowDesktopDockedBar({
      order: received,
      cardScrolledPast: true,
      dismissedReceivedOrderNo: 'SMS-LIVE',
    }),
    false,
  )
  assert.equal(
    shouldShowDesktopDockedBar({
      order: refunded,
      cardScrolledPast: true,
      dismissedReceivedOrderNo: '',
    }),
    false,
  )
})

test('countdown, expiry progress bar, and copy value normalization handle edge cases', () => {
  assert.equal(formatSmsCountdown(888), '14:48')
  assert.equal(formatSmsCountdown(0), '00:00')
  assert.equal(formatSmsCountdown(-12), '00:00')

  const now = Date.parse('2026-12-16T00:00:00.000Z')
  assert.equal(computeRemainingSeconds('2026-12-16T00:02:00.000Z', now), 120)
  assert.equal(computeRemainingSeconds('2026-12-15T23:59:00.000Z', now), 0)
  assert.equal(computeRemainingSeconds('invalid-date', now), 0)

  assert.equal(computeExpiryProgressPercent(900, 900), 100)
  assert.equal(computeExpiryProgressPercent(450, 900), 50)
  assert.equal(computeExpiryProgressPercent(5, 900), 4)
  assert.equal(computeExpiryProgressPercent(0, 900), 0)

  assert.equal(normalizeSmsCopyValue('  +66 81 234 5678  '), '+66 81 234 5678')
  assert.equal(normalizeSmsCopyValue(''), '')
})

test('resolveSmsPayableSummary applies matching coupon preview and ignores stale preview on country switch', () => {
  const country = { country_code: '187', sale_amount: '3.00', currency: 'CNY' }

  const base = resolveSmsPayableSummary({
    selectedServiceCode: 'dr',
    selectedCountry: country,
    couponPreview: null,
  })
  assert.deepEqual(base, {
    originalAmount: '3.00',
    discountAmount: '0.00',
    payAmount: '3.00',
    currency: 'CNY',
    appliedCode: '',
    hasDiscount: false,
    isZeroPayable: false,
  })

  const discounted = resolveSmsPayableSummary({
    selectedServiceCode: 'dr',
    selectedCountry: country,
    couponPreview: {
      service_code: 'dr',
      country_code: '187',
      original_amount: '3.00',
      coupon_code: 'ALL1',
      coupon_discount: '1.00',
      pay_amount: '2.00',
      currency: 'CNY',
    },
  })
  assert.equal(discounted?.hasDiscount, true)
  assert.equal(discounted?.payAmount, '2.00')
  assert.equal(discounted?.appliedCode, 'ALL1')
  assert.equal(discounted?.isZeroPayable, false)

  const zeroPay = resolveSmsPayableSummary({
    selectedServiceCode: 'dr',
    selectedCountry: country,
    couponPreview: {
      service_code: 'dr',
      country_code: '187',
      original_amount: '3.00',
      coupon_code: 'FREE5',
      coupon_discount: '3.00',
      pay_amount: '0.00',
      currency: 'CNY',
    },
  })
  assert.equal(zeroPay?.hasDiscount, true)
  assert.equal(zeroPay?.isZeroPayable, true)

  const switched = resolveSmsPayableSummary({
    selectedServiceCode: 'dr',
    selectedCountry: { country_code: '6', sale_amount: '5.50', currency: 'CNY' },
    couponPreview: {
      service_code: 'dr',
      country_code: '187',
      original_amount: '3.00',
      coupon_code: 'FREE5',
      coupon_discount: '3.00',
      pay_amount: '0.00',
      currency: 'CNY',
    },
  })
  assert.equal(switched?.hasDiscount, false)
  assert.equal(switched?.payAmount, '5.50')
  assert.equal(hasPositiveMoneyValue('1.00'), true)
  assert.equal(hasPositiveMoneyValue('0.00'), false)
})

test('all smsVerify i18n keys used by SmsVerify.vue exist in zh-CN, zh-TW, and en-US locales', () => {
  const vueSrc = readFileSync(resolve(__dirname, '../src/views/SmsVerify.vue'), 'utf8')
  const keyMatches = [...vueSrc.matchAll(/t\('smsVerify\.([a-zA-Z0-9_]+)'/g)]
  const usedKeys = [...new Set(keyMatches.map((m) => m[1]!))]
  assert.ok(usedKeys.length > 20, 'Expected SmsVerify.vue to reference smsVerify i18n keys')

  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const json = JSON.parse(readFileSync(resolve(__dirname, `../src/i18n/locales/${locale}.json`), 'utf8'))
    const smsVerifyDict = json.smsVerify as Record<string, unknown>
    assert.ok(smsVerifyDict, `Missing smsVerify block in ${locale}.json`)
    for (const key of usedKeys) {
      assert.ok(
        typeof smsVerifyDict[key] === 'string' && String(smsVerifyDict[key]).trim().length > 0,
        `Missing or empty smsVerify.${key} in ${locale}.json`,
      )
    }
  }
})
