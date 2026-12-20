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
  credentials_configured: false, key_ready: true,
  enabled: false, mode: 'production', version: 7, detail_reconcile_enabled: false, card_operations_enabled: false,
  read_ready: false, detail_ready: false, sales_enabled: false, live_writes: false, card_operations_ready: false,
  blockers: ['scoped_authorization', 'card_spend_cap', 'regional_quote'], allowed_actions: [], max_amount: '',
}
const active = {
  ...config, credentials_configured: true, enabled: true, read_ready: true, detail_ready: true,
  live_writes: true, card_operations_enabled: true, card_operations_ready: true,
  allowed_actions: ['create', 'recharge', 'refund', 'freeze', 'delete'], max_amount: '100.00',
}
const op = {
  id: 3, action: 'create', product_code: 'P-1', amount: '15.00', actor: 1, approver: 0,
  status: 'awaiting_approval', can_reconcile: false, can_approve: true,
}
const operations = '/admin/orbitcard/card-operations'
const reply = (data: unknown) => ({ data: { data } })
const cache = {
  policy_version: 1, ttl_seconds: 3600, refresh_interval_seconds: -1, status: 'fresh', refreshing: false,
  synced_at: '2026-01-01T00:00:00Z', last_attempt_at: '2026-01-01T00:00:00Z', expires_at: '2026-01-01T01:00:00Z',
}
const pricing = {
  version: 2, sales_enabled: false, card_product_code: '', accounts_per_card: 3,
  service_fee_usdt: '', open_card_fee: '', recharge_fee_percent: '', payment_fee_percent: '0',
}
const direct = { pricing, options: [], ready: false, sales_effective: false }
const catalog = {
  cache,
  plans: {
    fetched_at: '2026-01-01T00:00:00Z',
    data: { enabled: true, tier_name: '', plans: [{ name: 'Plus', type: 'plus', service_code: 'chatgpt', fee_configured: true, service_fee: '0.15' }] },
  },
  products: null, regions: {}, failed: { plans: false, products: false, regions: [] },
}
const snapshot = { fetched_at: '2026-01-02T03:04:05Z', data: { available_balance: '72.05', updated_at: '2026-01-01T01:01:01Z' } }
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
  requests.get.mockImplementation(async (url: string) => {
    if (url.endsWith('/catalog')) return reply(catalog)
    if (url.endsWith('/direct-catalog')) return reply(direct)
    if (url.endsWith('/snapshot')) return reply(snapshot)
    throw new Error('Unexpected automatic request: ' + url)
  })
})
afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
})

