import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import test from 'node:test'
import { buildAuroraThemeVars, isSafeAuroraHref, resolveAuroraLocalized } from '../src/templates/aurora/utils/auroraConfig.ts'
import {
  buildAuroraBentoCategories,
  buildAuroraPricingMatrixTabs,
  buildSelectionMatrix,
  getInlineSkuPreviews,
  getProductStartingPrice,
} from '../src/templates/aurora/utils/pricingMatrix.ts'
import { parseProductHighlights } from '../src/templates/aurora/utils/productHighlights.ts'

test('aurora pricing matrix groups regions, splits subscription vs credits, and highlights lowest available price', () => {
  const products = [
    {
      id: 1,
      slug: 'gpt-direct',
      category_id: 10,
      category: { id: 10, slug: 'gpt', name: { 'zh-CN': 'GPT' } },
      fulfillment_type: 'gpt_direct',
      title: { 'zh-CN': 'GPT Direct' },
      skus: [
        { id: 101, sku_code: 'plus-us', price_amount: '150.00', is_active: true, stock_status: 'in_stock', spec_values: { plan: 'plus', country: 'US' } },
        { id: 102, sku_code: 'plus-ph', price_amount: '128.00', is_active: true, stock_status: 'in_stock', spec_values: { plan: 'plus', country: 'PH' } },
        { id: 103, sku_code: 'plus-cl', price_amount: '110.00', is_active: true, stock_status: 'out_of_stock', spec_values: { plan: 'plus', country: 'CL' } },
        { id: 104, sku_code: 'codex-500-us', price_amount: '88.00', is_active: true, stock_status: 'in_stock', spec_values: { plan: 'codex_500', country: 'US', kind: 'credit' } },
        { id: 105, sku_code: 'codex-500-ph', price_amount: '79.00', is_active: true, stock_status: 'in_stock', spec_values: { plan: 'codex_500', country: 'PH', kind: 'credit' } },
      ],
    },
  ]
  const categories = [{ id: 10, slug: 'gpt', name: { 'zh-CN': 'GPT' } }]
  const tabs = buildAuroraPricingMatrixTabs(products, categories, 'zh-CN', [
    { key: 'oai', label: { 'zh-CN': 'OAI 套餐' }, category_slug: 'gpt', regions: ['US', 'PH', 'CL'], collapsible_credit_group: true },
  ], 'Popular')

  assert.equal(tabs.length, 1)
  const tab = tabs[0]!
  assert.deepEqual(tab.regions.map((r) => r.code), ['US', 'PH', 'CL'])
  assert.equal(tab.subscriptionRows.length, 1)
  assert.equal(tab.creditRows.length, 1)

  const plusRow = tab.subscriptionRows[0]!
  // CL is cheaper (110) but out_of_stock, so PH (128, in_stock) must be marked lowest!
  assert.equal(plusRow.cells.PH?.isLowest, true)
  assert.equal(plusRow.cells.US?.isLowest, false)
  assert.equal(plusRow.cells.CL?.isLowest, false)

  const creditRow = tab.creditRows[0]!
  assert.equal(creditRow.cells.PH?.isLowest, true)
  assert.equal(creditRow.cells.US?.isLowest, false)
})

test('aurora direct grid uses checkout plan keys, live prices and the selected delivery channel', () => {
  const sku = (id: number, country: string, plan: string, amount: number, available = true) => ({
    id, is_active: true, stock_status: available ? 'in_stock' : 'out_of_stock', price_amount: '450',
    spec_values: { country, plan }, amount,
  })
  const item = { slug: 'direct', fulfillment_type: 'hosted_recharge', skus: [
    sku(11, 'US', 'plus_1m', 7500), sku(12, 'US', 'plus_1m', 8400),
    sku(13, 'CL', 'plus_1m', 8100), sku(14, 'PH', 'plus_1m', 4000, false),
    sku(15, 'MY', 'plus_1m', 9500), sku(16, 'GB', 'plus_1m', 9900),
    sku(17, 'US', 'codex_500', 5000), sku(18, 'PH', 'pro_1m', 6000, false),
  ] }
  const selection = {
    plans: [{ value: 'pro_1m', label: '专业版' }, { value: 'plus_1m', label: '个人版' },
      { value: 'codex_500', label: '点数包' }],
    planKey: (s: typeof item.skus[number]) => s.spec_values.plan,
    priceCents: (s: typeof item.skus[number]) => s.amount,
    selectedId: 12,
  }
  const matrix = buildSelectionMatrix(item, 'zh-CN', selection, ['GB', 'US', 'US'])!
  assert.deepEqual(matrix.regions.map(r => r.code), ['GB', 'US', 'CL', 'PH', 'MY'])
  assert.deepEqual(matrix.subscriptionRows.map(r => r.label), ['专业版', '个人版'])
  assert.equal(matrix.creditRows[0]?.key, 'codex_500')
  const cells = matrix.subscriptionRows[1]!.cells
  assert.equal(cells.US?.skuId, 12)
  assert.equal(cells.US?.price, 84)
  assert.equal(cells.CL?.isLowest, true)
  assert.equal(cells.PH?.available, false)
  assert.equal(matrix.subscriptionRows[0]?.cells.PH?.isLowest, false)
  const switched = buildSelectionMatrix(item, 'en-US', { ...selection, selectedId: 13 })!
  assert.equal(switched.subscriptionRows[1]!.cells.US?.skuId, 11)
  assert.equal(switched.subscriptionRows[1]!.cells.US?.isLowest, true)
  const disabled = buildSelectionMatrix({ ...item, is_sold_out: true }, 'zh-TW', selection)!
  assert.equal(disabled.creditRows[0]!.cells.US?.available, false)
  assert.equal(disabled.creditRows[0]!.cells.US?.isLowest, false)
})

