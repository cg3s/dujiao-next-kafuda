import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import {
  buildHostedRechargeSkuPlans,
  directCheckoutRestriction,
  filterDirectSkusBySpec,
  findLowestPriceDirectSkuIds,
  getHostedRechargeSkuPlan,
  HOSTED_RECHARGE,
  isDirectFulfillmentType,
  isHostedChannel2Sku,
  isHostedRechargeType,
  isSingleItemDirectType,
  resolveDirectSkuIdForSpec,
} from '../src/utils/directPurchase.ts'
import {
  HOSTED_SESSION_MAX_BYTES,
  hostedRechargeScene,
  hostedRechargeStatusOrderNo,
  hostedRechargeSteps,
  isHostedRechargeOrder,
  isHostedRechargeOrderFulfillment,
  isTerminalHostedRechargeStage,
  parseHostedRechargeStatus,
  validateHostedSessionJson,
} from '../src/utils/hostedRechargeStatus.ts'
import { journeyFrame, journeyLayout, journeyPosition } from '../src/components/recharge/journey.ts'

test('completed recharges switch immediately from searching to three static checks', () => {
  assert.equal(hostedRechargeScene('recharging'), 'seek')
  assert.equal(hostedRechargeScene('succeeded'), null)
  assert.deepEqual(hostedRechargeSteps('succeeded').map(step => step.state), ['done', 'done', 'done'])
})

test('only pending account confirmation and active recharge stages animate', () => {
  for (const stage of ['waiting_procurement', 'waiting_submit', 'resubmit_required'] as const) {
    assert.equal(hostedRechargeScene(stage), 'walk')
  }
  assert.equal(hostedRechargeScene('recharging'), 'seek')
  for (const stage of ['waiting_payment', 'procurement_blocked', 'manual_review', 'refunding', 'closed', 'refunded'] as const) {
    assert.equal(hostedRechargeScene(stage), null)
  }
  for (const stage of ['waiting_submit', 'recharging', 'succeeded'] as const) {
    assert.equal(hostedRechargeScene(stage, true), null)
    assert.equal(hostedRechargeScene(stage, false, true), null)
  }
})

test('walking stops at the account node and searching loops while recharging', () => {
  const hour = 3_600_000
  assert.deepEqual(journeyFrame('walk', hour), { progress: 1, pose: 1, stopped: true })
  const waiting = journeyFrame('seek', hour)
  assert.equal(waiting.stopped, false)
  assert.equal(waiting.progress, 1)
  assert.notEqual(waiting.pose, journeyFrame('seek', hour + 1000).pose)
})

test('the journey stays on the track and the first search pause clears the account icon', () => {
  for (const [width, radius] of [[234, 18], [320, 21], [568, 21], [571, 28], [980, 28]] as const) {
    const layout = journeyLayout(width, radius)
    assert.ok(journeyPosition('seek', layout, 0.46) > width / 2 + radius)
    let previous = layout.start
    for (const scene of ['walk', 'seek'] as const) {
      assert.ok(Math.abs(journeyPosition(scene, layout, 0) - previous) < 1e-6)
      for (let time = 0; time <= 18000; time += 50) {
        const { progress } = journeyFrame(scene, time)
        const x = journeyPosition(scene, layout, progress)
        assert.ok(x >= previous && x <= layout.finish)
        previous = x
      }
    }
  }
})

test('connected recharge steps track confirmation, retries, fulfillment and terminal states', () => {
  const steps = (stage: Parameters<typeof hostedRechargeSteps>[0]) => hostedRechargeSteps(stage).map(step => step.state)
  assert.deepEqual(steps('waiting_payment'), ['active', 'pending', 'pending'])
  assert.deepEqual(steps('waiting_procurement'), ['done', 'pending', 'pending'])
  assert.deepEqual(steps('procurement_blocked'), ['done', 'pending', 'pending'])
  assert.deepEqual(steps('waiting_submit'), ['done', 'active', 'pending'])
  assert.deepEqual(steps('resubmit_required'), ['done', 'active', 'pending'])
  assert.deepEqual(steps('recharging'), ['done', 'done', 'active'])
  assert.deepEqual(steps('manual_review'), ['done', 'done', 'active'])
  assert.deepEqual(steps('refunding'), ['done', 'done', 'active'])
  assert.deepEqual(steps('succeeded'), ['done', 'done', 'done'])
  assert.deepEqual(steps('closed'), ['pending', 'pending', 'pending'])
  assert.deepEqual(steps('refunded'), ['done', 'done', 'pending'])
})

