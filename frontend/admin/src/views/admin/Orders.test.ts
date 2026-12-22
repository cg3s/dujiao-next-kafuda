import { createApp, nextTick } from 'vue'
import { expect, it, onTestFinished, vi } from 'vitest'
import i18n from '@/i18n'
import Orders from './Orders.vue'

const getOrders = vi.hoisted(() => vi.fn())
const api = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
const hasPermission = vi.hoisted(() => vi.fn((_key: string) => false))
vi.mock('@/api/admin', () => ({ adminAPI: { getOrders } }))
vi.mock('@/api/client', () => ({ api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission }) }))
const route = vi.hoisted(() => ({ query: {} as Record<string, string> }))
vi.mock('vue-router', () => ({ useRoute: () => route }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn() }))
vi.mock('./components/OrderDetailDialog.vue', () => ({ default: { render: () => null } }))
vi.mock('./components/OrderFulfillmentModal.vue', () => ({ default: { render: () => null } }))

const flush = async () => {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}

const reactivationPath = '/admin/group-buys/reactivations'
const candidate = {
  order_id: 12, group_id: 'TEST-GROUP', version: 4, campaign_id: 7, previous_rule_version: 2, rule_version: 6,
  name: 'Example', invite_hours: 72, previous_reserved: '0.00', reserve_per_group: '140.00', public: true,
  allow_existing_unpaid: true, allow_existing_paid: false, leader_reward: '20.00', member_reward: '10.00', size: 5,
}
const findButton = (label: string) => [...document.querySelectorAll('button')].find(el => el.textContent?.trim() === label)
async function mountReactivations(methods = ['GET', 'POST']) {
  hasPermission.mockImplementation(key => methods.some(method => key === method + ':' + reactivationPath))
  getOrders.mockClear().mockImplementation(({ page }) => ({
    data: {
      data: [11, 12].map(id => ({ id, order_no: 'ORDER-' + id, status: 'completed' })),
      pagination: { page, page_size: 20, total: 2, total_page: 1 },
    },
  }))
  const host = document.createElement('div')
  document.body.append(host)
  const app = createApp(Orders).use(i18n)
  onTestFinished(() => {
    app.unmount()
    host.remove()
    vi.resetAllMocks()
  })
  app.mount(host)
  await flush()
  return host
}

it.each(['GET', 'POST'])('skips reactivation checks with only %s permission', async method => {
  const host = await mountReactivations([method])
  expect(host.textContent).toContain('ORDER-12')
  expect(api.get).not.toHaveBeenCalled()
  expect(findButton('重新开团')).toBeUndefined()
})

it('loads only eligible leader actions in one batch and refreshes eligibility after a confirmed reopen', async () => {
  api.get.mockResolvedValueOnce({ data: { data: { items: [candidate] } } }).mockResolvedValueOnce({ data: { data: { items: [] } } })
  api.post.mockResolvedValueOnce({ data: { data: { id: candidate.group_id, expires_at: '2032-01-02T03:00:00Z' } } })
  const host = await mountReactivations()
  expect(api.get).toHaveBeenCalledExactlyOnceWith(reactivationPath, { params: { order_ids: '11,12' } })
  const rows = host.querySelectorAll('tbody tr')
  expect(rows[0]?.textContent).not.toContain('重新开团')
  expect(rows[1]?.textContent).toContain('重新开团')
  findButton('重新开团')!.click()
  await flush()
  const dialog = document.querySelector('[role=dialog]')!
  for (const text of ['ORDER-12', 'TEST-GROUP', 'v6', 'v2', '5 人', '72 小时', '¥20.00', '¥10.00', '¥0.00', '¥140.00',
    '已注册但从未付费的用户', '公开招募', '原邀请链接继续有效', '重新确认参团']) expect(dialog.textContent).toContain(text)
  expect(dialog.textContent).not.toContain('已有付费记录的用户')
  expect(findButton('确认')!.disabled).toBe(true)
  expect(api.post).not.toHaveBeenCalled()
  const area = dialog.querySelector('textarea')!
  area.value = '  apply updated rules  '
  area.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  findButton('确认')!.click()
  await flush()
  expect(api.post).toHaveBeenCalledExactlyOnceWith(reactivationPath, {
    order_no: 'ORDER-12', group_id: 'TEST-GROUP', version: 4, campaign_id: 7, rule_version: 6, reason: 'apply updated rules',
  }, { headers: { 'Idempotency-Key': expect.any(String) } })
  expect(api.get).toHaveBeenCalledTimes(2)
  expect(getOrders).toHaveBeenCalledTimes(1)
  expect(findButton('重新开团')).toBeUndefined()
})

