import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { validateDirectSession } from '../src/utils/directOrderStatus.ts'
import {
  buildDirectSkuRegions,
  buildDirectSkuSpecs,
  directCheckoutRestriction,
  filterDirectSkusByRegion,
  filterDirectSkusBySpec,
  findLowestPriceDirectSkuIds,
  formatDirectCreditPlanLabel,
  formatDirectSkuRegionLabel,
  getDirectSkuRegion,
  GPT_DIRECT,
  isDirectCreditPlanOption,
  isDirectCreditSku,
  isDirectSkuAvailable,
  resolveDirectSkuIdForRegion,
  resolveDirectSkuIdForSpec,
  sortDirectSkusByPrice,
  UNKNOWN_DIRECT_SKU_REGION,
} from '../src/utils/directPurchase.ts'
import { resolveCardDisplayPrice } from '../src/utils/productPricing.ts'
import { buildSkuDisplayText, formatSkuSpecValues, resolveLocalizedSpecName } from '../src/utils/sku.ts'

const availableSku = {
  id: 7,
  is_active: true,
  is_sold_out: false,
  stock_status: 'in_stock',
  auto_stock_available: 0,
  manual_stock_total: 0,
}

test('direct SKU availability follows the storefront status at zero inventory', () => {
  assert.equal(isDirectSkuAvailable(availableSku), true)
  assert.equal(isDirectSkuAvailable({ ...availableSku, stock_status: 'out_of_stock' }), false)
  assert.equal(isDirectSkuAvailable({ ...availableSku, is_sold_out: true }), false)
  assert.equal(isDirectSkuAvailable({ ...availableSku, is_active: false }), false)
  assert.equal(isDirectSkuAvailable({ ...availableSku, stock_status: undefined }), false)
  assert.equal(isDirectSkuAvailable({ ...availableSku, id: 0 }), false)
  assert.equal(isDirectSkuAvailable(null), false)
})

const direct = { fulfillmentType: GPT_DIRECT, skuId: 7, quantity: 1 }
const ordinary = { fulfillmentType: 'auto', skuId: 8, quantity: 2 }

test('direct checkout accepts one specified SKU for an authenticated buyer or a guest-enabled direct product', () => {
  const guestDirect = { ...direct, purchaseType: 'guest' }
  assert.equal(directCheckoutRestriction([direct], true, true, false), '')
  assert.equal(directCheckoutRestriction([direct], true, false, false), 'directPurchase.loginRequired')
  assert.equal(directCheckoutRestriction([guestDirect], true, false, false), '')
  assert.equal(directCheckoutRestriction([guestDirect], true, false, true), 'directPurchase.checkoutRestricted')
  assert.equal(directCheckoutRestriction([guestDirect], false, false, false), 'directPurchase.checkoutRestricted')
  assert.equal(directCheckoutRestriction([direct], true, true, true), 'directPurchase.checkoutRestricted')
  assert.equal(directCheckoutRestriction([direct], false, true, false), 'directPurchase.checkoutRestricted')
})

test('an existing provider-prefixed checkout draft keeps the direct restrictions', () => {
  const legacy = { ...direct, fulfillmentType: 'kafuda_gpt_direct' }
  assert.equal(directCheckoutRestriction([legacy], true, true, false), '')
  assert.equal(directCheckoutRestriction([legacy], false, true, false), 'directPurchase.checkoutRestricted')
})

test('storefront translations omit the provider name and still disclose the token transfer', () => {
  for (const [locale, provider] of [['zh-CN', '直充服务商'], ['zh-TW', '直充服務商'], ['en-US', 'recharge provider']]) {
    const source = readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8')
    assert.doesNotMatch(source, /kafuda/i, locale)
    const parsed = JSON.parse(source)
    assert.ok(parsed.directPurchase.authorization.privacy.includes(provider), locale)
    assert.ok(parsed.directPurchase.authorization.sessionHint.includes('sessionToken'), locale)
    assert.ok(parsed.directPurchase.authorization.tooLarge.length > 0, locale)
  }
})

