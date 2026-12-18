import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, nextTick, type App } from 'vue'
import { assistantLocales, type StaffStatus } from '@/api/telegramAssistant'
import i18n from '@/i18n'
import TelegramStaffBinding from './TelegramStaffBinding.vue'

const api = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() }))
const auth = vi.hoisted(() => ({ hasPermission: vi.fn((_permission: string) => true) }))
const confirm = vi.hoisted(() => vi.fn())
vi.mock('@/api/client', () => ({ api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => auth }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn() }))
vi.mock('@/utils/confirm', () => ({ confirmAction: confirm }))

const base = '/admin/telegram-staff'
const initial = { enabled: true, can_bind: true, bot_username: 'TestBot' }
const sample = 'staff_' + 'a'.repeat(32)
const url = 'https://t.me/TestBot?start=' + sample
const telegram_id = '4567891234567'
const expires = () => new Date(Date.now() + 300000).toISOString()
const account = { telegram_id, telegram_username: 'AgentDemo', id: 23 }
const binding = {
  ...account, admin_id: 12, admin_name: '客服', created_at: '2026-05-10T08:00:00Z',
  created: true, reply: true, overdue: false,
}
const host = document.createElement('div')
let app: App
const result = (data: unknown) => ({ data: { data } })
const settle = async () => {
  await vi.advanceTimersByTimeAsync(0)
  await nextTick()
}
async function mount(overrides: Partial<StaffStatus> = {}) {
  api.get.mockResolvedValue(result({ ...initial, ...overrides }))
  document.body.appendChild(host)
  app = createApp(TelegramStaffBinding).use(i18n)
  app.mount(host)
  await settle()
}
const button = (text: string) => Array.from(host.querySelectorAll('button')).find(b => b.textContent?.trim() === text)
async function click(text: string) {
  const el = button(text)
  if (!el) throw new Error('Missing ' + text)
  el.click()
  await settle()
}
async function generate(target = url, expires_at = expires()) {
  api.post.mockResolvedValueOnce(result({ id: account.id, url: target, expires_at }))
  await click('生成绑定链接')
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.resetAllMocks()
  auth.hasPermission.mockReturnValue(true)
  i18n.global.locale.value = 'zh-CN'
})
afterEach(() => {
  app.unmount()
  host.remove()
  vi.useRealTimers()
  i18n.global.locale.value = 'zh-CN'
})

it('keeps a private start link in memory and confirms only the candidate ID after an explicit action', async () => {
  await mount()
  await generate()
  expect(api.post).toHaveBeenCalledWith(base + '/link', {})
  const anchor = host.querySelector('a')
  expect(anchor?.href).toBe(url)
  expect(anchor?.getAttribute('rel')).toContain('noreferrer')
  expect(host.textContent).not.toContain(sample)
  expect(button('确认绑定此账号')).toBeUndefined()
  expect(JSON.stringify([localStorage, sessionStorage])).not.toContain(sample)
  api.get.mockResolvedValue(result({ ...initial, pending: { ...account, expires_at: expires() } }))
  await vi.advanceTimersByTimeAsync(4100)
  expect(api.get).toHaveBeenCalledWith(base)
  expect(api.post).toHaveBeenCalledTimes(1)
  expect(host.innerHTML).not.toContain(sample)
  expect(host.textContent).toContain(telegram_id)
  expect(host.textContent).toContain('@AgentDemo')
  api.get.mockResolvedValue(result({ ...initial, binding }))
  await click('确认绑定此账号')
  expect(api.post).toHaveBeenLastCalledWith(base + '/confirm', { id: account.id, telegram_id })
  expect(host.textContent).toContain('已绑定')
  const count = api.get.mock.calls.length
  await vi.advanceTimersByTimeAsync(10000)
  expect(api.get).toHaveBeenCalledTimes(count)
})

it.each(['https://t.me/FakeBot?start=' + sample, 'https://t.me.evil.test/TestBot?start=' + sample,
  url + '&next=evil', 'javascript:alert(1)'])('never links to a malformed response %s', async target => {
  await mount()
  await generate(target)
  expect(host.querySelector('a')).toBeNull()
  expect(host.textContent).not.toContain(target)
})

it('removes the link on expiry and lets the admin clear a pending request', async () => {
  await mount()
  await generate(url, new Date(Date.now() + 500).toISOString())
  await vi.advanceTimersByTimeAsync(1001)
  expect(host.querySelector('a')).toBeNull()
  expect(host.textContent).toContain('已过期')
  await click('取消申请')
  expect(api.delete).toHaveBeenCalledWith(base)
  expect(button('生成绑定链接')).toBeDefined()
})

it('requires a fresh confirmation after a stale link error', async () => {
  const pending = { ...account, expires_at: expires() }
  await mount({ pending })
  api.post.mockRejectedValueOnce(new Error('should not leak'))
  await click('确认绑定此账号')
  expect(button('确认绑定此账号')).toBeUndefined()
  expect(host.textContent).not.toContain('should not leak')
  api.get.mockResolvedValue(result({ ...initial, pending: { ...pending, id: 108, telegram_id: '111' } }))
  await click('刷新')
  await click('确认绑定此账号')
  expect(api.post).toHaveBeenLastCalledWith(base + '/confirm', { id: 108, telegram_id: '111' })
})

it('submits only personal notification preferences and no identity or role fields', async () => {
  await mount({ binding })
  host.querySelector<HTMLButtonElement>('button[role=switch]')!.click()
  await settle()
  await click('保存提醒偏好')
  expect(api.put).toHaveBeenCalledWith(base, { created: false, reply: true, overdue: false })
})

it('allows an existing admin to unlink while disabled but only after confirmation', async () => {
  await mount({ enabled: false, binding })
  expect(host.querySelector('[role=switch]')).toBeNull()
  confirm.mockResolvedValueOnce(false)
  await click('解除绑定')
  expect(api.delete).not.toHaveBeenCalled()
  api.get.mockResolvedValue(result({ ...initial, enabled: false }))
  confirm.mockResolvedValueOnce(true)
  await click('解除绑定')
  expect(api.delete).toHaveBeenCalledWith(base)
  expect(host.textContent).not.toContain(telegram_id)
  expect(button('生成绑定链接')).toBeUndefined()
})

it('does not show linking when the current account lacks ticket permissions', async () => {
  await mount({ can_bind: false })
  expect(button('生成绑定链接')).toBeUndefined()
  expect(host.textContent).toContain('缺少处理工单')
})

it.each(assistantLocales)('respects limited roles and translates preferences in %s', async lang => {
  i18n.global.locale.value = lang
  auth.hasPermission.mockImplementation(key => key.startsWith('GET:'))
  await mount({ binding })
  expect(host.querySelector<HTMLButtonElement>('button[role=switch]')?.disabled).toBe(true)
  expect(button(i18n.global.t('telegramStaff.unlink'))).toBeUndefined()
  expect(host.textContent).not.toContain('telegramStaff.')
  expect(host.textContent).not.toContain('tickets.service.')
})
