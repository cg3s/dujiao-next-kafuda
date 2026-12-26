import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import {
  buildHostedPlanComparisonModel,
  buildPlanMinPriceMap,
  CHATGPT_PLAN_COMPARE_ROWS,
  CHATGPT_TIER_CHIP_KEYS,
  resolveChatGptPlanTier,
  type ChatGptPlanTierKey,
} from '../src/utils/hostedPlanComparison.ts'

test('resolveChatGptPlanTier classifies ChatGPT tiers and ignores credit packs or unrelated plans', () => {
  assert.equal(resolveChatGptPlanTier({ value: 'plus_1m', label: 'Plus 1个月', group: 'subscriptions' }), 'plus')
  assert.equal(resolveChatGptPlanTier({ value: 'pro_5x_1m', label: 'Pro 100', group: 'subscriptions' }), 'pro100')
  assert.equal(resolveChatGptPlanTier({ value: 'pro_20x_1m', label: 'Pro 200', group: 'subscriptions' }), 'pro200')
  assert.equal(resolveChatGptPlanTier({ value: 'pro_50x_1m', label: 'Pro 500', group: 'subscriptions' }), 'pro500')
  assert.equal(resolveChatGptPlanTier({ value: 'go_1m', label: 'Go 1个月', group: 'subscriptions' }), 'go')
  assert.equal(resolveChatGptPlanTier({ value: 'codex_500', label: '500 点', group: 'credits' }), null)
  assert.equal(resolveChatGptPlanTier({ value: 'spotify_family', label: 'Spotify Family', group: 'subscriptions' }), null)
})

test('buildHostedPlanComparisonModel pairs Plus against ordered Pro 100/200/500 and hides activeTier on credits', () => {
  const plans = [
    { value: 'plus_1m', label: 'Plus', group: 'subscriptions' as const },
    { value: 'pro_50x_1m', label: 'Pro 500', group: 'subscriptions' as const },
    { value: 'pro_5x_1m', label: 'Pro 100', group: 'subscriptions' as const },
    { value: 'pro_20x_1m', label: 'Pro 200', group: 'subscriptions' as const },
    { value: 'codex_1000', label: '1,000 点', group: 'credits' as const },
  ]
  const prices = {
    plus_1m: '125.00 CNY',
    pro_5x_1m: '630.00 CNY',
    pro_20x_1m: '1250.00 CNY',
    pro_50x_1m: '3100.00 CNY',
  }

  const plusModel = buildHostedPlanComparisonModel(plans, 'plus_1m', prices)
  assert.equal(plusModel.canCompare, true)
  assert.equal(plusModel.activeTier?.tierKey, 'plus')
  assert.equal(plusModel.leftTier?.planValue, 'plus_1m')
  assert.equal(plusModel.leftTier?.priceText, '125.00 CNY')
  assert.deepEqual(plusModel.rightTiers.map(tier => tier.proCode), ['100', '200', '500'])
  assert.equal(plusModel.rightTiers[1]?.priceText, '1250.00 CNY')

  const creditModel = buildHostedPlanComparisonModel(plans, 'codex_1000', prices)
  assert.equal(creditModel.activeTier, null)
  assert.equal(creditModel.canCompare, true)
})

test('buildPlanMinPriceMap picks lowest available SKU price per plan and falls back when sold out', () => {
  const skus = [
    { id: 1, is_active: true, is_sold_out: false, stock_status: 'in_stock', price_amount: '165.00', spec_values: { plan: 'plus_1m', country: 'US' } },
    { id: 2, is_active: true, is_sold_out: false, stock_status: 'in_stock', price_amount: '125.00', spec_values: { plan: 'plus_1m', country: 'PH' } },
    { id: 3, is_active: true, is_sold_out: true, stock_status: 'out_of_stock', price_amount: '99.00', spec_values: { plan: 'plus_1m', country: 'EG' } },
    { id: 4, is_active: true, is_sold_out: true, stock_status: 'out_of_stock', price_amount: '1250.00', spec_values: { plan: 'pro_20x_1m', country: 'PH' } },
  ]
  const priceMap = buildPlanMinPriceMap(skus, {
    isHostedRecharge: true,
    getSpecName: () => '',
    formatPrice: (amount) => `${amount.toFixed(2)} CNY`,
  })
  assert.deepEqual(priceMap, {
    plus_1m: '125.00 CNY',
    pro_20x_1m: '1250.00 CNY',
  })
})

