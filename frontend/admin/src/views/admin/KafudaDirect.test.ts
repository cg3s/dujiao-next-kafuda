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
      t: (key: string, params?: { time?: string; currency?: string; count?: number }) =>
        params?.time || key + (params?.currency ?? (key.endsWith('sharedOpenFee') ? params?.count : '')),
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
    const search = snapshot.querySelector<HTMLInputElement>('[aria-label="kafuda.config.catalog.search"]')!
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

  it('preserves the old snapshot and merchant draft when saving a rate, and applies the new total only on sync', async () => {
    const config = { configured: true, payment_fee_rate_bps: 0, product_code: 'CURRENT' }
    const option = { sku_code: 'PLUS-PH', plan: 'plus', country: 'PH', available: true }
    api.getKafudaConfig.mockResolvedValue({ data: { data: config } })
    api.getKafudaCatalog.mockResolvedValue({ data: { data: { options: [
      { ...option, estimated_cost_cny: 123.45 }, { ...option, sku_code: 'PLUS-JP', country: 'JP' },
    ] } } })
    api.updateKafudaConfig.mockResolvedValue({ data: { data: { ...config, payment_fee_rate_bps: 60 } } })
    await mountPage()
    const input = host.querySelector<HTMLInputElement>('#catalog-payment-fee')!
    const save = findButton('kafuda.config.catalog.saveFee')!
    const merchant = host.querySelector<HTMLInputElement>('#kafuda-product-code')!
    const cells = (row: number) => [...host.querySelectorAll(`section[aria-labelledby="kafuda-catalog-title"] tbody tr:nth-child(${row}) td`)]
      .map(cell => cell.textContent?.trim())
    const enter = async (value: string) => {
      input.value = value
      input.dispatchEvent(new Event('input'))
      await flush()
    }
    expect(input.value).toBe('0.00')
    expect(cells(1)).toHaveLength(10)
    merchant.value = 'UNSAVED'
    merchant.dispatchEvent(new Event('input'))
    for (const value of ['', '-1', '100.01', '1.234', '1e1']) {
      await enter(value)
      expect(save.disabled).toBe(true)
      expect(input.getAttribute('aria-invalid')).toBe('true')
    }
    await enter('0.60')
    expect(cells(1)[8]).toBe('123.45 CNY')
    save.click()
    await flush()
    expect(api.updateKafudaConfig).toHaveBeenCalledExactlyOnceWith({ payment_fee_rate_bps: 60 })
    expect(merchant.value).toBe('UNSAVED')
    expect(api.syncKafudaCatalog).not.toHaveBeenCalled()
    expect(cells(1)[8]).toBe('123.45 CNY')
    expect(cells(2)[8]).toBe('—')

    api.updateKafudaConfig.mockRejectedValueOnce(new Error('Rate update failed'))
    await enter('100')
    save.click()
    await flush()
    expect(api.updateKafudaConfig).toHaveBeenLastCalledWith({ payment_fee_rate_bps: 10000 })
    expect(notify.notifyError).toHaveBeenCalledWith('Rate update failed')
    expect(cells(1)[8]).toBe('123.45 CNY')
    findButton('kafuda.config.actions.save')!.click()
    await flush()
    const payload = api.updateKafudaConfig.mock.lastCall![0]
    expect(payload.product_code).toBe('UNSAVED')
    expect(payload).not.toHaveProperty('payment_fee_rate_bps')
    api.syncKafudaCatalog.mockResolvedValue({ data: { data: { options: [
      { ...option, estimated_cost_cny: 124.19, cost_breakdown: { payment_fee_rate_bps: 60, payment_fee_cny: '0.74' } },
      { ...option, sku_code: 'PLUS-JP', country: 'JP' },
    ] } } })
    findButton('kafuda.config.actions.syncCatalog')!.click()
    await flush()
    expect(cells(1).slice(8, 10)).toEqual(['0.74', '124.19 CNY'])
    expect(cells(2).slice(8, 10)).toEqual(['—', '—'])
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
    expect(costs).toEqual([['110.66', '1.44', '7.20 kafuda.config.catalog.fullOpenFee', '—', '119.30 CNY'], ['—', '—', '—', '—', '—']])
  })

  it('shows the snapshot funding principal and rate only when the funding fee is present', async () => {
    api.getKafudaConfig.mockResolvedValue({ data: { data: { configured: true, payment_fee_rate_bps: 60 } } })
    const row = { plan: 'go', label: 'Go', country: 'PH', available: true }
    const cost = { fx_currency: 'USD', fx_amount: '4.70', fx_rate: 7.2, funding_amount_usd: '10.00', funding_fee_rate_bps: 100 }
    api.getKafudaCatalog.mockResolvedValue({ data: { data: {
      stale: false, enabled: true, options: [
        { ...row, sku_code: 'GO-PH', cost_breakdown: { ...cost, funding_fee_cny: '0.72' } },
        { ...row, sku_code: 'GO-US', country: 'US', cost_breakdown: cost },
        { ...row, sku_code: 'GO-CL', country: 'CL', cost_breakdown: { ...cost, funding_fee_cny: '0.00', funding_fee_rate_bps: 0 } },
        { ...row, sku_code: 'GO-EG', country: 'EG', cost_breakdown: { ...cost, funding_fee_cny: '0.90', funding_fee_rate_bps: 125 } },
      ],
    } } })
    await mountPage()
    const cells = host.querySelectorAll('section[aria-labelledby="kafuda-catalog-title"] tbody tr td:nth-child(8)')
    expect(cells[0]!.textContent?.trim()).toBe('0.72 10.00 USD × 1%')
    expect(cells[1]!.textContent?.trim()).toBe('—')
    expect(cells[2]!.textContent?.trim()).toBe('0.00 10.00 USD × 0%')
    expect(cells[3]!.textContent?.trim()).toBe('0.90 10.00 USD × 1.25%')
  })

  it('saves the selected share count and shows the actual per-row fee until the next sync', async () => {
    const config = { configured: true, open_fee_shares: 3 }
    api.getKafudaConfig.mockResolvedValue({ data: { data: config } })
    api.updateKafudaConfig.mockImplementation(async payload => {
      config.open_fee_shares = payload.open_fee_shares
      return { data: { data: config } }
    })
    const snapshot = (count: number, amount: string) => ({ data: { data: {
      stale: false, enabled: true,
      options: [
        { sku_code: 'PLUS-US', plan: 'plus', label: 'Plus', country: 'US', available: true,
          cost_breakdown: { open_fee_cny: amount, open_fee_shares: count } },
        { sku_code: 'CREDIT-US', plan: 'credit250', label: 'Codex', country: 'US', available: true,
          cost_breakdown: { open_fee_cny: '7.20', open_fee_shares: 1 } },
      ],
    } } })
    api.getKafudaCatalog.mockResolvedValue(snapshot(3, '2.40'))
    api.syncKafudaCatalog.mockResolvedValue(snapshot(2, '3.60'))
    await mountPage()
    const radios = host.querySelectorAll<HTMLButtonElement>('#kafuda-open-fee-shares [role="radio"]')
    expect(radios).toHaveLength(3)
    expect(radios[2]!.getAttribute('aria-checked')).toBe('true')
    const fees = () => host.querySelectorAll('section[aria-labelledby="kafuda-catalog-title"] tbody tr td:nth-child(7)')
    expect(fees()[0]!.textContent).toContain('2.40')
    expect(fees()[0]!.textContent).toContain('kafuda.config.catalog.sharedOpenFee3')
    expect(fees()[1]!.textContent).toContain('kafuda.config.catalog.fullOpenFee')
    radios[1]!.click()
    await flush()
    findButton('kafuda.config.actions.save')!.click()
    await flush()
    expect(api.updateKafudaConfig).toHaveBeenCalledWith(expect.objectContaining({ open_fee_shares: 2 }))
    expect(radios[1]!.getAttribute('aria-checked')).toBe('true')
    expect(api.syncKafudaCatalog).not.toHaveBeenCalled()
    expect(fees()[0]!.textContent).toContain('kafuda.config.catalog.sharedOpenFee3')
    findButton('kafuda.config.actions.syncCatalog')!.click()
    await flush()
    expect(fees()[0]!.textContent).toContain('3.60')
    expect(fees()[0]!.textContent).toContain('kafuda.config.catalog.sharedOpenFee2')
    expect(fees()[1]!.textContent).toContain('7.20')
    expect(fees()[1]!.textContent).toContain('kafuda.config.catalog.fullOpenFee')
  })

  it('respects read-only access and a saved full-fee policy', async () => {
    auth.hasPermission.mockImplementation(permission => permission !== 'PUT:/admin/kafuda-gpt/config')
    api.getKafudaConfig.mockResolvedValue({ data: { data: { open_fee_shares: 1 } } })
    await mountPage()
    const radios = host.querySelectorAll<HTMLButtonElement>('#kafuda-open-fee-shares [role="radio"]')
    expect(radios[0]!.getAttribute('aria-checked')).toBe('true')
    expect([...radios].every(radio => radio.disabled)).toBe(true)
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
    expect(payload.open_fee_shares).toBe(3)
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
