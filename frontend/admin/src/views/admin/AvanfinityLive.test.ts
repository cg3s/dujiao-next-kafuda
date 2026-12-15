import { createApp, nextTick } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import { merchant } from '@/api/avanfinityLive'
import { avanfinityMessages } from '@/i18n/avanfinity'
import AvanfinityLive from './components/AvanfinityLive.vue'

const api = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }))
vi.mock('@/api/client', () => ({ api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission: () => true }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn() }))
vi.mock('@/utils/confirm', () => ({ confirmAction: () => Promise.resolve(true) }))

const root = '/admin/avanfinity/live/'
const fixture = () => ({
  mode: 'read_only', version: 0, enabled: false, configured: false, readable: false,
  app_id_suffix: '', key_ready: true, sales_enabled: false, live_writes_enabled: false,
})
const response = (data: unknown) => ({ data: { data } })
const flush = async () => {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}
const label = (key: string) => i18n.global.t('avanfinity.live.' + key)
let host: HTMLElement
let teardown: (() => void) | undefined
async function render() {
  host = document.createElement('div')
  document.body.appendChild(host)
  const app = createApp(AvanfinityLive)
  app.use(i18n).mount(host)
  teardown = () => { app.unmount(); host.remove() }
  await flush()
}
function btn(key: string) {
  return Array.from(host.querySelectorAll('button')).find(button => button.textContent?.trim() === label(key))
}
const switches = () => Array.from(host.querySelectorAll<HTMLButtonElement>('[role="switch"]'))
function input(field: HTMLInputElement, value: string) {
  field.value = value
  field.dispatchEvent(new Event('input', { bubbles: true }))
}

describe('Avanfinity read-only integration', () => {
  beforeEach(() => { vi.resetAllMocks() })
  afterEach(() => { teardown?.(); teardown = undefined })

  it('does not accept a simulator, a sales mode or a write-enabled response', async () => {
    for (const patch of [{ mode: 'mock' }, { live_writes_enabled: true }, { sales_enabled: true }]) {
      api.get.mockResolvedValueOnce(response({ ...fixture(), ...patch }))
      await expect(merchant.config()).rejects.toThrow()
    }
    await expect(merchant.query('order', 1, 1, '../balance')).rejects.toThrow()
    expect(api.get).toHaveBeenCalledTimes(3)
  })

  it('saves separately, locks sales, and only fetches balance on an explicit request', async () => {
    const cfg = fixture()
    api.get.mockImplementation(async (path: string) => {
      if (path === root + 'config') return response({ ...cfg })
      if (path === root + 'balance') return response({ as_of: '2026-12-14T10:00:00Z',
        data: { balance: '12.012345', totalBalance: '13.012345', riskLockedBalance: '1', retryReservedBalance: '1' } })
      throw new Error('Unexpected API route')
    })
    api.put.mockImplementation(async (path: string, data) => {
      cfg.version++
      if (path === root + 'credentials') Object.assign(cfg, { readable: true, configured: true, app_id_suffix: 'bbbbbb' })
      else if (path === root + 'config') cfg.enabled = data.enabled
      else throw new Error('Unexpected write')
    })
    await render()
    expect(switches().every(item => item.disabled)).toBe(true)
    const id = 'app_' + 'b'.repeat(32)
    const secret = 'sk_' + 'f'.repeat(64)
    const fields = host.querySelectorAll('input')
    input(fields[0]!, id)
    input(fields[1]!, secret)
    await flush()
    btn('save')!.click()
    await flush()
    expect(api.put).toHaveBeenCalledWith(root + 'credentials', { version: 0, action: 'save', app_id: id, app_secret: secret })
    expect(host.querySelector('[type=password]')).toBeNull()
    expect(host.innerHTML).not.toContain(secret)
    expect(btn('balance')).toBeUndefined()
    switches()[0]!.click()
    await flush()
    expect(api.put).toHaveBeenLastCalledWith(root + 'config', { version: 1, enabled: true })
    expect(switches()[1]!.disabled).toBe(true)
    expect(api.get.mock.calls.every(call => call[0] === root + 'config')).toBe(true)
    btn('balance')!.click()
    await flush()
    expect(api.get).toHaveBeenLastCalledWith(root + 'balance', { params: { version: 2 } })
    expect(host.textContent).toContain('12.012345')
    switches()[0]!.click()
    await flush()
    expect(api.put).toHaveBeenLastCalledWith(root + 'config', { version: 2, enabled: false })
    expect(host.textContent).not.toContain('12.012345')
  })

  it('uses order UUIDs only and discards the old result on a failed lookup', async () => {
    const cfg = { ...fixture(), enabled: true, version: 5, configured: true, readable: true }
    const id = 'effcc320-0257-4906-8bde-40716361b32e'
    api.get.mockResolvedValue(response(cfg))
    await render()
    api.get.mockResolvedValueOnce(response({ as_of: '2026-12-14T10:00:00Z', data: {
      total: 1, list: [{ id, revision: 1, plan: 'plus', updatedAt: '2026-12-14T09:00:00Z',
        status: 'pending', operationStatus: 'PENDING', payment: { status: 'paid', targetConfirmed: false },
        processing: { active: true, status: 'waiting_upstream' } }],
    } }))
    btn('orders')!.click()
    await flush()
    expect(host.textContent).toContain(id)
    expect(host.textContent).toContain(label('states.paid'))
    expect(host.textContent).toContain(label('no'))
    api.get.mockRejectedValueOnce(new Error('failed'))
    host.querySelector<HTMLButtonElement>('article button')!.click()
    await flush()
    expect(api.get).toHaveBeenCalledWith(root + 'orders/' + id, { params: { version: 5 } })
    expect(host.textContent).not.toContain(id)
    expect(host.querySelector('[role=alert]')).not.toBeNull()
    expect(api.put).not.toHaveBeenCalled()
  })

  it('keeps all locales aligned', () => {
    const base = avanfinityMessages['zh-CN'].live
    for (const locale of Object.values(avanfinityMessages)) {
      expect(Object.keys(locale.live)).toEqual(Object.keys(base))
      expect(Object.keys(locale.live.states)).toEqual(Object.keys(base.states))
      expect(Object.keys(locale.live.amounts)).toEqual(Object.keys(base.amounts))
    }
  })
})
