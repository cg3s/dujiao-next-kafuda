import { createApp, nextTick } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import { avanfinityMessages } from '@/i18n/avanfinity'
import AvanfinityDirectConfig from './components/AvanfinityDirectConfig.vue'

const adminAPI = vi.hoisted(() => ({
  getAvanfinityDirectConfig: vi.fn(),
  updateAvanfinityDirectConfig: vi.fn(),
  testAvanfinityDirectConfig: vi.fn(),
  getAvanfinityDirectCatalog: vi.fn(),
  syncAvanfinityDirectCatalog: vi.fn(),
}))

const hasPermission = vi.hoisted(() => vi.fn((_permission: string) => true))
vi.mock('@/api/admin', () => ({ adminAPI }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn(), notifyError: vi.fn() }))

const flush = async () => {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}

let host: HTMLElement
let teardown: (() => void) | undefined

const findButton = (text: string) =>
  Array.from(host.querySelectorAll('button')).find(b => b.textContent?.trim() === text)

async function mountConfig() {
  host = document.createElement('div')
  document.body.appendChild(host)
  const app = createApp(AvanfinityDirectConfig)
  app.use(i18n).mount(host)
  teardown = () => {
    app.unmount()
    host.remove()
  }
  await flush()
}

const configFixture = (overrides: Record<string, unknown> = {}) => ({
  data: {
    data: {
      api_base_url: 'https://www.avanfinity.com',
      has_credentials: true,
      app_id_suffix: 'a1b2c3',
      key_ready: true,
      product_code: 'AV_CARD_01',
      payment_fee_rate_bps: 0,
      max_cost_cents: 5000,
      sales_enabled: false,
      catalog_ttl_seconds: 3600,
      catalog_refresh_interval_seconds: 0,
      poll_interval_seconds: 10,
      poll_review_after_seconds: 86400,
      config_source: 'database',
      version: 2,
      configured: true,
      gateway_config_invalid: false,
      worker_ready: true,
      sales_block_reason: 'sales_disabled',
      catalog_stale: false,
      catalog_enabled: true,
      catalog_options_count: 1,
      cards: [
        {
          product_code: 'AV_CARD_01',
          name: 'Avanfinity Primary',
          open_fee: '1.50',
          recharge_rate: '0.02',
          min_amount: '5.00',
          max_amount: '500.00',
          restricted: false,
        },
        {
          product_code: 'AV_CARD_02',
          name: 'Avanfinity Secondary',
          open_fee: '1.00',
          recharge_rate: '0.015',
          min_amount: '5.00',
          max_amount: '500.00',
          restricted: false,
        },
      ],
      ...overrides,
    },
  },
})

const catalogFixture = (cost = 185.5) => ({
  data: {
    data: {
      enabled: true,
      stale: false,
      configured: true,
      options: [
        {
          sku_code: 'AV-PLUS-US',
          plan: 'plus',
          country: 'US',
          label: 'Plus',
          currency: 'USD',
          estimated_local_minor: 2000,
          estimated_cost_cny: cost,
          available: true,
          catalog_revision: 1,
        },
      ],
    },
  },
})

