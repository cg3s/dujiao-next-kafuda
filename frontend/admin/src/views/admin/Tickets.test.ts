import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, nextTick, type App } from 'vue'
import i18n from '@/i18n'
import { ticketCategories, type Ticket, type TicketDetail, type TicketList } from '@/api/tickets'
import Tickets from './Tickets.vue'
import TicketSettings from './TicketSettings.vue'

const api = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }))
const auth = vi.hoisted(() => ({ hasPermission: vi.fn((_permission: string) => true) }))
vi.mock('@/api/client', () => ({ api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => auth }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: { order_no: 'DEMO' } }) }))

const fixture: Ticket = {
  id: 4, ticket_no: 'TEST-004', order_id: 1, order_no: 'DEMO', user_id: 0,
  target_type: 'order', target_id: 1, category: 'direct', product: 'Test',
  status: 'pending', priority: 'normal', assignee_id: 0, version: 7,
  last_seq: 1, unread: true, last_message_at: '2026-12-10T02:10:00Z', created_at: '2026-12-10T02:10:00Z',
}
let list: TicketList
let detail: TicketDetail
let app: App
const host = document.createElement('div')
const flush = async () => {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}
const mount = async (component: typeof Tickets | typeof TicketSettings = Tickets) => {
  document.body.append(host)
  app = createApp(component).use(i18n)
  app.component('RouterLink', { template: '<a><slot /></a>' })
  app.mount(host)
  await flush()
}
const button = (label: string) => Array.from(host.querySelectorAll('button')).find(b => b.textContent?.trim() === label)
const click = async (label: string) => {
  const element = button(label)
  if (!element) throw new Error('Missing button ' + label)
  element.click()
  await flush()
}
const open = async () => {
  await mount()
  host.querySelector<HTMLButtonElement>('section button[aria-pressed]')!.click()
  await flush()
}
const write = async (value: string, selector = 'textarea') => {
  const el = host.querySelector<HTMLTextAreaElement | HTMLSelectElement>(selector)!
  el.value = value
  el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
  await flush()
}
const text = () => host.querySelector('textarea')?.value
const result = (data: unknown) => ({ data: { data } })

beforeEach(() => {
  vi.resetAllMocks()
  auth.hasPermission.mockReturnValue(true)
  list = {
    mode: 'open', items: [{ ...fixture }], total: 1, admin_id: 8,
    counts: { all: 1, pending: 1, mine: 0, resolved: 0, closed: 0, waiting_customer: 0 },
    agents: [{ id: 8, username: 'Staff A' }, { id: 9, username: 'Staff B' }],
  }
  detail = {
    mode: 'open', ticket: { ...fixture }, has_more: false, failed_notifications: 0,
    messages: [{ seq: 1, body: '<i>demo</i>', role: 'user', actor_id: 0, created_at: fixture.created_at }],
    notes: [], events: [], order: { status: 'paid', currency: 'CNY', amount: '10.00' },
  }
  api.get.mockImplementation(async (path: string) => result(path === '/admin/tickets' ? list : detail))
  api.post.mockResolvedValue(result({}))
})
afterEach(() => {
  app.unmount()
  host.remove()
  i18n.global.locale.value = 'zh-CN'
})

it('opens a filtered order, escapes user text, and keeps private notes out of public drafts', async () => {
  await open()
  expect(api.get).toHaveBeenCalledWith('/admin/tickets', { params: { order_no: 'DEMO', queue: 'all', page: 1, page_size: 20 } })
  expect(api.get).toHaveBeenCalledWith('/admin/tickets/4')
  expect(host.textContent).toContain('<i>demo</i>')
  expect(host.querySelector('article i')).toBeNull()
  expect(host.querySelector('a[href$="/orders?order_id=1"]')).toBeTruthy()
  await write('A public answer')
  await click('内部备注')
  expect(text()).toBe('')
  await write('Private note')
  await click('公开对话')
  expect(text()).toBe('A public answer')
  await click('内部备注')
  expect(text()).toBe('Private note')
  await click('保存备注')
  expect(api.post).toHaveBeenCalledWith('/admin/tickets/4/notes', {
    version: 7, body: 'Private note', request_id: expect.any(String),
  })
  await click('公开对话')
  await write('resolved', 'section select')
  await click('认领并回复')
  expect(api.post).toHaveBeenCalledWith('/admin/tickets/4/messages', {
    version: 7, body: 'A public answer', action: 'resolved', request_id: expect.any(String),
  })
  expect(text()).toBe('')
})

it('blocks sensitive messages and retries a failed reply with the same idempotency key', async () => {
  await open()
  await write('verification code: 000000')
  expect(button('认领并回复')!.disabled).toBe(true)
  await write('DJ12345678901234567890 订单已处理')
  api.post.mockRejectedValueOnce(new Error('timeout'))
  await click('认领并回复')
  expect(text()).toContain('订单已处理')
  const payload = api.post.mock.lastCall?.[1]
  await click('认领并回复')
  expect(api.post.mock.lastCall?.[1]).toEqual(payload)
  expect(text()).toBe('')
})