test('shared recharge form keeps direct input formats and limits the encoded request without truncation', () => {
  const source = readFileSync(new URL('../src/components/HostedRechargePanel.vue', import.meta.url), 'utf8')
  assert.doesNotMatch(source, /:maxlength="16000"/)
  assert.match(source, /hostedRecharge\.submit\.howToTitle/)
  assert.doesNotMatch(source, /directPurchase\.authorization\.sessionHint/)
  assert.equal(validateDirectSession('  ').valid, false)
  assert.equal(validateDirectSession('plain-example').status, 'plain')
  assert.equal(validateDirectSession('{"user":{"email":"buyer@example.com"}}').email, 'buyer@example.com')
  assert.equal(validateDirectSession('{}').valid, false)
  const exact = 'x'.repeat(256 * 1024 - JSON.stringify({ session: '' }).length)
  assert.equal(validateDirectSession(exact).valid, true)
  assert.equal(validateDirectSession(exact + 'x').errorKey, 'directPurchase.authorization.tooLarge')
  assert.equal(validateDirectSession(JSON.stringify({ field: '"'.repeat(80_000) })).valid, false)
})

test('direct checkout rejects mixed lines, quantities other than one, and missing SKU IDs', () => {
  for (const items of [
    [direct, ordinary],
    [direct, direct],
    [{ ...direct, quantity: 2 }],
    [{ ...direct, quantity: 0 }],
    [{ ...direct, skuId: undefined }],
    [{ ...direct, skuId: 0 }],
    [{ ...direct, skuId: 0.5 }],
  ]) {
    assert.equal(directCheckoutRestriction(items, true, true, false), 'directPurchase.checkoutRestricted')
  }
})

test('ordinary product checkout keeps its existing modes', () => {
  assert.equal(directCheckoutRestriction([ordinary], false, false, false), '')
  assert.equal(directCheckoutRestriction([ordinary], true, true, true), '')
  assert.equal(directCheckoutRestriction([], true, true, false), '')
})

test('direct product cards calculate member pricing only for available SKUs', () => {
  const unavailable = { ...availableSku, id: 8, stock_status: 'out_of_stock', price_amount: '20.00' }
  const product = { fulfillment_type: GPT_DIRECT, price_amount: '100.00', skus: [unavailable, { ...availableSku, price_amount: '100.00' }] }
  assert.equal(resolveCardDisplayPrice(product, 3, 80), '80.00')
  assert.equal(resolveCardDisplayPrice({ ...product, skus: [unavailable] }, 3, 80), null)
})

