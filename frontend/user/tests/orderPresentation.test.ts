import assert from 'node:assert/strict'
import test from 'node:test'
import { hostedRechargeTier, orderPlanLabel, orderProductGroups, orderReceipt, orderRechargeRegion, rechargeTier, showChatGPTBilling, showCheckoutChatGPTBilling, singleRechargeItem, type OrderDisplayData, type OrderDisplayItem } from '../src/utils/orderPresentation.ts'

const parent = { order_no: 'ORDER', status: 'completed', currency: 'CNY' }
const voucher = { fulfillment_type: 'auto', quantity: 2, instructions: { 'en-US': 'Redeem your voucher' } }
const delivery = { type: 'auto', status: 'delivered', payload: 'preview', payload_line_count: 125 }

test('only one direct item without separate submission, currency or delivery details fits the header', () => {
  const compact = (order: OrderDisplayData) => singleRechargeItem(order, orderProductGroups(order))
  const item = { fulfillment_type: 'hosted_recharge', quantity: 1 }
  const child = { ...parent, order_no: 'ORDER-01', items: [item] }
  assert.equal(compact({ ...parent, items: [item], children: [child] }), item)
  assert.equal(compact({ ...parent, items: [{ ...item, fulfillment_type: 'gpt_direct' }] })?.quantity, 1)
  assert.equal(compact({ ...parent, items: [voucher], fulfillment: delivery }), undefined)
  assert.equal(compact({ ...parent, items: [{ ...item, quantity: 2 }] }), undefined)
  assert.equal(compact({ ...parent, items: [{ ...item, manual_form_submission: { color: 'blue' } }] }), undefined)
  assert.equal(compact({ ...parent, items: [item, voucher] }), undefined)
  assert.equal(compact({ ...parent, children: [child, { ...child, order_no: 'ORDER-02' }] }), undefined)
  assert.equal(compact({ ...parent, children: [{ ...child, currency: 'USD' }] }), undefined)
})

test('direct order regions use the purchased country in the selected locale independently of plan labels', () => {
  const sku_snapshot = { spec_values: { country: ' ph ', plan: 'plus_1m', 'zh-CN': 'Plus · 1个月 · 菲律宾' } }
  for (const fulfillment_type of ['gpt_direct', 'hosted_recharge', 'kafuda_gpt_direct', 'quefa_hosted']) {
    const item = { fulfillment_type, sku_snapshot }
    assert.equal(orderRechargeRegion(item, 'zh-CN'), '菲律宾')
    assert.equal(orderRechargeRegion(item, 'zh-TW'), '菲律賓')
    assert.equal(orderRechargeRegion(item, 'en-US'), 'Philippines')
    assert.doesNotMatch(orderPlanLabel(item, 'zh-CN', '1个月'), /菲律宾|PH/)
  }
  assert.equal(orderRechargeRegion({ ...voucher, sku_snapshot }, 'zh-CN'), '')
})

test('missing regions are never inferred from codes, labels or other items', () => {
  const item = { fulfillment_type: 'hosted_recharge', quantity: 1 }
  assert.equal(orderRechargeRegion(item, 'zh-CN'), '')
  for (const country of [undefined, null, '', '  ', '__unknown__', 123]) {
    const sku_snapshot = { sku_code: 'chatgpt_plus_ph_1m', spec_values: { country, 'zh-CN': 'Plus · 菲律宾' } }
    assert.equal(orderRechargeRegion({ ...item, sku_snapshot }, 'zh-CN'), '')
  }
  const withRegion = { ...item, sku_snapshot: { spec_values: { country: 'EG' } } }
  const groups = orderProductGroups({ ...parent, items: [withRegion], children: [
    { ...parent, order_no: 'ORDER-01', items: [item] },
    { ...parent, order_no: 'ORDER-02', items: [withRegion] },
  ] })
  assert.deepEqual(groups.flatMap(group => group.items.map(row => orderRechargeRegion(row, 'zh-CN'))), ['', '埃及'])
})

test('a full online payment uses one total and hides the payment deadline after purchase', () => {
  const receipt = orderReceipt({
    ...parent, status: 'paid', created_at: 'created', paid_at: 'paid', expires_at: 'deadline',
    original_amount: '117', total_amount: '117.00', discount_amount: '0.00',
    wallet_paid_amount: '0.00', online_paid_amount: '117.0',
  })
  assert.equal(receipt.method, 'orderDetail.amountOnlinePaid')
  assert.deepEqual(receipt.amounts, [])
  assert.deepEqual(receipt.times, [
    { label: 'orderDetail.createdAtLabel', value: 'created' },
    { label: 'orderDetail.paidAtLabel', value: 'paid' },
  ])
})