test('aurora inline SKU preview sorts ascending, caps at 4, and reports remaining count', () => {
  const product = {
    fulfillment_type: 'auto',
    price_amount: '50.00',
    skus: [
      { id: 1, sku_code: 'S1', price_amount: '99.00', is_active: true, spec_values: { 'zh-CN': 'A' } },
      { id: 2, sku_code: 'S2', price_amount: '39.00', is_active: true, spec_values: { 'zh-CN': 'B' } },
      { id: 3, sku_code: 'S3', price_amount: '59.00', is_active: true, spec_values: { 'zh-CN': 'C' } },
      { id: 4, sku_code: 'S4', price_amount: '79.00', is_active: true, spec_values: { 'zh-CN': 'D' } },
      { id: 5, sku_code: 'S5', price_amount: '129.00', is_active: true, spec_values: { 'zh-CN': 'E' } },
    ],
  }
  const preview = getInlineSkuPreviews(product, 'zh-CN', 'Spec', 4)
  assert.equal(preview.isMultiSku, true)
  assert.deepEqual(preview.items.map((item) => item.price), [39, 59, 79, 99])
  assert.equal(preview.remaining, 1)
  assert.equal(getProductStartingPrice(product), 39)
})

test('aurora bento categories aggregate product counts, min prices, and tags', () => {
  const categories = [
    { id: 1, slug: 'gpt', name: { 'zh-CN': 'GPT' }, icon: '' },
    { id: 2, slug: 'empty', name: { 'zh-CN': 'Empty' }, icon: '' },
  ]
  const products = [
    { id: 11, category_id: 1, price_amount: '120', tags: ['gpt', 'plus'], skus: [] },
    { id: 12, category_id: 1, price_amount: '45', tags: ['go'], skus: [] },
  ]
  const cards = buildAuroraBentoCategories(products, categories, 'zh-CN')
  assert.equal(cards.length, 1)
  assert.equal(cards[0]!.productCount, 2)
  assert.equal(cards[0]!.minPrice, 45)
  assert.deepEqual(cards[0]!.tags, ['gpt', 'plus', 'go'])
})

test('aurora config href validator rejects javascript and protocol-relative URLs', () => {
  assert.equal(isSafeAuroraHref('/products'), true)
  assert.equal(isSafeAuroraHref('https://example.com/guide'), true)
  assert.equal(isSafeAuroraHref('javascript:alert(1)'), false)
  assert.equal(isSafeAuroraHref('//evil.example/x'), false)
  assert.equal(resolveAuroraLocalized({ 'zh-CN': '中文', 'en-US': 'English' }, 'en-US'), 'English')
})

test('buildAuroraThemeVars resolves presets, custom hex colors, dark-mode lift, and rejects invalid hex', () => {
  assert.deepEqual(buildAuroraThemeVars(undefined, false), {})
  assert.deepEqual(buildAuroraThemeVars({ preset: 'custom', primary: 'not-a-hex' }, false), {})

  const emeraldLight = buildAuroraThemeVars({ preset: 'emerald' }, false)
  assert.equal(emeraldLight['--au-brand'], '#10a37f')
  assert.equal(emeraldLight['--au-btn-from'], '#10a37f')
  assert.equal(emeraldLight['--au-btn-to'], '#059669')
  assert.equal(emeraldLight['--ui-accent'], '#10a37f')

  const slateDark = buildAuroraThemeVars({ preset: 'slate' }, true)
  assert.equal(slateDark['--au-btn-from'], '#18181b')
  assert.notEqual(slateDark['--au-brand'], '#18181b')

  const custom = buildAuroraThemeVars({ preset: 'custom', primary: '#2563EB', secondary: '#0EA5E9' }, false)
  assert.equal(custom['--au-brand'], '#2563eb')
  assert.equal(custom['--au-brand-2'], '#0ea5e9')
})

