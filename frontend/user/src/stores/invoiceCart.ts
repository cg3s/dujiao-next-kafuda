import { computed, shallowRef, watch } from 'vue'
import { defineStore } from 'pinia'
import { useUserAuthStore } from './userAuth'
import { guestOrderSession } from '../utils/guestOrderAuth'
import { isMemberView } from '../utils/memberView'
import type { InvoiceInfo } from '../composables/useInvoiceForm'

interface InvoiceDraft {
  orderNo: string
  guest: boolean
  product: string
  info: InvoiceInfo
  syncEmail: boolean
  fee: string
  currency: string
}

// Keep billing details out of durable storage and the merchandise cart sync API.
// After submission, the server alone restores the active payment for an order.
export const useInvoiceCart = defineStore('invoice-cart', () => {
  const user = useUserAuthStore()
  const items = shallowRef<InvoiceDraft[]>([])
  let guestSession = guestOrderSession()
  const checkGuest = () => {
    const current = guestOrderSession()
    if (current !== guestSession) {
      items.value = items.value.filter(item => !item.guest)
    }
    guestSession = current
  }
  watch(() => user.token, () => { items.value = [] }, { flush: 'sync' })
  const drafts = computed(() => isMemberView() ? [] : items.value)
  const remove = (orderNo: string) => {
    items.value = items.value.filter(item => item.orderNo !== orderNo)
  }
  function add(draft: InvoiceDraft) {
    checkGuest()
    remove(draft.orderNo)
    items.value = [...items.value, draft]
  }
  return { drafts, add, remove, checkGuest }
})