it('keeps drafts on conflict and enforces ownership after refresh', async () => {
  await open()
  await write('Hold for review')
  api.post.mockRejectedValueOnce(new Error('conflict'))
  detail = { ...detail, ticket: { ...fixture, version: 8, assignee_id: 9, status: 'processing' } }
  await click('认领并回复')
  expect(host.textContent).toContain('工单有更新')
  expect(text()).toBe('Hold for review')
  expect(button('认领并回复')!.disabled).toBe(true)
  host.querySelector<HTMLButtonElement>('section [aria-label="刷新"]')!.click()
  await flush()
  expect(button('发送回复')).toBeUndefined()
  expect(button('关闭工单')).toBeUndefined()
  expect(host.textContent).toContain('Staff B')
  await click('内部备注')
  expect(button('保存备注')).toBeDefined()
})

it('requires a reason for reassignment and can retry failed notifications', async () => {
  detail.failed_notifications = 1
  await open()
  await click('重发通知')
  expect(api.post).toHaveBeenCalledWith('/admin/tickets/4/retry')
  await click('转交')
  await write('9', 'section select')
  expect(button('确认')!.disabled).toBe(true)
  await write('Hand over')
  await click('确认')
  expect(api.post).toHaveBeenCalledWith('/admin/tickets/4/assign', {
    assignee_id: 9, version: 7, reason: 'Hand over', request_id: expect.any(String),
  })
})

it('loads previous messages, shows the historical recharge region and closes with a public explanation', async () => {
  detail = {
    ...detail,
    order: { status: 'paid', amount: '10.00', currency: 'CNY', region: 'PH', direct_status: 'waiting_submit' },
    messages: [{ seq: 3, body: 'last', role: 'user', actor_id: 0, created_at: fixture.created_at }],
    has_more: true,
  }
  await open()
  expect(host.textContent).toContain('菲律宾')
  expect(host.textContent).toContain('待买家提交账号')
  api.get.mockResolvedValueOnce(result({
    messages: [{ seq: 2, body: 'earlier', role: 'user', actor_id: 0, created_at: fixture.created_at }],
    has_more: false,
  }))
  await click('加载更早的消息')
  expect(api.get).toHaveBeenCalledWith('/admin/tickets/4/messages', { params: { before_seq: 3 } })
  expect(host.querySelector('article')!.textContent).toContain('earlier')
  await click('关闭工单')
  expect(host.textContent).toContain('关闭说明将发送给买家')
  await write('Issue already resolved')
  await click('确认')
  expect(api.post).toHaveBeenCalledWith('/admin/tickets/4/close', {
    version: 7, reason: 'Issue already resolved', request_id: expect.any(String),
  })
})

it('does not offer changes while off or expose the order link without permission', async () => {
  list.mode = 'off'
  detail.mode = 'off'
  auth.hasPermission.mockImplementation(permission => !permission.startsWith('GET:/admin/orders'))
  await open()
  expect(host.querySelector('a[href*="/orders?"]')).toBeNull()
  expect(button('认领')).toBeUndefined()
  expect(button('关闭工单')).toBeUndefined()
  expect(host.querySelector('textarea')).toBeNull()
  await click('内部备注')
  expect(host.querySelector('textarea')).toBeNull()
  expect(api.post).not.toHaveBeenCalled()
})

const config = {
  mode: 'off', member_enabled: true, guest_enabled: false, categories: [...ticketCategories],
  auto_close_hours: 72, gray: false, order_nos: [], user_ids: [], email_enabled: false,
}

it('validates pilot restrictions and persists only explicit settings changes', async () => {
  api.get.mockResolvedValue(result({ ...config }))
  api.put.mockImplementation(async (_path, data) => result(data))
  await mount(TicketSettings)
  expect(button('保存')!.disabled).toBe(true)
  const switches = host.querySelectorAll<HTMLButtonElement>('[role="switch"]')
  switches[2]!.click()
  switches[4]!.click()
  await flush()
  expect(host.textContent).toContain('请填写至少一个')
  expect(button('保存')!.disabled).toBe(true)
  await write('abc')
  expect(button('保存')!.disabled).toBe(true)
  await write('11, 22，11')
  expect(api.put).not.toHaveBeenCalled()
  await click('保存')
  expect(api.put).toHaveBeenCalledWith('/admin/settings/tickets', {
    ...config, auto_close_hours: 0, gray: true, user_ids: [11, 22],
  })
  expect(button('保存')!.disabled).toBe(true)
})

it('honours read-only access and renders localized settings', async () => {
  i18n.global.locale.value = 'en-US'
  auth.hasPermission.mockImplementation(permission => permission.startsWith('GET:'))
  api.get.mockResolvedValue(result({ ...config }))
  await mount(TicketSettings)
  expect(host.textContent).toContain('Ticket settings')
  expect(host.querySelector('fieldset')!.disabled).toBe(true)
  expect(host.querySelector('button[type="submit"]')).toBeNull()
  i18n.global.locale.value = 'zh-TW'
  await flush()
  expect(host.textContent).toContain('工單設定')
})
