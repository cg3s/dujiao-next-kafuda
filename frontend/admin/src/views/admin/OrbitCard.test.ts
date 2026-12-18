import { createApp, nextTick, type App } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import { orbit } from '@/api/orbitcard'
import { orbitcardMessages } from '@/i18n/orbitcard'
import OrbitCard from './OrbitCard.vue'

const requests = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }))
const access = vi.hoisted(() => vi.fn((_permission: string) => true))
vi.mock('@/api/client', () => ({ api: requests }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission: access }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn(), notifyError: vi.fn() }))

const config = {
  enabled: false, mode: 'mock', version: 7, detail_reconcile_enabled: false,
  read_ready: false, detail_ready: false, sales_enabled: false, live_writes: false,
  blockers: ['scoped_authorization', 'card_spend_cap', 'regional_quote'],
}
const sku = {
  code: 'OCSIM:demo', plan_type: 'plus', name: 'Plus', region: 'US', available: true,
  pricing: { payment_bps: 60, funding_bps: 100, service_fee_usdt: '0.15', open_fee_usd: '1.00', shares: 3, markup_percent: '10' },
}
const order = {
  id: 2, order_no: 'OCSIM-2', child_no: 'OCSIM-2-1', sku, stage: 'uncertain', buyer: 'guest',
  scenario: 'late_success', delivered: false, fee_status: 'released',
}
const state = { version: 26, skus: [sku], cart: [], orders: [order] }
const book = {
  mode: 'mock', currency: 'USD', balance: '1000.00', reserved: '0.00', fee_balance_usdt: '5.00', fee_reserved_usdt: '0.00',
  cards: [{ id: 1, status: 'ACTIVE', currency: 'USD', balance: '100.00', held: '0.00' }],
  operations: [{ id: 3, action: 'create', amount: '15.00', actor: 1, quantity: 1, scenario: 'success', status: 'awaiting_approval' }],
  flows: [],
}
const reply = (data: unknown) => ({ data: { data } })
const flush = async () => {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}
let app: App | undefined
let host: HTMLElement
async function mount(options = {}) {
  requests.get.mockResolvedValueOnce(reply({ ...config, ...options }))
  host = document.createElement('div')
  document.body.appendChild(host)
  app = createApp(OrbitCard)
  app.use(i18n).mount(host)
  await flush()
}
const get = (selector: string) => {
  const found = host.querySelector<HTMLButtonElement>(selector)
  if (!found) throw new Error('Element missing ' + selector)
  return found
}
async function click(selector: string) {
  get(selector).click()
  await flush()
}
beforeEach(() => {
  vi.resetAllMocks()
  access.mockReturnValue(true)
})
afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
})