test('breakdown keeps individual discounts and split payments without counting item allocations twice', () => {
  const receipt = orderReceipt({
    ...parent, original_amount: '128.00', total_amount: '117.00',
    discount_amount: '5.00', promotion_discount_amount: '3.00', member_discount_amount: '2.00',
    wallet_paid_amount: '40.00', online_paid_amount: '77.00',
  }, { fulfillment_type: 'gpt_direct', quantity: 1, coupon_discount_amount: '5.00', wholesale_discount_amount: '1.00' })
  assert.equal(receipt.method, '')
  assert.deepEqual(receipt.amounts.map(row => [row.label, row.value, row.discount]), [
    ['orderDetail.amountOriginal', '128.00', false],
    ['checkout.previewCoupon', '5.00', true],
    ['checkout.previewPromotion', '3.00', true],
    ['orderDetail.amountMemberDiscount', '2.00', true],
    ['orderDetail.amountWholesaleDiscount', '1.00', true],
    ['orderDetail.amountWalletPaid', '40.00', false],
    ['orderDetail.amountOnlinePaid', '77.00', false],
  ])
  assert.equal(orderReceipt({ ...parent, total_amount: '20', wallet_paid_amount: '20.00' }).method, 'orderDetail.amountWalletPaid')
  assert.equal(orderReceipt({ ...parent, total_amount: '20', wallet_paid_amount: '10.00' }).amounts[0]?.value, '10.00')
})

test('only pending and expired unpaid orders display a payment deadline', () => {
  const order = { ...parent, created_at: 'created', expires_at: 'deadline' }
  for (const status of ['pending_payment', 'expired']) {
    assert.deepEqual(orderReceipt({ ...order, status }).times.map(row => row.value), ['created', 'deadline'])
  }
  assert.deepEqual(orderReceipt({
    ...order, status: 'pending_payment', payment_awaiting_closure: true, payment_deadline: 'earlier',
  }).times.at(-1), { label: 'orderDetail.paymentDeadline', value: 'earlier' })
  const canceled = orderReceipt({ ...order, status: 'canceled', canceled_at: 'canceled' })
  assert.deepEqual(canceled.times.map(row => row.value), ['created', 'canceled'])
  assert.deepEqual(orderReceipt(order).times.map(row => row.value), ['created'])
})

test('ChatGPT billing is limited to enabled, completed subscription orders', () => {
  const enabled = { ...parent, chatgpt_billing_enabled: true }
  for (const fulfillment_type of ['gpt_direct', 'hosted_recharge', 'kafuda_gpt_direct', 'quefa_hosted']) {
    const item = (plan: string) => ({ fulfillment_type, quantity: 1, sku_snapshot: { spec_values: { plan } } })
    for (const plan of ['plus', 'pro_5x', 'go_1m']) {
      assert.equal(showChatGPTBilling(enabled, item(plan), 'zh-CN'), true)
    }
    for (const plan of ['codex_250', 'credits_100', 'other', '']) {
      assert.equal(showChatGPTBilling(enabled, item(plan), 'zh-CN'), false)
    }
    for (const status of ['pending_payment', 'paid', 'fulfilling', 'refunded', 'canceled']) {
      assert.equal(showChatGPTBilling({ ...enabled, status }, item('plus'), 'en-US'), false)
    }
    assert.equal(showChatGPTBilling(parent, item('plus'), 'zh-TW'), false)
    assert.equal(showChatGPTBilling({ ...enabled, chatgpt_billing_enabled: false }, item('plus'), 'zh-TW'), false)
    assert.equal(showChatGPTBilling(enabled, { ...item('plus'), fulfillment_type: 'manual' }, 'en-US'), false)
  }
  assert.equal(showChatGPTBilling(enabled, undefined, 'en-US'), false)
})

test('checkout ChatGPT billing shows for enabled direct/hosted subscription plans only', () => {
  for (const fulfillmentType of ['gpt_direct', 'hosted_recharge', 'kafuda_gpt_direct', 'quefa_hosted']) {
    const item = (plan: string) => ({ fulfillmentType, skuSpecValues: { plan } })
    for (const plan of ['plus', 'pro_5x', 'go_1m']) {
      assert.equal(showCheckoutChatGPTBilling(true, item(plan), 'zh-CN'), true)
      assert.equal(showCheckoutChatGPTBilling(false, item(plan), 'zh-CN'), false)
      assert.equal(showCheckoutChatGPTBilling(undefined, item(plan), 'zh-CN'), false)
    }
    for (const plan of ['codex_250', 'credits_100', 'other', '']) {
      assert.equal(showCheckoutChatGPTBilling(true, item(plan), 'zh-CN'), false)
    }
    assert.equal(showCheckoutChatGPTBilling(true, { ...item('plus'), fulfillmentType: 'manual' }, 'en-US'), false)
  }
  assert.equal(showCheckoutChatGPTBilling(true, undefined, 'en-US'), false)
})