it('keeps orders usable if eligibility fails and ignores stale candidates from a previous list', async () => {
  let respond!: () => void
  api.get.mockReturnValueOnce(new Promise(resolve => {
    respond = () => resolve({ data: { data: { items: [candidate] } } })
  })).mockRejectedValueOnce(new Error('offline'))
  const host = await mountReactivations()
  expect(host.textContent).toContain('ORDER-12')
  findButton('刷新')!.click()
  await flush()
  expect(api.get).toHaveBeenCalledTimes(2)
  respond()
  await flush()
  expect(host.textContent).toContain('ORDER-12')
  expect(findButton('重新开团')).toBeUndefined()
})

it('shows a text-only order source and keeps exact domain searches across pages', async () => {
  const order = { id: 1, order_no: 'DEMO', status: 'completed' }
  const longDomain = 'referral.subdomain.example.com'
  getOrders.mockClear().mockImplementation(({ page }) => ({
    data: {
      data: [{ ...order, source_domain: longDomain }, { ...order, id: 2, order_no: 'OLDER' }],
      pagination: { page, page_size: 20, total: 21, total_page: 2 },
    },
  }))
  const host = document.createElement('div')
  document.body.append(host)
  const app = createApp(Orders).use(i18n)
  try {
    app.mount(host)
    await flush()
    expect(getOrders.mock.lastCall?.[0].source_domain).toBeUndefined()
    const headers = Array.from(host.querySelectorAll('th'), el => el.textContent?.trim())
    expect(headers[headers.indexOf('状态') + 1]).toBe('来源')
    const sources = host.querySelectorAll<HTMLTableCellElement>('td[data-order-source]')
    expect(sources[0]?.cellIndex).toBe(headers.indexOf('来源'))
    expect(sources[0]?.textContent).toBe(longDomain)
    expect(sources[0]?.querySelector('[title]')?.getAttribute('title')).toBe(longDomain)
    expect(sources[0]?.querySelector('a')).toBeNull()
    expect(sources[1]?.textContent).toBe('—')
    const compact = host.querySelectorAll('[data-order-source-compact] bdi')
    expect(compact[0]?.textContent).toBe(longDomain)
    expect(compact[1]?.textContent).toBe('—')

    const nextPage = [...host.querySelectorAll('button')].find(el => el.textContent?.trim() === '下一页')!
    const input = host.querySelector<HTMLInputElement>('input[name="source_domain"]')!
    const search = async (value: string) => {
      input.value = value
      input.dispatchEvent(new Event('input', { bubbles: true }))
      await nextTick()
    }
    nextPage.click()
    await flush()
    expect(getOrders.mock.lastCall?.[0].page).toBe(2)
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    await search('chat')
    await search(' ChatGPT.COM ')
    expect(getOrders).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(300)
    expect(getOrders).toHaveBeenCalledTimes(3)
    expect(getOrders.mock.lastCall?.[0]).toMatchObject({ source_domain: 'chatgpt.com', page: 1 })
    nextPage.click()
    await nextTick()
    expect(getOrders.mock.lastCall?.[0]).toMatchObject({ source_domain: 'chatgpt.com', page: 2 })
    await search('  ')
    await vi.advanceTimersByTimeAsync(300)
    expect(getOrders.mock.lastCall?.[0]).toMatchObject({ source_domain: undefined, page: 1 })
  } finally {
    vi.useRealTimers()
    app.unmount()
    host.remove()
  }
})

