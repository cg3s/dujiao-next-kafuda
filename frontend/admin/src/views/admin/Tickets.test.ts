import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, nextTick, type App } from 'vue'
import i18n from '@/i18n'
import { allTicketIssues, ticketBusinesses, ticketCategories, ticketIssues, type Ticket, type TicketBusiness, type TicketDetail, type TicketList } from '@/api/tickets'
import { serviceSettingsError, validateImages } from '@/utils/tickets'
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
const emailCheckbox = () => host.querySelector<HTMLInputElement>('section form input[type="checkbox"]')
const result = (data: unknown) => ({ data: { data } })

beforeEach(() => {
  vi.resetAllMocks()
  auth.hasPermission.mockReturnValue(true)
  list = {
    mode: 'open', items: [{ ...fixture }], total: 1, admin_id: 8,
    counts: { all: 1, pending: 1, mine: 0, overdue: 0, resolved: 0, closed: 0, waiting_customer: 0 },
    agents: [{ id: 8, username: 'Staff A' }, { id: 9, username: 'Staff B' }],
  }
  detail = {
    mode: 'open', ticket: { ...fixture }, has_more: false, failed_notifications: 0, email_enabled: true,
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
  expect(emailCheckbox()!.checked).toBe(true)
  await write('A public answer')
  await click('内部备注')
  expect(emailCheckbox()).toBeNull()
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
    version: 7, body: 'A public answer', action: 'resolved', email_reply: true, request_id: expect.any(String),
  })
  expect(text()).toBe('')
})

it('keeps the email opt-out with a public draft until the reply succeeds', async () => {
  await open()
  await write('Site only')
  const label = emailCheckbox()!.closest('label')!
  expect(label.textContent).toContain('邮件发送本条回复')
  label.click()
  await flush()
  await click('内部备注')
  await write('Private note')
  await click('保存备注')
  await click('公开对话')
  expect(emailCheckbox()!.checked).toBe(false)
  api.post.mockRejectedValueOnce(new Error('timeout'))
  await click('认领并回复')
  const payload = api.post.mock.lastCall?.[1]
  expect(payload).toMatchObject({ body: 'Site only', email_reply: false })
  expect(emailCheckbox()!.checked).toBe(false)
  await click('认领并回复')
  expect(api.post.mock.lastCall?.[1]).toEqual(payload)
  expect(emailCheckbox()!.checked).toBe(true)
})