test('hosted recharge type helpers stay distinct from gpt_direct while sharing single-item checkout rules', () => {
  assert.equal(isHostedRechargeType(HOSTED_RECHARGE), true)
  assert.equal(isHostedRechargeType('quefa_hosted'), true)
  assert.equal(isHostedRechargeType('gpt_direct'), false)
  assert.equal(isDirectFulfillmentType(HOSTED_RECHARGE), false)
  assert.equal(isSingleItemDirectType(HOSTED_RECHARGE), true)
  assert.equal(isSingleItemDirectType('gpt_direct'), true)
  assert.equal(isSingleItemDirectType('auto'), false)

  const hostedItem = { fulfillmentType: HOSTED_RECHARGE, skuId: 12, quantity: 1, purchaseType: 'member' }
  const guestHosted = { ...hostedItem, purchaseType: 'guest' }

  assert.equal(directCheckoutRestriction([hostedItem], true, true, false), '')
  assert.equal(directCheckoutRestriction([hostedItem], true, false, false), 'directPurchase.loginRequired')
  assert.equal(directCheckoutRestriction([guestHosted], true, false, false), '')
  assert.equal(directCheckoutRestriction([guestHosted], true, false, true), 'directPurchase.checkoutRestricted')
  assert.equal(directCheckoutRestriction([hostedItem], false, true, false), 'directPurchase.checkoutRestricted')
  assert.equal(directCheckoutRestriction([{ ...hostedItem, quantity: 2 }], true, true, false), 'directPurchase.checkoutRestricted')
})

test('hosted recharge order detection and status parser handle all valid stages', () => {
  const order = {
    order_no: 'DJ-20261123-0001',
    status: 'paid',
    children: [{ items: [{ fulfillment_type: HOSTED_RECHARGE }] }],
  }
  assert.equal(isHostedRechargeOrder(order), true)
  assert.equal(isHostedRechargeOrderFulfillment(order.children[0].items), true)
  assert.equal(hostedRechargeStatusOrderNo(order), 'DJ-20261123-0001')
  assert.equal(hostedRechargeStatusOrderNo({ ...order, status: 'pending_payment' }), '')

  const parsed = parseHostedRechargeStatus({
    stage: 'waiting_submit',
    progress_stage: 'ready',
    progress_message: 'Ready for submission',
    account_email_masked: 'u***@example.com',
    attempt_no: 1,
    paused: false,
    retry_allowed: false,
    next_action: 'wait',
    can_submit_redemption: true,
    can_open_fulfillment: true,
    has_hosted_entry: true,
    updated_at: '2026-11-23T12:00:00Z',
  })
  assert.deepEqual(parsed, {
    stage: 'waiting_submit',
    progress_stage: 'ready',
    progress_message: 'Ready for submission',
    progress_updated_at: undefined,
    account_email_masked: 'u***@example.com',
    attempt_no: 1,
    paused: false,
    retry_allowed: false,
    next_action: 'wait',
    error_category: undefined,
    failure_code: undefined,
    can_submit_redemption: true,
    can_open_fulfillment: true,
    has_hosted_entry: true,
    price_adjustment_amount: undefined,
    price_adjustment_currency: undefined,
    price_adjustment_synced_at: undefined,
    updated_at: '2026-11-23T12:00:00Z',
    completed_at: undefined,
  })

  const withAdjustment = parseHostedRechargeStatus({
    stage: 'succeeded',
    can_submit_redemption: false,
    can_open_fulfillment: false,
    price_adjustment_amount: '42.50',
    price_adjustment_currency: 'cny',
    price_adjustment_synced_at: '2026-12-24T08:05:00Z',
    updated_at: '2026-12-24T08:05:00Z',
    completed_at: '2026-12-24T08:04:00Z',
  })
  assert.equal(withAdjustment?.price_adjustment_amount, '42.50')
  assert.equal(withAdjustment?.price_adjustment_currency, 'CNY')
  assert.equal(withAdjustment?.price_adjustment_synced_at, '2026-12-24T08:05:00Z')

  const zeroAdjustment = parseHostedRechargeStatus({
    stage: 'succeeded',
    can_submit_redemption: false,
    can_open_fulfillment: false,
    price_adjustment_amount: '0.00',
    price_adjustment_currency: 'CNY',
    price_adjustment_synced_at: '2026-12-24T08:05:00Z',
    updated_at: '2026-12-24T08:05:00Z',
  })
  assert.equal(zeroAdjustment?.price_adjustment_amount, undefined)
  assert.equal(zeroAdjustment?.price_adjustment_currency, undefined)
  assert.equal(zeroAdjustment?.price_adjustment_synced_at, undefined)

  assert.equal(parseHostedRechargeStatus({ stage: 'unknown', updated_at: '2026-11-23T12:00:00Z' }), null)
  assert.equal(parseHostedRechargeStatus({ stage: 'waiting_submit', updated_at: 'not-a-date' }), null)
  assert.equal(isTerminalHostedRechargeStage('succeeded'), true)
  assert.equal(isTerminalHostedRechargeStage('closed'), true)
  assert.equal(isTerminalHostedRechargeStage('refunded'), true)
  assert.equal(isTerminalHostedRechargeStage('recharging'), false)
})