describe('OrbitCard admin', () => {
  it('starts closed without automatic supplier calls or sales controls', async () => {
    await mount()
    expect(requests.get).toHaveBeenCalledTimes(1)
    expect(requests.get).toHaveBeenCalledWith('/admin/orbitcard/config')
    expect(host.querySelectorAll('[role=switch]')).toHaveLength(3)
    expect(host.querySelectorAll('[role=switch]:disabled')).toHaveLength(3)
    expect(host.querySelectorAll('input[type=password]:enabled')).toHaveLength(2)
    expect(host.textContent).not.toContain('ORBITCARD_')
    expect(host.querySelectorAll('[data-tab]')).toHaveLength(4)
    expect(get('[data-save]').disabled).toBe(true)
    expect(get('[data-test-connection]').disabled).toBe(true)
    expect(get('[data-sync]').disabled).toBe(true)
    await click('[data-tab=orders]')
    expect(host.querySelector('[data-query-orders]')).toBeNull()
    expect(requests.get).toHaveBeenCalledTimes(1)
    expect(requests.put).not.toHaveBeenCalled()
    expect(requests.post).not.toHaveBeenCalled()
  })

  it('turns off checks and writes when disabling the connection and retains untouched credentials', async () => {
    await mount({ ...active, detail_ready: true, detail_reconcile_enabled: true })
    await click('[data-read]')
    requests.put.mockResolvedValueOnce(reply({ ...config, version: 8 }))
    await click('[data-save]')
    expect(requests.put).toHaveBeenCalledWith('/admin/orbitcard/config',
      { mode: 'production', enabled: false, detail_reconcile_enabled: false, card_operations_enabled: false, version: 7,
        allowed_actions: active.allowed_actions, max_amount: active.max_amount })
  })

  it('allows a credential pair and read grants in one save, then clears the inputs without querying upstream', async () => {
    await mount()
    const credentials = { api_key: 'local-id', api_secret: 'local-test' }
    await input('[data-api-key]', credentials.api_key)
    expect(get('[data-save]').disabled).toBe(true)
    for (const invalid of ['trailing ', 'white space', 'a'.repeat(1025)]) {
      await input('[data-api-secret]', invalid)
      expect(get('[data-read]').disabled).toBe(true)
      expect(get('[data-save]').disabled).toBe(true)
    }
    await input('[data-api-secret]', credentials.api_secret)
    await click('[data-read]')
    await click('[data-detail]')
    expect(get('[data-writes]').disabled).toBe(true)
    const settings = { mode: 'production', enabled: true, detail_reconcile_enabled: true, card_operations_enabled: false,
      allowed_actions: [], max_amount: '' }
    requests.put.mockResolvedValueOnce(reply({ ...config, ...settings, version: 8, credentials_configured: true, read_ready: true, detail_ready: true }))
    await click('[data-save]')
    expect(requests.put).toHaveBeenCalledExactlyOnceWith('/admin/orbitcard/config', { ...settings, ...credentials, version: 7 })
    expect(get('[data-api-key]').value).toBe('')
    expect(get('[data-api-secret]').value).toBe('')
    expect(get('[data-api-secret]').getAttribute('placeholder')).toContain('•••')
    expect(host.innerHTML).not.toContain(credentials.api_secret)
    expect(requests.get.mock.calls.map(call => call[0])).toEqual([
      '/admin/orbitcard/config', '/admin/orbitcard/snapshot', '/admin/orbitcard/catalog', '/admin/orbitcard/direct-catalog',
    ])
    expect(requests.post).not.toHaveBeenCalled()
  })

  it('disables card operations during credential rotation and discards a cancelled draft', async () => {
    await mount(active)
    await input('[data-api-secret]', 'test-secret')
    expect(get('[data-save]').disabled).toBe(true)
    await click('[data-cancel]')
    expect(get('[data-api-secret]').value).toBe('')
    expect(get('[data-writes]').getAttribute('aria-checked')).toBe('true')
    await input('[data-api-key]', 'test-key')
    await input('[data-api-secret]', 'test-secret')
    expect(get('[data-writes]').disabled).toBe(true)
    expect(get('[data-writes]').getAttribute('aria-checked')).toBe('false')
    requests.put.mockResolvedValueOnce(reply({ ...active, live_writes: false, card_operations_enabled: false, version: 8 }))
    await click('[data-save]')
    expect(requests.put).toHaveBeenCalledExactlyOnceWith('/admin/orbitcard/config', expect.objectContaining({
      api_key: 'test-key', api_secret: 'test-secret', card_operations_enabled: false,
    }))
    expect(get('[data-writes]').disabled).toBe(false)
  })

  it('requires confirmation before clearing credentials, connection, policy and all grants', async () => {
    await mount({ ...active, detail_reconcile_enabled: true })
    await click('[data-clear-credentials]')
    document.querySelector<HTMLButtonElement>('[data-cancel-clear]')!.click()
    await flush()
    expect(requests.put).not.toHaveBeenCalled()
    await click('[data-clear-credentials]')
    requests.put.mockResolvedValueOnce(reply({ ...config, version: 8 }))
    document.querySelector<HTMLButtonElement>('[data-confirm-clear]')!.click()
    await flush()
    expect(requests.put).toHaveBeenCalledExactlyOnceWith('/admin/orbitcard/config', {
      mode: 'production', version: 7, clear_credentials: true, enabled: false, detail_reconcile_enabled: false,
      card_operations_enabled: false, allowed_actions: [], max_amount: '',
    })
    expect(host.querySelector('[data-clear-credentials]')).toBeNull()
    expect(get('[data-read]').disabled).toBe(true)
  })

  it('fails closed on missing site encryption key and still allows clearing stored credentials', async () => {
    await mount({ key_ready: false, credentials_configured: true })
    expect(get('[data-api-key]').disabled).toBe(true)
    expect(get('[data-api-secret]').disabled).toBe(true)
    expect(get('[data-clear-credentials]').disabled).toBe(false)
    expect(host.textContent).toContain('app.secret_key')
    expect(get('[data-read]').disabled).toBe(true)
  })

  it('allows a disabled policy to be prepared independently with exact limit validation', async () => {
    await mount()
    expect(get('[data-max-amount]').disabled).toBe(true)
    await click('[data-allow-action=refund]')
    for (const invalid of ['', '0', '0.00', '1e3', '01', '-10', '1234567890123', '1.001']) {
      await input('[data-max-amount]', invalid)
      expect(get('[data-save]').disabled).toBe(true)
    }
    await input('[data-max-amount]', '0.01')
    await click('[data-allow-action=refund]')
    expect(get('[data-max-amount]').value).toBe('')
    expect(get('[data-save]').disabled).toBe(true)
    await click('[data-allow-action=refund]')
    await input('[data-max-amount]', '999999999999.99')
    const policy = { allowed_actions: ['refund'], max_amount: '999999999999.99' }
    requests.put.mockResolvedValueOnce(reply({ ...config, ...policy, version: 8 }))
    await click('[data-save]')
    expect(requests.put).toHaveBeenCalledExactlyOnceWith('/admin/orbitcard/config', {
      mode: 'production', version: 7, enabled: false, detail_reconcile_enabled: false, card_operations_enabled: false, ...policy,
    })
    expect(get('[data-save]').disabled).toBe(true)
  })

  it('shows the updated limit and permissions before confirming changes to a live policy', async () => {
    await mount(active)
    await click('[data-allow-action=unfreeze]')
    await input('[data-max-amount]', '12.34')
    await click('[data-save]')
    expect(requests.put).not.toHaveBeenCalled()
    const dialog = document.querySelector('[role=dialog]')
    expect(dialog?.textContent).toContain('12.34')
    expect(dialog?.textContent).toContain(i18n.global.t('orbitcard.unfreeze'))
    const policy = { allowed_actions: ['create', 'recharge', 'refund', 'freeze', 'unfreeze', 'delete'], max_amount: '12.34' }
    requests.put.mockResolvedValueOnce(reply({ ...active, ...policy, version: 8 }))
    document.querySelector<HTMLButtonElement>('[data-confirm-writes]')!.click()
    await flush()
    expect(requests.put).toHaveBeenCalledExactlyOnceWith('/admin/orbitcard/config', {
      mode: 'production', version: 7, enabled: true, detail_reconcile_enabled: false, card_operations_enabled: true,
      confirm_card_operations: true, ...policy,
    })
  })

  it('requires independent opt-ins for card writes and billable order verification', async () => {
    await mount({ ...active, enabled: false, card_operations_enabled: false, live_writes: false })
    expect(get('[data-writes]').disabled).toBe(true)
    await click('[data-read]')
    expect(get('[data-writes]').getAttribute('aria-checked')).toBe('false')
    expect(get('[data-detail]').getAttribute('aria-checked')).toBe('false')
    await click('[data-writes]')
    expect(host.textContent).toContain(i18n.global.t('orbitcard.realWarning'))
    requests.put.mockResolvedValueOnce(reply(active))
    await click('[data-save]')
    expect(requests.put).not.toHaveBeenCalled()
    const confirmWrites = document.querySelector<HTMLButtonElement>('[data-confirm-writes]')
    expect(confirmWrites).not.toBeNull()
    confirmWrites!.click()
    await flush()
    expect(requests.put).toHaveBeenCalledWith('/admin/orbitcard/config',
      { mode: 'production', enabled: true, detail_reconcile_enabled: false, card_operations_enabled: true, version: 7,
        allowed_actions: active.allowed_actions, max_amount: active.max_amount, confirm_card_operations: true })
    expect(requests.post).not.toHaveBeenCalled()
  })

  it('rejects sales, incomplete write grants and unexpected environments', async () => {
    for (const change of [{ sales_enabled: true }, { live_writes: true }, { mode: 'sandbox' }]) {
      requests.get.mockResolvedValueOnce(reply({ ...config, ...change }))
      await expect(orbit.config()).rejects.toThrow()
    }
  })

  it('loads only local snapshots and never reports a connection until a successful balance test', async () => {
    await mount({ enabled: true, read_ready: true })
    expect(requests.get).toHaveBeenCalledTimes(4)
    expect(requests.get).toHaveBeenCalledWith('/admin/orbitcard/direct-catalog')
    expect(requests.get).toHaveBeenCalledWith('/admin/orbitcard/catalog', { params: { version: 7 } })
    expect(requests.get).toHaveBeenCalledWith('/admin/orbitcard/snapshot', {
      params: { version: 7, resource: 'balance', optional: 1 },
    })
    expect(get('[data-balance]').textContent).toBe('72.05')
    expect(get('[data-connection]').textContent).toContain(i18n.global.t('orbitcard.untested'))
    expect(host.textContent).toContain('Plus')
    requests.get.mockResolvedValueOnce(reply({ available_balance: '10000.00000001' }))
    await click('[data-test-connection]')
    expect(requests.get).toHaveBeenLastCalledWith('/admin/orbitcard/balance', { params: { version: 7 } })
    expect(get('[data-connection]').textContent).toContain(i18n.global.t('orbitcard.connected'))
    expect(get('[data-balance]').textContent).toBe('10,000.00000001')
    requests.get.mockRejectedValueOnce(new Error('timeout'))
    await click('[data-test-connection]')
    expect(get('[data-connection]').textContent).toContain(i18n.global.t('orbitcard.connectionFailed'))
    expect(requests.post).not.toHaveBeenCalled()
  })

  it('saves the cache independently of connection and manual sync permissions using both revisions', async () => {
    access.mockImplementation(permission => !permission.startsWith('POST:') && permission !== 'PUT:/admin/orbitcard/config')
    await mount(active)
    expect(host.querySelector('[data-sync]')).toBeNull()
    expect(get('[data-cache-mode=manual]').getAttribute('aria-pressed')).toBe('true')
    expect(get('[data-cache-ttl]').value).toBe('3600')
    expect(get('[data-cache-save]').disabled).toBe(true)
    await click('[data-cache-mode=fixed]')
    for (const invalid of ['59', '86401', '60.9', '1e3']) {
      await input('[data-cache-interval]', invalid)
      expect(get('[data-cache-save]').disabled).toBe(true)
    }
    await input('[data-cache-interval]', '60')
    await input('[data-cache-ttl]', '0')
    expect(get('[data-cache-save]').disabled).toBe(true)
    await input('[data-cache-ttl]', '86400')
    const policy = { ...cache, policy_version: 2, ttl_seconds: 86400, refresh_interval_seconds: 60 }
    requests.put.mockResolvedValueOnce(reply({ ...catalog, cache: policy }))
    await click('[data-cache-save]')
    expect(requests.put).toHaveBeenCalledExactlyOnceWith('/admin/orbitcard/catalog/cache',
      { version: 7, policy_version: 1, ttl_seconds: 86400, refresh_interval_seconds: 60 })
    expect(get('[data-cache-save]').disabled).toBe(true)
    await click('[data-cache-mode=before]')
    requests.put.mockResolvedValueOnce(reply({ ...catalog, cache: { ...policy, policy_version: 3, refresh_interval_seconds: 0 } }))
    await click('[data-cache-save]')
    expect(requests.put).toHaveBeenLastCalledWith('/admin/orbitcard/catalog/cache',
      { version: 7, policy_version: 2, ttl_seconds: 86400, refresh_interval_seconds: 0 })
    expect(requests.get.mock.calls.filter(([url]) => url !== '/admin/orbitcard/direct-catalog')).toHaveLength(3)
    expect(requests.post).not.toHaveBeenCalled()
  })

  it('keeps credential edits intact while reloading local status and blocks sync during supplier cooldown', async () => {
    await mount(active)
    await click('[data-cache-mode=before]')
    await input('[data-api-key]', 'draft-key')
    expect(get('[data-cache-save]').disabled).toBe(true)
    const retry_at = new Date(Date.now() + 60000).toISOString()
    requests.get.mockResolvedValueOnce(reply({ ...catalog, cache: { ...cache, status: 'partial', retry_at, next_refresh_at: retry_at } }))
    await click('[data-cache-reload]')
    expect(requests.get.mock.calls.slice(-2)[0]).toEqual(['/admin/orbitcard/catalog', { params: { version: 7 } }])
    expect(requests.get).toHaveBeenLastCalledWith('/admin/orbitcard/direct-catalog')
    expect(get('[data-api-key]').value).toBe('draft-key')
    expect(get('[data-cache-mode=before]').getAttribute('aria-pressed')).toBe('true')
    await click('[data-cancel]')
    expect(get('[data-sync]').disabled).toBe(true)
    expect(get('[data-catalog-cache]').textContent).toContain(i18n.global.t('orbitcard.cachePartial'))
    expect(get('[data-catalog-cache]').textContent).toContain(i18n.global.t('orbitcard.cacheKept'))
    expect(host.querySelectorAll('[data-catalog-cache] time')).toHaveLength(4)
    await click('[data-cache-reload]')
    expect(get('[data-sync]').disabled).toBe(false)
    expect(requests.post).not.toHaveBeenCalled()
    expect(requests.put).not.toHaveBeenCalled()
  })

  it('shows read-only cache status without the cache policy permission', async () => {
    access.mockImplementation(permission => permission !== 'PUT:/admin/orbitcard/catalog/cache')
    await mount(active)
    expect(get('[data-cache-ttl]').disabled).toBe(true)
    expect(get('[data-cache-mode=fixed]').disabled).toBe(true)
    expect(host.querySelector('[data-cache-save]')).toBeNull()
    expect(get('[data-sync]').disabled).toBe(false)
  })

  it('pins a manual catalog sync to the displayed version and keeps old entries with a warning on partial failure', async () => {
    await mount(active)
    requests.post.mockResolvedValueOnce(reply({ ...catalog, failed: { plans: true, products: false, regions: [] } }))
    await click('[data-sync]')
    expect(requests.post).toHaveBeenCalledExactlyOnceWith('/admin/orbitcard/catalog/sync', { version: 7 })
    expect(host.textContent).toContain(i18n.global.t('orbitcard.catalogStale'))
    expect(host.textContent).toContain('Plus')
    await click('[data-read]')
    expect(get('[data-sync]').disabled).toBe(true)
    expect(get('[data-tab=orders]').disabled).toBe(true)
  })

  it('keeps catalog and order data out of a finance-only view', async () => {
    access.mockImplementation(p => /\/(balance|config|flows|transactions|card-operations)$/.test(p) && p.startsWith('GET:'))
    await mount(active)
    expect(requests.get).toHaveBeenCalledTimes(1)
    expect(host.querySelector('[data-tab=orders]')).toBeNull()
    expect(host.querySelector('[data-plan-count]')).toBeNull()
    expect(host.querySelector('[data-sync]')).toBeNull()
    expect(host.querySelector('[data-save]')).toBeNull()
    expect(get('[data-api-key]').disabled).toBe(true)
    expect(get('[data-api-secret]').disabled).toBe(true)
    expect(get('[data-max-amount]').disabled).toBe(true)
    expect(get('[data-allow-action=create]').disabled).toBe(true)
    expect(host.querySelector('[data-clear-credentials]')).toBeNull()
    await click('[data-tab=money]')
    requests.get.mockResolvedValueOnce(reply({ available_balance: '0.00' }))
    await click('[data-query-balance]')
    expect(get('[data-balance]').textContent).toBe('0.00')
  })

  it('only verifies a listed task after explicit confirmation and pins both requests to the displayed version', async () => {
    await mount({ enabled: true, read_ready: true, detail_ready: true, detail_reconcile_enabled: true })
    await click('[data-tab=orders]')
    requests.get.mockResolvedValueOnce(reply({ items: [{ client_order_no: 'D1', task_no: 'S1', plan_type: 'test', status: 'succeeded' }] }))
    await click('[data-query-orders]')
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

  async function ledger(items: object[] = [op], admin = 2) {
    requests.get.mockResolvedValueOnce(reply({ items, admin_id: admin }))
    await click('[data-tab=ledger]')
    expect(requests.get).toHaveBeenLastCalledWith(operations, { params: { version: 7, page: 1 } })
  }
  async function input(selector: string, value: string) {
    const control = get(selector)
    control.value = value
    control.dispatchEvent(new Event(control.tagName === 'SELECT' ? 'change' : 'input'))
    await flush()
  }
  async function confirm() {
    const button = document.querySelector<HTMLButtonElement>('[data-confirm-decision]')
    expect(button).not.toBeNull()
    button!.click()
    await flush()
  }

  it('does not let the requester approve or reject their own request', async () => {
    await mount(active)
    await ledger([op], 1)
    expect(host.querySelector('[data-decision]')).toBeNull()
    expect(host.textContent).toContain(i18n.global.t('orbitcard.noSelfReview'))
  })

  it('requires explicit approval with the target and real debit impact, no retry on ambiguous response', async () => {
    access.mockImplementation(key => !key.includes('POST') || key.endsWith('/approve'))
    await mount(active)
    await ledger()
    expect(host.querySelector('[data-request]')).toBeNull()
    await click('[data-decision=approve]')
    expect(requests.post).not.toHaveBeenCalled()
    const text = document.querySelector('[role=dialog]')?.textContent
    expect(text).toContain('P-1')
    expect(text).toContain('15.00')
    expect(text).toContain(i18n.global.t('orbitcard.createEffect'))
    requests.post.mockRejectedValueOnce(new Error('no response'))
    await confirm()
    expect(requests.post).toHaveBeenCalledExactlyOnceWith(operations + '/3/approve', { version: 7, confirmed: true })
    expect(host.querySelector('[data-decision]')).toBeNull()
  })

  it('allows rejection only when disconnected', async () => {
    await mount({ read_ready: true })
    await ledger()
    expect(host.querySelector('[data-request]')).toBeNull()
    expect(host.querySelector('[data-decision=approve]')).toBeNull()
    await click('[data-decision=reject]')
    requests.post.mockResolvedValueOnce(reply({ ...op, status: 'rejected' }))
    await confirm()
    expect(requests.post).toHaveBeenCalledExactlyOnceWith(operations + '/3/reject', { version: 7, confirmed: true })
    expect(host.querySelector('[data-decision]')).toBeNull()
  })

  it('keeps stale approvals and unresolved closures locked for manual review', async () => {
    await mount(active)
    await ledger([{ ...op, can_approve: false }, { ...op, id: 4, action: 'delete', status: 'uncertain', card_id: 11 }])
    expect(host.querySelector('[data-decision=approve]')).toBeNull()
    expect(host.querySelector('[data-decision=reconcile]')).toBeNull()
    expect(host.textContent).toContain(i18n.global.t('orbitcard.manualCheck'))
    expect(requests.post).not.toHaveBeenCalled()
  })

  it('only the original finance approver can replay issuance, with a charge warning', async () => {
    const processing = { ...op, status: 'processing', approver: 2, can_reconcile: true }
    await mount(active)
    await ledger([processing], 3)
    expect(host.querySelector('[data-decision]')).toBeNull()
    expect(host.querySelector('[data-issuance-fees]')).toBeNull()
    requests.get.mockResolvedValueOnce(reply({ items: [processing], admin_id: 2 }))
    await click('[data-refresh]')
    await click('[data-decision=replay]')
    expect(document.querySelector('[role=dialog]')?.textContent).toContain(i18n.global.t('orbitcard.replayHint'))
    expect(requests.post).not.toHaveBeenCalled()
    const issued = { ...processing, status: 'succeeded', can_reconcile: false, fee_amount: '0.50', total_debit_amount: '15.50' }
    requests.post.mockResolvedValueOnce(reply({ ...issued, open_card_fee: '0.50000000', recharge_fee: '0' }))
    await confirm()
    expect(requests.post).toHaveBeenCalledExactlyOnceWith(operations + '/3/replay', { version: 7, confirmed: true })
    expect(host.querySelector('[data-decision]')).toBeNull()
    const fees = () => Array.from(host.querySelectorAll('[data-issuance-fees] dd'), el => el.textContent)
    expect(fees()).toEqual(['0.50000000', '0', '0.50', '15.50'])
    requests.get.mockResolvedValueOnce(reply({ items: [{ ...issued, id: 4 }], admin_id: 2 }))
    await click('[data-refresh]')
    const missing = i18n.global.t('orbitcard.ledgerFeeMissing')
    expect(fees()).toEqual([missing, missing, '0.50', '15.50'])
  })

  it('never replays a non-issuance action, and waits for server reconciliation eligibility', async () => {
    const processing = { ...op, action: 'recharge', card_id: 11, status: 'uncertain', approver: 2, can_reconcile: true }
    await mount(active)
    await ledger([processing, { ...processing, id: 4, can_reconcile: false }])
    expect(host.querySelectorAll('[data-decision]')).toHaveLength(1)
    await click('[data-decision=reconcile]')
    requests.post.mockResolvedValueOnce(reply({ ...processing, status: 'succeeded', can_reconcile: false }))
    await confirm()
    expect(requests.post).toHaveBeenCalledExactlyOnceWith(operations + '/3/reconcile', { version: 7, confirmed: true })
  })

  it('only offers allowed actions and validates exact amount and ID before sending one request', async () => {
    access.mockImplementation(key => !key.endsWith('/approve') && !key.endsWith('/reject'))
    await mount(active)
    await ledger()
    expect(host.querySelector('[data-decision]')).toBeNull()
    expect(host.querySelector('[value="unfreeze"]')).toBeNull()
    await input('[data-action]', 'recharge')
    await input('[data-card-id]', '9007199254740992')
    await input('[data-amount]', '20')
    expect(get('[type=submit]').disabled).toBe(true)
    await input('[data-card-id]', '9')
    for (const invalid of ['0.00', '-1', '1e1', '12.345', '100.01']) {
      await input('[data-amount]', invalid)
      expect(get('[type=submit]').disabled).toBe(true)
    }
    await input('[data-amount]', '100.00')
    requests.post.mockResolvedValueOnce(reply({ ...op, id: 6, actor: 2, action: 'recharge', card_id: 9, amount: '100.00' }))
    await click('[type=submit]')
    expect(requests.post).toHaveBeenCalledExactlyOnceWith(operations,
      { version: 7, action: 'recharge', card_id: 9, amount: '100.00', request_id: expect.stringMatching(/^[a-f0-9-]{36}$/) })
    expect(host.querySelector('[data-amount]')).toBeNull()
  })

  it('preserves the request ID after an uncertain submission and a manual refresh', async () => {
    await mount(active)
    await ledger([])
    await input('[data-action]', 'create')
    await input('[data-product]', 'P-1')
    await input('[data-amount]', '15.00')
    requests.post.mockRejectedValueOnce(new Error('no response'))
    await click('[type=submit]')
    expect(requests.post).toHaveBeenCalledTimes(1)
    expect(get('[type=submit]').disabled).toBe(true)
    requests.get.mockResolvedValueOnce(reply({ items: [], admin_id: 2 }))
    await click('[data-refresh]')
    requests.post.mockResolvedValueOnce(reply({ ...op, actor: 2 }))
    await click('[type=submit]')
    expect(requests.post.mock.calls[0]).toEqual(requests.post.mock.calls[1])
  })

  it('saves pricing separately from connection and live card permissions with explicit zero and inherited fees', async () => {
    await mount(active)
    expect(get('#oc-sales').getAttribute('aria-checked')).toBe('false')
    expect(get('[data-save-pricing]').disabled).toBe(true)
    expect(get('#oc-shares').value).toBe('3')
    await click('#oc-sales')
    expect(host.textContent).toContain(i18n.global.t('orbitcard.salesHint'))
    expect(get('[data-save]').disabled).toBe(true)
    await input('#oc-open_card_fee', '0')
    for (const invalid of ['1e2', '-2', '100001', '0.0000001']) {
      await input('#oc-service_fee_usdt', invalid)
      expect(get('[data-save-pricing]').disabled).toBe(true)
    }
    await input('#oc-service_fee_usdt', '0.120001')
    for (const invalid of ['-2', '100.01', '0.001', '']) {
      await input('#oc-payment_fee_percent', invalid)
      expect(get('[data-save-pricing]').disabled).toBe(true)
    }
    await input('#oc-payment_fee_percent', '0.35')
    const expected = { ...pricing, sales_enabled: true, service_fee_usdt: '0.120001', open_card_fee: '0', payment_fee_percent: '0.35' }
    requests.put.mockResolvedValueOnce(reply({ ...expected, version: 3 }))
    await click('[data-save-pricing]')
    expect(requests.put).toHaveBeenCalledExactlyOnceWith('/admin/orbitcard/pricing', expected)
    expect(get('[data-pricing-pending]').textContent).toContain(i18n.global.t('kafuda.config.catalog.feeSaved'))
    expect(get('[data-save-pricing]').disabled).toBe(true)
    expect(requests.post).not.toHaveBeenCalled()
    expect(get('[data-writes]').getAttribute('aria-checked')).toBe('true')
    await input('#oc-open_card_fee', '')
    await input('#oc-recharge_fee_percent', '0')
    requests.put.mockResolvedValueOnce(reply({ ...expected, version: 4, open_card_fee: '', recharge_fee_percent: '0' }))
    await click('[data-save-pricing]')
    expect(requests.put).toHaveBeenLastCalledWith('/admin/orbitcard/pricing', {
      ...expected, version: 3, open_card_fee: '', recharge_fee_percent: '0',
    })
  })

  it('does not allow pricing updates with catalog and connection permissions alone', async () => {
    access.mockImplementation(permission => permission !== 'PUT:/admin/orbitcard/pricing')
    await mount(active)
    expect(get('#oc-sales').disabled).toBe(true)
    expect(get('#oc-service_fee_usdt').disabled).toBe(true)
    expect(host.querySelector('[data-save-pricing]')).toBeNull()
    expect(requests.put).not.toHaveBeenCalled()
  })

  it('has the same keys for all admin locales', () => {
    for (const locale of Object.values(orbitcardMessages)) {
      expect(Object.keys(locale).sort()).toEqual(Object.keys(orbitcardMessages['en-US']).sort())
    }
  })
})
