import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { adminAssistOrderAPI, hasAdminAssistToken, userOrderAPI } from '../api'
import { ApiRequestError } from '../api/client'
import { debounceAsync } from '../utils/debounce'
import { currentAdminToken, currentUserToken, isMemberView } from '../utils/memberView'
import { directPendingPaymentOrderNo, startDirectOrderPolling } from '../utils/directOrderStatus'
import { startHostedRechargePolling } from '../utils/hostedRechargeStatus'
import { useOrderRechargePanel } from './useOrderRechargePanel'
import { useConfirmDialog } from './useConfirmDialog'
import { toast } from './useToast'
import { useOrderDisplayHelpers } from './useOrderDisplayHelpers'
import { useOrderInvoiceDownload } from './useOrderInvoiceDownload'
import { useOrderPaymentWindow } from './useOrderPaymentWindow'
import { isPaidOrderStatus } from '../utils/paymentResumePolicy'

const ORDER_LOAD_RETRY_DELAYS = [2_000, 5_000]
const DIRECT_PAYMENT_REFRESH_INTERVAL = 10_000
type OrderLoadMode = 'foreground' | 'retry' | 'sync'

/**
 * 已登录用户订单详情逻辑（classic + vault 共用）。
 */
export function useOrderDetail() {
  const route = useRoute()
  const router = useRouter()
  const { confirm: showConfirm } = useConfirmDialog()
  const { t } = useI18n()

  const loading = ref(true)
  const order = ref<any>(null)
  const orderOffline = ref(!navigator.onLine)
  const orderLoadFailed = ref(false)
  const fulfillmentDownloading = ref(false)
  const orderNo = computed(() => String(route.params.order_no || '').trim())
  const currentOrder = computed(() => order.value?.order_no === orderNo.value ? order.value : null)
  const pendingDirectOrderNo = computed(() => directPendingPaymentOrderNo(currentOrder.value))

  const helpers = useOrderDisplayHelpers(order)
  const readOnly = isMemberView()
  const explicitAdminAssist = computed(() => !readOnly && route.query.admin_assist === '1')
  const sessionToken = currentUserToken()
  let adminSessionToken = currentAdminToken()
  const hasStoredUserToken = Boolean((sessionToken || '').trim())
  const hasStoredAdminToken = Boolean((adminSessionToken || '').trim())
  const adminAssist = ref((explicitAdminAssist.value || !hasStoredUserToken) && hasStoredAdminToken)
  // 支付回跳只展示一次，刷新或从历史记录返回时恢复普通订单详情。
  const history = router.options.history
  const fromPayment = ref(history.state?.paymentSuccessOrder === orderNo.value)
  if (fromPayment.value) history.replace(history.location, { ...history.state, paymentSuccessOrder: null })
  const paymentSucceeded = computed(() => fromPayment.value && !adminAssist.value && !readOnly
    && isPaidOrderStatus(currentOrder.value?.status))
  const {
    rechargePanel, deliveryPanel, priceAdjustment,
    directOrderNo, directStatus, directStatusRefresh, directStatusUnavailable,
    hostedRechargeOrderNo, hostedRechargeStatus, hostedRechargeRefresh, hostedRechargeUnavailable,
  } = useOrderRechargePanel(currentOrder, { adminAssist })
  let orderRequest = 0
  let reloading = false
  let disposed = false
  let inFlight: Promise<void> | undefined
  let retryTimer: ReturnType<typeof setTimeout> | undefined
  let directPaymentTimer: ReturnType<typeof setTimeout> | undefined
  let retries = 0
  let initialAttempted = false
  let retryableFailure = false
  const isCurrentSession = () => !disposed && !reloading && (
    adminAssist.value
      ? currentAdminToken() === adminSessionToken
      : currentUserToken() === sessionToken
  )

  const clearInitialRetry = () => {
    clearTimeout(retryTimer)
    retryTimer = undefined
  }

  const clearDirectPaymentRefresh = () => {
    clearTimeout(directPaymentTimer)
    directPaymentTimer = undefined
  }

  const resetOrderLoad = () => {
    orderRequest++
    inFlight = undefined
    clearInitialRetry()
    clearDirectPaymentRefresh()
    debouncedLoadOrder.cancel()
    retries = 0
    initialAttempted = false
    retryableFailure = false
    orderLoadFailed.value = false
  }

  const checkStoredSession = () => {
    if (reloading || isCurrentSession()) return
    reloading = true
    resetOrderLoad()
    order.value = null
    directStatus.value = null
    directStatusUnavailable.value = false
    hostedRechargeStatus.value = null
    hostedRechargeUnavailable.value = false
    loading.value = true
    // 重新经过路由鉴权，并丢弃旧账号的页面状态。
    window.location.reload()
  }
  const handleStoredSessionChange = (event: StorageEvent) => {
    const watchedKey = adminAssist.value ? 'admin_token' : 'user_token'
    if (event.storageArea === localStorage && (event.key === watchedKey || event.key === null)) {
      checkStoredSession()
    }
  }

  const handleDownloadFulfillment = async (number: string) => {
    if (readOnly) return void toast.info(t('memberView.readOnlyAction'))
    if (fulfillmentDownloading.value || !isCurrentSession()) return
    fulfillmentDownloading.value = true
    try {
      const res = adminAssist.value
        ? await adminAssistOrderAPI.downloadFulfillment(number)
        : await userOrderAPI.downloadFulfillment(number)
      if (!isCurrentSession()) return
      const blob = new Blob([res.data], { type: 'text/plain; charset=utf-8' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `fulfillment-${number}.txt`
      a.click()
      URL.revokeObjectURL(url)
    } catch {} finally {
      fulfillmentDownloading.value = false
    }
  }

  const { invoiceDownloading, handleDownloadInvoice } = useOrderInvoiceDownload(currentOrder, {
    isCurrent: isCurrentSession, adminAssist,
  })

  const canLoadInitialOrder = () => isCurrentSession() && !!orderNo.value && !order.value && !inFlight
    && document.visibilityState === 'visible' && navigator.onLine

  const canRetryInitialOrder = () => canLoadInitialOrder() && retryableFailure && retries < ORDER_LOAD_RETRY_DELAYS.length

  const retryInitialOrder = (): void => {
    clearInitialRetry()
    if (!canRetryInitialOrder()) return
    retries++
    void loadOrder('retry')
  }

  const scheduleInitialRetry = (): void => {
    if (retryTimer !== undefined || !canRetryInitialOrder()) return
    retryTimer = setTimeout(retryInitialOrder, ORDER_LOAD_RETRY_DELAYS[retries])
  }

  const loadOrder = async (mode: OrderLoadMode = 'foreground'): Promise<void> => {
    if (!isCurrentSession() || !orderNo.value) return
    if (inFlight) return inFlight
    const number = orderNo.value
    orderOffline.value = !navigator.onLine
    if (orderOffline.value) {
      loading.value = false
      return
    }
    const request = ++orderRequest
    const isCurrent = () => isCurrentSession() && request === orderRequest && number === orderNo.value
    clearInitialRetry()
    initialAttempted = true
    if (mode === 'foreground') loading.value = true
    inFlight = (async () => {
      try {
        const useAdmin = !readOnly && (adminAssist.value || ((explicitAdminAssist.value || !hasStoredUserToken) && hasAdminAssistToken()))
        if (useAdmin && !adminAssist.value) {
          adminAssist.value = true
          adminSessionToken = currentAdminToken()
        }
        const response = useAdmin
          ? await adminAssistOrderAPI.detail(number, { silentBusinessError: mode !== 'foreground' })
          : await userOrderAPI.detail(number, { silentBusinessError: mode !== 'foreground' })
        if (!isCurrent()) return
        if (response.data.data?.order_no !== number) {
          if (mode !== 'sync') {
            order.value = null
            orderLoadFailed.value = true
            retryableFailure = false
          }
          return
        }
        order.value = response.data.data
        if (order.value?.group_buy?.verifying) order.value.payment_review_pending = true
        orderLoadFailed.value = false
        retryableFailure = false
        retries = 0
      } catch (error) {
        if (mode === 'sync' || !isCurrent()) return
        const failure = error instanceof ApiRequestError ? error : undefined
        const status = failure?.status ?? 0
        if (!readOnly && !adminAssist.value && (status === 404 || status === 403) && hasAdminAssistToken()) {
          try {
            const assistResp = await adminAssistOrderAPI.detail(number, { silentBusinessError: true })
            if (!isCurrent()) return
            if (assistResp.data.data?.order_no === number) {
              adminAssist.value = true
              adminSessionToken = currentAdminToken()
              order.value = assistResp.data.data
              orderLoadFailed.value = false
              retryableFailure = false
              retries = 0
              return
            }
          } catch {
            // Fall through to normal error handling when admin assist cannot access the order.
          }
        }
        order.value = null
        orderOffline.value = !navigator.onLine
        orderLoadFailed.value = status !== 404 && status !== 403
        retryableFailure = failure?.kind === 'network' || failure?.kind === 'timeout'
          || status === 408 || (status >= 500 && status < 600)
      }
    })().finally(() => {
      if (!isCurrent()) return
      inFlight = undefined
      loading.value = false
      scheduleInitialRetry()
    })
    return inFlight
  }

  const { paymentWindow, standardPaymentActions } = useOrderPaymentWindow(
    currentOrder, () => loadOrder('sync'),
  )

  const canRefreshDirectPayment = (number: string) => !!number && pendingDirectOrderNo.value === number
    && isCurrentSession() && document.visibilityState === 'visible' && navigator.onLine

  const scheduleDirectPaymentRefresh = (number: string) => {
    clearDirectPaymentRefresh()
    if (canRefreshDirectPayment(number)) {
      directPaymentTimer = setTimeout(() => void refreshDirectPayment(number), DIRECT_PAYMENT_REFRESH_INTERVAL)
    }
  }

  const refreshDirectPayment = async (number: string) => {
    if (pendingDirectOrderNo.value !== number) return
    clearDirectPaymentRefresh()
    if (!canRefreshDirectPayment(number)) return
    await loadOrder('sync')
    if (canRefreshDirectPayment(number)) scheduleDirectPaymentRefresh(number)
  }

  const handleOrderConnectivity = () => {
    const reconnected = orderOffline.value && navigator.onLine
    orderOffline.value = !navigator.onLine
    if (pendingDirectOrderNo.value) {
      void refreshDirectPayment(pendingDirectOrderNo.value)
      return
    }
    if (!canLoadInitialOrder()) {
      clearInitialRetry()
      return
    }
    if (!initialAttempted) void loadOrder()
    else if (reconnected) retryInitialOrder()
    else scheduleInitialRetry()
  }

  const handlePageResume = () => {
    checkStoredSession()
    handleOrderConnectivity()
  }

  const debouncedLoadOrder = debounceAsync(() => {
    retries = 0
    return loadOrder()
  }, 300)

  watch(pendingDirectOrderNo, scheduleDirectPaymentRefresh)

  watch([directOrderNo, directStatusRefresh], ([number], [previousNumber], onCleanup) => {
    if (number !== previousNumber) {
      directStatus.value = null
      directStatusUnavailable.value = false
    }
    if (!number) return
    onCleanup(startDirectOrderPolling(
      async () => {
        if (!isCurrentSession()) return null
        const response = adminAssist.value
          ? await adminAssistOrderAPI.directStatus(number)
          : await userOrderAPI.directStatus(number)
        return response.data.data
      },
      (status) => {
        if (!isCurrentSession() || number !== directOrderNo.value) return
        directStatusUnavailable.value = status === null
        if (!status) return
        directStatus.value = status
        if (status.stage === 'manual_review' && order.value?.status === 'paid') void loadOrder('sync')
      },
      document,
      async (stage) => {
        if (!isCurrentSession() || number !== directOrderNo.value || order.value?.status === stage) return true
        await loadOrder('sync')
        return !isCurrentSession() || number !== directOrderNo.value || order.value?.status === stage
      },
      { isOnline: () => navigator.onLine, events: window },
    ))
  })

  watch([hostedRechargeOrderNo, hostedRechargeRefresh], ([number], [previousNumber], onCleanup) => {
    if (number !== previousNumber) {
      hostedRechargeStatus.value = null
      hostedRechargeUnavailable.value = false
    }
    if (!number) return
    onCleanup(startHostedRechargePolling(
      async () => {
        if (!isCurrentSession()) return null
        const response = adminAssist.value
          ? await adminAssistOrderAPI.hostedRechargeStatus(number)
          : await userOrderAPI.hostedRechargeStatus(number)
        return response.data.data
      },
      (status) => {
        if (!isCurrentSession() || number !== hostedRechargeOrderNo.value) return
        hostedRechargeUnavailable.value = status === null
        if (!status) return
        hostedRechargeStatus.value = status
      },
      document,
      async (stage) => {
        const expected = stage === 'succeeded' ? 'completed' : stage === 'refunded' ? 'refunded' : ''
        if (!isCurrentSession() || number !== hostedRechargeOrderNo.value) return true
        if (expected && order.value?.status === expected) return true
        await loadOrder('sync')
        if (!expected) return true
        return !isCurrentSession() || number !== hostedRechargeOrderNo.value || order.value?.status === expected
      },
      { isOnline: () => navigator.onLine, events: window },
    ))
  })

  watch(orderNo, (number) => {
    fromPayment.value = false
    resetOrderLoad()
    order.value = null
    if (number) void loadOrder()
  }, { flush: 'sync' })

  const cancelOrder = async () => {
    if (readOnly) return void toast.info(t('memberView.readOnlyAction'))
    if (adminAssist.value) return void toast.info(t('orderDetail.adminAssistReadOnly'))
    if (!standardPaymentActions.value) return
    const number = order.value?.order_no
    const isCurrent = () => isCurrentSession() && number === orderNo.value
    if (!number || !isCurrent()) return
    const confirmed = await showConfirm({
      title: t('orderDetail.cancel'),
      message: t('orderDetail.cancelConfirm'),
      confirmText: t('common.confirm'),
      cancelText: t('common.cancel'),
      variant: 'danger',
    })
    if (!confirmed || !isCurrent() || !standardPaymentActions.value) return
    try {
      await userOrderAPI.cancel(number)
      if (!isCurrent()) return
      if (pendingDirectOrderNo.value === number) {
        // A payment refresh started before cancellation may still carry the old status.
        resetOrderLoad()
        await refreshDirectPayment(number)
      } else {
        await debouncedLoadOrder()
      }
    } catch (error) {
      if (!isCurrent()) return
      // A payment may have been started in another tab while the dialog was open.
      await loadOrder('sync')
      if (isCurrent() && standardPaymentActions.value) {
        toast.error(error instanceof ApiRequestError && error.message || t('orderDetail.cancelFailed'))
      }
    }
  }

  onMounted(() => {
    window.addEventListener('storage', handleStoredSessionChange)
    window.addEventListener('online', handleOrderConnectivity)
    window.addEventListener('offline', handleOrderConnectivity)
    window.addEventListener('pageshow', handlePageResume)
    document.addEventListener('visibilitychange', handlePageResume)
    checkStoredSession()
    if (!isCurrentSession()) return
    if (!route.params.order_no) {
      router.push(adminAssist.value ? '/' : '/me/orders')
      return
    }
    loadOrder()
  })

  onUnmounted(() => {
    disposed = true
    window.removeEventListener('storage', handleStoredSessionChange)
    window.removeEventListener('online', handleOrderConnectivity)
    window.removeEventListener('offline', handleOrderConnectivity)
    window.removeEventListener('pageshow', handlePageResume)
    document.removeEventListener('visibilitychange', handlePageResume)
    resetOrderLoad()
  })

  return {
    adminAssist,
    paymentSucceeded,
    loading,
    order,
    orderOffline,
    orderLoadFailed,
    rechargePanel, deliveryPanel, priceAdjustment,
    directOrderNo,
    directStatus,
    hostedRechargeStatus,
    debouncedLoadOrder,
    paymentWindow,
    standardPaymentActions,
    cancelOrder,
    fulfillmentDownloading,
    handleDownloadFulfillment,
    invoiceDownloading,
    handleDownloadInvoice,
    ...helpers,
  }
}
