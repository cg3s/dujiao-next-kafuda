import { createApp, nextTick } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n'

const api = vi.hoisted(() => ({
  getSmsVerifyConfig: vi.fn(),
  updateSmsVerifyConfig: vi.fn(),
  testSmsVerifyConnection: vi.fn(),
  syncSmsVerifyCatalog: vi.fn(),
  getSmsVerifyCatalog: vi.fn(),
  getSmsVerifyOrders: vi.fn(),
  refundSmsVerifyOrder: vi.fn(),
}))

const notify = vi.hoisted(() => ({
  notifySuccess: vi.fn(),
  notifyError: vi.fn(),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: api,
}))

vi.mock('@/utils/notify', () => notify)

import SmsVerify from './SmsVerify.vue'

const flush = async () => {
  await Promise.resolve()
  await nextTick()
  await Promise.resolve()
  await nextTick()
}

describe('SmsVerify admin SMS-Man config & checkbox selector', () => {
  let host: HTMLDivElement
  let unmount: (() => void) | null = null

  beforeEach(() => {
    vi.clearAllMocks()
    i18n.global.locale.value = 'zh-CN'
    host = document.createElement('div')
    document.body.appendChild(host)
  })

  afterEach(() => {
    unmount?.()
    unmount = null
    host.remove()
  })

  it('compiles all admin.smsVerify i18n keys cleanly across zh-CN, zh-TW, and en-US', () => {
    const walkKeys = (obj: Record<string, unknown>, prefix: string): string[] => {
      const keys: string[] = []
      for (const [k, v] of Object.entries(obj)) {
        const next = `${prefix}.${k}`
        if (typeof v === 'string') {
          keys.push(next)
        } else if (v && typeof v === 'object' && !Array.isArray(v)) {
          keys.push(...walkKeys(v as Record<string, unknown>, next))
        }
      }
      return keys
    }
    const params = {
      balance: '12.50',
      currency: 'USD',
      count: 3,
      total: 50,
      upstream: 'USD',
      rate: '7.30',
      markup: '30',
      sale: '4.75',
      min: '1.00',
      amount: '2.00',
      shown: 2,
    }
    for (const loc of ['zh-CN', 'zh-TW', 'en-US'] as const) {
      i18n.global.locale.value = loc
      const msg = i18n.global.getLocaleMessage(loc) as { admin?: { smsVerify?: Record<string, unknown> } }
      const keys = walkKeys(msg.admin?.smsVerify || {}, 'admin.smsVerify')
      expect(keys.length).toBeGreaterThan(35)
      for (const key of keys) {
        expect(() => i18n.global.t(key, params)).not.toThrow()
      }
    }
  })

  it('renders featured OpenAI/Google/Claude cards, lets admin tick other services, and saves USD config', async () => {
    api.getSmsVerifyConfig.mockResolvedValue({
      data: {
        data: {
          enabled: true,
          provider: 'smsman',
          api_base_url: 'https://api.sms-man.com/control',
          has_api_key: true,
          upstream_currency: 'USD',
          exchange_rate: '7.3000',
          currency: 'CNY',
          markup_mode: 'percent',
          markup_percent: '30.00',
          markup_amount: '0.00',
          min_price: '1.00',
          cancel_min_seconds: 120,
          expire_seconds: 900,
          service_allowlist: ['openai', 'google', 'claude'],
          country_allowlist: [],
        },
      },
    })
    api.getSmsVerifyCatalog.mockResolvedValue({
      data: {
        data: {
          items: [
            { service_code: '2754', service_name: 'OpenAI', featured_key: 'openai', min_price: '4.75', currency: 'CNY', total_stock: 88, countries: [{ country_code: '1', country_name: 'United States', cost_amount: '0.5000', upstream_currency: 'USD', sale_amount: '4.75', currency: 'CNY', stock: 88 }] },
          ],
          available_services: [
            { service_code: '2754', service_name: 'OpenAI', featured_key: 'openai', min_cost: '0.5000', upstream_currency: 'USD', min_sale: '4.75', currency: 'CNY', total_stock: 88, country_count: 1, selected: true },
            { service_code: '102', service_name: 'Google,youtube,Gmail', featured_key: 'google', min_cost: '0.3000', upstream_currency: 'USD', min_sale: '2.85', currency: 'CNY', total_stock: 120, country_count: 1, selected: true },
            { service_code: '3100', service_name: 'Claude', featured_key: 'claude', min_cost: '0.6000', upstream_currency: 'USD', min_sale: '5.69', currency: 'CNY', total_stock: 45, country_count: 1, selected: true },
            { service_code: '3', service_name: 'Telegram', featured_key: '', min_cost: '0.4000', upstream_currency: 'USD', min_sale: '3.80', currency: 'CNY', total_stock: 300, country_count: 2, selected: false },
          ],
          available_countries: [
            { country_code: '5', country_name: 'United States/USA', total_stock: 553 },
            { country_code: '150', country_name: 'Brazil', total_stock: 800 },
            { country_code: '137', country_name: 'Algeria', total_stock: 120 },
          ],
          synced_at: '2026-12-15T14:00:00Z',
        },
      },
    })
    api.getSmsVerifyOrders.mockResolvedValue({ data: { data: { items: [], total: 0 } } })
    api.updateSmsVerifyConfig.mockResolvedValue({ data: { data: { has_api_key: true } } })

    const app = createApp(SmsVerify)
    app.use(i18n)
    app.mount(host)
    unmount = () => app.unmount()
    await flush()

    expect(host.textContent).toContain('OpenAI / ChatGPT')
    expect(host.textContent).toContain('Google / Gmail')
    expect(host.textContent).toContain('Claude / Anthropic')
    expect(host.textContent).toContain('Telegram')
    expect(host.textContent).toContain('0.50 USD')

    // Verify endpoint and API key inputs disable browser credential autofill
    const endpointInput = host.querySelector('[data-sms-endpoint-input]') as HTMLInputElement | null
    const apiKeyInput = host.querySelector('[data-sms-apikey-input]') as HTMLInputElement | null
    expect(endpointInput?.getAttribute('autocomplete')).toBe('off')
    expect(endpointInput?.getAttribute('data-lpignore')).toBe('true')
    expect(apiKeyInput?.type).toBe('text')
    expect(apiKeyInput?.getAttribute('autocomplete')).toBe('off')
    expect(apiKeyInput?.getAttribute('data-1p-ignore')).toBe('true')
    expect(apiKeyInput?.getAttribute('data-lpignore')).toBe('true')

    // Click Telegram card to tick it
    const tgCard = [...host.querySelectorAll('[data-service-option]')].find((el) => el.textContent?.includes('Telegram')) as HTMLElement | undefined
    expect(tgCard).toBeDefined()
    tgCard!.click()
    await nextTick()

    // Open A-Z country dropdown and verify alphabetical order + selection
    const countryTrigger = host.querySelector('[data-country-picker-trigger]') as HTMLButtonElement | null
    expect(countryTrigger).not.toBeNull()
    countryTrigger!.click()
    await flush()

    const countryOptions = [...document.body.querySelectorAll('[data-country-option]')]
    expect(countryOptions.map((el) => el.textContent?.trim() || '')).toEqual([
      expect.stringContaining('Algeria(137)'),
      expect.stringContaining('Brazil(150)'),
      expect.stringContaining('United States/USA(5)'),
    ])
    expect(countryOptions.map((el) => el.querySelector('[data-country-iso]')?.getAttribute('data-country-iso'))).toEqual([
      'DZ',
      'BR',
      'US',
    ])
    ;(countryOptions[2] as HTMLElement).click()
    await nextTick()

    // Switch markup mode to fixed amount (+2.00 CNY) and verify live preview & saved payload
    const fixedModeBtn = host.querySelector('[data-markup-mode="fixed"]') as HTMLButtonElement | null
    expect(fixedModeBtn).not.toBeNull()
    fixedModeBtn!.click()
    await nextTick()
    const amountInput = host.querySelector('[data-markup-amount-input]') as HTMLInputElement | null
    expect(amountInput).not.toBeNull()
    amountInput!.value = '2.00'
    amountInput!.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(host.textContent).toContain('+ 2.00 CNY = 5.65 CNY')

    // Click Save Config
    const saveBtn = [...host.querySelectorAll('button')].find((btn) => btn.textContent?.trim() === '保存配置')
    expect(saveBtn).toBeDefined()
    saveBtn!.click()
    await flush()

    expect(api.updateSmsVerifyConfig).toHaveBeenCalledTimes(1)
    const payload = api.updateSmsVerifyConfig.mock.calls[0]?.[0]
    expect(payload).toBeDefined()
    expect(payload.provider).toBe('smsman')
    expect(payload.upstream_currency).toBe('USD')
    expect(payload.exchange_rate).toBe('7.3000')
    expect(payload.markup_mode).toBe('fixed')
    expect(payload.markup_amount).toBe('2.00')
    expect(payload.service_allowlist).toEqual(expect.arrayContaining(['openai', 'google', 'claude', '3']))
    expect(payload.country_allowlist).toEqual(['5'])
  })

  it('caps rendered service cards to 60 per page and loads more on demand', async () => {
    api.getSmsVerifyConfig.mockResolvedValue({
      data: {
        data: {
          enabled: true,
          provider: 'smsman',
          api_base_url: '',
          has_api_key: true,
          upstream_currency: 'USD',
          exchange_rate: '7.3000',
          currency: 'CNY',
          markup_mode: 'percent',
          markup_percent: '30.00',
          markup_amount: '0.00',
          min_price: '1.00',
          cancel_min_seconds: 120,
          expire_seconds: 900,
          service_allowlist: ['openai', 'google', 'claude'],
          country_allowlist: [],
        },
      },
    })
    const manyServices = Array.from({ length: 85 }, (_, idx) => ({
      service_code: String(1000 + idx),
      service_name: `Service ${idx + 1}`,
      featured_key: '',
      min_cost: '0.2000',
      upstream_currency: 'USD',
      min_sale: '1.90',
      currency: 'CNY',
      total_stock: 100 - idx,
      country_count: 10,
      selected: false,
    }))
    api.getSmsVerifyCatalog.mockResolvedValue({
      data: {
        data: {
          items: [],
          available_services: manyServices,
          available_countries: [],
          synced_at: '2026-12-15T14:00:00Z',
        },
      },
    })
    api.getSmsVerifyOrders.mockResolvedValue({ data: { data: { items: [], total: 0 } } })

    const app = createApp(SmsVerify)
    app.use(i18n)
    app.mount(host)
    unmount = () => app.unmount()
    await flush()

    expect(host.querySelectorAll('[data-service-option]').length).toBe(60)
    const loadMoreBtn = host.querySelector('[data-load-more-services]') as HTMLButtonElement | null
    expect(loadMoreBtn).not.toBeNull()
    loadMoreBtn!.click()
    await nextTick()
    expect(host.querySelectorAll('[data-service-option]').length).toBe(85)
  })
})