test('hosted recharge groups regions by plan and recommends the lowest available price within each plan', () => {
  const available = { is_active: true, stock_status: 'in_stock' }
  const skus = [
    { ...available, id: 1, sku_code: 'local-plus', price_amount: '110.00', spec_values: { product_code: 'chatgpt_plus_cdk_1m', country: 'PH' } },
    { ...available, id: 2, sku_code: 'chatgpt_plus_us_direct_1m', price_amount: '100.00', spec_values: { country: 'US' } },
    { ...available, id: 3, sku_code: 'chatgpt_plus_eg_1m', price_amount: '90.00', is_sold_out: true, spec_values: { country: 'EG' } },
    { ...available, id: 4, sku_code: 'chatgpt_plus_pro20x_ph_1m', price_amount: '112.00', spec_values: { country: 'PH', fulfillment_mode: 'direct' } },
    { ...available, id: 5, sku_code: 'codex_250', price_amount: '80.00', spec_values: { country: 'PH' } },
    { ...available, id: 6, sku_code: 'codex_500', price_amount: '150.00', spec_values: { country: 'PH' } },
  ]
  assert.equal(isHostedChannel2Sku(skus[3]), true)
  assert.deepEqual(buildHostedRechargeSkuPlans(skus, 'Other plans'), [
    { value: 'plus_1m', label: 'Plus 1M', group: 'subscriptions' },
    { value: 'codex_250', label: 'Codex 250', group: 'credits' },
    { value: 'codex_500', label: 'Codex 500', group: 'credits' },
  ])
  const plusSKUs = filterDirectSkusBySpec(skus, 'plus_1m', getHostedRechargeSkuPlan)
  assert.deepEqual(plusSKUs.map(sku => sku.id), [1, 2, 3, 4])
  const options = { getSpecName: getHostedRechargeSkuPlan, normalizeId: Number }
  assert.equal(resolveDirectSkuIdForSpec(skus, 'plus_1m', options), 2)
  assert.deepEqual(findLowestPriceDirectSkuIds(plusSKUs, options), new Set([2]))
})

test('hosted specs use the saved plan or compatible catalog code instead of the region label', () => {
  const skus = [
    { sku_code: 'gpt_plus_1m', spec_values: { country: 'PH', 'zh-CN': '菲律宾 Plus 月卡' } },
    { sku_code: 'chatgpt_plus_eg_1m', spec_values: { country: 'EG', 'zh-CN': '埃及 Plus 月卡' } },
    { sku_code: 'us-recharge', spec_values: { plan: 'Plus-1M', country: 'US' } },
  ]
  assert.deepEqual(buildHostedRechargeSkuPlans(skus, 'Other plans'), [{ value: 'plus_1m', label: 'Plus 1M', group: 'subscriptions' }])
})