describe('AvanfinityDirectConfig', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    hasPermission.mockReturnValue(true)
    adminAPI.getAvanfinityDirectConfig.mockResolvedValue(configFixture())
    adminAPI.getAvanfinityDirectCatalog.mockResolvedValue(catalogFixture())
    adminAPI.updateAvanfinityDirectConfig.mockImplementation(async (payload: Record<string, unknown>) =>
      configFixture({ product_code: payload.product_code, sales_enabled: payload.sales_enabled, open_fee_shares: payload.open_fee_shares, version: 3 }),
    )
    adminAPI.syncAvanfinityDirectCatalog.mockResolvedValue(catalogFixture(192))
  })

  afterEach(() => {
    teardown?.()
    teardown = undefined
  })

  it('loads config and catalog, selects a card, omits blank credentials on save, and syncs catalog', async () => {
    await mountConfig()
    expect(host.textContent).toContain(i18n.global.t('avanfinity.direct.salesBlockReasons.sales_disabled'))
    expect(host.textContent).toContain('AV-PLUS-US')

    // Pick the second card from the cards table.
    findButton(i18n.global.t('avanfinity.direct.actions.useCard'))!.click()
    await nextTick()

    // Save without typing app_id / app_secret -> credentials must be omitted.
    findButton(i18n.global.t('avanfinity.direct.actions.save'))!.click()
    await flush()

    expect(adminAPI.updateAvanfinityDirectConfig).toHaveBeenCalledTimes(1)
    const payload = adminAPI.updateAvanfinityDirectConfig.mock.calls[0]?.[0] as Record<string, unknown>
    expect(payload.product_code).toBe('AV_CARD_02')
    expect(payload.open_fee_shares).toBe(3)
    expect(payload).not.toHaveProperty('payment_fee_rate_bps')
    expect(payload).not.toHaveProperty('app_id')
    expect(payload).not.toHaveProperty('app_secret')

    // Sync catalog updates snapshot rows.
    findButton(i18n.global.t('avanfinity.direct.actions.syncCatalog'))!.click()
    await flush()
    expect(adminAPI.syncAvanfinityDirectCatalog).toHaveBeenCalledTimes(1)
    expect(host.textContent).toContain('192.00')
  })

  it('keeps the actual snapshot payment fee and total after saving zero and prevents concurrent writes', async () => {
    adminAPI.getAvanfinityDirectConfig.mockResolvedValue(configFixture({ payment_fee_rate_bps: 100 }))
    const original = catalogFixture(187.36)
    Object.assign(original.data.data.options[0]!, { cost_breakdown: { payment_fee_rate_bps: 100, payment_fee_cny: '1.86' } })
    adminAPI.getAvanfinityDirectCatalog.mockResolvedValue(original)
    let finish!: (response: ReturnType<typeof configFixture>) => void
    adminAPI.updateAvanfinityDirectConfig.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    await mountConfig()
    const input = host.querySelector<HTMLInputElement>('#catalog-payment-fee')!
    const snapshot = host.querySelector('section[aria-labelledby="kafuda-catalog-title"]')!
    const save = findButton(i18n.global.t('kafuda.config.catalog.saveFee'))!
    expect(input.value).toBe('1.00')
    expect(snapshot.textContent).toContain('187.36 CNY')
    expect(snapshot.textContent).toContain('1.86')
    input.value = '0'
    input.dispatchEvent(new Event('input'))
    await flush()
    save.click()
    await flush()
    expect(adminAPI.updateAvanfinityDirectConfig).toHaveBeenCalledExactlyOnceWith({ payment_fee_rate_bps: 0 })
    expect(findButton(i18n.global.t('avanfinity.direct.actions.saving'))?.disabled).toBe(true)
    expect(findButton(i18n.global.t('avanfinity.direct.actions.syncCatalog'))?.disabled).toBe(true)
    expect(snapshot.textContent).toContain('187.36 CNY')
    finish(configFixture({ payment_fee_rate_bps: 0 }))
    await flush()
    expect(snapshot.querySelectorAll('thead th')).toHaveLength(11)
    expect(snapshot.textContent).toContain('187.36 CNY')
    expect(snapshot.textContent).toContain(i18n.global.t('kafuda.config.catalog.paymentFee', { rate: 1 }))
    expect(input.value).toBe('0.00')
    expect(adminAPI.syncAvanfinityDirectCatalog).not.toHaveBeenCalled()
  })

  it('shows the original total and warns when the rate cannot be loaded', async () => {
    adminAPI.getAvanfinityDirectConfig.mockResolvedValue(configFixture({ config_source: 'error', payment_fee_rate_bps: 0 }))
    await mountConfig()
    expect(host.querySelector('#catalog-payment-fee')).toBeNull()
    expect(host.textContent).toContain(i18n.global.t('kafuda.config.catalog.feeRateUnavailable'))
    expect(host.textContent).toContain('185.50 CNY')
  })

  it('saves the share count without relabeling the snapshot until catalog sync', async () => {
    const snapshot = (count: number, amount: string) => {
      const option = catalogFixture().data.data.options[0]!
      return { data: { data: { enabled: true, stale: false, options: [
        { ...option, cost_breakdown: { open_fee_cny: amount, open_fee_shares: count } },
        { ...option, sku_code: 'AV-CREDITS-US', plan: 'credits_250', cost_breakdown: { open_fee_cny: '7.20', open_fee_shares: 1 } },
      ] } } }
    }
    adminAPI.getAvanfinityDirectCatalog.mockResolvedValue(snapshot(3, '2.40'))
    adminAPI.syncAvanfinityDirectCatalog.mockResolvedValue(snapshot(2, '3.60'))
    await mountConfig()
    const choices = host.querySelectorAll<HTMLButtonElement>('#avanfinity-open-fee-shares [role="radio"]')
    expect(choices).toHaveLength(3)
    expect(choices[2]!.getAttribute('aria-checked')).toBe('true')
    choices[1]!.click()
    await flush()
    findButton(i18n.global.t('avanfinity.direct.actions.save'))!.click()
    await flush()
    expect(adminAPI.updateAvanfinityDirectConfig).toHaveBeenCalledWith(expect.objectContaining({ open_fee_shares: 2 }))
    expect(choices[1]!.getAttribute('aria-checked')).toBe('true')
    expect(adminAPI.syncAvanfinityDirectCatalog).not.toHaveBeenCalled()
    const fees = () => [...host.querySelectorAll('section[aria-labelledby="kafuda-catalog-title"] tbody td:nth-child(7)')]
      .map(cell => cell.textContent?.trim())
    const share = (count: number) => i18n.global.t('kafuda.config.catalog.sharedOpenFee', { count })
    const full = i18n.global.t('kafuda.config.catalog.fullOpenFee')
    expect(fees()).toEqual([`2.40 ${share(3)}`, `7.20 ${full}`])
    adminAPI.getAvanfinityDirectConfig.mockResolvedValue(configFixture({ open_fee_shares: 2 }))
    findButton(i18n.global.t('avanfinity.direct.actions.syncCatalog'))!.click()
    await flush()
    expect(fees()).toEqual([`3.60 ${share(2)}`, `7.20 ${full}`])
  })

  it('respects a saved full fee and read-only access', async () => {
    hasPermission.mockImplementation(permission => permission !== 'PUT:/admin/avanfinity/direct/config')
    adminAPI.getAvanfinityDirectConfig.mockResolvedValue(configFixture({ open_fee_shares: 1, payment_fee_rate_bps: 100 }))
    await mountConfig()
    expect(host.querySelector<HTMLInputElement>('#catalog-payment-fee')!.disabled).toBe(true)
    expect(host.textContent).toContain('185.50 CNY')
    const choices = host.querySelectorAll<HTMLButtonElement>('#avanfinity-open-fee-shares [role="radio"]')
    expect(choices[0]!.getAttribute('aria-checked')).toBe('true')
    expect([...choices].every(choice => choice.disabled)).toBe(true)
  })

  it('shows the exact USD conversion, rounded CNY components and the independent snapshot total', async () => {
    const synced = '2026-12-17T07:23:00Z'
    const updated = '2026-12-16T23:20:00Z'
    const option = catalogFixture().data.data.options[0]!
    const cost = {
      base_cny: '140.72', service_fee_cny: '0.00', open_fee_cny: '2.14', funding_fee_cny: '1.06',
      funding_amount_usd: '22.55', funding_fee_rate_bps: 125.7,
      fx_amount: '19.54416048', fx_currency: 'USD', fx_rate: 7.20000012,
      fx_source: 'ExchangeRate-API', fx_updated_at: updated,
    }
    adminAPI.getAvanfinityDirectCatalog.mockResolvedValue({ data: { data: {
      enabled: true, stale: false, synced_at: synced, options: [
        { ...option, sku_code: 'AV-PLUS-PH', country: 'PH', currency: 'PHP', estimated_local_minor: 98214, estimated_cost_cny: 143.93, cost_breakdown: cost },
        { ...option, estimated_local_minor: 1954, estimated_cost_cny: 143.93, cost_breakdown: cost },
        { ...option, sku_code: 'AV-PLUS-CA', country: 'CA', currency: 'CAD', estimated_local_minor: null, estimated_cost_cny: null },
      ],
    } } })
    await mountConfig()
    const snapshot = host.querySelector('section[aria-labelledby="kafuda-catalog-title"]')!
    expect(snapshot.textContent).toContain(new Date(synced).toLocaleString())
    expect(snapshot.textContent).toContain(new Date(updated).toLocaleString())
    expect(snapshot.textContent).toContain('ExchangeRate-API')
    expect(snapshot.textContent?.match(/1 USD = 7\.2000001 CNY/g)).toHaveLength(1)
    expect(snapshot.querySelector('[title="1 USD = 7.20000012 CNY"]')).not.toBeNull()
    expect(snapshot.textContent).not.toContain('1 PHP =')
    expect(snapshot.textContent).toContain(i18n.global.t('kafuda.config.catalog.legacyCost'))
    const rows = snapshot.querySelectorAll('tbody tr')
    expect(rows[0]!.textContent).toContain('982.14 PHP')
    expect(rows[0]!.textContent).toContain('19.54416048 USD')
    expect(rows[1]!.textContent).toContain('19.54 USD')
    expect(rows[1]!.textContent).toContain('19.54416048 USD')
    const cells = (index: number) => [...rows[index]!.querySelectorAll('td')].map(cell => cell.textContent?.trim())
    expect(cells(0).slice(4, 9)).toEqual(['140.72', '0.00', `2.14 ${i18n.global.t('kafuda.config.catalog.fullOpenFee')}`, '1.06 22.55 USD × 1.257%', '143.93 CNY'])
    expect(cells(2).slice(3, 9)).toEqual(['—', '—', '—', '—', '—', '—'])
  })

  it('keeps all avanfinity.direct locale keys aligned across zh-CN, zh-TW, and en-US', () => {
    const base = avanfinityMessages['zh-CN'].direct
    const collectKeys = (obj: Record<string, unknown>, prefix = ''): string[] =>
      Object.entries(obj).flatMap(([k, v]) =>
        v && typeof v === 'object' ? collectKeys(v as Record<string, unknown>, `${prefix}${k}.`) : [`${prefix}${k}`],
      ).sort()
    const expected = collectKeys(base as unknown as Record<string, unknown>)
    for (const locale of Object.values(avanfinityMessages)) {
      expect(locale.type).toBeTruthy()
      expect(collectKeys(locale.direct as unknown as Record<string, unknown>)).toEqual(expected)
    }
  })
})
