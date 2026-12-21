import { computed, ref, watch, type Ref } from 'vue'
import { useAppStore } from '../stores/app'
import type { OrderDisplayData } from '../utils/orderPresentation'

export interface PaymentWindow {
  orderNo: string
  countdown: string
  expired: boolean
  offline: boolean
}

// Only the server knows whether a payment link has been issued and can still collect money.
export function useOrderPaymentWindow(order: Ref<OrderDisplayData | null>, refresh: () => Promise<void>) {
  const app = useAppStore()
  const pending = computed(() => order.value?.status === 'pending_payment' && !order.value.payment_review_pending)
  const standardPaymentActions = computed(() => pending.value && !order.value?.payment_awaiting_closure)
  const number = computed(() => pending.value && order.value?.payment_awaiting_closure ? order.value.order_no : '')
  const deadline = computed(() => {
    if (!number.value) return null
    const time = Date.parse(order.value?.payment_deadline || order.value?.expires_at || '')
    return Number.isFinite(time) ? time : null
  })
  const now = ref(app.getServerTime())
  const offline = ref(false)
  const paymentWindow = computed<PaymentWindow | null>(() => {
    if (!number.value) return null
    const seconds = deadline.value === null ? null : Math.max(0, Math.ceil((deadline.value - now.value) / 1000))
    return {
      orderNo: number.value,
      countdown: seconds ? [Math.floor(seconds / 60), seconds % 60].map(n => String(n).padStart(2, '0')).join(':') : '',
      expired: seconds === 0,
      offline: offline.value,
    }
  })

  watch([number, deadline], ([id, end], _, onCleanup) => {
    if (!id) return
    let timer: ReturnType<typeof setTimeout>
    let refreshing = false
    let nextRefresh = app.getServerTime() + 15_000
    let expired = false
    let attempts = 0
    const tick = () => {
      clearTimeout(timer)
      now.value = app.getServerTime()
      offline.value = !navigator.onLine
      if (document.visibilityState !== 'visible') return
      // Expiry is a reason to check the payment, never proof that the order was canceled.
      if (!expired && end !== null && now.value >= end) {
        expired = true
        nextRefresh = now.value
      }
      if (!offline.value && !refreshing && now.value >= nextRefresh) {
        refreshing = true
        if (expired) attempts++
        nextRefresh = now.value + (attempts > 4 ? 60_000 : 15_000)
        void refresh().finally(() => { refreshing = false })
      }
      if (!expired && end !== null) {
        timer = setTimeout(tick, Math.min(1000, end - now.value))
      } else if (!offline.value) {
        timer = setTimeout(tick, Math.max(1000, nextRefresh - now.value))
      }
    }
    document.addEventListener('visibilitychange', tick)
    window.addEventListener('online', tick)
    window.addEventListener('offline', tick)
    window.addEventListener('pageshow', tick)
    tick()
    onCleanup(() => {
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', tick)
      window.removeEventListener('online', tick)
      window.removeEventListener('offline', tick)
      window.removeEventListener('pageshow', tick)
    })
  }, { immediate: true })
  return { paymentWindow, standardPaymentActions }
}
