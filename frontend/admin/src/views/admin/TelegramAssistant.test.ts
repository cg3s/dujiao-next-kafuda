import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, nextTick, type App } from 'vue'
import i18n from '@/i18n'
import { assistantLocales, staffDefaults, type AssistantSettings } from '@/api/telegramAssistant'
import TelegramAssistant from './TelegramAssistant.vue'

const api = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() }))
const confirm = vi.hoisted(() => vi.fn())
const auth = vi.hoisted(() => ({ hasPermission: vi.fn((_permission: string) => true) }))
vi.mock('@/api/client', () => ({ api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => auth }))
vi.mock('@/stores/siteBrand', () => ({ useSiteBrandStore: () => ({ brand: { site_url: 'https://shop.example.test/' } }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn() }))
vi.mock('@/utils/confirm', () => ({ confirmAction: confirm }))

const base = '/admin/settings/telegram-assistant'
const initial: AssistantSettings = {
  ...staffDefaults,
  enabled: false, site_url: '', notifications_enabled: false,
  welcome: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
  bot_username: '', bot_token_configured: false, status: 'disabled',
}
const result = (data: unknown) => ({ data: { data } })
const host = document.createElement('div')
let app: App
const flush = async () => {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}
async function mount(data: Partial<AssistantSettings> = {}, staffPanel = false) {
  document.body.appendChild(host)
  api.get.mockResolvedValue(result({ ...initial, ...data }))
  app = createApp(TelegramAssistant, { staffPanel }).use(i18n)
  app.component('RouterLink', { template: '<a><slot /></a>' })
  app.mount(host)
  await flush()
}
const submit = () => host.querySelector<HTMLButtonElement>('button[type=submit]')
const token = () => host.querySelector<HTMLInputElement>('#assistant-token')!
const button = (label: string) => Array.from(host.querySelectorAll('button')).find(b => b.textContent?.trim() === label)
async function click(label: string) {
  const el = button(label)
  if (!el) throw new Error('Missing ' + label)
  el.click()
  await flush()
}
async function write(field: string, value: string) {
  const input = host.querySelector<HTMLInputElement>('#assistant-' + field)!
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
}
async function toggle(index: number) {
  host.querySelectorAll<HTMLButtonElement>('button[role=switch]')[index]!.click()
  await flush()
}

beforeEach(() => {
  vi.resetAllMocks()
  auth.hasPermission.mockReturnValue(true)
  i18n.global.locale.value = 'zh-CN'
})
afterEach(() => {
  app.unmount()
  host.remove()
  i18n.global.locale.value = 'zh-CN'
})

it('uses dedicated endpoints, checks a new token without saving, and clears it on save', async () => {
  await mount()
  expect(api.get).toHaveBeenCalledWith(base)
  expect(token().type).toBe('password')
  expect(button('测试连接')?.disabled).toBe(true)
  expect(submit()?.disabled).toBe(true)
  await toggle(0)
  expect(host.textContent).toContain('启用前请填写')
  await write('token', '  demo-token  ')
  expect(submit()?.disabled).toBe(true)
  await click('使用站点地址')
  api.post.mockResolvedValue(result({ bot_username: 'DemoBot', webhook_active: false }))
  await click('测试连接')
  expect(api.post).toHaveBeenCalledWith(base + '/test', { bot_token: 'demo-token' })
  expect(api.put).not.toHaveBeenCalled()
  expect(host.textContent).toContain('@DemoBot')
  expect(host.textContent).not.toContain('demo-token')
  await toggle(1)
  await write('welcome', '<b>您好</b>')
  expect(host.querySelector('aside b')).toBeNull()
  await click('英文')
  await write('welcome', 'Hello!')
  const config = {
    ...staffDefaults,
    enabled: true, site_url: 'https://shop.example.test', notifications_enabled: true,
    welcome: { 'zh-CN': '<b>您好</b>', 'zh-TW': '', 'en-US': 'Hello!' },
  }
  api.put.mockResolvedValue(result({
    ...config, bot_username: 'DemoBot', bot_token_configured: true, status: 'running',
  }))
  await click('保存配置')
  expect(api.put).toHaveBeenCalledWith(base, { ...config, bot_token: 'demo-token' })
  expect(token().value).toBe('')
  expect(submit()?.disabled).toBe(true)
  expect(host.querySelector('a[href="https://t.me/DemoBot"]')?.getAttribute('rel')).toContain('noopener')
})

it('retains stored credentials and does not submit runtime data', async () => {
  await mount({ bot_token_configured: true, site_url: 'https://shop.example.test', bot_username: 'DemoBot' })
  api.post.mockResolvedValue(result({ bot_username: 'DemoBot', webhook_active: true }))
  await click('测试连接')
  expect(api.post).toHaveBeenCalledWith(base + '/test', { bot_token: '' })
  expect(host.textContent).toContain('已配置 Webhook')
  await toggle(0)
  expect(submit()?.disabled).toBe(true)
  await toggle(0)
  await write('welcome', '您好')
  api.put.mockResolvedValue(result(initial))
  await click('保存配置')
  expect(api.put).toHaveBeenCalledWith(base, {
    ...staffDefaults,
    enabled: false, notifications_enabled: false, bot_token: '', site_url: 'https://shop.example.test',
    welcome: { ...initial.welcome, 'zh-CN': '您好' },
  })
})

it('refreshes status without losing a draft and never displays raw failures', async () => {
  await mount()
  await write('token', 'draft-only')
  await write('welcome', 'Keep this')
  api.get.mockResolvedValue(result({
    ...initial, status: 'error', last_error: 'unsafe-debug-value', bot_username: 'unexpected/external/url',
  }))
  await click('刷新状态')
  expect(host.textContent).toContain('连接异常')
  expect(host.textContent).not.toContain('unsafe-debug-value')
  expect(host.textContent).not.toContain('unexpected/external/url')
  expect(token().value).toBe('draft-only')
  expect(host.querySelector('textarea')?.value).toBe('Keep this')
  api.put.mockRejectedValueOnce(new Error('failure'))
  await click('保存配置')
  expect(host.querySelector('textarea')?.value).toBe('Keep this')
  await click('重置')
  expect(token().value).toBe('')
  expect(submit()?.disabled).toBe(true)
})

it('invalidates the probe result when the draft token changes', async () => {
  await mount({ bot_token_configured: true })
  api.post.mockResolvedValue(result({ bot_username: 'FirstBot', webhook_active: true }))
  await click('测试连接')
  expect(host.textContent).toContain('@FirstBot')
  await write('token', 'replacement')
  expect(host.textContent).not.toContain('@FirstBot')
  expect(host.textContent).not.toContain('已配置 Webhook')
})

it.each(['http://shop.example.test', 'https://u:p@shop.example.test', 'https://shop.example.test/admin',
  'https://shop.example.test/?go=elsewhere', 'https://shop.example.test#fragment', 'https://shop.example.test/a/..'])(
  'disallows an invalid storefront origin %s', async value => {
    await mount()
    await write('site', value)
    expect(submit()?.disabled).toBe(true)
    expect(host.textContent).toContain('HTTPS 商城根地址')
  },
)

it('checks each welcome message by Unicode code point, including inactive languages', async () => {
  await mount()
  await write('welcome', '😀'.repeat(601))
  await click('英文')
  expect(submit()?.disabled).toBe(true)
  expect(host.textContent).toContain('简体中文欢迎语')
  await click('简体中文')
  await write('welcome', '😀'.repeat(600))
  expect(submit()?.disabled).toBe(false)
})

it('keeps a misplaced token out of the chat preview and save request', async () => {
  await mount()
  const sample = '123:' + 'a'.repeat(30)
  await write('welcome', 'contact ' + sample)
  expect(host.querySelector('aside')?.textContent).not.toContain(sample)
  expect(submit()?.disabled).toBe(true)
  await click('英文')
  expect(host.textContent).toContain('简体中文欢迎语中疑似含有机器人令牌')
  expect(api.put).not.toHaveBeenCalled()
})

it('honors save and test permissions independently', async () => {
  auth.hasPermission.mockImplementation(permission => permission === 'POST:' + base + '/test')
  await mount({ bot_token_configured: true })
  expect(submit()).toBeNull()
  expect(token().disabled).toBe(true)
  expect(host.querySelector('textarea')?.disabled).toBe(true)
  api.post.mockResolvedValue(result({ bot_username: 'DemoBot', webhook_active: false }))
  await click('测试连接')
  expect(api.post).toHaveBeenCalledWith(base + '/test', { bot_token: '' })
  expect(api.put).not.toHaveBeenCalled()
})

it('hides the test action when only editing is authorized', async () => {
  auth.hasPermission.mockImplementation(permission => permission === 'PUT:' + base)
  await mount({ bot_token_configured: true })
  expect(button('测试连接')).toBeUndefined()
  expect(token().disabled).toBe(false)
})

it.each(assistantLocales)('offers translated commands and safe errors for %s', async locale => {
  i18n.global.locale.value = locale
  await mount({ status: 'error', last_error: 'conflict' })
  expect(host.querySelectorAll('dt')).toHaveLength(11)
  expect(host.textContent).toContain('/support')
  expect(host.textContent).toContain('/reply')
  expect(host.textContent).not.toContain('telegramAssistant.')
  expect(host.querySelector('[role=alert]')?.textContent).toBe(i18n.global.t('telegramAssistant.errors.conflict'))
})

const staffURL = base + '/staff'
const bot = { enabled: true, site_url: 'https://shop.example.test', bot_token_configured: true }
const staff = {
  bindings: [{
    id: 39, admin_id: 5, admin_name: 'Agent', telegram_id: '4321000199', telegram_username: 'AgentTG',
    created: true, reply: false, overdue: true, created_at: '2026-11-01T00:00:00Z',
  }],
  logs: [{
    id: 28, admin_id: 5, admin_name: 'Agent', action: 'assign', ticket_no: 'TK-8',
    created_at: '2026-11-01T00:00:00Z', target_admin_id: 8,
  }],
  total: 21,
}

it('edits the staff policy without resetting the shop draft or credentials', async () => {
  await mount(bot)
  await write('welcome', 'Hi')
  api.get.mockResolvedValue(result(staff))
  await click('客服与告警')
  expect(host.querySelectorAll('dt')).toHaveLength(6)
  expect(host.querySelectorAll<HTMLButtonElement>('button[role=switch]')[1]?.disabled).toBe(true)
  await toggle(0)
  await toggle(2)
  await toggle(4)
  await click('机器人与连接')
  expect(host.querySelector('textarea')?.value).toBe('Hi')
  api.put.mockResolvedValue(result(initial))
  await click('保存配置')
  expect(api.put).toHaveBeenCalledWith(base, expect.objectContaining({
    staff_enabled: true, staff_created: true, staff_reply: false, staff_overdue: true, staff_attachments: true,
    notifications_enabled: false, bot_token: '', welcome: expect.objectContaining({ 'zh-CN': 'Hi' }),
  }))
})

it('paginates safe audit rows and only revokes the selected binding after confirmation', async () => {
  await mount(bot)
  api.get.mockResolvedValue(result(staff))
  await click('客服与告警')
  expect(api.get).toHaveBeenLastCalledWith(staffURL, { params: { page: 1, page_size: 20 } })
  expect(host.textContent).toContain('@AgentTG')
  expect(host.textContent).toContain('转交工单')
  expect(host.textContent).toContain('管理员 #8')
  await click('下一页')
  expect(api.get).toHaveBeenLastCalledWith(staffURL, { params: { page: 2, page_size: 20 } })
  confirm.mockResolvedValueOnce(false)
  await click('撤销绑定')
  expect(api.delete).not.toHaveBeenCalled()
  expect(confirm).toHaveBeenCalledWith(expect.objectContaining({ description: expect.stringContaining('4321000199') }))
  confirm.mockResolvedValueOnce(true)
  api.get.mockResolvedValue(result({ bindings: null, logs: [], total: 0 }))
  await click('撤销绑定')
  expect(api.delete).toHaveBeenCalledWith(staffURL + '/39')
  expect(host.textContent).not.toContain('@AgentTG')
})

it('does not infer staff access from bot configuration rights', async () => {
  auth.hasPermission.mockImplementation(p => p.endsWith(base))
  await mount(bot)
  await click('客服与告警')
  expect(api.get).toHaveBeenCalledTimes(1)
  expect(host.textContent).not.toContain('绑定我的 Telegram')
  expect(host.textContent).not.toContain('管理员操作日志')
})

it.each(assistantLocales)('localizes read-only staff commands and activity for %s', async locale => {
  auth.hasPermission.mockImplementation(p => p.startsWith('GET:'))
  i18n.global.locale.value = locale
  await mount({ ...bot, staff_enabled: true })
  api.get.mockResolvedValue(result(staff))
  await click(i18n.global.t('telegramAssistant.staffNav'))
  expect(host.textContent).toContain('/admin')
  expect(host.textContent).toContain('/quick')
  expect(host.textContent).toContain('TK-8')
  expect(host.textContent).not.toContain('telegramStaff.')
  expect(host.textContent).not.toContain('tickets.service.')
  expect(host.querySelector<HTMLButtonElement>('button[role=switch]')?.disabled).toBe(true)
  expect(button(i18n.global.t('telegramStaff.revoke'))).toBeUndefined()
  expect(submit()).toBeNull()
})

it('opens the staff route on the support panel without exposing credential inputs', async () => {
  auth.hasPermission.mockImplementation(permission => permission !== 'GET:/admin/settings/telegram-assistant/staff')
  await mount(bot, true)
  expect(host.querySelector('h1')?.textContent).toBe('客服与告警')
  expect(token()).toBeNull()
  expect(host.textContent).toContain('/admin')
  expect(host.textContent).not.toContain('商业扩展')
})