test('aurora template is registered and all 3 storefront locales define white-labeled aurora keys', () => {
  const registry = readFileSync(new URL('../src/templates/registry.ts', import.meta.url), 'utf8')
  assert.match(registry, /'aurora'/)
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const source = readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8')
    const json = JSON.parse(source)
    assert.ok(json.aurora?.hero?.defaultTitle, `${locale} missing aurora.hero.defaultTitle`)
    assert.ok(json.aurora?.matrix?.lowest, `${locale} missing aurora.matrix.lowest`)
    assert.ok(json.aurora?.support?.button, `${locale} missing aurora.support.button`)
    assert.ok(json.aurora?.soul?.titleHighlight, `${locale} missing aurora.soul.titleHighlight`)
    assert.ok(json.aurora?.soul?.pillars?.zeroPassword?.title, `${locale} missing aurora.soul.pillars.zeroPassword.title`)
    assert.ok(json.tutorial?.stepsTitle, `${locale} missing tutorial.stepsTitle`)
    assert.ok(json.invoice?.calculator?.title, `${locale} missing invoice.calculator.title`)
    assert.ok(json.smsVerify?.step1Title, `${locale} missing smsVerify.step1Title`)
    assert.doesNotMatch(source, /kafuda|quefa|tibo\.ink|sms-activate/i, `${locale} must stay white-labeled`)
  }
})

test('all static and ternary i18n keys used across storefront exist in zh-CN, zh-TW, and en-US', () => {
  const flatten = (obj: Record<string, unknown>, prefix = '', out = new Set<string>()) => {
    for (const [k, v] of Object.entries(obj)) {
      const key = prefix ? `${prefix}.${k}` : k
      if (v && typeof v === 'object' && !Array.isArray(v)) {
        flatten(v as Record<string, unknown>, key, out)
      } else {
        out.add(key)
      }
    }
    return out
  }

  const localeMaps = (['zh-CN', 'zh-TW', 'en-US'] as const).map((locale) => [
    locale,
    flatten(JSON.parse(readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8'))),
  ] as const)

  const srcRoot = fileURLToPath(new URL('../src', import.meta.url))
  const walk = (dir: string, acc: string[] = []) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name)
      if (entry.isDirectory()) walk(full, acc)
      else if (/\.(vue|ts)$/.test(entry.name) && !entry.name.endsWith('.test.ts')) acc.push(full)
    }
    return acc
  }

  const missing: string[] = []
  const callRe = /(?<![A-Za-z0-9_])(?:\$t|t|i18n\.global\.t)\(\s*['"]([A-Za-z0-9_]+\.[A-Za-z0-9_.-]+)['"]/g
  for (const file of walk(srcRoot)) {
    const content = readFileSync(file, 'utf8')
    for (const match of content.matchAll(callRe)) {
      const key = match[1]!
      if (key.endsWith('.')) continue
      for (const [locale, set] of localeMaps) {
        if (!set.has(key)) {
          missing.push(`${locale}: ${key} (${path.relative(srcRoot, file)})`)
        }
      }
    }
  }
  assert.deepEqual(missing, [], `Missing storefront i18n keys:\n${missing.join('\n')}`)
})

test('parseProductHighlights splits lead summary and feature checklist lines cleanly', () => {
  const raw = `写东西、做研究、写代码，含 Dots 个人智能体，大多数人选这个。

Codex 和深度研究
- 项目和自定义 GPT
• ChatGPT Work 和生图
✓ 可随时加购 Codex 点数
5. Dots 个人智能体
Extra line 6
Extra line 7`

  const parsed = parseProductHighlights(raw, 6)
  assert.equal(parsed.summary, '写东西、做研究、写代码，含 Dots 个人智能体，大多数人选这个。')
  assert.deepEqual(parsed.features, [
    'Codex 和深度研究',
    '项目和自定义 GPT',
    'ChatGPT Work 和生图',
    '可随时加购 Codex 点数',
    'Dots 个人智能体',
    'Extra line 6',
  ])

  const single = parseProductHighlights('免密码原号极速直充')
  assert.equal(single.summary, '免密码原号极速直充')
  assert.deepEqual(single.features, [])

  const bulletOnly = parseProductHighlights('- 自动交付\n- 失败退款')
  assert.equal(bulletOnly.summary, '')
  assert.deepEqual(bulletOnly.features, ['自动交付', '失败退款'])

  assert.deepEqual(parseProductHighlights('   '), { summary: '', features: [] })
})