it('disables email when ticket email is off and still accepts a public reply', async () => {
  detail.email_enabled = false
  await open()
  expect(emailCheckbox()!.disabled).toBe(true)
  expect(emailCheckbox()!.checked).toBe(false)
  expect(host.textContent).toContain('请在工单设置中开启邮件提醒')
  await write('Site only')
  await click('认领并回复')
  expect(api.post).toHaveBeenCalledWith('/admin/tickets/4/messages', expect.objectContaining({ email_reply: false }))
  expect(emailCheckbox()!.checked).toBe(false)
  expect(api.get).not.toHaveBeenCalledWith('/admin/settings/tickets')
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
  expect(emailCheckbox()).toBeNull()
  expect(host.textContent).toContain('关闭说明将发送给用户')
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

const service = () => ({
  ...config,
  attachments_enabled: false,
  attachment_retention_days: 30,
  hours: { enabled: true, weekdays: [1, 2, 3, 4, 5], timezone: 'Asia/Shanghai', start: '09:00', end: '18:00' },
  response_minutes: 120,
  urgent_minutes: 30,
  ops_events: [],
  quick_replies: [],
})

it('saves each service independently and rejects an open desk with no eligible audience', async () => {
  const businesses = { order: true, consult: false, wallet: false, sms: false, lottery: false, affiliate: false }
  api.get.mockResolvedValue(result({ ...service(), mode: 'open', businesses: { ...businesses } }))
  api.put.mockImplementation(async (_path, data) => result(data))
  await mount(TicketSettings)
  const toggle = async (label: string) => {
    host.querySelector<HTMLButtonElement>('[role="switch"][aria-label="' + label + '"]')!.click()
    await flush()
  }
  for (const key of ticketBusinesses) {
    const label = i18n.global.t('tickets.business.' + key)
    expect(host.querySelector('[aria-label="' + label + '"]')!.getAttribute('aria-checked')).toBe(String(businesses[key]))
  }
  await toggle('商品订单')
  expect(button('保存')!.disabled).toBe(true)
  expect(host.textContent).not.toContain('商品订单可选问题类型')
  await toggle('钱包充值')
  expect(button('保存')!.disabled).toBe(false)
  await toggle('已验证的游客（仅商品订单）')
  await toggle('已登录会员')
  expect(button('保存')!.disabled).toBe(true)
  expect(host.textContent).toContain('除商品订单外')
  await toggle('已登录会员')
  await click('保存')
  expect(api.put.mock.lastCall?.[1]).toMatchObject({
    member_enabled: true, guest_enabled: true, categories: [...ticketCategories],
    businesses: { ...businesses, order: false, wallet: true },
  })
})

it('scopes categories to a business and clears stale references and order numbers on change', async () => {
  await mount()
  const business = 'select[aria-label="业务类型"]'
  const options = () => [...host.querySelectorAll<HTMLOptionElement>('select[aria-label="问题类型"] option')].map(el => el.value).slice(1)
  expect(options()).toEqual(allTicketIssues)
  await write('affiliate', business)
  expect(options()).toEqual(ticketIssues.affiliate)
  expect(host.querySelector('input[aria-label="订单号"]')).toBeNull()
  await write('commission', 'select[aria-label="记录类型"]')
  await write('123', 'input[aria-label="业务编号"]')
  await click('筛选')
  await write('commission_amount', 'select[aria-label="问题类型"]')
  await write('42', 'input[aria-label="会员 ID"]')
  await click(i18n.global.t('admin.common.search'))
  expect(api.get.mock.lastCall?.[1].params).toEqual({
    business: 'affiliate', category: 'commission_amount', user_id: '42', reference_type: 'commission',
    reference_no: '123', queue: 'all', page: 1, page_size: 20,
  })
  await write('consult', business)
  expect(options()).toEqual(ticketIssues.consult)
  expect(host.querySelector('input[aria-label="业务编号"]')).toBeNull()
  expect(api.get.mock.lastCall?.[1].params).toEqual({ business: 'consult', user_id: '42', queue: 'all', page: 1, page_size: 20 })
})

function memberTicket(business: TicketBusiness, reference_type = '', reference_no = '') {
  detail.ticket = {
    ...fixture, business, user_id: 42, category: ticketIssues[business][0],
    order_no: '', order_id: 0, product: '', target_type: reference_type || business,
    reference_type, reference_no,
  }
  list.items = [detail.ticket]
}

it('opens member enquiries without an order and links to member ticket history only', async () => {
  memberTicket('consult')
  await open()
  expect(host.textContent).toContain('本工单未关联业务记录')
  expect(host.textContent).not.toContain('下单用户')
  expect(host.querySelector('a[href*="/orders?"]')).toBeNull()
  expect(host.querySelector('a[href$="/tickets?user_id=42"]')).toBeTruthy()
  expect(host.textContent).not.toContain('关联工单')
  expect(button('认领并回复')).toBeDefined()
})

it.each([
  ['wallet', 'recharge', 'success', 'credited_amount', '14.75 CNY', '到账金额', '14.75 CNY'],
  ['sms', 'sms_order', 'received', 'phone_masked', '1***42', '已收到短信', '1***42'],
  ['lottery', 'draw', 'issued', 'coupon_status', 'used', '优惠券状态', '已使用'],
  ['lottery', 'draw', 'issued', 'credited_amount', '12.30 CNY', '到账金额', '12.30 CNY'],
  ['lottery', 'grant', 'available', 'source', 'admin', '赠次来源', '后台发放'],
  ['lottery', 'lottery_order', 'paid', 'remaining_chances', '26', '剩余次数', '26'],
  ['affiliate', 'commission', 'pending_confirm', 'rate_percent', '5%', '返利比例', '5%'],
  ['affiliate', 'withdraw', 'pending_review', 'amount', '22.05', '提现金额', '22.05'],
  ['affiliate', 'withdraw', 'paid', 'channel', 'bank_card', '银行卡', '银行卡'],
  ['affiliate', 'profile', 'active', 'valid_order_count', '94', '有效订单数', '94'],
] as const)('renders allowed %s / %s metadata without unrelated order or private data', async (business, type, status, key, value, label, output) => {
  memberTicket(business, type, '123')
  detail.source = { type, reference: '123', title: '', fields: [
    { key: 'status', value: status }, { key, value }, { key: 'verification_code', value: 'private-test-value' },
  ] }
  await open()
  expect(host.querySelector('a[href$="/tickets?business=' + business + '&reference_type=' + type + '&reference_no=123"]')).toBeTruthy()
  expect(host.querySelector('a[href*="/orders?"]')).toBeNull()
  const panel = host.querySelector('aside')!
  expect(panel.textContent).toContain(label)
  expect(panel.textContent).toContain(output)
  expect(panel.textContent).not.toContain('private-test-value')
  expect(panel.textContent).not.toContain('10.00 CNY')
  for (const locale of ['zh-CN', 'zh-TW', 'en-US'] as const) {
    i18n.global.locale.value = locale
    await flush()
    expect(panel.textContent).not.toContain('tickets.')
    expect(panel.textContent).not.toContain(i18n.global.t('tickets.unknown'))
    for (const issue of allTicketIssues) expect(i18n.global.te('tickets.categories.' + issue, locale)).toBe(true)
  }
})

it('hides another record and never falls back to a linked order or an unmasked phone', async () => {
  memberTicket('sms', 'sms_order', '123')
  detail.source = { type: 'sms_order', reference: '124', title: 'wrong record', fields: [] }
  await open()
  expect(host.textContent).toContain('暂无可查看的业务详情')
  expect(host.textContent).not.toContain('wrong record')
  detail.source = { type: 'sms_order', reference: '123', title: '', fields: [{ key: 'phone_masked', value: '1234567890' }] }
  host.querySelector<HTMLButtonElement>('section [aria-label="刷新"]')!.click()
  await flush()
  expect(host.textContent).toContain('手机号（已脱敏）')
  expect(host.textContent).not.toContain('1234567890')
})

it('validates service hours, retention and response thresholds', () => {
  const cfg = service()
  expect(serviceSettingsError(cfg)).toBe('')
  expect(serviceSettingsError({ ...cfg, hours: { ...cfg.hours, end: '24:00' } })).toBe('')
  for (const change of [{ weekdays: [] }, { end: '24:01' }, { end: '09:00' }, { start: '25:00' }, { start: '18:01' }]) {
    expect(serviceSettingsError({ ...cfg, hours: { ...cfg.hours, ...change } })).toBe('scheduleError')
  }
  expect(serviceSettingsError({ ...cfg, hours: { ...cfg.hours, timezone: 'wrong/zone' } })).toBe('zoneError')
  expect(serviceSettingsError({ ...cfg, attachment_retention_days: 0 })).toBe('retentionError')
  expect(serviceSettingsError({ ...cfg, urgent_minutes: 121 })).toBe('minutesError')
  expect(serviceSettingsError({ ...cfg, response_minutes: 10081 })).toBe('minutesError')
})

it('saves team alerts, file handling and category replies together without automatic sending', async () => {
  api.get.mockResolvedValue(result(service()))
  api.put.mockImplementation(async (_path, data) => result(data))
  await mount(TicketSettings)
  expect(host.querySelector('a[to="/settings/notifications"]')?.textContent).toContain('通知中心')
  host.querySelector<HTMLInputElement>('input[value="overdue"]')!.click()
  host.querySelector<HTMLButtonElement>('[aria-label="允许上传图片"]')!.click()
  await click('新增回复')
  expect(button('保存')!.disabled).toBe(true)
  await write('Late delivery', 'input[maxlength="60"]')
  await write('delivery', 'select')
  await write('password: example')
  expect(button('保存')!.disabled).toBe(true)
  await write('We are checking the delivery.')
  expect(api.put).not.toHaveBeenCalled()
  await click('保存')
  expect(api.put).toHaveBeenCalledWith('/admin/settings/tickets', {
    ...service(), ops_events: ['overdue'], attachments_enabled: true,
    quick_replies: [{ title: 'Late delivery', category: 'delivery', body: 'We are checking the delivery.' }],
  })
  await click('删除')
  await click('确认删除')
  await click('保存')
  expect(api.put.mock.lastCall?.[1].quick_replies).toEqual([])
})

it('drills from date-scoped statistics to the matching overdue queue', async () => {
  list.counts.overdue = 1
  list.items[0]!.overdue = true
  list.items[0]!.waiting_since = fixture.created_at
  const row = {
    category: 'direct', total: 3, resolved: 2, waiting: 1, overdue: 1, reopened: 0,
    first_response_minutes: 90, resolution_minutes: null,
  }
  const report = { from: '2026-01-01', to: '2026-01-31', timezone: 'Asia/Shanghai', total: row, items: [row] }
  await mount()
  api.get.mockResolvedValueOnce(result(report))
  await click('分类统计')
  expect(api.get).toHaveBeenCalledWith('/admin/ticket-statistics', { params: {} })
  expect(host.querySelector('table')!.textContent).toContain('1.5 小时')
  expect(host.querySelector('table')!.textContent).toContain('—')
  host.querySelector<HTMLButtonElement>('table button[aria-label]')!.click()
  await flush()
  expect(api.get.mock.lastCall).toEqual(['/admin/tickets', { params: {
    queue: 'overdue', category: 'direct', from: report.from, to: report.to, page: 1, page_size: 20,
  } }])
  expect(host.querySelector('table')).toBeNull()
})

it('hides statistics and attachment previews without their own permissions', async () => {
  auth.hasPermission.mockImplementation(key => !key.includes('ticket-statistics') && !key.includes('attachments'))
  detail.messages[0]!.attachments = [{ id: 27, width: 100, height: 60, size: 100, mime: 'image/jpeg' }]
  await open()
  expect(button('分类统计')).toBeUndefined()
  expect(host.textContent).not.toContain('100×60')
  expect(api.get).not.toHaveBeenCalledWith('/admin/tickets/4/attachments/27', expect.anything())
})

it('checks upload limits and formats', () => {
  const image = new File(['ok'], 'test.png', { type: 'image/png' })
  expect(validateImages([image], 2)).toBe('')
  expect(validateImages([image], 3)).toBe('tooMany')
  expect(validateImages([new File(['svg'], 'x.svg', { type: 'image/svg+xml' })], 0)).toBe('imageType')
  expect(validateImages([new File([], 'empty.jpg', { type: 'image/jpeg' })], 0)).toBe('imageSize')
  expect(validateImages([new File([new Uint8Array(5 * 1024 * 1024 + 1)], 'large.png', { type: 'image/png' })], 0)).toBe('imageSize')
})

it('isolates public and private files, strips original names and reuses the request ID after a failed upload', async () => {
  detail.attachments_enabled = true
  detail.quick_replies = [{ category: 'direct', title: 'Example reply', body: 'Hello!' }]
  await open()
  const upload = async (body: string) => {
    const input = host.querySelector<HTMLInputElement>('input[type=file]')!
    const file = new File([body], 'private-name.png', { type: 'image/png' })
    Object.defineProperty(input, 'files', { value: [file], configurable: true })
    input.dispatchEvent(new Event('change'))
    await flush()
  }
  const urls = { createObjectURL: vi.fn(() => 'blob:test'), revokeObjectURL: vi.fn() }
  vi.stubGlobal('URL', urls)
  try {
    await upload('public')
    expect(button('认领并回复')!.disabled).toBe(true)
    await write('Public response')
    await click('内部备注')
    expect(button('快捷回复')).toBeUndefined()
    expect(host.querySelector('img')).toBeNull()
    await upload('private-note')
    await write('Staff note')
    api.post.mockRejectedValueOnce(new Error('timeout'))
    await click('保存备注')
    const first = api.post.mock.lastCall?.[1] as FormData
    const file = first.get('images') as File
    expect(file.name).toBe('image.png')
    expect(file.size).toBe('private-note'.length)
    expect(JSON.parse(String(first.get('payload'))).body).toBe('Staff note')
    expect(JSON.parse(String(first.get('payload')))).not.toHaveProperty('email_reply')
    await click('保存备注')
    expect(api.post.mock.lastCall?.[1].get('payload')).toBe(first.get('payload'))
    await click('公开对话')
    expect(host.querySelector('img')).toBeTruthy()
    await click('认领并回复')
    const sent = api.post.mock.lastCall?.[1] as FormData
    expect((sent.get('images') as File).size).toBe('public'.length)
    expect(JSON.parse(String(sent.get('payload')))).toMatchObject({ body: 'Public response', email_reply: true })
    expect(host.querySelector('img')).toBeNull()
    expect(urls.revokeObjectURL).toHaveBeenCalled()
  } finally {
    vi.unstubAllGlobals()
  }
})
