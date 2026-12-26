import assert from 'node:assert/strict'
import test from 'node:test'
import { paymentMethodName, paymentRefundPolicy, productRefundPolicy } from '../src/utils/refundGuidance.ts'
import { rechargeSelectionLabel } from '../src/utils/orderPresentation.ts'

const partner = { id: 11, provider_type: 'quefa', channel_type: 'alipay', name: '支付宝' }
const shop = { id: 23, provider_type: 'epay', channel_type: 'alipay', name: '支付宝' }
const hosted = { fulfillment_type: 'hosted_recharge' }

test('product guidance requires an explicit, fully resolved set of compatible channel IDs', () => {
  const channels = [shop, partner, { ...partner, id: 12, channel_type: 'usdt' }]
  const resolve = (payment_channel_ids: unknown) => productRefundPolicy({ ...hosted, payment_channel_ids }, channels)
  assert.equal(resolve([11, 12]), 'split')
  assert.equal(resolve([23]), 'shop')
  for (const ids of [[], undefined, [23, 11], [11, 23], [11, 99], [0], [null], '[11]']) {
    assert.equal(resolve(ids), 'pending')
  }
  const product = { ...hosted, payment_channel_ids: [11] }
  assert.equal(productRefundPolicy(product, undefined), 'pending')
  assert.equal(productRefundPolicy(product, [{ ...partner, is_active: false }]), 'pending')
  assert.equal(productRefundPolicy(product, [{ id: 11, channel_type: 'quefa' }]), 'pending')
  assert.equal(productRefundPolicy(product, channels, true), 'pending')
  assert.equal(productRefundPolicy({ ...product, fulfillment_type: 'gpt_direct' }, channels), 'pending')
})

test('refund guidance follows the selected provider, balance and the payment snapshot', () => {
  const selection = { requiresOnline: true, walletCents: 2000 }
  assert.equal(paymentRefundPolicy(selection), 'choose')
  assert.equal(paymentRefundPolicy({ ...selection, channel: shop }), 'shop')
  assert.equal(paymentRefundPolicy({ ...selection, channel: partner }), 'split')
  assert.equal(paymentRefundPolicy({ ...selection, channel: partner, walletCents: 0 }), 'online')
  assert.equal(paymentRefundPolicy({ ...selection, channel: partner, requiresOnline: false }), 'balance')
  assert.equal(paymentRefundPolicy({ ...selection, channel: partner, payment: shop }), 'shop')
  assert.equal(paymentRefundPolicy({ ...selection, channel: shop, payment: partner, orderWalletAmount: '20.00' }), 'split')
  assert.equal(paymentRefundPolicy({ ...selection, channel: shop, payment: partner, orderWalletAmount: '0.00' }), 'online')
  assert.equal(paymentRefundPolicy({ ...selection, channel: partner, payment: {} }), 'unknown')
  assert.equal(paymentMethodName({ ...partner, name: 'Quefa 托管代收' }, key => key), 'payment.channelTypes.alipay')
  assert.equal(paymentMethodName(shop, key => key), '支付宝')
})

test('purchase summaries display billing period from the SKU and hide delivery channel labels', () => {
  const summary = (spec_values: Record<string, string>) =>
    rechargeSelectionLabel({ ...hosted, sku_snapshot: { spec_values } }, 'zh-CN', '1个月')
  assert.equal(summary({ plan: 'plus_1m', country: 'PH' }), 'Plus · 菲律宾 · 1个月')
  assert.equal(summary({ plan: 'pro_20x_1m', 'plan_label_zh-CN': '高阶版', country: 'CL' }), '高阶版 · 智利 · 1个月')
  assert.equal(summary({ plan: 'pro_20x_1m', 'plan_label_zh-CN': '专业版 · 月付' }), '专业版 · 月付')
  assert.equal(summary({ plan: 'plus_1y', country: 'US' }), 'Plus 1Y · 美国')
  assert.equal(summary({ plan: 'codex_250' }), 'Codex 250')
  assert.equal(summary({ 'zh-CN': 'Plus · 菲律宾 · 渠道二 · 免预检', country: 'PH' }), 'Plus · 菲律宾')
})