test('hosted subscription tiers group across channels without changing the actual Pro tier', () => {
  const tiers = ['5x', '20x', '50x']
  const rows = tiers.flatMap(tier => [
    { sku_code: 'custom-old-code', spec_values: { product_code: `chatgpt_pro_${tier}_cdk_1m`, country: 'PH', fulfillment_mode: 'cdk' } },
    { sku_code: `chatgpt_pro_${tier}_pro20x_us_1m`, spec_values: { country: 'US', fulfillment_mode: 'direct' } },
  ])
  const compactPro = { sku_code: 'gpt_pro20x_eg_cdk_1m', spec_values: { country: 'EG', fulfillment_mode: 'cdk' } }
  assert.deepEqual(buildHostedRechargeSkuPlans([...rows, compactPro], 'Other plans'), tiers.map(tier => ({
    value: `pro_${tier}_1m`, label: `Pro ${tier} 1M`, group: 'subscriptions',
  })))
  assert.deepEqual(rows.map(isHostedChannel2Sku), [false, true, false, true, false, true])
  assert.equal(isHostedChannel2Sku(compactPro), false)
})

test('monthly display labels are localized without changing subscription keys, credit packs or other plans', () => {
  const plans = ['plus_1m', 'pro_5x_1m', 'pro_20x_1m', 'pro_50x_1m', 'go_1m', 'plus_1y', 'codex_250']
  const skus = plans.map(plan => ({ spec_values: { plan } }))
  for (const [locale, duration] of [['zh-CN', '1个月'], ['zh-TW', '1個月'], ['en-US', '1 month']] as const) {
    const json = JSON.parse(readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8'))
    const labels = buildHostedRechargeSkuPlans(skus, 'Other', { locale, oneMonth: json.hostedRecharge.oneMonth })
    assert.deepEqual(labels.map(p => p.value), plans)
    assert.deepEqual(labels.map(p => p.label), [
      `Plus ${duration}`, `Pro 100 ${duration}`, `Pro 200 ${duration}`, `Pro 500 ${duration}`,
      'Go 1M', 'Plus 1Y', 'Codex 250',
    ])
  }
})

test('a localized plan name is shared across channels without changing which SKU is selected', () => {
  const available = { is_active: true, stock_status: 'in_stock' }
  const skus = [
    { ...available, id: 1, sku_code: 'chatgpt_pro_5x_us_cdk_1m', price_amount: '100', spec_values: { country: 'US' } },
    { ...available, id: 2, sku_code: 'local', price_amount: '120', spec_values: {
      country: 'PH', product_code: 'chatgpt_pro_5x_pro20x_ph_1m', 'zh-CN': '菲律宾直充',
      'plan_label_zh-CN': ' 专业版 ', 'plan_label_en-US': '   ',
    } },
    { ...available, id: 3, sku_code: 'chatgpt_pro_20x_eg_1m', price_amount: '250', spec_values: { country: 'EG' } },
  ]
  const labels = buildHostedRechargeSkuPlans(skus, 'Other', { locale: 'zh-CN', oneMonth: '1个月' })
  assert.deepEqual(labels, [
    { value: 'pro_5x_1m', label: '专业版', defaultLabel: 'Pro 100 1个月', group: 'subscriptions' },
    { value: 'pro_20x_1m', label: 'Pro 200 1个月', group: 'subscriptions' },
  ])
  const english = buildHostedRechargeSkuPlans(skus, 'Other', { locale: 'en-US', oneMonth: '1 month' })
  assert.deepEqual(english[0], { value: 'pro_5x_1m', label: 'Pro 100 1 month', group: 'subscriptions' })
  assert.equal(resolveDirectSkuIdForSpec(skus, labels[0]!.value, {
    getSpecName: getHostedRechargeSkuPlan, normalizeId: Number,
  }), 1)
})

test('hosted plan tabs sort by availability and lowest price by default, and follow max sort_order in manual sort mode', () => {
  const available = { is_active: true, stock_status: 'in_stock' }
  const skus = [
    { ...available, id: 1, sku_code: 'chatgpt_pro_50x_cdk_1m', price_amount: '3350.00', sort_order: 10, spec_values: { country: 'PH' } },
    { ...available, id: 2, sku_code: 'chatgpt_pro_20x_cdk_1m', price_amount: '1100.00', sort_order: 50, spec_values: { country: 'PH' } },
    { ...available, id: 3, sku_code: 'chatgpt_pro_5x_cdk_1m', price_amount: '660.00', sort_order: 20, spec_values: { country: 'PH' } },
    { ...available, id: 4, sku_code: 'chatgpt_pro_5x_us_1m', price_amount: '781.00', sort_order: 100, spec_values: { country: 'US' } },
    { ...available, id: 5, sku_code: 'chatgpt_plus_1m', price_amount: '120.00', is_sold_out: true, sort_order: 1, spec_values: { country: 'PH' } },
  ]
  assert.deepEqual(buildHostedRechargeSkuPlans(skus, 'Other plans'), [
    { value: 'pro_5x_1m', label: 'Pro 5x 1M', group: 'subscriptions' },
    { value: 'pro_20x_1m', label: 'Pro 20x 1M', group: 'subscriptions' },
    { value: 'pro_50x_1m', label: 'Pro 50x 1M', group: 'subscriptions' },
    { value: 'plus_1m', label: 'Plus 1M', group: 'subscriptions' },
  ])
  assert.deepEqual(buildHostedRechargeSkuPlans(skus, 'Other plans', { manualSort: true }), [
    { value: 'pro_5x_1m', label: 'Pro 5x 1M', group: 'subscriptions' },
    { value: 'pro_20x_1m', label: 'Pro 20x 1M', group: 'subscriptions' },
    { value: 'pro_50x_1m', label: 'Pro 50x 1M', group: 'subscriptions' },
    { value: 'plus_1m', label: 'Plus 1M', group: 'subscriptions' },
  ])
  const reordered = skus.map(s => s.id === 4 ? { ...s, sort_order: 5 } : s)
  assert.deepEqual(buildHostedRechargeSkuPlans(reordered, 'Other plans', { manualSort: true }), [
    { value: 'pro_20x_1m', label: 'Pro 20x 1M', group: 'subscriptions' },
    { value: 'pro_5x_1m', label: 'Pro 5x 1M', group: 'subscriptions' },
    { value: 'pro_50x_1m', label: 'Pro 50x 1M', group: 'subscriptions' },
    { value: 'plus_1m', label: 'Plus 1M', group: 'subscriptions' },
  ])
  const options = { getSpecName: getHostedRechargeSkuPlan, normalizeId: Number }
  assert.equal(resolveDirectSkuIdForSpec(skus, 'pro_5x_1m', options), 3)
  assert.equal(resolveDirectSkuIdForSpec(skus, 'pro_5x_1m', { ...options, manualSort: true }), 4)
})

test('hosted p20_credits_xxx_xx SKUs are grouped under credits rather than subscriptions', () => {
  const available = { is_active: true, stock_status: 'in_stock' }
  const skus = [
    { ...available, id: 1, sku_code: 'p20_credits_150_ph', price_amount: '52.00', spec_values: { country: 'PH', 'plan_label_zh-CN': '150' } },
    { ...available, id: 2, sku_code: 'p20_credits_150_cl', price_amount: '54.00', spec_values: { country: 'CL', 'plan_label_zh-CN': '150' } },
    { ...available, id: 3, sku_code: 'custom-500', price_amount: '150.00', spec_values: { country: 'PH', product_code: 'p20_credits_500_ph' } },
    { ...available, id: 4, sku_code: 'chatgpt_plus_ph_1m', price_amount: '125.00', spec_values: { country: 'PH' } },
    { ...available, id: 5, sku_code: 'codex_250', price_amount: '80.00', spec_values: { country: 'PH' } },
  ]
  assert.deepEqual(buildHostedRechargeSkuPlans(skus, 'Other plans', { locale: 'zh-CN', oneMonth: '1个月' }), [
    { value: 'plus_1m', label: 'Plus 1个月', group: 'subscriptions' },
    { value: 'p20_credits_150', label: '150', defaultLabel: 'P20 Credits 150', group: 'credits' },
    { value: 'codex_250', label: 'Codex 250', group: 'credits' },
    { value: 'p20_credits_500', label: 'P20 Credits 500', group: 'credits' },
  ])
})

test('storefront translations are white-labeled and contain no quefa, tibo.ink, or external hosted portal wording', () => {
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const source = readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8')
    assert.doesNotMatch(source, /quefa/i, `${locale} must not expose quefa`)
    assert.doesNotMatch(source, /tibo\.ink/i, `${locale} must not expose tibo.ink`)
    assert.doesNotMatch(source, /托管充值页|托管页|託管儲值頁|託管頁|Hosted Portal/i, `${locale} must not expose external hosted portal`)
    const json = JSON.parse(source)
    assert.equal(json.hostedRecharge?.entry, undefined, `${locale} must not define hostedRecharge.entry`)
    assert.ok(json.hostedRecharge?.progress?.waiting_submit, `${locale} missing waiting_submit`)
    assert.ok(json.hostedRecharge?.stageHints?.resubmit_required, `${locale} missing resubmit_required`)
    assert.ok(json.hostedRecharge?.summary?.priceAdjustmentTitle, `${locale} missing priceAdjustmentTitle`)
    assert.ok(json.hostedRecharge?.summary?.priceAdjustmentDesc, `${locale} missing priceAdjustmentDesc`)
    assert.match(json.hostedRecharge.success.subscription, /\{tier\}/)
    for (const key of ['credits', 'title', 'prompt', 'coding', 'open']) assert.ok(json.hostedRecharge.success[key])
    assert.ok(json.orderDetail.specification)
  }
})

