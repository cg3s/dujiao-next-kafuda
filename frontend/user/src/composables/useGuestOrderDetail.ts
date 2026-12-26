import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { adminAssistOrderAPI, guestOrderAPI, hasAdminAssistToken, userOrderAPI } from '../api'
import { useUserAuthStore } from '../stores/userAuth'
import { validGuestOrderNo } from '../utils/guestOrderClaim'
import { currentUserToken, isMemberView } from '../utils/memberView'
import { debounceAsync } from '../utils/debounce'
import { startDirectOrderPolling } from '../utils/directOrderStatus'
import { startHostedRechargePolling } from '../utils/hostedRechargeStatus'
import { useOrderRechargePanel } from './useOrderRechargePanel'
import { clearGuestOrderAuth, loadGuestOrderAuth, saveGuestOrderAuth } from '../utils/guestOrderAuth'
import { resolveGuestOrderDetailViewState } from '../utils/guestOrderDetailState'
import { useOrderDisplayHelpers } from './useOrderDisplayHelpers'
import { useOrderInvoiceDownload } from './useOrderInvoiceDownload'
import { useOrderPaymentWindow } from './useOrderPaymentWindow'

/**
 * 游客订单详情逻辑（classic + vault 共用）。
 */
export function useGuestOrderDetail() {
  const route = useRoute()
  const router = useRouter()
  const { t } = useI18n()
  const member = useUserAuthStore()

  const loading = ref(true)
  const order = ref<any>(null)
  const authError = ref('')
  const auth = ref({
    email: '',
    order_password: '',
  })
  const fulfillmentDownloading = ref(false)
  const orderNo = computed(() => String(route.params.order_no || '').trim())
  const currentOrder = computed(() => order.value?.order_no === orderNo.value ? order.value : null)
  const {
    rechargePanel, deliveryPanel, priceAdjustment,
    directOrderNo, directStatus, directStatusRefresh, directStatusUnavailable,
    hostedRechargeOrderNo, hostedRechargeStatus, hostedRechargeRefresh, hostedRechargeUnavailable,
  } = useOrderRechargePanel(currentOrder, { guestAuth: auth })

  const helpers = useOrderDisplayHelpers(order)

  const handleDownloadFulfillment = async (orderNo: string) => {
    if (fulfillmentDownloading.value) return
    fulfillmentDownloading.value = true
    try {
      const res = await guestOrderAPI.downloadFulfillment(orderNo, {
        email: auth.value.email,
        order_password: auth.value.order_password,
      })
      const blob = new Blob([res.data], { type: 'text/plain; charset=utf-8' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `fulfillment-${orderNo}.txt`
      a.click()
      URL.revokeObjectURL(url)
    } catch {} finally {
      fulfillmentDownloading.value = false
    }
  }

  const loadSavedAuth = () => {
    auth.value = loadGuestOrderAuth()
  }

  const hasAuth = computed(() => Boolean(auth.value.email && auth.value.order_password))
  const showAuthForm = computed(() => !hasAuth.value || authError.value !== '')
  const viewState = computed(() => resolveGuestOrderDetailViewState({
    loading: loading.value,
    order: order.value,
    showAuthForm: showAuthForm.value,
  }))

  // Registration can transfer the order while the buyer is away on the auth page.
  // Check the current member's order API before replacing an expired guest link.
  const openMemberOrder = async (number: string) => {
    const token = member.token
    if (!token || isMemberView() || !validGuestOrderNo(number) || token !== currentUserToken()) return false
    const path = route.path
    try {
      const response = await userOrderAPI.detail(number, { authToken: token, silentBusinessError: true })
      if (disposed || path !== route.path || number !== orderNo.value || response.data.data?.order_no !== number
        || token !== member.token || token !== currentUserToken()) return false
      if (hasAuth.value && member.user?.email?.trim().toLowerCase() === auth.value.email.trim().toLowerCase()) {
        clearGuestOrderAuth()
      }
      await router.replace({ name: 'order-detail', params: { order_no: number } })
      return true
    } catch {
      return false
    }
  }

  const loadOrder = async () => {
    loading.value = true
    const number = orderNo.value
    try {
      if (!hasAuth.value) {
        if (await openMemberOrder(number)) return
        if (number && hasAdminAssistToken()) {
          try {
            const assistResp = await adminAssistOrderAPI.detail(number, { silentBusinessError: true })
            if (assistResp.data.data?.order_no === number) {
              await router.replace(`/orders/${encodeURIComponent(number)}?admin_assist=1`)
              return
            }
          } catch {
            // Ignore invalid/expired admin tokens and fall back to normal guest verification.
          }
        }
        order.value = null
        authError.value = t('guestOrderDetail.authRequired')
        return
      }
      const response = await guestOrderAPI.detail(number, {
        email: auth.value.email,
        order_password: auth.value.order_password,
      }, { silentBusinessError: true })
      order.value = response.data.data
      authError.value = ''
    } catch (error) {
      if (await openMemberOrder(number)) return
      order.value = null
      authError.value = t('guestOrderDetail.authInvalid')
    } finally {
      loading.value = false
    }
  }

  const debouncedLoadOrder = debounceAsync(loadOrder, 300)

  const persistAuth = () => {
    saveGuestOrderAuth({
      email: auth.value.email,
      order_password: auth.value.order_password,
    })
  }

  const handleAuthSubmit = async () => {
    authError.value = ''
    if (!hasAuth.value) {
      authError.value = t('guestOrderDetail.authRequired')
      return
    }
    persistAuth()
    loading.value = true
    await debouncedLoadOrder()
  }

  const clearAuth = () => {
    clearGuestOrderAuth()
    auth.value = { email: '', order_password: '' }
    order.value = null
    directStatus.value = null
    directStatusUnavailable.value = false
    hostedRechargeStatus.value = null
    hostedRechargeUnavailable.value = false
    authError.value = t('guestOrderDetail.authRequired')
  }

  let disposed = false
  const { paymentWindow, standardPaymentActions } = useOrderPaymentWindow(currentOrder, async () => {
    const previous = currentOrder.value
    const credentials = auth.value
    if (disposed || !previous || showAuthForm.value) return
    try {
      const response = await guestOrderAPI.detail(previous.order_no, credentials, { silentBusinessError: true })
      if (disposed || currentOrder.value !== previous || auth.value !== credentials || showAuthForm.value) return
      if (response.data.data?.order_no === previous.order_no) order.value = response.data.data
    } catch {
      // A transient refresh failure must not clear the verified guest's order or reopen the form.
    }
  })
  const { invoiceDownloading, handleDownloadInvoice } = useOrderInvoiceDownload(currentOrder, {
    isCurrent: () => !disposed && !showAuthForm.value, guestAuth: auth,
  })

  watch([directOrderNo, directStatusRefresh], ([number], _prev, onCleanup) => {
    directStatus.value = null
    directStatusUnavailable.value = false
    if (!number || !hasAuth.value) return
    const credentials = {
      email: auth.value.email,
      order_password: auth.value.order_password,
    }
    onCleanup(startDirectOrderPolling(
      async () => {
        const response = await guestOrderAPI.directStatus(number, credentials)
        return response.data.data
      },
      (status) => {
        if (disposed || number !== directOrderNo.value) return
        directStatusUnavailable.value = status === null
        if (!status) return
        directStatus.value = status
        if (status.stage === 'manual_review' && order.value?.status === 'paid') void loadOrder()
      },
      document,
      async (stage) => {
        if (disposed || number !== directOrderNo.value || order.value?.status === stage) return true
        await loadOrder()
        return disposed || number !== directOrderNo.value || order.value?.status === stage
      },
      { isOnline: () => navigator.onLine, events: window },
    ))
  })

  watch([hostedRechargeOrderNo, hostedRechargeRefresh], ([number], _prev, onCleanup) => {
    hostedRechargeStatus.value = null
    hostedRechargeUnavailable.value = false
    if (!number || !hasAuth.value) return
    const credentials = {
      email: auth.value.email,
      order_password: auth.value.order_password,
    }
    onCleanup(startHostedRechargePolling(
      async () => {
        const response = await guestOrderAPI.hostedRechargeStatus(number, credentials)
        return response.data.data
      },
      (status) => {
        if (disposed || number !== hostedRechargeOrderNo.value) return
        hostedRechargeUnavailable.value = status === null
        if (!status) return
        hostedRechargeStatus.value = status
      },
      document,
      async (stage) => {
        const expected = stage === 'succeeded' ? 'completed' : stage === 'refunded' ? 'refunded' : ''
        if (disposed || number !== hostedRechargeOrderNo.value) return true
        if (expected && order.value?.status === expected) return true
        await loadOrder()
        if (!expected) return true
        return disposed || number !== hostedRechargeOrderNo.value || order.value?.status === expected
      },
      { isOnline: () => navigator.onLine, events: window },
    ))
  })

  onMounted(() => {
    if (!route.params.order_no) {
      router.push('/guest/orders')
      return
    }
    loadSavedAuth()
    loadOrder()
  })

  onUnmounted(() => {
    disposed = true
    debouncedLoadOrder.cancel()
  })

  return {
    loading,
    order,
    rechargePanel, deliveryPanel, priceAdjustment,
    directOrderNo,
    directStatus,
    hostedRechargeStatus,
    authError,
    auth,
    showAuthForm,
    viewState,
    paymentWindow,
    standardPaymentActions,
    debouncedLoadOrder,
    handleAuthSubmit,
    clearAuth,
    fulfillmentDownloading,
    handleDownloadFulfillment,
    invoiceDownloading,
    handleDownloadInvoice,
    ...helpers,
  }
}
