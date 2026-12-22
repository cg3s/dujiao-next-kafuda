import { ref, watch } from 'vue'
import { useDocumentVisibility, useEventBus } from '@vueuse/core'
import { adminAPI } from '@/api/admin'
import { useAdminAuthStore } from '@/stores/auth'

export const pendingInvoiceQuery = { invoice_status: 'pending', invoice_actionable: '1' }
export const useInvoiceUpdates = () => useEventBus<'changed' | 'open'>('admin-invoice-queue')

export function usePendingInvoices() {
  const auth = useAdminAuthStore()
  const visibility = useDocumentVisibility()
  const updates = useInvoiceUpdates()
  const count = ref(0)
  watch([() => auth.hasPermission('GET:/admin/orders'), visibility], ([allowed, visible], _, onCleanup) => {
    if (!allowed) count.value = 0
    if (!allowed || visible !== 'visible') return

    let generation = 0
    const refresh = async () => {
      const request = ++generation
      try {
        const { data } = await adminAPI.getOrders({ ...pendingInvoiceQuery, count_only: 1 })
        if (generation === request) count.value = Number(data.pagination?.total) || 0
      } catch {
        // 保留上一次的提醒。接口层已提示错误，等下次激活页面后再恢复轮询。
        if (generation === request) window.clearInterval(timer)
      }
    }
    const timer = window.setInterval(refresh, 90_000)
    const off = updates.on(event => { if (event === 'changed') void refresh() })
    void refresh()
    onCleanup(() => {
      generation++
      off()
      window.clearInterval(timer)
    })
  }, { immediate: true })
  return count
}
