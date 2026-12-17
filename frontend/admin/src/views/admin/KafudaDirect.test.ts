import { createApp, nextTick } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({
  getKafudaConfig: vi.fn(),
  updateKafudaConfig: vi.fn(),
  testKafudaConfig: vi.fn(),
  getKafudaCatalog: vi.fn(),
  syncKafudaCatalog: vi.fn(),
}))

const notify = vi.hoisted(() => ({
  notifySuccess: vi.fn(),
  notifyError: vi.fn(),
}))

const auth = vi.hoisted(() => ({
  hasPermission: vi.fn<(permission: string) => boolean>(() => true),
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  const { ref } = await import('vue')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: { time?: string; currency?: string }) => params?.time || key + (params?.currency ?? ''),
      te: () => true,
      locale: ref('en-US'),
    }),
  }
})

vi.mock('@/api/admin', () => ({
  adminAPI: api,
}))

vi.mock('@/utils/notify', () => notify)

vi.mock('@/stores/auth', () => ({
  useAdminAuthStore: () => auth,
}))

import KafudaDirect from './KafudaDirect.vue'

const flush = async () => {
  await Promise.resolve()
  await nextTick()
  await Promise.resolve()
  await nextTick()
}

describe('KafudaDirect', () => {
  let host: HTMLDivElement
  let unmount: (() => void) | null = null

  beforeEach(() => {
    vi.clearAllMocks()
    auth.hasPermission.mockReturnValue(true)
    api.getKafudaCatalog.mockResolvedValue({ data: { data: { options: [], stale: true } } })
    host = document.createElement('div')
    document.body.appendChild(host)
  })

  afterEach(() => {
    unmount?.()
    unmount = null
    host.remove()
  })

  const mountPage = async () => {
    const app = createApp(KafudaDirect)
    app.mount(host)
    unmount = () => app.unmount()
    await flush()
  }

  const findButton = (label: string) =>
    [...host.querySelectorAll('button')].find((btn) => btn.textContent?.trim() === label)

  it('shows the cached SKUs, filters the snapshot and replaces its rows after a sync', async () => {
    api.getKafudaConfig.mockResolvedValue({ data: { data: { configured: true } } })
    const options = [
      { sku_code: 'GPT-PLUS-PH', plan: 'plus', label: 'Plus', country: 'PH', available: true, currency: 'PHP', estimated_local_minor: 98214, local_exponent: 2, estimated_cost_cny: 123.45 },
      { sku_code: 'GPT-PLUS-JP', plan: 'plus', label: 'Plus', country: 'JP', available: false, currency: 'JPY', estimated_local_minor: 2800, local_exponent: 0 },
      { sku_code: 'GPT-GO-US', plan: 'go', label: 'Go', country: 'US', available: true, currency: 'USD', estimated_local_minor: 800 },
    ]
    api.getKafudaCatalog.mockResolvedValue({ data: { data: {
      options, stale: true, enabled: true, synced_at: '2026-11-30T08:00:00Z', fx_unavailable: true,
    } } })
    api.syncKafudaCatalog.mockResolvedValue({ data: { data: {
      options: [{ ...options[2], sku_code: 'GPT-GO-CL', country: 'CL', currency: 'CLP', estimated_local_minor: 6714 }],
      stale: false, enabled: true, synced_at: '2026-12-01T08:00:00Z',
    } } })

    await mountPage()

    const snapshot = host.querySelector('section[aria-labelledby="kafuda-catalog-title"]')!
    expect(api.getKafudaCatalog).toHaveBeenCalledOnce()
    expect(snapshot.textContent).toContain('kafuda.config.status.catalogStale')
    expect(snapshot.textContent).toContain('kafuda.config.catalog.fxUnavailable')
    expect(snapshot.textContent).toContain('982.14 PHP')
    expect(snapshot.textContent).toContain('123.45 CNY')
    expect(snapshot.textContent).toContain('kafuda.config.catalog.legacyCost')
    expect(snapshot.textContent).not.toContain('kafuda.config.catalog.fxTitle')
    expect(snapshot.textContent).toContain('2800 JPY')
    expect(snapshot.textContent).toContain('8.00 USD')
    expect(snapshot.textContent).toContain('Philippines')
    const skuCodes = () => [...snapshot.querySelectorAll('tbody tr td:first-child')]
      .map(cell => cell.textContent?.trim())

    findButton('Plus (2)')!.click()
    await flush()
    expect(skuCodes()).toEqual(['GPT-PLUS-PH', 'GPT-PLUS-JP'])
    findButton('kafuda.config.catalog.unavailable')!.click()
    await flush()
    expect(skuCodes()).toEqual(['GPT-PLUS-JP'])
    const search = snapshot.querySelector('input')!
    search.value = 'Philippines'
    search.dispatchEvent(new Event('input'))
    await flush()
    expect(snapshot.textContent).toContain('kafuda.config.catalog.noMatches')
    findButton('kafuda.config.catalog.reset')!.click()
    await flush()
    expect(skuCodes()).toHaveLength(3)

    findButton('Plus (2)')!.click()
    await flush()
    findButton('kafuda.config.actions.syncCatalog')!.click()
    await flush()
    await flush()
    expect(api.syncKafudaCatalog).toHaveBeenCalledOnce()
    expect(api.getKafudaCatalog).toHaveBeenCalledOnce()
    expect(skuCodes()).toEqual(['GPT-GO-CL'])
    expect(snapshot.textContent).toContain('kafuda.config.status.catalogFresh')
    expect(snapshot.textContent).toContain('6714 CLP')
    expect(snapshot.textContent).not.toContain('kafuda.config.catalog.legacyCost')
  })

  it('uses only actual conversion currencies, folds long rate lists and marks unapplied fees', async () => {
    api.getKafudaConfig.mockResolvedValue({ data: { data: { configured: true } } })
    const options = ['AUD', 'BRL', 'CAD', 'EUR', 'USD', 'USD', 'CNY', 'JPY'].map((currency, index) => ({
      sku_code: `PLUS-${index}`, plan: 'plus', label: 'Plus', country: 'PH', available: true,
      currency: index === 4 ? 'PHP' : currency, estimated_local_minor: index === 4 ? 98214 : currency === 'JPY' ? 20 : 2000,
      estimated_cost_cny: 20,
      cost_breakdown: { base_cny: '20.00', fx_amount: '20.00', fx_currency: currency, fx_rate: 1 },
    }))
    api.getKafudaCatalog.mockResolvedValue({ data: { data: { options, stale: false, enabled: true } } })
    await mountPage()

    const snapshot = host.querySelector('section[aria-labelledby="kafuda-catalog-title"]')!
    const currencies = () => [...snapshot.querySelectorAll('[title^="kafuda.config.catalog.fxRate"]')]
      .map(element => element.textContent?.trim().slice(-3))
    expect(currencies()).toEqual(['USD', 'AUD', 'BRL', 'CAD', 'EUR'])
    findButton('kafuda.config.catalog.fxMore')!.click()
    await flush()
    expect(currencies()).toEqual(['USD', 'AUD', 'BRL', 'CAD', 'EUR', 'JPY'])
    findButton('kafuda.config.catalog.fxLess')!.click()
    await flush()
    expect(currencies()).toHaveLength(5)
    expect(snapshot.textContent?.match(/kafuda\.config\.catalog\.fxAmount/g)).toHaveLength(1)
    const fallback = snapshot.querySelectorAll('tbody tr')[4]!
    expect(fallback.textContent).toContain('982.14 PHP')
    expect(fallback.textContent).toContain('kafuda.config.catalog.fxAmount')
    expect([...fallback.querySelectorAll('td')].slice(4, 9).map(cell => cell.textContent?.trim()))
      .toEqual(['20.00', '—', '—', '—', '20.00 CNY'])
  })

  it('shows both USD-based fees and warns when a SKU lacks a complete quote', async () => {
    api.getKafudaConfig.mockResolvedValue({ data: { data: { configured: true } } })
    const row = { sku_code: 'PLUS-PH', plan: 'plus', label: 'Plus', country: 'PH', available: true, currency: 'PHP', estimated_local_minor: 98214 }
    api.getKafudaCatalog.mockResolvedValue({ data: { data: {
      stale: false, enabled: true, fees_incomplete: true,
      options: [
        { ...row, estimated_cost_cny: 119.30, cost_breakdown: {
          base_cny: '110.66', service_fee_cny: '1.44', open_fee_cny: '7.20', fx_amount: '15.37', fx_currency: 'USD', fx_rate: 7.2,
        } },
        { ...row, sku_code: 'GO-PH', plan: 'go', label: 'Go' },
      ],
    } } })
    await mountPage()
    const snapshot = host.querySelector('section[aria-labelledby="kafuda-catalog-title"]')!
    expect(snapshot.textContent).toContain('kafuda.config.catalog.feesIncomplete')
    const costs = [...snapshot.querySelectorAll('tbody tr')].map(tr =>
      [...tr.querySelectorAll('td')].slice(4, 9).map(cell => cell.textContent?.trim()))
    expect(costs).toEqual([['110.66', '1.44', '7.20', '—', '119.30 CNY'], ['—', '—', '—', '—', '—']])
  })

  it('allows retrying a failed snapshot read and respects catalog read permission', async () => {
    api.getKafudaConfig.mockResolvedValue({ data: { data: {} } })
    api.getKafudaCatalog.mockRejectedValueOnce(new Error('Catalog read failed'))
    await mountPage()
    expect(host.querySelector('[role="alert"]')?.textContent).toBe('Catalog read failed')
    findButton('kafuda.retryRead')!.click()
    await flush()
    expect(api.getKafudaCatalog).toHaveBeenCalledTimes(2)
    expect(host.textContent).toContain('kafuda.config.catalog.empty')

    unmount?.()
    auth.hasPermission.mockImplementation(permission => permission !== 'GET:/admin/kafuda-gpt/catalog')
    await mountPage()
    expect(api.getKafudaCatalog).toHaveBeenCalledTimes(2)
    expect(host.querySelector('#kafuda-catalog-title')).toBeNull()
  })

  it('loads config, lets operator pick a card, and omits blank api_key on save', async () => {
    const initial = {
      api_base_url: 'https://kafuda.com',
      has_api_key: true,
      product_code: '',
      max_cost_cents: 2500,
      allowed_kinds: ['new'],
      sales_enabled: false,
      reference_lookup_verified: true,
      catalog_ttl_seconds: 3600,
      catalog_refresh_interval_seconds: 0,
      poll_review_after_seconds: 86400,
      poll_interval_seconds: 10,
      config_source: 'database',
      version: 2,
      configured: true,
      gateway_config_invalid: false,
      worker_ready: true,
      sales_block_reason: 'sales_disabled',
      catalog_enabled: true,
      catalog_stale: false,
      catalog_options_count: 12,
      cards: [
        {
          product_code: 'XL537872',
          name: 'Visa XL',
          restricted: false,
          gpt_recommended: true,
          open_fee_cents: 100,
          min_amount_cents: 500,
        },
        {
          product_code: 'PP5450RC',
          name: 'Restricted Card',
          restricted: true,
          gpt_recommended: false,
          open_fee_cents: 100,
          min_amount_cents: 500,
        },
      ],
    }

    api.getKafudaConfig.mockResolvedValue({ data: { data: initial } })
    api.updateKafudaConfig.mockResolvedValue({
      data: {
        data: {
          ...initial,
          product_code: 'XL537872',
          version: 3,
        },
      },
    })

    await mountPage()

    expect(api.getKafudaConfig).toHaveBeenCalledTimes(1)
    expect(host.textContent).toContain('kafuda.salesBlockReasons.sales_disabled')
    expect(host.textContent).toContain('XL537872')

    const useButtons = [...host.querySelectorAll('button')].filter(
      (btn) => btn.textContent?.trim() === 'kafuda.config.actions.useCard'
    )
    expect(useButtons).toHaveLength(2)
    expect(useButtons[0]?.disabled).toBe(false)
    expect(useButtons[1]?.disabled).toBe(true)

    useButtons[0]!.click()
    await flush()

    const saveBtn = findButton('kafuda.config.actions.save')
    expect(saveBtn).toBeTruthy()
    saveBtn!.click()
    await flush()

    expect(api.updateKafudaConfig).toHaveBeenCalledTimes(1)
    const payload = api.updateKafudaConfig.mock.calls[0]![0]
    expect(payload.product_code).toBe('XL537872')
    expect(payload.api_key).toBeUndefined()
    expect(payload.clear_api_key).toBeUndefined()
    expect(notify.notifySuccess).toHaveBeenCalledWith('kafuda.config.alerts.saveSuccess')
  })

  it('tests connection with unsaved credentials and populates returned cards', async () => {
    api.getKafudaConfig.mockResolvedValue({
      data: {
        data: {
          api_base_url: 'https://kafuda.com',
          has_api_key: false,
          product_code: '',
          max_cost_cents: 0,
          allowed_kinds: ['new'],
          sales_enabled: false,
          reference_lookup_verified: false,
          catalog_ttl_seconds: 3600,
          catalog_refresh_interval_seconds: 0,
          poll_review_after_seconds: 86400,
          poll_interval_seconds: 10,
          config_source: 'config_file',
          version: 0,
          configured: false,
          gateway_config_invalid: false,
          worker_ready: true,
          sales_block_reason: 'gateway_not_configured',
          catalog_enabled: false,
          catalog_stale: true,
          catalog_options_count: 0,
          cards: [],
        },
      },
    })
    api.testKafudaConfig.mockResolvedValue({
      data: {
        data: {
          ok: true,
          enabled: true,
          options_count: 8,
          cards: [
            {
              product_code: 'NEWCARD',
              name: 'New Card',
              restricted: false,
              gpt_recommended: true,
              open_fee_cents: 50,
              min_amount_cents: 200,
            },
          ],
        },
      },
    })

    await mountPage()

    const keyInput = host.querySelector<HTMLInputElement>('#kafuda-api-key')
    expect(keyInput).toBeTruthy()
    keyInput!.value = 'kf_test_ephemeral_key'
    keyInput!.dispatchEvent(new Event('input'))
    await flush()

    const testBtn = findButton('kafuda.config.actions.test')
    testBtn!.click()
    await flush()

    expect(api.testKafudaConfig).toHaveBeenCalledWith({
      api_base_url: 'https://kafuda.com',
      api_key: 'kf_test_ephemeral_key',
    })
    expect(host.textContent).toContain('NEWCARD')
  })
})