test('success titles identify the purchased subscription, credit packs and unknown plans separately', () => {
  const tier = (sku_snapshot: OrderDisplayItem['sku_snapshot'], fulfillment_type = 'hosted_recharge') =>
    hostedRechargeTier({ fulfillment_type, sku_snapshot }, 'zh-CN')
  assert.equal(tier({ sku_code: 'chatgpt_plus_pro20x_ph_1m' }), 'Plus')
  assert.equal(tier({ spec_values: { product_code: 'chatgpt_pro_20x_us_1m' } }, 'quefa_hosted'), 'Pro')
  assert.equal(tier({ spec_values: { plan: 'go_1m' } }), 'Go')
  assert.equal(tier({ spec_values: { 'zh-CN': 'Plus 20美元' } }), 'Plus')
  assert.equal(tier({ spec_values: { product_code: 'codex_250' } }), 'credits')
  assert.equal(tier({ spec_values: { plan: 'codex_500', 'zh-CN': 'Pro' } }), 'credits')
  assert.equal(tier({ sku_code: 'chatgpt_plus_1m' }, 'gpt_direct'), '')
  for (const fulfillment_type of ['hosted_recharge', 'gpt_direct', 'kafuda_gpt_direct']) {
    assert.equal(rechargeTier({ fulfillment_type, sku_snapshot: { spec_values: { plan: 'plus_1m' } } }, 'zh-CN'), 'Plus')
    assert.equal(rechargeTier({ fulfillment_type, sku_snapshot: { spec_values: { plan: 'codex_500' } } }, 'zh-CN'), 'credits')
  }
  assert.equal(tier({ sku_code: 'other_plan' }), '')
  assert.equal(tier(undefined), '')
})

test('a single child shows its items once and keeps the actual delivery and download order number', () => {
  const child = { order_no: 'ORDER-01', status: 'completed', items: [voucher], fulfillment: delivery }
  const groups = orderProductGroups({ ...parent, items: [{ ...voucher }], children: [child] })
  assert.equal(groups.length, 1)
  const group = groups[0]!
  assert.equal(group.child, undefined)
  assert.deepEqual(group.items, [voucher])
  assert.equal(group.currency, parent.currency)
  assert.deepEqual(group.fulfillment, delivery)
  assert.equal(group.deliveryOrderNo, child.order_no)
})

test('a single child can fall back to parent items and parent delivery independently', () => {
  const child = { order_no: 'ORDER-01', status: 'completed', items: [] }
  const order = { ...parent, items: [voucher], fulfillment: delivery }
  const ownDelivery = { type: 'manual', status: 'delivered', delivery_data: { note: 'Complete' } }
  const withDelivery = orderProductGroups({ ...order, children: [{ ...child, fulfillment: ownDelivery }] })[0]!
  assert.deepEqual(withDelivery.items, [voucher])
  assert.deepEqual(withDelivery.fulfillment, ownDelivery)
  assert.equal(withDelivery.deliveryOrderNo, child.order_no)

  const inherited = orderProductGroups({ ...order, children: [child] })[0]!
  assert.deepEqual(inherited.items, [voucher])
  assert.deepEqual(inherited.fulfillment, delivery)
  assert.equal(inherited.deliveryOrderNo, parent.order_no)
})

test('an order without children keeps its own manual submission and delivery', () => {
  const item = { fulfillment_type: 'manual', manual_form_submission: { option: 'blue' } }
  const fulfillment = { type: 'manual', status: 'delivered', delivery_data: { entries: [{ key: 'Color', value: 'blue' }] } }
  const [group] = orderProductGroups({ ...parent, items: [item], fulfillment })
  assert.equal(group?.child, undefined)
  assert.deepEqual(group?.items, [item])
  assert.deepEqual(group?.fulfillment, fulfillment)
  assert.equal(group?.deliveryOrderNo, parent.order_no)
})