describe('OrbitCard admin', () => {
  it('starts closed, does not query the supplier automatically and requires a new opt-in for live reads', async () => {
    await mount()
    expect(requests.get).toHaveBeenCalledTimes(1)
    expect(requests.get).toHaveBeenCalledWith('/admin/orbitcard/config')
    expect(host.querySelectorAll('[role=switch]')).toHaveLength(1)
    expect(get('[data-save]').disabled).toBe(true)
    await click('[role=switch]')
    await click('[data-mode="read_only"]')
    expect(get('[role=switch]').getAttribute('aria-checked')).toBe('false')
    await click('[role=switch]')
    expect(get('[data-save]').disabled).toBe(true)
    expect(requests.put).not.toHaveBeenCalled()
    expect(requests.post).not.toHaveBeenCalled()
  })

  it('turns off paid checks when disabling reads and sends no credentials or live switches', async () => {
    await mount({ mode: 'read_only', enabled: true, read_ready: true, detail_ready: true, detail_reconcile_enabled: true })
    await click('[role=switch]')
    requests.put.mockResolvedValueOnce(reply({ ...config, mode: 'read_only', version: 8 }))
    await click('[data-save]')
    expect(requests.put).toHaveBeenCalledWith('/admin/orbitcard/config',
      { mode: 'read_only', enabled: false, detail_reconcile_enabled: false, version: 7 })
  })

  it('rejects a sales-capable config or unexpected mode', async () => {
    for (const change of [{ sales_enabled: true }, { live_writes: true }, { mode: 'live' }]) {
      requests.get.mockResolvedValueOnce(reply({ ...config, ...change }))
      await expect(orbit.config()).rejects.toThrow()
    }
  })

  it('opens a versioned local snapshot without refreshing the merchant balance', async () => {
    await mount({ enabled: true, mode: 'read_only', read_ready: true })
    await click('[data-tab=lookup]')
    requests.get.mockResolvedValueOnce(reply({
      fetched_at: '2026-01-02T03:04:05Z', data: { available_balance: '72.05', updated_at: '2026-01-01T01:01:01Z' },
    }))
    await click('[data-snapshot]')
    expect(requests.get).toHaveBeenCalledTimes(2)
    expect(requests.get).toHaveBeenLastCalledWith('/admin/orbitcard/snapshot', {
      params: { version: 7, resource: 'balance', plan_type: undefined },
    })
    expect(host.textContent).toContain('72.05')
    expect(requests.post).not.toHaveBeenCalled()
  })

  it('only verifies a listed task after explicit confirmation and pins both requests to the displayed version', async () => {
    await mount({ mode: 'read_only', enabled: true, read_ready: true, detail_ready: true, detail_reconcile_enabled: true })
    await click('[data-tab=lookup]')
    const resource = get('[data-resource]')
    resource.value = 'orders'
    resource.dispatchEvent(new Event('change'))
    await flush()
    requests.get.mockResolvedValueOnce(reply({ items: [{ client_order_no: 'D1', task_no: 'S1', plan_type: 'test', status: 'succeeded' }] }))
    await click('button[type=submit]')
    expect(requests.get).toHaveBeenLastCalledWith('/admin/orbitcard/orders', { params: { version: 7, page: 1 } })
    await click('[data-verify]')
    expect(requests.post).not.toHaveBeenCalled()
    expect(host.textContent).toContain(i18n.global.t('orbitcard.feeWarning'))
    requests.post.mockResolvedValueOnce(reply({ task_no: 'S1', outcome: 'succeeded', subscription_cancelled: null }))
    await click('[data-confirm]')
    expect(requests.post).toHaveBeenCalledTimes(1)
    expect(requests.post).toHaveBeenCalledWith('/admin/orbitcard/orders/verify',
      { task_no: 'S1', confirmed: true }, { params: { version: 7 } })
    expect(host.textContent).toContain(i18n.global.t('orbitcard.unknown'))
    expect(host.querySelector('[data-confirm]')).toBeNull()
  })

  it('only offers original order reconciliation after timeout, never re-delivers a fee-pending success', async () => {
    await mount()
    requests.get.mockResolvedValueOnce(reply(state))
    await click('[data-tab=simulation]')
    expect(host.querySelector('[data-sync]')).toBeNull()
    expect(host.querySelectorAll('[data-step]')).toHaveLength(1)
    const completed = { ...order, stage: 'completed', delivered: true, fee_status: 'charge_pending' }
    requests.post.mockResolvedValueOnce(reply({ ...state, version: 27, orders: [completed] }))
    await click('[data-step=reconcile]')
    expect(requests.post).toHaveBeenCalledWith('/admin/orbitcard/simulation/advance',
      { action: 'reconcile', version: 26, order_id: 2 })
    expect(host.querySelectorAll('[data-step]')).toHaveLength(1)
    requests.post.mockResolvedValueOnce(reply({ ...state, version: 28, orders: [{ ...completed, fee_status: 'settled' }] }))
    await click('[data-step=reconcile]')
    expect(host.querySelectorAll('[data-step]')).toHaveLength(0)
  })

  it('can resume pending mock results while paused without submitting a new order', async () => {
    await mount()
    const newest = { ...order, id: 3, stage: 'pending_payment' }
    requests.get.mockResolvedValueOnce(reply({ ...state, orders: [newest, order] }))
    await click('[data-tab=simulation]')
    requests.post.mockResolvedValueOnce(reply({ ...state, version: 27, orders: [newest,
      { ...order, stage: 'awaiting_captcha', verification_round: 1 }] }))
    await click('[data-recover]')
    expect(requests.post).toHaveBeenCalledWith('/admin/orbitcard/simulation/advance', { action: 'recover', version: 26 })
    expect(host.querySelector('[data-recover]')).toBeNull()
    expect(host.querySelector('[data-step=verify]')).not.toBeNull()
  })

  it('uses basis points and per-SKU overrides for demo pricing', async () => {
    await mount({ enabled: true })
    requests.get.mockResolvedValueOnce(reply(state))
    await click('[data-tab=simulation]')
    await click('[data-price]')
    const input = host.querySelectorAll('input')[2]!
    input.value = '1.25'
    input.dispatchEvent(new Event('input'))
    await flush()
    requests.post.mockResolvedValueOnce(reply({ ...state, version: 27 }))
    await click('button[type=submit]')
    expect(requests.post).toHaveBeenCalledWith('/admin/orbitcard/simulation/advance',
      { version: 26, action: 'price', sku: sku.code, pricing: { ...sku.pricing, funding_bps: 125 } })
  })

  it('separates finance approval from requests and never resubmits after an ambiguous response', async () => {
    access.mockImplementation(key => ['GET:/admin/orbitcard/config', 'GET:/admin/orbitcard/cardsim', 'POST:/admin/orbitcard/cardsim/approve'].includes(key))
    await mount({ enabled: true })
    expect(host.querySelector('[data-tab=simulation]')).toBeNull()
    expect(host.querySelector('[data-save]')).toBeNull()
    requests.get.mockResolvedValueOnce(reply(book))
    await click('[data-tab=ledger]')
    expect(host.querySelector('[data-request]')).toBeNull()
    expect(host.textContent).toContain('5.00 USDT')
    requests.post.mockRejectedValueOnce(new Error('no response'))
    await click('[data-approve]')
    expect(requests.post).toHaveBeenCalledTimes(1)
    expect(requests.post).toHaveBeenCalledWith('/admin/orbitcard/cardsim/approve', { action: 'approve', id: 3 })
  })

  it('reuses the idempotency key on a deliberate retry and does not offer finance buttons to integration staff', async () => {
    access.mockImplementation(key => !key.endsWith('/approve'))
    await mount({ enabled: true })
    requests.get.mockResolvedValueOnce(reply(book))
    await click('[data-tab=ledger]')
    expect(host.querySelector('[data-approve]')).toBeNull()
    requests.post.mockRejectedValueOnce(new Error('no response')).mockResolvedValueOnce(reply(book))
    await click('button[type=submit]')
    expect(requests.post).toHaveBeenCalledTimes(1)
    await click('button[type=submit]')
    expect(requests.post.mock.calls[0]).toEqual(requests.post.mock.calls[1])
    expect(requests.post.mock.calls[0]?.[1]).toMatchObject({ action: 'create', amount: '20.00', key: expect.stringMatching(/^[a-f0-9]{32}$/) })
  })

  it('has the same keys for all admin locales', () => {
    for (const locale of Object.values(orbitcardMessages)) {
      expect(Object.keys(locale).sort()).toEqual(Object.keys(orbitcardMessages['en-US']).sort())
    }
  })
})