it('opens the paid pending invoice queue and labels the separate reissue fee', async () => {
  route.query = { invoice_status: 'pending', invoice_actionable: '1' }
  getOrders.mockResolvedValueOnce({ data: { data: [{
    id: 23, order_no: 'ORDER-23', status: 'completed', invoice_requested: true, total_amount: '662.00',
    invoice_reissue_no: 'IR-23', invoice_reissue_fee_amount: '39.72', currency: 'CNY', invoice_status: 'pending',
  }] } })
  const host = document.createElement('div')
  document.body.append(host)
  const app = createApp(Orders).use(i18n)
  try {
    app.mount(host)
    await flush()
    expect(getOrders.mock.lastCall?.[0]).toMatchObject({ invoice_status: 'pending', invoice_actionable: '1', page: 1 })
    expect(host.textContent).toContain('已支付待开票')
    expect(host.textContent).toContain('订单补开 · 39.72 CNY')
    expect(host.textContent).toContain('662.00 CNY')
  } finally {
    app.unmount()
    host.remove()
    route.query = {}
  }
})

it('filters by invoice and order status independently across pages and refreshes', async () => {
  const order = { id: 1, order_no: 'DEMO', status: 'completed', invoice_requested: true }
  getOrders.mockImplementation(({ page, invoice_status }) => ({
    data: {
      data: [{ ...order, invoice_status: invoice_status || 'pending' }],
      pagination: { page, page_size: 20, total: 21, total_page: 2 },
    },
  }))
  const host = document.createElement('div')
  document.body.append(host)
  const app = createApp(Orders).use(i18n)
  const find = (selector: string, label: string) => {
    const element = [...document.querySelectorAll<HTMLElement>(selector)].find(el => el.textContent?.trim() === label)
    if (!element) throw new Error(`Missing ${selector}: ${label}`)
    return element
  }
  const select = async (current: string, next: string) => {
    const enter = () => new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    find('[role="combobox"]', current).dispatchEvent(enter())
    await flush()
    find('[role="option"]', next).dispatchEvent(enter())
    await flush()
  }
  try {
    app.mount(host)
    await flush()
    expect(getOrders.mock.lastCall?.[0].invoice_status).toBeUndefined()
    await select('全部状态', '已完成')
    await select('全部开票状态', '未开票')
    expect(getOrders.mock.lastCall?.[0]).toMatchObject({ status: 'completed', invoice_status: 'pending', page: 1 })
    expect(host.querySelector('tbody')?.textContent).toContain('未开票')
    find('button', '下一页').click()
    await flush()
    expect(getOrders.mock.lastCall?.[0]).toMatchObject({ invoice_status: 'pending', page: 2 })
    find('button', '刷新').click()
    await flush()
    expect(getOrders.mock.lastCall?.[0]).toMatchObject({ invoice_status: 'pending', page: 2 })

    // The last pending order on page 2 was just invoiced.
    getOrders.mockReturnValueOnce({
      data: { data: [], pagination: { page: 2, page_size: 20, total: 20, total_page: 1 } },
    })
    find('button', '刷新').click()
    await flush()
    expect(getOrders.mock.lastCall?.[0]).toMatchObject({ status: 'completed', invoice_status: 'pending', page: 1 })
    expect(host.querySelector('tbody')?.textContent).toContain('未开票')

    // A slow pending refresh must not replace the newer issued results.
    let finishRefresh!: () => void
    getOrders.mockReturnValueOnce(new Promise(resolve => {
      finishRefresh = () => resolve({ data: { data: [{ ...order, invoice_status: 'pending' }] } })
    }))
    find('button', '刷新').click()
    await select('未开票', '已开票')
    expect(getOrders.mock.lastCall?.[0]).toMatchObject({ status: 'completed', invoice_status: 'issued', page: 1 })
    finishRefresh()
    await flush()
    expect(host.querySelector('tbody')?.textContent).toContain('已开票')
    await select('已开票', '全部开票状态')
    expect(getOrders.mock.lastCall?.[0]).toMatchObject({ status: 'completed', invoice_status: undefined })
  } finally {
    app.unmount()
    host.remove()
  }
})