test('HostedRechargePanel never exposes upstream hosted portal links or fallback entry controls', () => {
  const source = readFileSync(new URL('../src/components/HostedRechargePanel.vue', import.meta.url), 'utf8')
  assert.doesNotMatch(source, /openHostedRechargeEntry/)
  assert.doesNotMatch(source, /fulfillment_url/)
  assert.doesNotMatch(source, /hostedRecharge\.entry/)
  assert.doesNotMatch(source, /can_open_fulfillment/)
  assert.doesNotMatch(source, /has_hosted_entry/)
  // Both ChatGPT login and session links must open in a new tab to preserve the current page
  assert.match(source, /href="https:\/\/chatgpt\.com"[\s\S]*?target="_blank"[\s\S]*?rel="noopener noreferrer"/)
  assert.match(source, /href="https:\/\/chatgpt\.com\/api\/auth\/session"[\s\S]*?target="_blank"[\s\S]*?rel="noopener noreferrer"/)
})

test('validateHostedSessionJson enforces valid non-empty JSON objects and extracts account email', () => {
  assert.deepEqual(validateHostedSessionJson('   '), {
    valid: false,
    status: 'empty',
    errorKey: '',
    email: '',
  })

  assert.equal(validateHostedSessionJson('not valid json').status, 'invalid_syntax')
  assert.equal(validateHostedSessionJson('{"user": {"email": "a@b.com"').status, 'invalid_syntax')
  assert.equal(validateHostedSessionJson('[{"a":1}]').status, 'not_object')
  assert.equal(validateHostedSessionJson('"hello"').status, 'not_object')
  assert.equal(validateHostedSessionJson('123').status, 'not_object')
  assert.equal(validateHostedSessionJson('null').status, 'not_object')
  assert.equal(validateHostedSessionJson('{}').status, 'empty_session')

  const oversized = `{"token":"${'x'.repeat(HOSTED_SESSION_MAX_BYTES)}"}`
  assert.equal(validateHostedSessionJson(oversized).status, 'too_large')

  assert.deepEqual(
    validateHostedSessionJson('{"user":{"email":" buyer@example.com "},"accessToken":"abc"}'),
    {
      valid: true,
      status: 'valid',
      errorKey: '',
      email: 'buyer@example.com',
    },
  )
  assert.deepEqual(
    validateHostedSessionJson('{"accessToken":"abc"}'),
    {
      valid: true,
      status: 'valid',
      errorKey: '',
      email: '',
    },
  )
})