test('plan comparison uses the same discounted prices as region choices for both direct modes', () => {
  const skus = [
    { id: 1, is_active: true, stock_status: 'in_stock', price_amount: '120.00', payable: 12000, spec_values: { plan: 'plus_1m' } },
    { id: 2, is_active: true, stock_status: 'in_stock', price_amount: '125.00', payable: 11875, spec_values: { plan: 'plus_1m' } },
    { id: 3, is_active: true, stock_status: 'out_of_stock', price_amount: '110.00', payable: 10000, spec_values: { plan: 'plus_1m' } },
    { id: 4, is_active: true, stock_status: 'in_stock', price_amount: '630.00', payable: 56000, spec_values: { plan: 'pro_5x_1m' } },
    { id: 5, is_active: true, stock_status: 'in_stock', price_amount: '5.00', payable: null, spec_values: { plan: 'pro_5x_1m' } },
  ]
  for (const isHostedRecharge of [true, false]) {
    const prices = buildPlanMinPriceMap(skus, {
      isHostedRecharge,
      getSpecName: sku => sku.spec_values.plan,
      getPriceCents: sku => sku.payable,
      formatPrice: amount => amount.toFixed(2),
    })
    assert.deepEqual(prices, { plus_1m: '118.75', pro_5x_1m: '560.00' })
  }
})

test('all 3 locales define complete hostedRecharge.planCompare copy for every tier, chip, and row', () => {
  const tiers: ChatGptPlanTierKey[] = ['go', 'plus', 'pro100', 'pro200', 'pro500']
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const raw = readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8')
    const json = JSON.parse(raw)
    const pc = json.hostedRecharge?.planCompare
    assert.ok(pc?.compareTrigger, `${locale} missing compareTrigger`)
    assert.ok(pc?.sheetTitle, `${locale} missing sheetTitle`)
    assert.ok(pc?.confirmBtn, `${locale} missing confirmBtn`)
    assert.ok(pc?.applyPlanBtn, `${locale} missing applyPlanBtn`)
    assert.ok(pc?.keepPlanBtn, `${locale} missing keepPlanBtn`)
    assert.ok(pc?.previewingBadge, `${locale} missing previewingBadge`)
    assert.ok(pc?.pendingSelected, `${locale} missing pendingSelected`)
    assert.ok(json.hostedRecharge?.selfCheck?.triggerHint, `${locale} missing selfCheck.triggerHint`)
    assert.ok(json.hostedRecharge?.selfCheck?.triggerAction, `${locale} missing selfCheck.triggerAction`)
    for (const proKey of ['pro100', 'pro200', 'pro500'] as const) {
      assert.ok(pc.proDeltaTags?.[proKey], `${locale} missing proDeltaTags.${proKey}`)
    }

    for (const tier of tiers) {
      assert.ok(pc.shortNotes?.[tier], `${locale} missing shortNotes.${tier}`)
      for (const chipKey of CHATGPT_TIER_CHIP_KEYS[tier]) {
        assert.ok(pc.chips?.[chipKey], `${locale} missing chips.${chipKey}`)
      }
      for (const row of CHATGPT_PLAN_COMPARE_ROWS) {
        assert.ok(pc.rows?.[row.key], `${locale} missing rows.${row.key}`)
        assert.ok(pc.specs?.[tier]?.[row.key], `${locale} missing specs.${tier}.${row.key}`)
      }
    }
  }
})

test('mobile compressed card keeps compact face free of price and hides support widgets when compare or self-check sheet opens', () => {
  const stageSource = readFileSync(new URL('../src/templates/spotlight/components/SpotlightStage.vue', import.meta.url), 'utf8')
  const compactStart = stageSource.indexOf('sp-pass-face-compact')
  const compactEnd = stageSource.indexOf('</Transition>', compactStart)
  assert.ok(compactStart > 0 && compactEnd > compactStart)
  const compactBlock = stageSource.slice(compactStart, compactEnd)
  assert.equal(compactBlock.includes('priceLabel'), false, 'compressed mobile card face must omit priceLabel')

  const styleCss = readFileSync(new URL('../src/style.css', import.meta.url), 'utf8')
  assert.match(styleCss, /\.hosted-compare-panel/)
  assert.match(styleCss, /\.self-check-panel/)

  const compareSheet = readFileSync(new URL('../src/components/HostedPlanComparisonSheet.vue', import.meta.url), 'utf8')
  assert.match(compareSheet, /draftPlan/)
  assert.match(compareSheet, /handleConfirm/)
  assert.match(compareSheet, /hosted-compare-cell-pulse/)
})
