import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import Orders from './Orders.vue'

const getOrders = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin', () => ({ adminAPI: { getOrders } }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission: () => false }) }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn() }))
vi.mock('./components/OrderDetailDialog.vue', () => ({ default: { render: () => null } }))
vi.mock('./components/OrderFulfillmentModal.vue', () => ({ default: { render: () => null } }))

const flush = async () => {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}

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
