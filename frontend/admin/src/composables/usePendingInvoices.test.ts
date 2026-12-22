import { effectScope, nextTick, ref } from 'vue'
import { expect, it, vi } from 'vitest'
import { useInvoiceUpdates, usePendingInvoices } from './usePendingInvoices'

const getOrders = vi.hoisted(() => vi.fn())
const allowed = ref(false)
vi.mock('@/api/admin', () => ({ adminAPI: { getOrders } }))
vi.mock('@/stores/auth', () => ({
  useAdminAuthStore: () => ({ hasPermission: (permission: string) => permission === 'GET:/admin/orders' && allowed.value }),
}))

it('counts only paid pending invoices and pauses the reminder without permission or visibility', async () => {
  vi.useFakeTimers()
  const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
  const scope = effectScope()
  try {
    const { count, updates } = scope.run(() => ({ count: usePendingInvoices(), updates: useInvoiceUpdates() }))!
    expect(getOrders).not.toHaveBeenCalled()
    getOrders.mockResolvedValue({ data: { pagination: { total: 3 } } })
    allowed.value = true
    await nextTick()
    await nextTick()
    expect(getOrders).toHaveBeenCalledWith({ invoice_status: 'pending', invoice_actionable: '1', count_only: 1 })
    expect(count.value).toBe(3)
    getOrders.mockResolvedValue({ data: { pagination: { total: 2 } } })
    updates.emit('changed')
    await nextTick()
    expect(count.value).toBe(2)
    visibility.mockReturnValue('hidden')
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    await vi.advanceTimersByTimeAsync(90_000)
    expect(getOrders).toHaveBeenCalledTimes(2)
    visibility.mockReturnValue('visible')
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(getOrders).toHaveBeenCalledTimes(3)
    allowed.value = false
    await nextTick()
    updates.emit('changed')
    expect(getOrders).toHaveBeenCalledTimes(3)
    expect(count.value).toBe(0)
  } finally {
    scope.stop()
    visibility.mockRestore()
    vi.useRealTimers()
  }
})
