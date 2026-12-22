import { computed, onUnmounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiRequestError } from '../api/client'
import { invoiceReissueAPI, type InvoiceQuote } from '../api/invoiceReissue'
import { useInvoiceCart } from '../stores/invoiceCart'
import { useUserAuthStore } from '../stores/userAuth'
import { loadGuestOrderAuth } from '../utils/guestOrderAuth'
import { currentUserToken, isMemberView } from '../utils/memberView'
import { validInvoiceQuote } from '../utils/invoiceReissue'
import type { InvoiceInfo } from './useInvoiceForm'

export function useInvoiceReissue(orderNo: string, guest: boolean) {
  const { t } = useI18n()
  const user = useUserAuthStore()
  const cart = useInvoiceCart()
  cart.checkGuest()
  const draft = computed(() => cart.drafts.find(item => item.orderNo === orderNo && item.guest === guest))
  const credentials = guest ? loadGuestOrderAuth() : user.token
  const guestEmail = computed(() => typeof credentials === 'string' ? '' : credentials.email)
  const api = invoiceReissueAPI(orderNo, credentials)
  const quote = shallowRef<InvoiceQuote>()
  const busy = ref(false)
  const error = ref('')
  let revision = 0
  let disposed = false

  const isCurrent = () => {
    if (disposed || isMemberView()) return false
    if (typeof credentials === 'string') {
      return !!credentials && user.token === credentials && currentUserToken() === credentials
    }
    const active = loadGuestOrderAuth()
    return !!credentials.email && !!credentials.order_password &&
      credentials.email === active.email && credentials.order_password === active.order_password
  }

  async function load(request: () => Promise<InvoiceQuote>) {
    const version = ++revision
    error.value = ''
    busy.value = true
    try {
      if (!isCurrent()) throw new Error()
      const data = await request()
      if (disposed || version !== revision) return
      if (!isCurrent() || !validInvoiceQuote(data, orderNo)) throw new Error()
      quote.value = data
      if (data.status !== 'ready') cart.remove(orderNo)
      return data
    } catch (cause) {
      if (disposed || version !== revision) return
      error.value = cause instanceof ApiRequestError && cause.message || t('invoice.reissue.loadFailed')
    } finally {
      if (version === revision) busy.value = false
    }
  }

  onUnmounted(() => { disposed = true })
  return {
    cart, draft, guestEmail, quote, busy, error, isCurrent,
    preview: (type: InvoiceInfo['invoice_type']) => load(() => api.preview(type)),
    submit: (info: InvoiceInfo, expectedFee: string, channel: number, expectedPayable?: string) =>
      load(() => api.submit(info, expectedFee, channel, expectedPayable)),
    refresh: (requestNo: string) => load(() => api.status(requestNo)),
  }
}
