import test from 'node:test'
import assert from 'node:assert/strict'
import {
  resolveCardDisplayPrice,
  resolveEnterprisePriceCents,
  resolveMemberPriceAmount,
  type EnterprisePricingContext,
} from '../src/utils/productPricing.ts'
import { filterVisiblePersonalSections } from '../src/utils/tenantFeature.ts'
import { orderReceipt } from '../src/utils/orderPresentation.ts'

test('enterprise pricing respects best_of vs stack_after_promo and SKU fixed override', () => {
  const product = {
    id: 10,
    price_amount: '100.00',
    promotion_price_amount: '90.00',
    skus: [
      { id: 101, price_amount: '100.00', promotion_price_amount: '90.00', is_active: true },
      { id: 102, price_amount: '200.00', is_active: true },
    ],
  }

  const bestOfCtx: EnterprisePricingContext = {
    enterpriseId: 7,
    discountRate: 92, // 92 vs promo 90 -> promo wins in best_of
    priceStackMode: 'best_of',
    exclusivePrices: [
      { product_id: 10, sku_id: 101, price_amount: '78.00', discount_rate: 0 },
    ],
  }

  // SKU 101 fixed override (78.00) beats promo (90.00)
  assert.equal(resolveEnterprisePriceCents(product, 101, 9000, bestOfCtx), 7800)
  assert.equal(resolveMemberPriceAmount(product, 101, '90.00', 0, 0, [], bestOfCtx), '78.00')

  // SKU 102 falls back to global 92% -> 184.00
  assert.equal(resolveEnterprisePriceCents(product, 102, 20000, bestOfCtx), 18400)

  // stack_after_promo stacks 90% on top of promo 90.00 -> 81.00
  const stackCtx: EnterprisePricingContext = {
    enterpriseId: 7,
    discountRate: 90,
    priceStackMode: 'stack_after_promo',
    exclusivePrices: [],
  }
  assert.equal(resolveEnterprisePriceCents(product, 101, 9000, stackCtx), 8100)
  assert.equal(resolveCardDisplayPrice(product, 0, 0, [], stackCtx), '81.00')

  // Unverified / null context exposes zero enterprise pricing
  assert.equal(resolveCardDisplayPrice(product, 0, 0, [], null), null)
})

test('reseller tenant hides enterprise personal center tab', () => {
  const items = [{ key: 'overview' }, { key: 'enterprise' }, { key: 'affiliate' }]
  const mainVisible = filterVisiblePersonalSections(items, { isResellerTenant: false, canAccessResellerConsole: false })
  assert.deepEqual(mainVisible.map((i) => i.key), ['overview', 'enterprise', 'affiliate'])

  const resellerVisible = filterVisiblePersonalSections(items, { isResellerTenant: true, canAccessResellerConsole: false })
  assert.deepEqual(resellerVisible.map((i) => i.key), ['overview'])
})

test('orderReceipt includes enterprise discount row when positive', () => {
  const receipt = orderReceipt({
    order_no: 'ORD-ENT-1',
    status: 'paid',
    original_amount: '100.00',
    enterprise_discount_amount: '20.00',
    discount_amount: '15.00',
    total_amount: '65.00',
  })
  const labels = receipt.amounts.map((a) => `${a.label}:${a.value}`)
  assert.ok(labels.includes('orderDetail.amountEnterpriseDiscount:20.00'))
  assert.ok(labels.includes('checkout.previewCoupon:15.00'))
})