test('Classic and Vault product browsing use shared availability labels', () => {
  for (const view of [
    'components/ProductCard.vue',
    'templates/vault/components/VaultProductCard.vue',
    'templates/vault/components/VaultProductListItem.vue',
  ]) {
    const source = readFileSync(new URL(`../src/${view}`, import.meta.url), 'utf8')
    assert.match(source, /getStockStatusLabel\(/, view)
    assert.doesNotMatch(source, /products\.stockStatus\.outOfStock/, view)
  }
})

test('direct SKU regions normalize, deduplicate, and localize region labels', () => {
  const skus = [
    { ...availableSku, id: 1, spec_values: { plan: 'Plus', country: ' us ' } },
    { ...availableSku, id: 2, spec_values: { plan: 'Pro', country: 'US' } },
    { ...availableSku, id: 3, spec_values: { plan: 'Plus', country: 'jp' } },
    { ...availableSku, id: 4, spec_values: { plan: 'Plus', country: 'GLOBAL' } },
    { ...availableSku, id: 5, spec_values: { plan: 'Plus' } },
  ]
  assert.equal(getDirectSkuRegion(skus[0]), 'US')
  assert.equal(getDirectSkuRegion(skus[4]), UNKNOWN_DIRECT_SKU_REGION)

  const zhRegions = buildDirectSkuRegions(skus, 'zh-CN', '未指定地区')
  assert.deepEqual(
    zhRegions.map((item) => item.value),
    ['US', 'JP', 'GLOBAL', UNKNOWN_DIRECT_SKU_REGION],
  )
  assert.equal(zhRegions[0]?.label, new Intl.DisplayNames(['zh-CN'], { type: 'region' }).of('US'))
  assert.equal(zhRegions[1]?.label, new Intl.DisplayNames(['zh-CN'], { type: 'region' }).of('JP'))
  assert.equal(zhRegions[2]?.label, 'GLOBAL')
  assert.equal(zhRegions[3]?.label, '未指定地区')

  assert.deepEqual(
    filterDirectSkusByRegion(skus, 'US').map((sku) => sku.id),
    [1, 2],
  )
})

test('resolveDirectSkuIdForRegion prefers the first available SKU in the selected region', () => {
  const skus = [
    { ...availableSku, id: 10, stock_status: 'out_of_stock', spec_values: { plan: 'Plus', country: 'US' } },
    { ...availableSku, id: 11, stock_status: 'in_stock', spec_values: { plan: 'Pro', country: 'US' } },
    { ...availableSku, id: 12, stock_status: 'out_of_stock', spec_values: { plan: 'Plus', country: 'JP' } },
  ]
  const normalize = (id: unknown) => Number(id) || 0
  assert.equal(resolveDirectSkuIdForRegion(skus, 'US', normalize), 11)
  assert.equal(resolveDirectSkuIdForRegion(skus, 'JP', normalize), 12)
  assert.equal(resolveDirectSkuIdForRegion(skus, 'GB', normalize), 0)
})

test('Classic, Vault, and Atelier product detail pages share the direct SKU picker with grouped plans, regions, and lowest-price badge', () => {
  for (const view of [
    'views/ProductDetail.vue',
    'templates/vault/ProductDetail.vue',
    'templates/atelier/ProductDetail.vue',
  ]) {
    const source = readFileSync(new URL(`../src/${view}`, import.meta.url), 'utf8')
    assert.match(source, /<HostedRechargeSkuPicker[\s\S]*?v-if="isDirect && directSkuSpecs\.length"/, view)
    assert.match(source, /:plans="directSkuSpecs"/, view)
    assert.match(source, /:regions="hostedRegionOptions"/, view)
    assert.match(source, /@select-plan="selectSkuSpec"/, view)
  }
  const pickerSource = readFileSync(new URL('../src/components/HostedRechargeSkuPicker.vue', import.meta.url), 'utf8')
  assert.match(pickerSource, /subscriptions/, 'picker groups subscriptions')
  assert.match(pickerSource, /credits/, 'picker groups credits')
  assert.match(pickerSource, /formatDirectCreditPlanLabel/, 'picker strips credit prefix')
  assert.match(pickerSource, /directPurchase\.lowestPriceTag/, 'picker renders lowest-price badge')
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const data = JSON.parse(readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8'))
    assert.ok(data.directPurchase.skuRegions, `${locale}: skuRegions`)
    assert.ok(data.directPurchase.unknownRegion, `${locale}: unknownRegion`)
    assert.ok(data.directPurchase.lowestPriceTag, `${locale}: lowestPriceTag`)
  }
})

test('direct SKU spec tabs separate subscriptions from credits and sort specs and regions by lowest available price', () => {
  const skus = [
    { ...availableSku, id: 10, sku_code: 'GPT-CREDIT1000-PH', price_amount: '255.00', spec_values: { plan: 'credit1000', country: 'PH', 'zh-CN': 'Codex 点数 1000' } },
    { ...availableSku, id: 11, sku_code: 'GPT-CREDIT250-PH', price_amount: '64.00', spec_values: { plan: 'credit250', country: 'PH', 'zh-CN': 'Codex 点数 250' } },
    { ...availableSku, id: 12, sku_code: 'GPT-CREDIT500-PH', price_amount: '128.00', spec_values: { plan: 'credit500', country: 'PH', 'zh-CN': 'Codex 点数 500' } },
    { ...availableSku, id: 4, sku_code: 'GPT-PRO-20X-PH', price_amount: '800.00', spec_values: { plan: 'pro_20x', country: 'PH', 'zh-CN': 'Pro 20x' } },
    { ...availableSku, id: 5, sku_code: 'GPT-PRO-20X-US', price_amount: '750.00', spec_values: { plan: 'pro_20x', country: 'US', 'zh-CN': 'Pro 20x' } },
    { ...availableSku, id: 1, sku_code: 'GPT-PLUS-US', price_amount: '140.00', spec_values: { plan: 'plus', country: 'US', 'zh-CN': 'Plus' } },
    { ...availableSku, id: 2, sku_code: 'GPT-PLUS-NG', stock_status: 'out_of_stock', price_amount: '40.00', spec_values: { plan: 'plus', country: 'NG', 'zh-CN': 'Plus' } },
    { ...availableSku, id: 3, sku_code: 'GPT-PLUS-PH', price_amount: '100.00', spec_values: { plan: 'plus', country: 'PH', 'zh-CN': 'Plus' } },
    { ...availableSku, id: 6, sku_code: 'GPT-PLUS-HALF-PH', price_amount: '55.00', spec_values: { plan: 'plus_half', country: 'PH', 'zh-CN': 'Plus 半价' } },
    { ...availableSku, id: 7, sku_code: 'GPT-GO-EG', price_amount: '26.00', spec_values: { plan: 'go', country: 'EG', 'zh-CN': 'Go' } },
    { ...availableSku, id: 8, sku_code: 'GPT-TEAM-US', stock_status: 'out_of_stock', price_amount: '10.00', spec_values: { plan: 'team', country: 'US', 'zh-CN': 'Team' } },
  ]
  const getSpecName = (sku: (typeof skus)[number]) => resolveLocalizedSpecName(sku.spec_values, 'zh-CN')
  const normalize = (id: unknown) => Number(id) || 0

  assert.deepEqual(buildDirectSkuSpecs(skus, getSpecName), [
    { value: 'Go', label: 'Go', group: 'subscriptions' },
    { value: 'Plus 半价', label: 'Plus 半价', group: 'subscriptions' },
    { value: 'Plus', label: 'Plus', group: 'subscriptions' },
    { value: 'Pro 20x', label: 'Pro 20x', group: 'subscriptions' },
    { value: 'Team', label: 'Team', group: 'subscriptions' },
    { value: 'Codex 点数 250', label: 'Codex 点数 250', group: 'credits' },
    { value: 'Codex 点数 500', label: 'Codex 点数 500', group: 'credits' },
    { value: 'Codex 点数 1000', label: 'Codex 点数 1000', group: 'credits' },
  ])
  assert.deepEqual(
    sortDirectSkusByPrice(filterDirectSkusBySpec(skus, 'Plus', getSpecName)).map((sku) => sku.id),
    [3, 1, 2],
  )
  assert.equal(resolveDirectSkuIdForSpec(skus, 'Plus', { getSpecName, normalizeId: normalize }), 3)
  assert.equal(resolveDirectSkuIdForSpec(skus, 'Pro 20x', { getSpecName, normalizeId: normalize }), 5)
  assert.equal(resolveDirectSkuIdForSpec(skus, 'Unknown', { getSpecName, normalizeId: normalize }), 0)
  assert.equal(formatDirectSkuRegionLabel('US', 'zh-CN', '未指定地区'), new Intl.DisplayNames(['zh-CN'], { type: 'region' }).of('US'))
  assert.equal(formatDirectSkuRegionLabel(UNKNOWN_DIRECT_SKU_REGION, 'zh-CN', '未指定地区'), '未指定地区')
})

test('direct credit SKU detection and label formatting handle Kafuda and Quefa naming', () => {
  assert.equal(isDirectCreditSku({ spec_values: { plan: 'credit250', country: 'PH' } }), true)
  assert.equal(isDirectCreditSku({ spec_values: { plan: 'credit25000', country: 'PH' } }), true)
  assert.equal(isDirectCreditSku({ spec_values: { plan: 'codex_500', country: 'PH' } }), true)
  assert.equal(isDirectCreditSku({ spec_values: { plan: 'plus', country: 'PH' } }), false)
  assert.equal(isDirectCreditSku({ spec_values: { plan: 'plus_half', country: 'PH' } }), false)
  assert.equal(isDirectCreditSku({ spec_values: { plan: 'pro_20x', country: 'PH' } }), false)
  assert.equal(isDirectCreditSku({ sku_code: 'GPT-CREDIT500-PH' }), true)
  assert.equal(isDirectCreditSku({ sku_code: 'p20_credits_150_ph', spec_values: { country: 'PH' } }), true)
  assert.equal(isDirectCreditSku({ sku_code: 'p20_credits_250_cl', spec_values: { country: 'CL' } }), true)
  assert.equal(isDirectCreditSku({ sku_code: 'local-sku', spec_values: { product_code: 'p20_credits_500_ph', country: 'PH' } }), true)
  assert.equal(isDirectCreditSku({}, 'Codex 点数 250'), true)
  assert.equal(isDirectCreditPlanOption({ value: 'p20_credits_150', label: '150' }), true)
  assert.equal(isDirectCreditPlanOption({ value: 'plus_1m', label: 'Plus 1个月' }), false)

  assert.equal(formatDirectCreditPlanLabel('Codex 点数 250'), '250')
  assert.equal(formatDirectCreditPlanLabel('Codex 點數 500'), '500')
  assert.equal(formatDirectCreditPlanLabel('Codex Credits 1000'), '1000')
  assert.equal(formatDirectCreditPlanLabel('Codex 250'), '250')
  assert.equal(formatDirectCreditPlanLabel('credit2500'), '2500')
  assert.equal(formatDirectCreditPlanLabel('250 点'), '250 点')
  assert.equal(formatDirectCreditPlanLabel('Codex 点数'), 'Codex 点数')
})

test('localized SKU spec names are extracted verbatim even when mixed with direct metadata', () => {
  const spec = { plan: 'plus', country: 'PH', 'zh-CN': 'Plus 月付', 'zh-TW': 'Plus 月付(繁)', 'en-US': 'Plus Monthly' }
  assert.equal(resolveLocalizedSpecName(spec, 'zh-CN'), 'Plus 月付')
  assert.equal(resolveLocalizedSpecName(spec, 'zh-TW'), 'Plus 月付(繁)')
  assert.equal(resolveLocalizedSpecName(spec, 'en-US'), 'Plus Monthly')
  assert.equal(formatSkuSpecValues(spec, 'zh-CN'), 'Plus 月付')
  assert.equal(buildSkuDisplayText({ specValues: spec, locale: 'en-US' }), 'Plus Monthly')
  assert.equal(resolveLocalizedSpecName({ plan: 'plus', country: 'PH', 'zh-TW': '僅繁體' }, 'zh-CN'), '僅繁體')
})

test('findLowestPriceDirectSkuIds flags strictly lowest purchasable SKUs across regions per spec name', () => {
  const skus = [
    // Plus: PH (100) and JP (100) tie for lowest against US (140); NG (80) is unavailable and ignored
    { ...availableSku, id: 1, price_amount: '100.00', spec_values: { plan: 'plus', country: 'PH', 'zh-CN': 'Plus' } },
    { ...availableSku, id: 2, price_amount: '140.00', spec_values: { plan: 'plus', country: 'US', 'zh-CN': 'Plus' } },
    { ...availableSku, id: 3, price_amount: '100.00', spec_values: { plan: 'plus', country: 'JP', 'zh-CN': 'Plus' } },
    { ...availableSku, id: 4, stock_status: 'out_of_stock', price_amount: '80.00', spec_values: { plan: 'plus', country: 'NG', 'zh-CN': 'Plus' } },
    // Pro: US (750) is strictly lower than PH (800)
    { ...availableSku, id: 5, price_amount: '800.00', spec_values: { plan: 'pro', country: 'PH', 'zh-CN': 'Pro' } },
    { ...availableSku, id: 6, price_amount: '750.00', spec_values: { plan: 'pro', country: 'US', 'zh-CN': 'Pro' } },
    // Equal across regions: no badge
    { ...availableSku, id: 7, price_amount: '50.00', spec_values: { plan: 'go', country: 'PH', 'zh-CN': 'Go' } },
    { ...availableSku, id: 8, price_amount: '50.00', spec_values: { plan: 'go', country: 'US', 'zh-CN': 'Go' } },
    // Only one region: no cross-region comparison
    { ...availableSku, id: 9, price_amount: '30.00', spec_values: { plan: 'mini', country: 'PH', 'zh-CN': 'Mini' } },
  ]
  const lowest = findLowestPriceDirectSkuIds(skus, {
    getSpecName: (sku) => resolveLocalizedSpecName(sku.spec_values, 'zh-CN'),
    normalizeId: (id) => Number(id) || 0,
  })
  assert.deepEqual([...lowest].sort((a, b) => a - b), [1, 3, 6])
})
