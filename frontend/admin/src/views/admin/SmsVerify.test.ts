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
          markup_percent: '30.00',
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
            { country_code: '1', country_name: 'United States', total_stock: 553 },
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

    // Click Telegram card to tick it
    const tgCard = [...host.querySelectorAll('[role="button"]')].find((el) => el.textContent?.includes('Telegram')) as HTMLElement | undefined
    expect(tgCard).toBeDefined()
    tgCard!.click()
    await nextTick()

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
    expect(payload.service_allowlist).toEqual(expect.arrayContaining(['openai', 'google', 'claude', '3']))
  })
})