test('HostedRechargeSkuPicker exposes configurable self-check guide across all three locales', () => {
  const pickerSource = readFileSync(new URL('../src/components/HostedRechargeSkuPicker.vue', import.meta.url), 'utf8')
  const sheetSource = readFileSync(new URL('../src/components/RechargeSelfCheckSheet.vue', import.meta.url), 'utf8')
  assert.match(pickerSource, /RechargeSelfCheckSheet/)
  assert.match(pickerSource, /hostedRecharge\.selfCheck\.trigger/)
  assert.match(pickerSource, /entryPosition === 'plan_header'/)
  assert.match(pickerSource, /entryPosition === 'bottom_actions'/)
  assert.match(pickerSource, /triggerMode !== 'auto_once'/)
  assert.match(sheetSource, /role="dialog"/)
  assert.match(sheetSource, /aria-modal="true"/)
  assert.match(sheetSource, /self-check-pos-bottom/)
  assert.match(sheetSource, /self-check-pos-center/)
  assert.match(sheetSource, /self-check-pos-right/)
  assert.match(sheetSource, /self-check-pos-left/)
  assert.match(sheetSource, /translateY\(100%\)/)
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const json = JSON.parse(readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8'))
    assert.ok(json.hostedRecharge.selfCheck?.trigger, locale)
    assert.ok(json.hostedRecharge.selfCheck?.applyBtn, locale)
    assert.ok(json.hostedRecharge.selfCheck?.contactCsBtn, locale)
    assert.ok(json.hostedRecharge.groupTierCount, locale)
    assert.ok(json.hostedRecharge.creditsPackBadge, locale)
    assert.ok(json.hostedRecharge.groupSubtitles?.subscriptions, locale)
    assert.ok(json.hostedRecharge.groupSubtitles?.credits, locale)
    assert.ok(json.hostedRecharge.groupShort?.subscriptions, locale)
    assert.ok(json.hostedRecharge.groupShort?.credits, locale)
  }
  assert.match(pickerSource, /resolvedGroupTabStyle === 'cards'/)
  assert.match(pickerSource, /resolvedGroupTabStyle === 'segmented'/)
  assert.match(pickerSource, /resolvedGroupTabStyle === 'underline'/)
  assert.match(pickerSource, /resolvedGroupTabStyle === 'header_pill'/)
  assert.match(sheetSource, /upgrade_current/)
  assert.match(sheetSource, /res_upgrade_same/)
  assert.match(sheetSource, /isRegionOptionDisabled/)
})