test('split orders keep each child status, refund, currency and delivery without repeating aggregate items', () => {
  const service = { fulfillment_type: 'manual' }
  const children = [
    { order_no: 'ORDER-01', status: 'completed', total_amount: '20.00', refunded_amount: '5.00', items: [voucher], fulfillment: delivery },
    { order_no: 'ORDER-02', status: 'fulfilling', currency: 'USD', total_amount: '10.00', items: [service] },
  ]
  const groups = orderProductGroups({ ...parent, status: 'partially_refunded', items: [voucher, service], children })
  assert.deepEqual(groups.map(group => group.items), [[voucher], [service]])
  assert.deepEqual(groups.map(({ child }) => [child?.status, child?.total_amount, child?.refunded_amount]), [
    ['completed', '20.00', '5.00'],
    ['fulfilling', '10.00', undefined],
  ])
  assert.deepEqual(groups.map(group => group.currency), ['CNY', 'USD'])
  assert.deepEqual(groups.map(group => group.deliveryOrderNo), ['ORDER-01', 'ORDER-02'])
  assert.deepEqual(groups.map(group => group.fulfillment), [delivery, undefined])
})

test('direct purchases suppress raw delivery even when only the item or fulfillment identifies the recharge', () => {
  for (const type of ['gpt_direct', 'kafuda_gpt_direct', 'hosted_recharge', 'quefa_hosted']) {
    const child = { order_no: 'ORDER-01', status: 'completed', items: [{ fulfillment_type: type }], fulfillment: { ...delivery, type: 'manual' } }
    assert.equal(orderProductGroups({ ...parent, children: [child] })[0]?.fulfillment, undefined)
    assert.equal(orderProductGroups({ ...parent, fulfillment: { ...delivery, type } })[0]?.fulfillment, undefined)
  }
})

test('monthly order labels use the purchased tier and the localized duration, omitting region and channel', () => {
  const tiers = [['plus_1m', 'Plus'], ['pro_5x_1m', 'Pro 100'], ['pro_20x_1m', 'Pro 200'], ['pro_50x_1m', 'Pro 500']] as const
  for (const [locale, month] of [['zh-CN', '1个月'], ['zh-TW', '1個月'], ['en-US', '1 month']] as const) {
    for (const [plan, name] of tiers) {
      const item = { fulfillment_type: 'hosted_recharge', sku_snapshot: { spec_values: { plan, [locale]: 'Legacy · CL · 2' } } }
      assert.equal(orderPlanLabel(item, locale, month), name + ' ' + month)
    }
    const go = { fulfillment_type: 'hosted_recharge', sku_snapshot: { spec_values: { product_code: 'chatgpt_go_1m' } } }
    assert.equal(orderPlanLabel(go, locale, month), 'Go ' + month)
  }
})

test('localized custom labels override the default tier only in the configured language', () => {
  const sku_snapshot = {
    sku_code: 'chatgpt_pro_5x_pro20x_us_1m',
    spec_values: { country: 'US', 'plan_label_zh-CN': '  专业版 · 月付  ', 'plan_label_en-US': '   ' },
  }
  const item = { fulfillment_type: 'quefa_hosted', sku_snapshot }
  assert.equal(orderPlanLabel(item, 'zh-CN', '1个月'), '专业版 · 月付')
  assert.equal(orderPlanLabel(item, 'en-US', '1 month'), 'Pro 100 1 month')
  assert.equal(orderPlanLabel({ ...item, fulfillment_type: 'auto' }, 'zh-CN', '1个月'), '')
})

test('old localized names drop the region and channel suffix while Codex packs retain their quantity', () => {
  const legacy = { fulfillment_type: 'gpt_direct', sku_snapshot: { spec_values: { 'zh-CN': 'Pro 100 一个月 · 智利 · 渠道二' } } }
  assert.equal(orderPlanLabel(legacy, 'zh-CN', '1个月'), 'Pro 100 一个月')
  const credits = { fulfillment_type: 'hosted_recharge', sku_snapshot: { spec_values: { plan: 'codex_250' } } }
  assert.equal(orderPlanLabel(credits, 'en-US', '1 month'), 'Codex 250')
  const codeOnly = { fulfillment_type: 'hosted_recharge', sku_snapshot: { sku_code: 'codex_500' } }
  assert.equal(orderPlanLabel(codeOnly, 'en-US', '1 month'), 'Codex 500')
  assert.equal(orderPlanLabel({ fulfillment_type: 'hosted_recharge' }, 'zh-CN', '1个月'), '')
})

test('a region can be hidden without dropping a meaningful period or credit amount', () => {
  const item = { fulfillment_type: 'gpt_direct', sku_snapshot: { spec_values: { country: 'CL', 'zh-CN': 'Codex · 500 点 · 智利' } } }
  assert.equal(orderPlanLabel(item, 'zh-CN', '1个月'), 'Codex · 500 点')
  const monthly = { fulfillment_type: 'gpt_direct', sku_snapshot: { spec_values: { 'zh-CN': 'Plus · 1个月' } } }
  assert.equal(orderPlanLabel(monthly, 'zh-CN', '1个月'), 'Plus · 1个月')
})
