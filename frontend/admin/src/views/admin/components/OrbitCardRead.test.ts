import { createApp, nextTick, type App } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import type { OrbitConfig } from '@/api/orbitcard'
import OrbitCardRead from './OrbitCardRead.vue'

const api = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('@/api/client', () => ({ api }))

const config: OrbitConfig = {
  credentials_configured: true, key_ready: true,
  enabled: true, mode: 'production', version: 8, detail_reconcile_enabled: true, detail_ready: true,
  read_ready: true, card_operations_enabled: false, card_operations_ready: false, live_writes: false,
  sales_enabled: false, allowed_actions: [], max_amount: '', blockers: [],
}
const cached = {
  available_balance: '120.00000001', frozen_balance: '0.00', total_balance: '120.00000001',
  pending_deposit_amount: null, estimated_card_balance: null, updated_at: '2026-01-01T00:00:00Z',
}
const reply = (data: unknown) => ({ data: { data } })
const flush = async () => {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}
let app: App
let host: HTMLElement
function render(section: 'orders' | 'money', permissions: string[]) {
  host = document.createElement('div')
  document.body.appendChild(host)
  const onBalance = vi.fn()
  app = createApp(OrbitCardRead, {
    section, config, busy: false, onBalance,
    balance: { data: cached, fetched_at: cached.updated_at },
    can: (path: string) => permissions.includes(path),
    run: (op: () => Promise<void>) => op(),
  })
  app.use(i18n).mount(host)
  return onBalance
}
function get(selector: string) {
  const node = host.querySelector<HTMLButtonElement>(selector)
  if (!node) throw new Error('Missing control ' + selector)
  return node
}
async function click(selector: string) {
  get(selector).click()
  await flush()
}
async function set(selector: string, value: string) {
  const field = get(selector)
  field.value = value
  field.dispatchEvent(new Event(field.tagName === 'SELECT' ? 'change' : 'input'))
  await flush()
}
beforeEach(() => vi.resetAllMocks())
afterEach(() => {
  app.unmount()
  host.remove()
})

describe('OrbitCard orders and account activity', () => {
  it('shows a permitted cached balance and only refreshes the parent on demand', async () => {
    const update = render('money', ['balance'])
    expect(api.get).not.toHaveBeenCalled()
    expect(host.textContent).toContain('120.00000001')
    expect(host.querySelector('[data-query-cards]')).toBeNull()
    const next = { ...cached, available_balance: '0.00000001' }
    api.get.mockResolvedValueOnce(reply(next))
    await click('[data-query-balance]')
    expect(api.get).toHaveBeenCalledExactlyOnceWith('/admin/orbitcard/balance', { params: { version: 8 } })
    expect(update).toHaveBeenCalledExactlyOnceWith({ data: next, fetched_at: expect.any(String) })
  })

  it('loads the selected masked card only when the operator requests details', async () => {
    render('money', ['cards', 'cards/:id'])
    expect(host.textContent).not.toContain('120.00000001')
    const row = { card_id: 28, last_four: '7492', balance: '19.00', status: 'ACTIVE', product_code: 'ABC' }
    api.get.mockResolvedValueOnce(reply({ items: [row] }))
    await click('[data-query-cards]')
    expect(api.get).toHaveBeenCalledTimes(1)
    expect(host.textContent).toContain('•••• 7492')
    api.get.mockResolvedValueOnce(reply({ ...row, balance: '5.55' }))
    await click('[data-card-detail]')
    expect(api.get).toHaveBeenLastCalledWith('/admin/orbitcard/cards/28', { params: { version: 8 } })
    expect(host.textContent).toContain('5.55')
  })

  it('validates the card identifier and clears stale results when changing account queries', async () => {
    render('money', ['transactions', 'flows'])
    expect(host.querySelector('[data-query-balance]')).toBeNull()
    expect(host.querySelector('[data-kind=cards]')).toBeNull()
    for (const invalid of ['0', '9007199254740992', '1e3']) {
      await set('[data-query-id]', invalid)
      expect(get('button[type=submit]').disabled).toBe(true)
    }
    await set('[data-query-id]', '28')
    api.get.mockResolvedValueOnce(reply({ items: [{
      transaction_id: 'TX-1', card_id: 28, transaction_type: 'Settlement', status: 'success',
      authorization_amount: '1.2300', authorization_currency: 'USD',
      settlement_amount: '7.000001', settlement_currency: 'CNY',
    }] }))
    await click('button[type=submit]')
    expect(api.get).toHaveBeenCalledExactlyOnceWith('/admin/orbitcard/transactions',
      { params: { version: 8, card_id: 28, page: 1, type: undefined } })
    expect(host.textContent).toContain('1.2300 USD')
    expect(host.textContent).toContain('7.000001 CNY')
    await click('[data-kind=flows]')
    await set('[data-flow-type]', 'refund')
    expect(host.textContent).not.toContain('TX-1')
    api.get.mockResolvedValueOnce(reply({ items: [{ order_no: 'R-1', amount: '12.0005', fee_amount: '0' }] }))
    await click('button[type=submit]')
    expect(api.get).toHaveBeenLastCalledWith('/admin/orbitcard/flows',
      { params: { version: 8, card_id: 28, page: 1, type: 'refund' } })
    expect(host.textContent).toContain('R-1')
    await set('[data-query-id]', '29')
    expect(host.textContent).not.toContain('R-1')
    expect(api.post).not.toHaveBeenCalled()
  })

  it('cannot confirm unbound tasks or a selection from a prior order list', async () => {
    render('orders', ['orders', 'orders/verify'])
    const item = { task_no: 'A', client_order_no: 'O1', plan_type: 'test' }
    api.get.mockResolvedValueOnce(reply({ items: [item] }))
    await click('[data-query-orders]')
    await click('[data-verify]')
    expect(get('[data-confirm]').disabled).toBe(false)
    api.get.mockResolvedValueOnce(reply({ items: [{ ...item, task_no: 'B', client_order_no: '' }] }))
    await click('[data-query-orders]')
    expect(host.querySelector('[data-confirm]')).toBeNull()
    expect(get('[data-verify]').disabled).toBe(true)
    expect(api.post).not.toHaveBeenCalled()
  })
})