test('selfCheckUpgrade filters higher subscription tiers and locks selectable regions to the same region', async () => {
  const {
    buildCurrentSubscriptionTiers,
    filterHigherUpgradePlans,
    filterSelectableRegions,
    matchesLockedRegion,
  } = await import('../src/utils/selfCheckUpgrade.ts')

  const plans = [
    { value: 'plus', label: 'Plus' },
    { value: 'pro_100', label: 'Pro 100' },
    { value: 'pro_200', label: 'Pro 200' },
    { value: 'pro_500', label: 'Pro 500' },
  ]

  const tiers = buildCurrentSubscriptionTiers(plans)
  assert.deepEqual(tiers.map(t => t.label), ['Go', 'Plus', 'Pro 100', 'Pro 200', 'Pro 500'])

  const fromGo = filterHigherUpgradePlans(plans, tiers[0]!)
  assert.deepEqual(fromGo.map(p => p.value), ['plus', 'pro_100', 'pro_200', 'pro_500'])

  const fromPlus = filterHigherUpgradePlans(plans, tiers[1]!)
  assert.deepEqual(fromPlus.map(p => p.value), ['pro_100', 'pro_200', 'pro_500'])

  const fromPro100 = filterHigherUpgradePlans(plans, tiers[2]!)
  assert.deepEqual(fromPro100.map(p => p.value), ['pro_200', 'pro_500'])

  const fromTop = filterHigherUpgradePlans(plans, tiers[4]!)
  assert.deepEqual(fromTop, [])

  const regions = [
    { id: 1, label: '菲律宾', region: 'PH', price: '620.00 CNY', available: true, selected: false, lowest: true },
    { id: 2, label: '智利', region: 'CL', price: '666.00 CNY', available: true, selected: false },
    { id: 3, label: '美国', region: 'US', price: '803.00 CNY', available: true, selected: false },
  ]
  const locked = { key: 'CL', label: '智利' }
  assert.equal(matchesLockedRegion(regions[0]!, locked), false)
  assert.equal(matchesLockedRegion(regions[1]!, locked), true)
  assert.deepEqual(filterSelectableRegions(regions, locked).map(r => r.id), [2])
  assert.deepEqual(filterSelectableRegions(regions, { key: 'JP', label: '日本' }), [])
})
