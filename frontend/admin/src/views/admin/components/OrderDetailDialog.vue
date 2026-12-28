<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Package } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import type { AdminOrder, AdminOrderItem, AdminFulfillment, AdminProcurementOrder, AdminPayment } from '@/api/types'
import IdCell from '@/components/IdCell.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogScrollContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Checkbox } from '@/components/ui/checkbox'
import { Card, CardContent } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import {
  extractPaymentIPCheck,
  orderStatusClass,
  orderStatusLabel,
  paymentExceptionLabel as paymentExceptionLabelMap,
  paymentIPCheckReasonLabel as paymentIPCheckReasonLabelMap,
  paymentStatusClass as paymentStatusClassMap,
  paymentStatusLabel as paymentStatusLabelMap,
} from '@/utils/status'
import {
  fulfillmentStatusLabel as fulfillmentStatusLabelMap,
  fulfillmentTypeLabel as fulfillmentTypeLabelMap,
} from '@/utils/fulfillment'
import { formatDate, formatMoney, getLocalizedText, hasPositiveAmount } from '@/utils/format'
import { providerTypeLabel as providerTypeLabelMap, paymentChannelTypeLabel as paymentChannelTypeLabelMap, formatFeeRate } from '@/utils/paymentChannelDisplay'
import { resolveSkuCodeFromSnapshot, resolveSkuSpecFromSnapshot } from '@/utils/sku'
import { adminUrl } from '@/utils/adminBase'
import { confirmAction } from '@/utils/confirm'
import { notifyError, notifySuccess } from '@/utils/notify'
import { useAdminAuthStore } from '@/stores/auth'
import { useInvoiceUpdates } from '@/composables/usePendingInvoices'
import { buildItemRefundAllocation, calcItemProfit, toNumber } from '@/utils/orderProfit'
import DirectQuoteCosts from './DirectQuoteCosts.vue'

const props = defineProps<{
  modelValue: boolean
  order: AdminOrder | null
  siteCurrency: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'refresh'): void
  (e: 'openFulfillment', order: AdminOrder, parentId?: number): void
}>()

const { t, te, locale } = useI18n()

const detailLoading = ref(false)
const detailError = ref('')
const selectedOrder = ref<AdminOrder | null>(null)
const openOrderId = computed(() => props.modelValue ? props.order?.id : undefined)
let detailSession = 0
let detailRequest = 0

const captureOrderContext = (orderId: number) => {
  const session = detailSession
  return () => session === detailSession && openOrderId.value === orderId
}

const auth = useAdminAuthStore()
const isOpenDirectOrder = (order: AdminOrder) => order.status === 'paid' || order.status === 'fulfilling'
const canConfirmUpstreamCompletion = (order: AdminOrder) => {
  const recharge = order.direct_recharge
  const attempt = recharge?.attempt
  return Boolean(isOpenDirectOrder(order) && recharge?.can_confirm_upstream_completion && recharge.child_id > 0 &&
    attempt && attempt.id > 0 && !attempt.active && attempt.upstream_order_id &&
    auth.hasPermission('POST:/admin/orders/:id/direct-confirm-upstream'))
}
const directCompleting = ref(false)
const handleDirectManualAction = async (action: 'complete' | 'release' | 'confirmUpstream') => {
  const order = selectedOrder.value
  const recharge = order?.direct_recharge
  const attempt = recharge?.attempt
  if (!order || !isOpenDirectOrder(order) || !recharge || !attempt || attempt.active || directCompleting.value) return
  if (action === 'confirmUpstream' ? !canConfirmUpstreamCompletion(order) : recharge.stage !== 'manual_delivery') return
  const isCurrent = captureOrderContext(order.id)
  if (!isCurrent()) return
  directCompleting.value = true
  try {
    const confirmed = await confirmAction({
      title: t(`admin.orders.directReview.${action}`),
      description: t(`admin.orders.directReview.${action}Prompt`),
      variant: 'destructive',
    })
    if (!confirmed || !isCurrent()) return
    if (action === 'confirmUpstream') {
      const current = selectedOrder.value
      if (!current || !canConfirmUpstreamCompletion(current) || current.direct_recharge?.attempt?.id !== attempt.id) return
      await adminAPI.confirmDirectUpstreamCompletion(recharge.child_id, attempt.id)
    } else {
      const submit = action === 'release' ? adminAPI.releaseDirectOrder : adminAPI.completeDirectOrder
      await submit(recharge.child_id, attempt.id)
    }
    if (isCurrent()) await fetchOrderDetail(order.id)
    emit('refresh')
  } catch {
    // The shared API client displays the error.
  } finally {
    if (isCurrent()) directCompleting.value = false
  }
}
const reconcileOrderID = ref('')
const directReconciliation = computed(() => {
  const order = selectedOrder.value
  const recharge = order?.direct_recharge
  if (!order || !isOpenDirectOrder(order) || recharge?.stage !== 'manual_review' || recharge.reason !== 'outcome_unknown' ||
      !recharge.attempt?.active || recharge.attempt.upstream_order_id || !auth.hasPermission('POST:/admin/orders/:id/direct-reconcile')) return null
  return { order, recharge, attempt: recharge.attempt }
})
const isAvanfinityDirectOrder = computed(() => {
  const order = selectedOrder.value
  if (!order) return false
  const items = order.items?.length ? order.items : (order.children ?? []).flatMap((c) => c.items ?? [])
  return items.some((i) => i.fulfillment_type === 'avanfinity')
})
const reconcileDirect = async () => {
  const target = directReconciliation.value
  const upstreamID = reconcileOrderID.value.trim()
  const validID = isAvanfinityDirectOrder.value
    ? /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(upstreamID)
    : /^\d{1,20}$/.test(upstreamID)
  if (!target || directCompleting.value || !validID) return
  const isCurrent = captureOrderContext(target.order.id)
  if (!isCurrent()) return
  directCompleting.value = true
  try {
    await adminAPI.reconcileDirectOrder(target.recharge.child_id, target.attempt.id, upstreamID)
    if (isCurrent()) await fetchOrderDetail(target.order.id)
    emit('refresh')
  } catch {
    if (!isCurrent()) return
    // Re-read the order in case the result was committed or a worker recovered it.
    const request = detailRequest
    try {
      const response = await adminAPI.getOrder(target.order.id)
      const order: AdminOrder | null = response.data.data
      if (!isCurrent() || request !== detailRequest || order?.id !== target.order.id) return
      selectedOrder.value = order
      ensureRefundTabAvailable(order)
      const current = directReconciliation.value
      if (current?.recharge.child_id !== target.recharge.child_id || current?.attempt.id !== target.attempt.id) emit('refresh')
    } catch {
      // Keep the current detail and input if the read also fails.
    }
  } finally {
    if (isCurrent()) directCompleting.value = false
  }
}
watch([
  () => directReconciliation.value?.recharge.child_id,
  () => directReconciliation.value?.attempt.id,
], () => { reconcileOrderID.value = '' })
const procurementOrder = ref<AdminProcurementOrder | null | undefined>(null)

const refundSubmitting = ref(false)
const refundError = ref('')
const refundSuccess = ref('')
const refundTab = ref<'manual' | 'wallet'>('wallet')
const refundForm = reactive({
  amount: '',
  remark: '',
})
const manualRefundSubmitting = ref(false)
const manualRefundError = ref('')
const manualRefundSuccess = ref('')
const manualRefundForm = reactive({
  amount: '',
  reason: '',
  paymentFeeRefunded: true,
})
const manualConfirmSubmitting = ref(false)
const manualConfirmError = ref('')
const manualConfirmSuccess = ref('')
const manualConfirmForm = reactive({
  providerRef: '',
  remark: '',
})
// 管理员必须明确选择要确认的那一条支付记录，不再默认取最新一条。
const manualConfirmPaymentId = ref<number | null>(null)


const userDetailLink = (userId: number) => adminUrl(`/users/${userId}`)
const productLink = (productId: number) => adminUrl(`/products?product_id=${productId}`)
const couponCodeLink = (code: string) => adminUrl(`/coupons?code=${encodeURIComponent(code)}`)
const promotionLink = (promotionId: number) => adminUrl(`/promotions?id=${promotionId}`)
const paymentLink = (paymentId: number) => adminUrl(`/payments?payment_id=${paymentId}`)

const statusLabel = (status: string) => orderStatusLabel(t, status)
const statusClass = (status: string) => orderStatusClass(status)
const fulfillmentTypeLabel = (type: string) => fulfillmentTypeLabelMap(t, type, 'admin.orders')
const fulfillmentStatusLabel = (status: string) => fulfillmentStatusLabelMap(t, status, 'admin.orders')
const paymentStatusLabel = (status: string) => paymentStatusLabelMap(t, status)
const paymentStatusClass = (status: string) => paymentStatusClassMap(status)

const providerTypeLabel = (value?: string) => providerTypeLabelMap(t, value)
const paymentChannelTypeLabel = (payment: AdminPayment) => paymentChannelTypeLabelMap(t, payment)

// 退款分摊按订单缓存；父订单的分摊同时覆盖其子订单项（按 item.id 查）。
const refundAllocationCache = new WeakMap<AdminOrder, Map<number, number>>()

const refundAllocationOf = (order: AdminOrder) => {
  let allocation = refundAllocationCache.get(order)
  if (!allocation) {
    allocation = buildItemRefundAllocation(order)
    refundAllocationCache.set(order, allocation)
  }
  return allocation
}

const itemRefundAmount = (order: AdminOrder | null, item: AdminOrderItem) => {
  if (!order) return 0
  return refundAllocationOf(order).get(item.id) || 0
}

const itemProfit = (order: AdminOrder | null, item: AdminOrderItem) => {
  if (!order) return 0
  return calcItemProfit(order, item, refundAllocationOf(order), order.refund_reverses_cost === true)
}

const orderPaymentFee = (order: AdminOrder | null) => {
  if (!order?.payments?.length) return 0
  const fee = order.payments.reduce((sum, payment) => {
    if (payment.status !== 'success' || payment.fee_policy !== 'merchant_absorbed') return sum
    return sum + Math.max(toNumber(payment.fee_amount), 0)
  }, 0)
  return Number(fee.toFixed(2))
}

const orderProfit = (order: AdminOrder | null) => {
  if (!order?.items?.length) return 0
  const itemTotal = order.items.reduce((sum, item) => sum + itemProfit(order, item), 0)
  return Number((itemTotal - orderPaymentFee(order)).toFixed(2))
}

const hasWalletPayment = (order: AdminOrder) => hasPositiveAmount(order?.wallet_paid_amount)
const hasOnlinePayment = (order: AdminOrder) => hasPositiveAmount(order?.online_paid_amount)
const formatDiscountMoney = (amount?: string | number, currency?: string) => {
  return hasPositiveAmount(amount) ? `-${formatMoney(amount, currency)}` : formatMoney(amount, currency)
}

const positiveAmountValue = (amount?: string | number) => {
  const value = Number(amount)
  return Number.isFinite(value) && value > 0 ? value : 0
}

const itemDiscountTotal = (item: AdminOrderItem) => {
  return Number((
    positiveAmountValue(item.promotion_discount_amount)
    + positiveAmountValue(item.member_discount_amount)
    + positiveAmountValue(item.wholesale_discount_amount)
    + positiveAmountValue(item.coupon_discount_amount)
  ).toFixed(2))
}

const hasItemDiscount = (item: AdminOrderItem) => itemDiscountTotal(item) > 0

const formatItemDiscountTotal = (item: AdminOrderItem, currency?: string) => {
  return formatMoney(itemDiscountTotal(item).toFixed(2), currency)
}

const itemPaidAmount = (item: AdminOrderItem) => {
  const paid = positiveAmountValue(item.total_price) - positiveAmountValue(item.coupon_discount_amount)
  return Number(Math.max(0, paid).toFixed(2))
}

const formatItemPaidAmount = (item: AdminOrderItem, currency?: string) => {
  return formatMoney(itemPaidAmount(item).toFixed(2), currency)
}

const orderPaymentMethodLabel = (order: AdminOrder) => {
  if (hasWalletPayment(order) && hasOnlinePayment(order)) {
    return t('admin.orders.paymentMethodMixed')
  }
  if (hasWalletPayment(order)) {
    return t('admin.orders.paymentMethodWalletOnly')
  }
  if (hasOnlinePayment(order)) {
    return t('admin.orders.paymentMethodOnlineOnly')
  }
  return t('admin.orders.paymentMethodUnknown')
}

const canCreateFulfillment = (order: AdminOrder | null) => {
  if (!order) return false
  if (order.fulfillment) return false
  if (order.parent_id == null && Array.isArray(order.children) && order.children.length > 0) return false
  if (Array.isArray(order.items) && order.items.length > 0 && !order.items.every((item: AdminOrderItem) => item.fulfillment_type === 'manual')) {
    return false
  }
  return order.status === 'paid' || order.status === 'fulfilling'
}

const canCreateChildFulfillment = (order: AdminOrder | null) => {
  if (!canCreateFulfillment(order)) return false
  if (!order || !order.items || !order.items.length) return false
  return order.items.every((item: AdminOrderItem) => item.fulfillment_type === 'manual')
}

const formatManualValue = (value: unknown) => {
  if (Array.isArray(value)) {
    return value.map((item) => String(item)).join(', ')
  }
  if (value === null || value === undefined) {
    return '-'
  }
  if (typeof value === 'object') {
    try {
      return JSON.stringify(value)
    } catch {
      return String(value)
    }
  }
  return String(value)
}

type ManualFormSnapshotField = {
  key: string
  label?: Record<string, unknown> | string
}

const normalizeManualSnapshotFields = (schemaSnapshot: Record<string, unknown> | null | undefined): ManualFormSnapshotField[] => {
  if (!schemaSnapshot || typeof schemaSnapshot !== 'object') return []
  const rawFields = Array.isArray(schemaSnapshot.fields) ? schemaSnapshot.fields : []
  return rawFields
    .map((field) => {
      if (!field || typeof field !== 'object') return null
      const key = String((field as Record<string, unknown>).key || '').trim()
      if (!key) return null
      return {
        key,
        label: (field as Record<string, unknown>).label as Record<string, unknown> | string | undefined,
      } satisfies ManualFormSnapshotField
    })
    .filter(Boolean) as ManualFormSnapshotField[]
}

const resolveManualFieldLabel = (field: ManualFormSnapshotField) => {
  const localized = getLocalizedText(field.label)
  if (localized) return String(localized)
  return field.key
}

const manualSubmissionRows = (
  submission: Record<string, unknown> | null | undefined,
  schemaSnapshot?: Record<string, unknown> | null
) => {
  if (!submission || typeof submission !== 'object') return []

  const entries = Object.entries(submission).filter(([key]) => String(key).trim() !== '')
  if (entries.length === 0) return []

  const valueMap = new Map(entries.map(([key, value]) => [String(key), value] as const))
  const rows: Array<{ key: string; label: string; value: string }> = []

  normalizeManualSnapshotFields(schemaSnapshot).forEach((field) => {
    if (!valueMap.has(field.key)) return
    rows.push({
      key: field.key,
      label: resolveManualFieldLabel(field),
      value: formatManualValue(valueMap.get(field.key)),
    })
    valueMap.delete(field.key)
  })

  valueMap.forEach((value, key) => {
    rows.push({
      key,
      label: key,
      value: formatManualValue(value),
    })
  })

  return rows
}

const parseOrderItemSkuId = (item: AdminOrderItem & Record<string, unknown>) => {
  const snapshot = item?.sku_snapshot as Record<string, unknown> | undefined
  const value = Number(item?.sku_id || snapshot?.sku_id || 0)
  if (!Number.isFinite(value)) return 0
  const normalized = Math.trunc(value)
  return normalized > 0 ? normalized : 0
}

const orderItemSkuCodeText = (item: AdminOrderItem & Record<string, unknown>) => {
  const code = resolveSkuCodeFromSnapshot(item?.sku_snapshot, {
    defaultLabel: t('admin.orders.itemSkuDefaultCode'),
  })
  if (code) return code
  const skuId = parseOrderItemSkuId(item)
  if (skuId > 0) return `#${skuId}`
  return t('admin.orders.itemSkuUnknown')
}

const orderItemSkuSpecText = (item: AdminOrderItem & Record<string, unknown>) => {
  const specText = resolveSkuSpecFromSnapshot(item?.sku_snapshot, locale.value)
  if (specText) return specText
  return t('admin.orders.itemSkuSpecEmpty')
}

const fulfillmentDeliveryLines = (fulfillment: AdminFulfillment & Record<string, unknown>) => {
  const lines: string[] = []
  const logistics = (fulfillment?.delivery_data || fulfillment?.logistics) as Record<string, unknown> | undefined
  if (logistics && typeof logistics === 'object') {
    const note = String(logistics.note || '').trim()
    if (note) {
      lines.push(note)
    }
    const entries = Array.isArray(logistics.entries) ? logistics.entries : []
    entries.forEach((item: Record<string, unknown>) => {
      const key = String(item?.key || '').trim()
      const value = String(item?.value || '').trim()
      if (!key && !value) {
        return
      }
      if (!key) {
        lines.push(value)
      } else if (!value) {
        lines.push(key)
      } else {
        lines.push(`${key}: ${value}`)
      }
    })

    Object.entries(logistics).forEach(([key, value]) => {
      if (key === 'note' || key === 'entries') return
      const text = String(value ?? '').trim()
      if (!text) return
      lines.push(`${key}: ${text}`)
    })
  }
  return lines
}

const fulfillmentDownloading = ref(false)

const isFulfillmentTruncated = (fulfillment: any) => {
  return fulfillment?.payload_line_count > 100
}

const handleDownloadFulfillment = async (orderId: number, orderNo: string) => {
  if (fulfillmentDownloading.value) return
  fulfillmentDownloading.value = true
  try {
    const res = await adminAPI.downloadFulfillment(orderId)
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

const isPaidOrder = (order: AdminOrder | null) => {
  if (!order) return false
  return Boolean(order.paid_at)
}

const isRefundWindowOpen = (order: AdminOrder | null) =>
  Boolean(order && isPaidOrder(order) && order.status !== 'canceled' && order.refund_window_expired === false)

const refundableAmountValue = (order: AdminOrder | null) => {
  if (!order) return 0
  if (!isPaidOrder(order)) return 0
  const total = toNumber(order.total_amount)
  const refunded = toNumber(order.refunded_amount)
  const value = total - refunded
  if (!Number.isFinite(value)) return 0
  return Number(Math.max(value, 0).toFixed(2))
}

const refundableAmountDisplay = (order: AdminOrder | null) => formatMoney(refundableAmountValue(order).toFixed(2), order?.currency)

const isDirectManualDelivery = (order: AdminOrder | null) => {
  const recharge = order?.direct_recharge
  return Boolean(order && !order.parent_id && isOpenDirectOrder(order) && recharge?.stage === 'manual_delivery'
    && recharge.attempt && !recharge.attempt.active)
}

const isDirectWaitingSession = (order: AdminOrder | null) => {
  const recharge = order?.direct_recharge
  return Boolean(order && !order.parent_id && isOpenDirectOrder(order) && recharge?.stage === 'waiting_session'
    && !recharge.attempt?.active)
}

const canUseRefundMethod = (order: AdminOrder, action: 'refund-to-wallet' | 'manual-refund') => {
  if (order.status === 'refund_pending') return false
  const recharge = order.direct_recharge
  if (recharge) {
    if (isDirectManualDelivery(order)) {
      return auth.hasPermission(`POST:/admin/orders/${order.id}/direct-${action}`)
    }
    if (isDirectWaitingSession(order)) {
      return auth.hasPermission(`POST:/admin/orders/${order.id}/${action}`)
    }
    return false
  }
  return auth.hasPermission(`POST:/admin/orders/${order.id}/${action}`)
}

// 认领的游客订单已有账号归属，仍保留原购买邮箱，只允许线下或原路退款。
const canSelectWalletRefundTab = (order: AdminOrder | null) =>
  Boolean(order?.user_id && !order.guest_email && canUseRefundMethod(order, 'refund-to-wallet'))
const canSelectManualRefundTab = (order: AdminOrder | null) => Boolean(order && canUseRefundMethod(order, 'manual-refund'))

const canRefundToWallet = (order: AdminOrder | null) =>
  isRefundWindowOpen(order) && canSelectWalletRefundTab(order) && refundableAmountValue(order) > 0

const canManualRefund = (order: AdminOrder | null) =>
  isRefundWindowOpen(order) && canSelectManualRefundTab(order) && refundableAmountValue(order) > 0

const shouldShowRefundCard = (order: AdminOrder | null) =>
  isRefundWindowOpen(order) && (canSelectWalletRefundTab(order) || canSelectManualRefundTab(order)) &&
    (!order?.direct_recharge || refundableAmountValue(order) > 0)

const showWalletRefundForm = computed(() => canSelectWalletRefundTab(selectedOrder.value) &&
  (refundTab.value === 'wallet' || !canSelectManualRefundTab(selectedOrder.value)))
const showManualRefundForm = computed(() => !showWalletRefundForm.value && canSelectManualRefundTab(selectedOrder.value))

const defaultRefundTab = (order: AdminOrder | null): 'manual' | 'wallet' => (canSelectWalletRefundTab(order) ? 'wallet' : 'manual')

const ensureRefundTabAvailable = (order: AdminOrder | null) => {
  refundTab.value = defaultRefundTab(order)
}

const resetRefundForm = () => {
  refundForm.amount = ''
  refundForm.remark = ''
  refundError.value = ''
  refundSuccess.value = ''
}

const resetManualRefundForm = () => {
  manualRefundForm.amount = ''
  manualRefundForm.reason = ''
  manualRefundForm.paymentFeeRefunded = true
  manualRefundError.value = ''
  manualRefundSuccess.value = ''
}

const resetManualConfirmForm = () => {
  manualConfirmForm.providerRef = ''
  manualConfirmForm.remark = ''
  manualConfirmPaymentId.value = null
  manualConfirmError.value = ''
  manualConfirmSuccess.value = ''
}

const invoiceStatusUpdating = ref(false)
const invoiceInfoEditing = ref(false)
const invoiceInfoSaving = ref(false)
const invoiceInfoForm = reactive({
  invoice_type: 'normal' as 'normal' | 'special',
  title: '',
  tax_no: '',
  email: '',
  remark: '',
})
const normalizeInvoiceType = (raw: unknown): 'normal' | 'special' =>
  String(raw || '').trim().toLowerCase() === 'special' ? 'special' : 'normal'
const invoiceBreakdown = computed(() => {
  const order = selectedOrder.value
  const info = order?.invoice_info
  if (!order || info?.premium_amount == null || info.tax_amount == null) return null
  return {
    premiumRate: info.premium_rate_percent ?? 0,
    premium: info.premium_amount,
    taxRate: (order.invoice_reissue_no ? order.invoice_reissue_fee_rate_percent : order.invoice_fee_rate_percent) ?? 0,
    tax: info.tax_amount,
  }
})
type InvoiceTitleSuggestionItem = {
  title: string
  tax_no: string
  source?: string
}
const invoiceTitleSuggestions = ref<InvoiceTitleSuggestionItem[]>([])
const invoiceTitleSearching = ref(false)
const invoiceTitleDropdownOpen = ref(false)
const invoiceTitleActiveIndex = ref(-1)
let invoiceTitleSearchTimer: ReturnType<typeof setTimeout> | null = null
let invoiceTitleSearchSeq = 0

const fetchInvoiceTitleSuggestions = async (keyword: string) => {
  const seq = ++invoiceTitleSearchSeq
  invoiceTitleSearching.value = true
  try {
    const res = await adminAPI.searchInvoiceTitles(keyword.trim())
    if (seq !== invoiceTitleSearchSeq) return
    const list = Array.isArray(res.data?.data) ? res.data.data : []
    invoiceTitleSuggestions.value = list
    invoiceTitleActiveIndex.value = list.length > 0 ? 0 : -1
    invoiceTitleDropdownOpen.value = list.length > 0
  } catch {
    if (seq === invoiceTitleSearchSeq) {
      invoiceTitleSuggestions.value = []
      invoiceTitleDropdownOpen.value = false
    }
  } finally {
    if (seq === invoiceTitleSearchSeq) {
      invoiceTitleSearching.value = false
    }
  }
}

const scheduleInvoiceTitleSearch = (keyword: string) => {
  if (invoiceTitleSearchTimer) {
    clearTimeout(invoiceTitleSearchTimer)
  }
  invoiceTitleSearchTimer = setTimeout(() => {
    void fetchInvoiceTitleSuggestions(keyword)
  }, 250)
}

const handleInvoiceTitleInput = () => {
  scheduleInvoiceTitleSearch(invoiceInfoForm.title)
}

const handleInvoiceTitleFocus = () => {
  if (invoiceTitleSuggestions.value.length > 0) {
    invoiceTitleDropdownOpen.value = true
    return
  }
  void fetchInvoiceTitleSuggestions(invoiceInfoForm.title)
}

const handleInvoiceTitleBlur = () => {
  setTimeout(() => {
    invoiceTitleDropdownOpen.value = false
  }, 150)
}

const selectInvoiceTitleSuggestion = (item: InvoiceTitleSuggestionItem) => {
  invoiceInfoForm.title = item.title
  if (item.tax_no) {
    invoiceInfoForm.tax_no = item.tax_no
  }
  invoiceTitleDropdownOpen.value = false
  invoiceTitleActiveIndex.value = -1
}

const handleInvoiceTitleKeydown = (event: KeyboardEvent) => {
  if (!invoiceTitleDropdownOpen.value || invoiceTitleSuggestions.value.length === 0) return
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    invoiceTitleActiveIndex.value = (invoiceTitleActiveIndex.value + 1) % invoiceTitleSuggestions.value.length
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    invoiceTitleActiveIndex.value =
      (invoiceTitleActiveIndex.value - 1 + invoiceTitleSuggestions.value.length) % invoiceTitleSuggestions.value.length
  } else if (event.key === 'Enter' && invoiceTitleActiveIndex.value >= 0) {
    event.preventDefault()
    const picked = invoiceTitleSuggestions.value[invoiceTitleActiveIndex.value]
    if (picked) selectInvoiceTitleSuggestion(picked)
  } else if (event.key === 'Escape') {
    invoiceTitleDropdownOpen.value = false
  }
}
const invoiceFileInputRef = ref<HTMLInputElement | null>(null)
const invoiceAutoMarkIssued = ref(true)
const invoiceSendEmail = ref(true)
const invoiceUploading = ref(false)
const invoiceDownloading = ref(false)
const invoiceResending = ref(false)
const invoiceEmailWarning = ref('')

const hasInvoiceFile = (order: AdminOrder | null) =>
  Boolean(order?.invoice_info?.file_storage_key || order?.invoice_info?.file_name)

const canUpdateInvoiceStatus = (order: AdminOrder | null) =>
  Boolean(order?.id && auth.hasPermission(`PATCH:/admin/orders/${order.id}/invoice-status`))

const canUpdateInvoiceInfo = (order: AdminOrder | null) =>
  Boolean(order?.id && auth.hasPermission(`PATCH:/admin/orders/${order.id}/invoice-info`))

const startEditInvoiceInfo = () => {
  const info = selectedOrder.value?.invoice_info
  invoiceInfoForm.invoice_type = normalizeInvoiceType(info?.invoice_type)
  invoiceInfoForm.title = String(info?.title || '')
  invoiceInfoForm.tax_no = String(info?.tax_no || '')
  invoiceInfoForm.email = String(info?.email || '')
  invoiceInfoForm.remark = String(info?.remark || '')
  invoiceInfoEditing.value = true
}

const cancelEditInvoiceInfo = () => {
  invoiceInfoEditing.value = false
  invoiceTitleDropdownOpen.value = false
  if (invoiceTitleSearchTimer) {
    clearTimeout(invoiceTitleSearchTimer)
    invoiceTitleSearchTimer = null
  }
}

const saveInvoiceInfo = async () => {
  const order = selectedOrder.value
  if (!order?.id || invoiceInfoSaving.value) return
  const invoiceType = normalizeInvoiceType(invoiceInfoForm.invoice_type)
  const title = invoiceInfoForm.title.trim()
  const taxNo = invoiceInfoForm.tax_no.trim()
  const email = invoiceInfoForm.email.trim()
  if (!title || !taxNo || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    notifyError(t('admin.orders.invoice.infoInvalid'))
    return
  }
  invoiceInfoSaving.value = true
  const isCurrent = captureOrderContext(order.id)
  try {
    const res = await adminAPI.updateOrderInvoiceInfo(order.id, {
      invoice_type: invoiceType,
      title,
      tax_no: taxNo,
      email,
      remark: invoiceInfoForm.remark.trim(),
    })
    if (!isCurrent() || !selectedOrder.value) return
    if (res.data?.data) {
      selectedOrder.value = { ...selectedOrder.value, ...res.data.data }
    } else {
      selectedOrder.value = {
        ...selectedOrder.value,
        invoice_info: {
          ...(selectedOrder.value.invoice_info || {}),
          invoice_type: invoiceType,
          title,
          tax_no: taxNo,
          email,
          remark: invoiceInfoForm.remark.trim(),
        },
      }
    }
    invoiceInfoEditing.value = false
    notifySuccess(t('admin.orders.invoice.infoUpdated'))
    emit('refresh')
  } catch (err: any) {
    if (isCurrent()) {
      notifyError(err?.message || t('admin.common.operationFailed'))
    }
  } finally {
    if (isCurrent()) {
      invoiceInfoSaving.value = false
    }
  }
}

const canUploadInvoiceFile = (order: AdminOrder | null) =>
  Boolean(order?.id && auth.hasPermission(`POST:/admin/orders/${order.id}/invoice-file`))

const canDownloadInvoiceFile = (order: AdminOrder | null) =>
  Boolean(order?.id && hasInvoiceFile(order) && auth.hasPermission(`GET:/admin/orders/${order.id}/invoice-file`))

const canResendInvoiceEmail = (order: AdminOrder | null) =>
  Boolean(order?.id && hasInvoiceFile(order) && auth.hasPermission(`POST:/admin/orders/${order.id}/invoice-send-email`))

const invoiceUpdates = useInvoiceUpdates()
const updateInvoiceStatus = async (status: 'pending' | 'issued' | 'voided') => {
  if (!selectedOrder.value?.id || invoiceStatusUpdating.value) return
  invoiceStatusUpdating.value = true
  try {
    const res = await adminAPI.updateOrderInvoiceStatus(selectedOrder.value.id, status)
    if (res.data?.data) {
      selectedOrder.value = { ...selectedOrder.value, ...res.data.data }
    } else {
      selectedOrder.value = { ...selectedOrder.value, invoice_status: status }
    }
    notifySuccess(t('admin.orders.invoice.statusUpdated'))
    invoiceUpdates.emit('changed')
    emit('refresh')
  } catch (err: any) {
    notifyError(err?.message || t('admin.common.operationFailed'))
  } finally {
    invoiceStatusUpdating.value = false
  }
}

const triggerInvoiceFileSelect = () => {
  if (invoiceUploading.value) return
  invoiceFileInputRef.value?.click()
}

const handleInvoiceFileChange = async (event: Event) => {
  const input = event.target as HTMLInputElement | null
  const file = input?.files?.[0]
  if (input) {
    input.value = ''
  }
  const order = selectedOrder.value
  if (!file || !order?.id || invoiceUploading.value) return
  if (file.size > 10 * 1024 * 1024) {
    notifyError(t('admin.orders.invoice.fileTooLarge'))
    return
  }

  invoiceUploading.value = true
  invoiceEmailWarning.value = ''
  const isCurrent = captureOrderContext(order.id)
  try {
    const formData = new FormData()
    formData.append('file', file)
    formData.append('auto_mark_issued', String(invoiceAutoMarkIssued.value))
    formData.append('send_email', String(invoiceSendEmail.value))
    const res = await adminAPI.uploadOrderInvoiceFile(order.id, formData)
    invoiceUpdates.emit('changed')
    if (!isCurrent()) return
    const payload = res.data?.data
    if (payload?.order) {
      selectedOrder.value = { ...selectedOrder.value, ...payload.order }
    }
    if (invoiceSendEmail.value) {
      if (payload?.email_sent) {
        notifySuccess(t('admin.orders.invoice.uploadAndSentSuccess'))
      } else {
        const msg = t('admin.orders.invoice.uploadSavedEmailFailed', {
          reason: payload?.email_error || t('admin.common.operationFailed'),
        })
        invoiceEmailWarning.value = msg
        notifyError(msg)
      }
    } else {
      notifySuccess(t('admin.orders.invoice.uploadSuccess'))
    }
    emit('refresh')
  } catch (err: any) {
    if (isCurrent()) {
      notifyError(err?.message || t('admin.common.operationFailed'))
    }
  } finally {
    if (isCurrent()) {
      invoiceUploading.value = false
    }
  }
}

const handleDownloadInvoiceFile = async () => {
  const order = selectedOrder.value
  if (!order?.id || invoiceDownloading.value) return
  invoiceDownloading.value = true
  try {
    const res = await adminAPI.downloadOrderInvoiceFile(order.id)
    const blob = res.data instanceof Blob
      ? res.data
      : new Blob([res.data], { type: order.invoice_info?.file_mime || 'application/octet-stream' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = order.invoice_info?.file_name || `invoice-${order.order_no}.pdf`
    a.click()
    URL.revokeObjectURL(url)
  } catch (err: any) {
    notifyError(err?.message || t('admin.common.operationFailed'))
  } finally {
    invoiceDownloading.value = false
  }
}

const handleResendInvoiceEmail = async () => {
  const order = selectedOrder.value
  if (!order?.id || invoiceResending.value) return
  invoiceResending.value = true
  invoiceEmailWarning.value = ''
  const isCurrent = captureOrderContext(order.id)
  try {
    const res = await adminAPI.resendOrderInvoiceEmail(order.id)
    if (!isCurrent()) return
    const payload = res.data?.data
    if (payload?.order) {
      selectedOrder.value = { ...selectedOrder.value, ...payload.order }
    }
    notifySuccess(t('admin.orders.invoice.resendSuccess'))
    emit('refresh')
  } catch (err: any) {
    if (isCurrent()) {
      notifyError(err?.message || t('admin.common.operationFailed'))
    }
  } finally {
    if (isCurrent()) {
      invoiceResending.value = false
    }
  }
}

const paymentExceptionLabel = (code?: string) => paymentExceptionLabelMap(t, code)
const paymentIPCheck = (payment: AdminPayment) => extractPaymentIPCheck(payment)
const paymentIPCheckReason = (payment: AdminPayment) => paymentIPCheckReasonLabelMap(t, paymentIPCheck(payment))

// 欠付款项已转入用户余额，不能再拿来确认履约（后端同样会拒绝）。
const isManualConfirmSelectable = (payment: AdminPayment) =>
  payment.exception_code !== 'underpaid_payment_succeeded'

// 仅未支付的父订单（待支付，或已被超时取消）才允许人工确认支付。
const canManualConfirmPayment = (order: AdminOrder | null) => {
  if (!order || order.parent_id) return false
  if (order.paid_at) return false
  return order.status === 'pending_payment' || order.status === 'canceled'
}

const submitManualConfirm = async () => {
  const order = selectedOrder.value
  if (!order || !canManualConfirmPayment(order) || manualConfirmSubmitting.value) return
  manualConfirmError.value = ''
  manualConfirmSuccess.value = ''
  const paymentId = manualConfirmPaymentId.value
  if (!paymentId) {
    manualConfirmError.value = t('admin.orders.manualConfirmSelectRequired')
    return
  }

  const isCurrent = captureOrderContext(order.id)
  if (!isCurrent()) return
  manualConfirmSubmitting.value = true
  try {
    const confirmed = await confirmAction({
      title: t('admin.orders.manualConfirmTitle'),
      description: t('admin.orders.manualConfirmPrompt'),
      variant: 'destructive',
    })
    if (!confirmed || !isCurrent()) return
    await adminAPI.manualConfirmOrderPayment(order.id, {
      payment_id: paymentId,
      provider_ref: manualConfirmForm.providerRef.trim() || undefined,
      remark: manualConfirmForm.remark.trim() || undefined,
    })
    if (isCurrent()) {
      manualConfirmSuccess.value = t('admin.orders.manualConfirmSuccess')
      manualConfirmForm.providerRef = ''
      manualConfirmForm.remark = ''
      manualConfirmPaymentId.value = null
      await fetchOrderDetail(order.id)
    }
    emit('refresh')
  } catch (err: any) {
    if (isCurrent()) manualConfirmError.value = err?.message || t('admin.orders.manualConfirmFailed')
  } finally {
    if (isCurrent()) manualConfirmSubmitting.value = false
  }
}

const quefaStatus = ref<any>(null)
const quefaSyncing = ref(false)
const quefaSyncError = ref('')
const quefaRefundID = ref('')
const quefaRefundPending = computed(() => quefaStatus.value?.collection_mode === 'platform_collect'
  && quefaStatus.value.stage === 'refunding' && quefaStatus.value.upstream_status === 'refunded')
const quefaReceipt = computed(() => quefaRefundPending.value ? quefaRefundID.value.trim() : '')
const invalidQuefaReceipt = computed(() => Boolean(quefaReceipt.value && !/^rf_[A-Za-z0-9_-]{1,125}$/.test(quefaReceipt.value)))
const canSyncQuefa = computed(() => auth.hasPermission('POST:/admin/orders/:id/quefa/sync'))
const quefaCopiedField = ref('')
const QUEFA_ZERO_DECIMAL_CURRENCIES = new Set(['JPY', 'KRW', 'VND', 'CLP'])
const formatQuefaMinorCharge = (minor?: number | null, currency?: string) => {
  if (minor === null || minor === undefined || !Number.isFinite(Number(minor))) return '-'
  const code = (currency || '').trim().toUpperCase()
  const value = Number(minor)
  const formatted = QUEFA_ZERO_DECIMAL_CURRENCIES.has(code)
    ? String(Math.round(value))
    : (value / 100).toFixed(2)
  return code ? `${formatted} ${code}` : formatted
}
const quefaRefundTypeLabel = (refundType?: string) => {
  const key = (refundType || '').trim()
  if (!key) return ''
  return te(`quefa.orderFields.refundTypes.${key}`) ? t(`quefa.orderFields.refundTypes.${key}`) : key
}
const copyQuefaField = async (field: string, value: string) => {
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    quefaCopiedField.value = field
    setTimeout(() => {
      if (quefaCopiedField.value === field) quefaCopiedField.value = ''
    }, 2000)
  } catch {
    // Ignore clipboard rejection in restricted contexts.
  }
}
const hasQuefaItems = (order: AdminOrder | null) => {
  if (!order) return false
  const items = [...(order.items || []), ...(order.children || []).flatMap((c) => c.items || [])]
  return items.some((i) => i.fulfillment_type === 'quefa_hosted')
}
const syncQuefaOrder = async () => {
  const order = selectedOrder.value
  if (!order || !quefaStatus.value || !canSyncQuefa.value || quefaSyncing.value || invalidQuefaReceipt.value) return
  const isCurrent = captureOrderContext(order.id)
  if (!isCurrent()) return
  const request = detailRequest
  quefaSyncError.value = ''
  quefaSyncing.value = true
  try {
    if (quefaReceipt.value) await adminAPI.syncOrderQuefaStatus(order.id, { refund_id: quefaReceipt.value })
    else await adminAPI.syncOrderQuefaStatus(order.id)
    emit('refresh')
    if (isCurrent() && request === detailRequest) await fetchOrderDetail(order.id)
  } catch (err: any) {
    if (isCurrent() && request === detailRequest) quefaSyncError.value = err?.message || t('quefa.syncOrderFailed')
  } finally {
    if (isCurrent()) quefaSyncing.value = false
  }
}

const fetchOrderDetail = async (orderId: number) => {
  const isInSession = captureOrderContext(orderId)
  if (!isInSession()) return
  const request = ++detailRequest
  const isCurrent = () => isInSession() && detailRequest === request
  detailLoading.value = true
  detailError.value = ''
  selectedOrder.value = null
  procurementOrder.value = null
  quefaStatus.value = null
  try {
    const response = await adminAPI.getOrder(orderId)
    if (!isCurrent()) return
    const order: AdminOrder | null = response.data.data
    selectedOrder.value = order
    if (order?.direct_recharge) manualRefundForm.paymentFeeRefunded = false
    ensureRefundTabAvailable(order)
    if (hasQuefaItems(order) && auth.hasPermission('GET:/admin/orders/:id/quefa')) {
      try {
        const qRes = await adminAPI.getOrderQuefaStatus(order!.id)
        if (isCurrent()) quefaStatus.value = qRes.data?.data || null
      } catch {
        // ignore if not found
      }
    }
    if (!order?.order_no || !auth.hasPermission('GET:/admin/procurement-orders')) return
    try {
      const procRes = await adminAPI.getProcurementOrders({ order_no: order.order_no, page_size: 1 })
      const procList = procRes.data.data
      if (isCurrent() && Array.isArray(procList) && procList.length > 0) {
        procurementOrder.value = procList[0]
      }
    } catch {
      // silently ignore - procurement order may not exist
    }
  } catch (err: any) {
    if (isCurrent()) detailError.value = err?.message || t('admin.orders.detailFetchFailed')
  } finally {
    if (isCurrent()) detailLoading.value = false
  }
}

const submitRefundToWallet = async () => {
  const order = selectedOrder.value
  if (!order || refundSubmitting.value) return
  const isCurrent = captureOrderContext(order.id)
  if (!isCurrent()) return
  refundError.value = ''
  refundSuccess.value = ''
  if (!canRefundToWallet(order)) {
    refundError.value = t('admin.orders.refundNoRemaining')
    return
  }
  const useDirectEndpoint = isDirectManualDelivery(order)
  const attempt = useDirectEndpoint ? order.direct_recharge?.attempt : undefined
  const amount = order.direct_recharge ? refundableAmountValue(order).toFixed(2) : refundForm.amount.trim()
  const value = Number(amount)
  if (!amount || Number.isNaN(value) || value <= 0) {
    refundError.value = t('admin.orders.refundInvalidAmount')
    return
  }
  if (value > refundableAmountValue(order)) {
    refundError.value = t('admin.orders.refundExceeded')
    return
  }

  refundSubmitting.value = true
  try {
    const data = {
      amount,
      remark: refundForm.remark.trim() || undefined,
    }
    if (attempt) {
      const confirmed = await confirmAction({
        title: t('admin.orders.refundSubmit'),
        description: t('admin.orders.directReview.walletRefundPrompt', { amount: refundableAmountDisplay(order) }),
        variant: 'destructive',
      })
      if (!confirmed || !isCurrent()) return
      await adminAPI.refundDirectOrderToWallet(order.id, { ...data, attempt_id: attempt.id, confirmed: true })
    } else {
      await adminAPI.refundOrderToWallet(order.id, data)
    }
    if (isCurrent()) {
      refundSuccess.value = t('admin.orders.refundSuccess')
      refundForm.amount = ''
      refundForm.remark = ''
      await fetchOrderDetail(order.id)
    }
    emit('refresh')
  } catch (err: any) {
    if (isCurrent()) refundError.value = err?.message || t('admin.orders.refundFailed')
  } finally {
    if (isCurrent()) refundSubmitting.value = false
  }
}

const submitManualRefund = async () => {
  const order = selectedOrder.value
  if (!order || manualRefundSubmitting.value) return
  const isCurrent = captureOrderContext(order.id)
  if (!isCurrent()) return
  manualRefundError.value = ''
  manualRefundSuccess.value = ''
  if (!canManualRefund(order)) {
    manualRefundError.value = t('admin.orders.refundNoRemaining')
    return
  }
  const useDirectEndpoint = isDirectManualDelivery(order)
  const attempt = useDirectEndpoint ? order.direct_recharge?.attempt : undefined
  const amount = order.direct_recharge ? refundableAmountValue(order).toFixed(2) : manualRefundForm.amount.trim()
  const value = Number(amount)
  if (!amount || Number.isNaN(value) || value <= 0) {
    manualRefundError.value = t('admin.orders.refundInvalidAmount')
    return
  }
  if (value > refundableAmountValue(order)) {
    manualRefundError.value = t('admin.orders.refundExceeded')
    return
  }

  manualRefundSubmitting.value = true
  try {
    const data = {
      amount,
      remark: manualRefundForm.reason.trim() || undefined,
      payment_fee_refunded: manualRefundForm.paymentFeeRefunded,
    }
    if (attempt) {
      const confirmed = await confirmAction({
        title: t('admin.orders.manualRefundSubmit'),
        description: t('admin.orders.directReview.manualRefundPrompt', { amount: refundableAmountDisplay(order) }),
        variant: 'destructive',
      })
      if (!confirmed || !isCurrent()) return
      await adminAPI.manualRefundDirectOrder(order.id, { ...data, attempt_id: attempt.id, confirmed: true })
    } else {
      await adminAPI.manualRefundOrder(order.id, data)
    }
    if (isCurrent()) {
      manualRefundSuccess.value = t('admin.orders.manualRefundSuccess')
      manualRefundForm.amount = ''
      manualRefundForm.reason = ''
      manualRefundForm.paymentFeeRefunded = true
      await fetchOrderDetail(order.id)
    }
    emit('refresh')
  } catch (err: any) {
    if (isCurrent()) manualRefundError.value = err?.message || t('admin.orders.refundFailed')
  } finally {
    if (isCurrent()) manualRefundSubmitting.value = false
  }
}

const resetDetail = () => {
  detailSession++
  selectedOrder.value = null
  procurementOrder.value = null
  detailLoading.value = false
  detailError.value = ''
  directCompleting.value = false
  reconcileOrderID.value = ''
  quefaStatus.value = null
  quefaSyncing.value = false
  quefaSyncError.value = ''
  quefaRefundID.value = ''
  refundSubmitting.value = false
  manualRefundSubmitting.value = false
  manualConfirmSubmitting.value = false
  refundTab.value = 'wallet'
  resetRefundForm()
  resetManualRefundForm()
  resetManualConfirmForm()
  invoiceEmailWarning.value = ''
  invoiceInfoEditing.value = false
  invoiceTitleDropdownOpen.value = false
  invoiceTitleSuggestions.value = []
}

const handleClose = () => {
  resetDetail()
  emit('update:modelValue', false)
}

const deliveryPageUrl = (orderNo: string) => `/orders/${encodeURIComponent(orderNo)}?admin_assist=1`

const handleOpenFulfillment = (order: AdminOrder, parentId?: number) => {
  handleClose()
  emit('openFulfillment', order, parentId)
}

watch(openOrderId, (orderId) => {
  resetDetail()
  if (orderId !== undefined) void fetchOrderDetail(orderId)
}, { immediate: true })

onUnmounted(() => { detailSession++ })
</script>

<template>
  <Dialog :open="modelValue" @update:open="(value) => { if (!value) handleClose() }">
    <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-5xl p-4 sm:p-6">
      <DialogHeader>
        <div class="flex flex-wrap items-center justify-between gap-2 pr-8">
          <DialogTitle class="mr-auto">{{ t('admin.orders.detailTitle') }}</DialogTitle>
          <Button
            v-if="selectedOrder?.order_no && auth.hasPermission('GET:/admin/tickets')"
            as-child
            size="sm"
            variant="outline"
          >
            <a :href="adminUrl('/tickets?order_no=' + encodeURIComponent(selectedOrder.order_no))" target="_blank" rel="noopener">
              {{ t('tickets.related') }}
            </a>
          </Button>
          <Button
            v-if="selectedOrder?.order_no && auth.hasPermission('GET:/admin/order-delivery/:order_no')"
            as-child
            size="sm"
            variant="outline"
          >
            <a :href="deliveryPageUrl(selectedOrder.order_no)" target="_blank" rel="noopener">
              {{ t('admin.orders.openDeliveryPage') }}
            </a>
          </Button>
        </div>
      </DialogHeader>
      <div class="space-y-6">
        <div v-if="detailLoading" class="h-32 rounded-lg border border-border bg-muted/40 animate-pulse"></div>
        <div v-else-if="detailError" class="rounded-lg border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive">
          {{ detailError }}
        </div>
        <div v-else-if="selectedOrder" class="space-y-6">
          <div class="grid grid-cols-1 gap-4 text-sm md:grid-cols-2 [&>*]:min-w-0">
            <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
              <CardContent class="p-3">
                <div class="text-xs text-muted-foreground">{{ t('admin.orders.table.id') }}</div>
                <div class="text-foreground font-mono mt-1">
                  <IdCell :value="selectedOrder.id" />
                </div>
              </CardContent>
            </Card>
            <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
              <CardContent class="p-3">
                <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailOrderNo') }}</div>
                <div class="mt-1 flex flex-wrap items-center gap-2">
                  <span class="break-all font-mono text-foreground">{{ selectedOrder.order_no }}</span>
                  <span
                    v-if="selectedOrder.group_buy_role === 'leader' || selectedOrder.group_buy_role === 'member'"
                    :data-group-buy-role="selectedOrder.group_buy_role"
                    class="inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium"
                    :class="selectedOrder.group_buy_role === 'leader'
                      ? 'border-amber-300/80 bg-amber-50 text-amber-800 dark:border-amber-500/40 dark:bg-amber-500/15 dark:text-amber-200'
                      : 'border-indigo-300/80 bg-indigo-50 text-indigo-700 dark:border-indigo-500/40 dark:bg-indigo-500/15 dark:text-indigo-200'"
                  >
                    {{ t(`admin.orders.groupBuyRole.${selectedOrder.group_buy_role}`) }}
                  </span>
                </div>
              </CardContent>
            </Card>
            <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
              <CardContent class="p-3">
                <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailUser') }}</div>
                <div class="text-sm text-foreground break-words">
                  <span v-if="selectedOrder.user_id">
                    {{ t('admin.orders.userLabel') }}:
                    <a :href="userDetailLink(selectedOrder.user_id)" target="_blank" rel="noopener" class="text-primary underline-offset-4 hover:underline">
                      #{{ selectedOrder.user_id }}
                    </a>
                  </span>
                  <span v-else class="break-all">{{ t('admin.orders.guestLabel') }}: {{ selectedOrder.guest_email || '-' }}</span>
                </div>
              </CardContent>
            </Card>
            <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
              <CardContent class="p-3">
                <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailStatus') }}</div>
                <div class="text-sm text-foreground">{{ statusLabel(selectedOrder.status) }}</div>
              </CardContent>
            </Card>
            <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
              <CardContent class="p-3">
                <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailCreatedAt') }}</div>
                <div class="text-sm text-foreground">{{ formatDate(selectedOrder.created_at) }}</div>
              </CardContent>
            </Card>
            <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
              <CardContent class="p-3">
                <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailClientIp') }}</div>
                <div class="break-all text-sm text-foreground">{{ selectedOrder.client_ip || '-' }}</div>
              </CardContent>
            </Card>
            <Card class="min-w-0 rounded-lg border-border bg-background shadow-none md:col-span-2">
              <CardContent class="space-y-1 p-3">
                <div class="text-xs text-muted-foreground">{{ t('admin.orders.table.source') }}</div>
                <bdi data-order-source-detail dir="ltr" class="block break-all text-sm text-foreground">{{ selectedOrder.source_domain || '—' }}</bdi>
                <p class="text-xs text-muted-foreground">{{ t('admin.orders.sourceHint') }}</p>
              </CardContent>
            </Card>
          </div>

          <section v-if="selectedOrder.direct_recharge" class="rounded-xl border border-border bg-muted/20 p-4">
            <h3 class="mb-3 text-sm font-semibold">{{ t('admin.orders.directReview.title') }}</h3>
            <dl class="grid gap-3 text-sm sm:grid-cols-2">
              <div><dt class="text-muted-foreground">{{ t('admin.orders.directReview.stage') }}</dt><dd>{{ t(`admin.orders.directReview.stages.${selectedOrder.direct_recharge.stage}`) }}</dd></div>
              <div><dt class="text-muted-foreground">{{ t('admin.orders.directReview.updatedAt') }}</dt><dd>{{ formatDate(selectedOrder.direct_recharge.updated_at) }}</dd></div>
              <div v-if="selectedOrder.direct_recharge.reason"><dt class="text-muted-foreground">{{ t('admin.orders.directReview.reason') }}</dt><dd>{{ te(`admin.orders.directReview.reasons.${selectedOrder.direct_recharge.reason}`) ? t(`admin.orders.directReview.reasons.${selectedOrder.direct_recharge.reason}`) : selectedOrder.direct_recharge.reason }}</dd></div>
              <template v-if="selectedOrder.direct_recharge.attempt">
                <div><dt class="text-muted-foreground">{{ t('admin.orders.directReview.sequence') }}</dt><dd>{{ selectedOrder.direct_recharge.attempt.sequence }} · {{ t(selectedOrder.direct_recharge.attempt.active ? 'admin.orders.directReview.active' : 'admin.orders.directReview.inactive') }}</dd></div>
                <div v-if="selectedOrder.direct_recharge.attempt.reference"><dt class="text-muted-foreground">{{ t('admin.orders.directReview.reference') }}</dt><dd class="break-all font-mono">{{ selectedOrder.direct_recharge.attempt.reference }}</dd></div>
                <div v-if="selectedOrder.direct_recharge.attempt.upstream_order_id"><dt class="text-muted-foreground">{{ t('admin.orders.directReview.upstreamId') }}</dt><dd class="break-all font-mono">{{ selectedOrder.direct_recharge.attempt.upstream_order_id }}</dd></div>
                <div v-if="selectedOrder.direct_recharge.attempt.masked_email"><dt class="text-muted-foreground">{{ t('admin.orders.directReview.account') }}</dt><dd>{{ selectedOrder.direct_recharge.attempt.masked_email }}</dd></div>
                <div v-if="selectedOrder.direct_recharge.attempt.card_charged_usd != null">
                  <dt class="text-muted-foreground">{{ t('admin.orders.directReview.cardCharged') }}</dt>
                  <dd class="font-mono">{{ selectedOrder.direct_recharge.attempt.card_charged_usd }} USD</dd>
                </div>
              </template>
              <div v-if="selectedOrder.direct_recharge.cost_limit_usd != null">
                <dt class="text-muted-foreground">{{ t('admin.orders.directReview.costLimit') }}</dt>
                <dd class="font-mono">{{ selectedOrder.direct_recharge.cost_limit_usd }} USD</dd>
              </div>
            </dl>
            <DirectQuoteCosts v-if="selectedOrder.direct_recharge.attempt?.quote_costs"
              :costs="selectedOrder.direct_recharge.attempt.quote_costs" />
            <Button v-if="auth.hasPermission('POST:/admin/orders/:id/direct-complete') && isOpenDirectOrder(selectedOrder) && selectedOrder.direct_recharge.stage === 'manual_delivery' && selectedOrder.direct_recharge.attempt && !selectedOrder.direct_recharge.attempt.active"
              class="mt-4" size="sm" :disabled="directCompleting" @click="handleDirectManualAction('complete')">
              {{ t('admin.orders.directReview.complete') }}
            </Button>
            <Button v-if="auth.hasPermission('POST:/admin/orders/:id/direct-release') && isOpenDirectOrder(selectedOrder) && selectedOrder.direct_recharge.stage === 'manual_delivery' && selectedOrder.direct_recharge.attempt && !selectedOrder.direct_recharge.attempt.active"
              class="mt-4 ms-2" size="sm" variant="outline" :disabled="directCompleting" @click="handleDirectManualAction('release')">
              {{ t('admin.orders.directReview.release') }}
            </Button>
            <Button v-if="canConfirmUpstreamCompletion(selectedOrder)" class="mt-4" size="sm"
              :disabled="directCompleting" @click="handleDirectManualAction('confirmUpstream')">
              {{ t('admin.orders.directReview.confirmUpstream') }}
            </Button>
            <form v-if="directReconciliation" class="mt-4 space-y-2" @submit.prevent="reconcileDirect">
              <label class="block text-sm font-medium" for="direct-reconcile-id">{{ t('admin.orders.directReview.upstreamId') }}</label>
              <p class="text-xs text-muted-foreground">{{ isAvanfinityDirectOrder ? t('admin.orders.directReview.reconcileHintUuid') : t('admin.orders.directReview.reconcileHint') }}</p>
              <div class="flex flex-wrap items-center gap-2">
                <Input
                  id="direct-reconcile-id"
                  v-model="reconcileOrderID"
                  :class="isAvanfinityDirectOrder ? 'w-full sm:w-80 font-mono text-xs' : 'w-full sm:w-56'"
                  :inputmode="isAvanfinityDirectOrder ? 'text' : 'numeric'"
                  :maxlength="isAvanfinityDirectOrder ? 36 : 20"
                  :pattern="isAvanfinityDirectOrder ? '[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}' : '[0-9]+'"
                  required
                  :disabled="directCompleting"
                />
                <Button type="submit" size="sm" :disabled="directCompleting || !reconcileOrderID">
                  {{ t('admin.orders.directReview.reconcile') }}
                </Button>
              </div>
            </form>
          </section>

          <section v-if="quefaStatus" class="rounded-xl border border-border bg-muted/20 p-4 space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex flex-wrap items-center gap-2">
                <h3 class="text-sm font-semibold text-foreground">{{ t('quefa.orderCardTitle') }}</h3>
                <Badge
                  :variant="quefaStatus.stage === 'succeeded' ? 'default' : (quefaStatus.stage === 'manual_review' || quefaStatus.stage === 'resubmit_required' || quefaStatus.stage === 'procurement_blocked' ? 'destructive' : 'secondary')"
                  class="text-xs"
                >
                  {{ te(`quefa.orderStages.${quefaStatus.stage}`) ? t(`quefa.orderStages.${quefaStatus.stage}`) : quefaStatus.stage }}
                </Badge>
                <Badge v-if="quefaStatus.paused" variant="destructive" class="text-xs">
                  {{ t('quefa.orderFields.pausedBadge') }}
                </Badge>
              </div>
              <form v-if="canSyncQuefa" class="flex min-w-0 flex-wrap items-center gap-2" @submit.prevent="syncQuefaOrder">
                <Input
                  v-if="quefaRefundPending"
                  v-model="quefaRefundID"
                  id="quefa-refund-id"
                  class="h-8 flex-1 basis-56 bg-background text-xs sm:w-64"
                  autocomplete="off"
                  :spellcheck="false"
                  :disabled="quefaSyncing"
                  :aria-label="t('quefa.refundIdOptional')"
                  :placeholder="t('quefa.refundIdOptional')"
                  :aria-invalid="invalidQuefaReceipt"
                  :aria-describedby="invalidQuefaReceipt ? 'quefa-refund-error' : 'quefa-refund-hint'"
                  @update:model-value="quefaSyncError = ''"
                />
                <Button type="submit" size="sm" variant="outline" :disabled="quefaSyncing || invalidQuefaReceipt">
                  {{ quefaSyncing ? t('quefa.syncing') : t('quefa.syncOrderAction') }}
                </Button>
              </form>
            </div>
            <div v-if="quefaRefundPending" id="quefa-refund-hint"
              class="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs leading-relaxed text-amber-800 dark:text-amber-300">
              <p class="font-semibold">{{ t('quefa.refundAwaitingVerification') }}</p>
              <p>{{ t('quefa.refundVerificationHint') }}</p>
            </div>
            <div v-if="invalidQuefaReceipt || quefaSyncError" id="quefa-refund-error" role="alert" class="text-xs text-destructive">
              {{ invalidQuefaReceipt ? t('quefa.invalidRefundId') : quefaSyncError }}
            </div>
            <dl class="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 gap-3 text-xs">
              <div>
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.productCode') }}</dt>
                <dd class="font-mono mt-0.5">{{ quefaStatus.product_code }}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.upstreamOrderId') }}</dt>
                <dd class="mt-0.5 flex items-center gap-1.5">
                  <span class="font-mono">{{ quefaStatus.upstream_order_id || '-' }}</span>
                  <button
                    v-if="quefaStatus.upstream_order_id"
                    type="button"
                    class="rounded border border-border bg-background px-1.5 py-0.5 text-[11px] hover:bg-muted"
                    @click="copyQuefaField('upstream', quefaStatus.upstream_order_id)"
                  >
                    {{ quefaCopiedField === 'upstream' ? t('quefa.orderFields.copied') : t('quefa.orderFields.copy') }}
                  </button>
                </dd>
              </div>
              <div>
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.latestRedemptionId') }}</dt>
                <dd class="mt-0.5 flex items-center gap-1.5">
                  <span class="font-mono">{{ quefaStatus.latest_redemption_id || '-' }}</span>
                  <button
                    v-if="quefaStatus.latest_redemption_id"
                    type="button"
                    class="rounded border border-border bg-background px-1.5 py-0.5 text-[11px] hover:bg-muted"
                    @click="copyQuefaField('redemption', quefaStatus.latest_redemption_id)"
                  >
                    {{ quefaCopiedField === 'redemption' ? t('quefa.orderFields.copied') : t('quefa.orderFields.copy') }}
                  </button>
                </dd>
              </div>
              <div>
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.targetAccount') }}</dt>
                <dd class="font-medium mt-0.5">{{ quefaStatus.account_email_masked || '-' }}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.attemptNo') }}</dt>
                <dd class="font-medium mt-0.5">{{ quefaStatus.attempt_no || 0 }}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.retryAllowed') }}</dt>
                <dd class="font-medium mt-0.5">
                  {{ quefaStatus.retry_allowed ? t('quefa.orderFields.yes') : t('quefa.orderFields.no') }}
                  <span v-if="quefaStatus.next_action" class="text-muted-foreground">({{ quefaStatus.next_action }})</span>
                </dd>
              </div>
              <div>
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.collectionMode') }}</dt>
                <dd class="font-medium mt-0.5">{{ te(`quefa.collectionModes.${quefaStatus.collection_mode}`) ? t(`quefa.collectionModes.${quefaStatus.collection_mode}`) : quefaStatus.collection_mode }}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.costFloor') }}</dt>
                <dd class="font-mono font-medium mt-0.5">{{ quefaStatus.cost_floor_amount }} {{ quefaStatus.settlement_currency }}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.saleAmount') }}</dt>
                <dd class="font-mono font-medium mt-0.5">{{ quefaStatus.sale_amount }} {{ quefaStatus.settlement_currency }}</dd>
              </div>
              <div v-if="quefaStatus.price_adjustment_amount" data-testid="quefa-price-adjustment">
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.priceAdjustment') }}</dt>
                <dd class="font-mono font-semibold text-emerald-700 dark:text-emerald-400 mt-0.5">
                  {{ quefaStatus.price_adjustment_amount }} {{ quefaStatus.settlement_currency }}
                  <span v-if="quefaStatus.price_adjustment_synced_at" class="ml-1 font-sans text-[11px] font-normal text-muted-foreground">
                    ({{ formatDate(quefaStatus.price_adjustment_synced_at) }})
                  </span>
                </dd>
              </div>
              <div v-if="quefaStatus.charge_amount_minor !== undefined && quefaStatus.charge_amount_minor !== null" data-testid="quefa-upstream-charge">
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.upstreamCharge') }}</dt>
                <dd class="font-mono font-medium mt-0.5">{{ formatQuefaMinorCharge(quefaStatus.charge_amount_minor, quefaStatus.charge_currency) }}</dd>
              </div>
              <div v-if="quefaStatus.card_last_four" data-testid="quefa-card-last-four">
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.cardLastFour') }}</dt>
                <dd class="font-mono font-medium mt-0.5">**** {{ quefaStatus.card_last_four }}</dd>
              </div>
              <div v-if="quefaStatus.upstream_refund_type || quefaStatus.upstream_refund_amount" data-testid="quefa-upstream-refund">
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.upstreamRefund') }}</dt>
                <dd class="font-medium mt-0.5">
                  <span v-if="quefaStatus.upstream_refund_type">{{ quefaRefundTypeLabel(quefaStatus.upstream_refund_type) }}</span>
                  <span v-if="quefaStatus.upstream_refund_amount" class="font-mono" :class="{ 'ml-1.5': quefaStatus.upstream_refund_type }">
                    {{ quefaStatus.upstream_refund_amount }} {{ quefaStatus.settlement_currency }}
                  </span>
                </dd>
              </div>
              <div v-if="quefaStatus.progress_stage">
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.progressStage') }}</dt>
                <dd class="font-mono mt-0.5">{{ quefaStatus.progress_stage }}</dd>
              </div>
              <div v-if="quefaStatus.exception_code">
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.exceptionCode') }}</dt>
                <dd class="font-medium text-destructive mt-0.5">{{ quefaStatus.exception_code }}</dd>
              </div>
              <div v-if="quefaStatus.refund_ref">
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.refundRef') }}</dt>
                <dd class="font-mono mt-0.5">{{ quefaStatus.refund_ref }}</dd>
              </div>
              <div v-if="quefaStatus.procurement_refund_ref">
                <dt class="text-muted-foreground">{{ t('quefa.orderFields.procurementRefundRef') }}</dt>
                <dd class="font-mono mt-0.5">{{ quefaStatus.procurement_refund_ref }}</dd>
              </div>
            </dl>
            <div
              v-if="quefaStatus.progress_message"
              class="rounded-lg border border-border bg-background px-3 py-2 text-xs text-muted-foreground"
            >
              <span class="font-medium text-foreground">{{ t('quefa.orderFields.progressMessage') }}: </span>
              {{ quefaStatus.progress_message }}
            </div>
          </section>

          <div class="rounded-xl border border-border bg-muted/20 p-4">
            <h3 class="text-sm font-semibold text-foreground mb-3">{{ t('orderDetail.amountTitle') }}</h3>
            <div class="grid grid-cols-1 gap-4 text-sm md:grid-cols-3 [&>*]:min-w-0">
              <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-muted-foreground">{{ t('orderDetail.amountOriginal') }}</div>
                  <div class="text-foreground font-mono mt-1">{{ formatMoney(selectedOrder.original_amount, selectedOrder.currency) }}</div>
                </CardContent>
              </Card>
              <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-muted-foreground">{{ t('orderDetail.amountDiscount') }}</div>
                  <div
                    class="font-mono mt-1"
                    :class="hasPositiveAmount(selectedOrder.discount_amount) ? 'text-red-600' : 'text-foreground'"
                  >
                    {{ formatDiscountMoney(selectedOrder.discount_amount, selectedOrder.currency) }}
                  </div>
                </CardContent>
              </Card>
              <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-muted-foreground">{{ t('orderDetail.amountTotal') }}</div>
                  <div class="text-foreground font-mono mt-1">{{ formatMoney(selectedOrder.total_amount, selectedOrder.currency) }}</div>
                </CardContent>
              </Card>
              <Card v-if="selectedOrder.invoice_requested && !selectedOrder.invoice_reissue_no" class="min-w-0 rounded-lg border-blue-200 bg-blue-50/40 shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-blue-700">
                    {{ t('admin.orders.invoice.surcharge') }}
                    <span v-if="!invoiceBreakdown">({{ selectedOrder.invoice_fee_rate_percent || 0 }}%)</span>
                  </div>
                  <div class="text-blue-700 font-mono mt-1">{{ formatMoney(selectedOrder.invoice_fee_amount, selectedOrder.currency) }}</div>
                </CardContent>
              </Card>
              <Card v-if="hasPositiveAmount(selectedOrder.wallet_paid_amount)" class="min-w-0 rounded-lg border-border bg-background shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailWalletPaid') }}</div>
                  <div class="text-foreground font-mono mt-1">{{ formatMoney(selectedOrder.wallet_paid_amount, selectedOrder.currency) }}</div>
                </CardContent>
              </Card>
              <Card v-if="hasPositiveAmount(selectedOrder.online_paid_amount)" class="min-w-0 rounded-lg border-border bg-background shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailOnlinePaid') }}</div>
                  <div class="text-foreground font-mono mt-1">{{ formatMoney(selectedOrder.online_paid_amount, selectedOrder.currency) }}</div>
                </CardContent>
              </Card>
              <Card v-if="hasPositiveAmount(selectedOrder.refunded_amount)" class="min-w-0 rounded-lg border-border bg-background shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailRefunded') }}</div>
                  <div class="text-foreground font-mono mt-1">{{ formatMoney(selectedOrder.refunded_amount, selectedOrder.currency) }}</div>
                </CardContent>
              </Card>
              <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailPaymentMethod') }}</div>
                  <div class="text-foreground mt-1">{{ orderPaymentMethodLabel(selectedOrder) }}</div>
                </CardContent>
              </Card>
            </div>
          </div>

          <div v-if="selectedOrder.invoice_requested" class="rounded-xl border border-blue-200 bg-blue-50/30 p-4 space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex flex-wrap items-center gap-2">
                <h3 class="text-sm font-semibold text-foreground">{{ t('admin.orders.invoice.sectionTitle') }}</h3>
                <Badge v-if="selectedOrder.invoice_reissue_no" variant="secondary">{{ t('admin.orders.invoice.reissue') }}</Badge>
                <span class="rounded-full border px-2 py-0.5 text-xs font-medium" :class="normalizeInvoiceType(selectedOrder.invoice_info?.invoice_type) === 'special' ? 'border-purple-300 bg-purple-50 text-purple-700' : 'border-blue-300 bg-blue-50 text-blue-700'">
                  {{ t(`admin.orders.invoice.types.${normalizeInvoiceType(selectedOrder.invoice_info?.invoice_type)}`) }}
                </span>
                <span class="rounded-full border px-2 py-0.5 text-xs font-medium" :class="selectedOrder.invoice_status === 'issued' ? 'border-emerald-300 bg-emerald-50 text-emerald-700' : (selectedOrder.invoice_status === 'voided' ? 'border-border bg-muted text-muted-foreground' : 'border-amber-300 bg-amber-50 text-amber-700')">
                  {{ t(`admin.orders.invoice.status.${selectedOrder.invoice_status || 'pending'}`) }}
                </span>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <Button
                  v-if="canUpdateInvoiceInfo(selectedOrder) && !invoiceInfoEditing"
                  size="sm"
                  variant="outline"
                  data-testid="invoice-edit-info-btn"
                  @click="startEditInvoiceInfo"
                >
                  {{ t('admin.orders.invoice.editInfo') }}
                </Button>
                <template v-if="canUpdateInvoiceStatus(selectedOrder)">
                  <Button
                    v-if="selectedOrder.invoice_status !== 'issued'"
                    size="sm"
                    variant="default"
                    :disabled="invoiceStatusUpdating"
                    @click="updateInvoiceStatus('issued')"
                  >
                    {{ t('admin.orders.invoice.markIssued') }}
                  </Button>
                  <Button
                    v-if="selectedOrder.invoice_status !== 'voided'"
                    size="sm"
                    variant="outline"
                    :disabled="invoiceStatusUpdating"
                    @click="updateInvoiceStatus('voided')"
                  >
                    {{ t('admin.orders.invoice.markVoided') }}
                  </Button>
                  <Button
                    v-if="selectedOrder.invoice_status !== 'pending'"
                    size="sm"
                    variant="ghost"
                    :disabled="invoiceStatusUpdating"
                    @click="updateInvoiceStatus('pending')"
                  >
                    {{ t('admin.orders.invoice.markPending') }}
                  </Button>
                </template>
              </div>
            </div>
            <div v-if="selectedOrder.invoice_reissue_no" class="grid gap-2 rounded-lg border border-blue-200/80 bg-background p-3 text-xs sm:grid-cols-2">
              <div class="min-w-0">
                <div class="text-muted-foreground">{{ t('admin.orders.invoice.reissueNo') }}</div>
                <div class="mt-1 break-all font-mono">{{ selectedOrder.invoice_reissue_no }}</div>
              </div>
              <div>
                <div class="text-muted-foreground">{{ t('admin.orders.invoice.reissueFee') }}</div>
                <div class="mt-1 font-mono">
                  {{ formatMoney(selectedOrder.invoice_reissue_fee_amount, selectedOrder.currency) }}
                  <span v-if="!invoiceBreakdown">({{ selectedOrder.invoice_reissue_fee_rate_percent || 0 }}%)</span>
                </div>
              </div>
            </div>
            <dl v-if="invoiceBreakdown" class="grid gap-2 rounded-lg border border-blue-200/80 bg-background p-3 text-xs sm:grid-cols-2">
              <div>
                <dt class="text-muted-foreground">{{ t('admin.orders.invoice.premium') }} ({{ invoiceBreakdown.premiumRate }}%)</dt>
                <dd class="mt-1 font-mono">{{ formatMoney(invoiceBreakdown.premium, selectedOrder.currency) }}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">{{ t('admin.orders.invoice.tax') }} ({{ invoiceBreakdown.taxRate }}%)</dt>
                <dd class="mt-1 font-mono">{{ formatMoney(invoiceBreakdown.tax, selectedOrder.currency) }}</dd>
              </div>
            </dl>
            <form
              v-if="invoiceInfoEditing"
              class="rounded-lg border border-blue-200/80 bg-background/90 p-3 space-y-3"
              data-testid="invoice-info-form"
              @submit.prevent="saveInvoiceInfo"
            >
              <div class="grid grid-cols-1 gap-3 text-xs sm:grid-cols-2">
                <div class="sm:col-span-2">
                  <label class="mb-1 block text-muted-foreground">{{ t('admin.orders.invoice.typeLabel') }} *</label>
                  <div class="inline-flex rounded-lg border border-border bg-muted/40 p-0.5" data-testid="invoice-info-type-group">
                    <button
                      type="button"
                      data-testid="invoice-info-type-normal"
                      class="rounded-md px-3 py-1 text-xs font-medium transition-colors"
                      :class="invoiceInfoForm.invoice_type === 'normal' ? 'bg-background text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'"
                      @click="invoiceInfoForm.invoice_type = 'normal'"
                    >
                      {{ t('admin.orders.invoice.types.normal') }}
                    </button>
                    <button
                      type="button"
                      data-testid="invoice-info-type-special"
                      class="rounded-md px-3 py-1 text-xs font-medium transition-colors"
                      :class="invoiceInfoForm.invoice_type === 'special' ? 'bg-background text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'"
                      @click="invoiceInfoForm.invoice_type = 'special'"
                    >
                      {{ t('admin.orders.invoice.types.special') }}
                    </button>
                  </div>
                </div>
                <div class="relative">
                  <label class="mb-1 block text-muted-foreground">{{ t('admin.orders.invoice.titleLabel') }} *</label>
                  <Input
                    v-model="invoiceInfoForm.title"
                    autocomplete="off"
                    data-testid="invoice-info-title-input"
                    :placeholder="t('admin.orders.invoice.titlePlaceholder')"
                    @input="handleInvoiceTitleInput"
                    @focus="handleInvoiceTitleFocus"
                    @blur="handleInvoiceTitleBlur"
                    @keydown="handleInvoiceTitleKeydown"
                  />
                  <div
                    v-if="invoiceTitleDropdownOpen && (invoiceTitleSuggestions.length > 0 || invoiceTitleSearching)"
                    class="absolute left-0 right-0 top-full z-30 mt-1 max-h-56 overflow-y-auto rounded-lg border border-border bg-popover p-1 shadow-lg"
                    data-testid="invoice-title-suggestions"
                  >
                    <div v-if="invoiceTitleSearching && invoiceTitleSuggestions.length === 0" class="px-2.5 py-2 text-xs text-muted-foreground">
                      {{ t('admin.orders.invoice.autocompleteSearching') }}
                    </div>
                    <button
                      v-for="(item, idx) in invoiceTitleSuggestions"
                      :key="`${item.title}-${item.tax_no}-${idx}`"
                      type="button"
                      class="flex w-full flex-col gap-0.5 rounded-md px-2.5 py-1.5 text-left transition-colors"
                      :class="idx === invoiceTitleActiveIndex ? 'bg-accent text-accent-foreground' : 'hover:bg-accent/60'"
                      @mousedown.prevent="selectInvoiceTitleSuggestion(item)"
                    >
                      <div class="flex items-center justify-between gap-2">
                        <span class="truncate text-xs font-medium text-foreground">{{ item.title }}</span>
                        <span class="shrink-0 rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">
                          {{ item.source === 'external' ? t('admin.orders.invoice.autocompleteSourceExternal') : t('admin.orders.invoice.autocompleteSourceHistory') }}
                        </span>
                      </div>
                      <span v-if="item.tax_no" class="font-mono text-[11px] text-muted-foreground">{{ item.tax_no }}</span>
                    </button>
                  </div>
                </div>
                <div>
                  <label class="mb-1 block text-muted-foreground">
                    {{ t('admin.orders.invoice.taxNoLabel') }} *
                  </label>
                  <Input
                    v-model="invoiceInfoForm.tax_no"
                    data-testid="invoice-info-taxno-input"
                    :placeholder="t('admin.orders.invoice.taxNoPlaceholder')"
                  />
                </div>
                <div>
                  <label class="mb-1 block text-muted-foreground">{{ t('admin.orders.invoice.emailLabel') }} *</label>
                  <Input
                    v-model="invoiceInfoForm.email"
                    type="email"
                    data-testid="invoice-info-email-input"
                    :placeholder="t('admin.orders.invoice.emailPlaceholder')"
                  />
                </div>
                <div>
                  <label class="mb-1 block text-muted-foreground">{{ t('admin.orders.invoice.remarkLabel') }}</label>
                  <Input
                    v-model="invoiceInfoForm.remark"
                    data-testid="invoice-info-remark-input"
                    :placeholder="t('admin.orders.invoice.remarkPlaceholder')"
                  />
                </div>
              </div>
              <div class="flex items-center justify-end gap-2">
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  :disabled="invoiceInfoSaving"
                  @click="cancelEditInvoiceInfo"
                >
                  {{ t('admin.orders.invoice.cancelEdit') }}
                </Button>
                <Button
                  type="submit"
                  size="sm"
                  variant="default"
                  :disabled="invoiceInfoSaving"
                  data-testid="invoice-info-save-btn"
                >
                  {{ invoiceInfoSaving ? t('admin.orders.invoice.savingInfo') : t('admin.orders.invoice.saveInfo') }}
                </Button>
              </div>
            </form>
            <div v-else class="grid grid-cols-1 gap-3 text-xs sm:grid-cols-2">
              <div><span class="text-muted-foreground">{{ t('admin.orders.invoice.typeLabel') }}: </span><span class="font-medium">{{ t(`admin.orders.invoice.types.${normalizeInvoiceType(selectedOrder.invoice_info?.invoice_type)}`) }}</span></div>
              <div><span class="text-muted-foreground">{{ t('admin.orders.invoice.titleLabel') }}: </span><span class="font-medium">{{ selectedOrder.invoice_info?.title || '-' }}</span></div>
              <div><span class="text-muted-foreground">{{ t('admin.orders.invoice.taxNoLabel') }}: </span><span class="font-mono">{{ selectedOrder.invoice_info?.tax_no || '-' }}</span></div>
              <div><span class="text-muted-foreground">{{ t('admin.orders.invoice.emailLabel') }}: </span><span class="font-mono">{{ selectedOrder.invoice_info?.email || '-' }}</span></div>
              <div class="sm:col-span-2"><span class="text-muted-foreground">{{ t('admin.orders.invoice.remarkLabel') }}: </span><span>{{ selectedOrder.invoice_info?.remark || '-' }}</span></div>
            </div>
            <div class="border-t border-blue-200/70 pt-3 space-y-2.5">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="text-xs font-medium text-foreground">{{ t('admin.orders.invoice.fileSectionTitle') }}</div>
                <div class="flex flex-wrap items-center gap-2">
                  <input
                    ref="invoiceFileInputRef"
                    type="file"
                    accept=".pdf,.ofd,.png,.jpg,.jpeg"
                    class="hidden"
                    data-testid="invoice-file-input"
                    @change="handleInvoiceFileChange"
                  />
                  <Button
                    v-if="canUploadInvoiceFile(selectedOrder)"
                    size="sm"
                    variant="default"
                    :disabled="invoiceUploading"
                    data-testid="invoice-upload-btn"
                    @click="triggerInvoiceFileSelect"
                  >
                    {{ invoiceUploading ? t('admin.orders.invoice.uploading') : (hasInvoiceFile(selectedOrder) ? t('admin.orders.invoice.replaceFile') : t('admin.orders.invoice.uploadFile')) }}
                  </Button>
                  <Button
                    v-if="canDownloadInvoiceFile(selectedOrder)"
                    size="sm"
                    variant="outline"
                    :disabled="invoiceDownloading"
                    data-testid="invoice-download-btn"
                    @click="handleDownloadInvoiceFile"
                  >
                    {{ invoiceDownloading ? t('admin.orders.invoice.downloading') : t('admin.orders.invoice.downloadFile') }}
                  </Button>
                  <Button
                    v-if="canResendInvoiceEmail(selectedOrder)"
                    size="sm"
                    variant="outline"
                    :disabled="invoiceResending"
                    data-testid="invoice-resend-btn"
                    @click="handleResendInvoiceEmail"
                  >
                    {{ invoiceResending ? t('admin.orders.invoice.sendingEmail') : (selectedOrder.invoice_info?.email_sent_at ? t('admin.orders.invoice.resendEmail') : t('admin.orders.invoice.sendEmail')) }}
                  </Button>
                </div>
              </div>
              <div v-if="canUploadInvoiceFile(selectedOrder)" class="flex flex-wrap items-center gap-4 text-xs text-muted-foreground">
                <label class="inline-flex items-center gap-1.5 cursor-pointer select-none">
                  <input v-model="invoiceAutoMarkIssued" type="checkbox" class="h-3.5 w-3.5 rounded border-border accent-primary" />
                  <span>{{ t('admin.orders.invoice.autoMarkIssued') }}</span>
                </label>
                <label class="inline-flex items-center gap-1.5 cursor-pointer select-none">
                  <input v-model="invoiceSendEmail" type="checkbox" class="h-3.5 w-3.5 rounded border-border accent-primary" />
                  <span>{{ t('admin.orders.invoice.sendEmailAfterUpload') }}</span>
                </label>
              </div>
              <div v-if="hasInvoiceFile(selectedOrder)" class="rounded-lg border border-blue-200/80 bg-background/80 px-3 py-2 text-xs space-y-1">
                <div class="font-mono text-foreground break-all">{{ selectedOrder.invoice_info?.file_name }}</div>
                <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-muted-foreground">
                  <span v-if="selectedOrder.invoice_info?.file_uploaded_at">
                    {{ t('admin.orders.invoice.fileUploadedAt') }}: {{ formatDate(selectedOrder.invoice_info.file_uploaded_at) }}
                  </span>
                  <span v-if="selectedOrder.invoice_info?.email_sent_at" class="text-emerald-700">
                    {{ t('admin.orders.invoice.emailSentAt') }}: {{ formatDate(selectedOrder.invoice_info.email_sent_at) }}
                    <template v-if="selectedOrder.invoice_info?.email_sent_to">({{ selectedOrder.invoice_info.email_sent_to }})</template>
                  </span>
                  <span v-else class="text-amber-700">{{ t('admin.orders.invoice.emailNotSent') }}</span>
                </div>
              </div>
              <div v-else class="text-xs text-muted-foreground">{{ t('admin.orders.invoice.fileNotUploaded') }}</div>
              <div v-if="invoiceEmailWarning" class="rounded-lg border border-amber-300 bg-amber-50 px-3 py-2 text-xs text-amber-800">
                {{ invoiceEmailWarning }}
              </div>
            </div>
          </div>

          <div class="rounded-xl border border-border bg-muted/20 p-4">
            <h3 class="text-sm font-semibold text-foreground mb-3">{{ t('admin.orders.detailDiscountTitle') }}</h3>
            <div class="grid grid-cols-1 gap-4 text-sm md:grid-cols-2 [&>*]:min-w-0">
              <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailCouponDiscount') }}</div>
                  <div
                    class="font-mono mt-1"
                    :class="hasPositiveAmount(selectedOrder.discount_amount) ? 'text-red-600' : 'text-foreground'"
                  >
                    {{ formatDiscountMoney(selectedOrder.discount_amount, selectedOrder.currency) }}
                  </div>
                </CardContent>
              </Card>
              <Card class="min-w-0 rounded-lg border-border bg-background shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailPromotionDiscount') }}</div>
                  <div
                    class="font-mono mt-1"
                    :class="hasPositiveAmount(selectedOrder.promotion_discount_amount) ? 'text-red-600' : 'text-foreground'"
                  >
                    {{ formatDiscountMoney(selectedOrder.promotion_discount_amount, selectedOrder.currency) }}
                  </div>
                </CardContent>
              </Card>
              <Card v-if="hasPositiveAmount(selectedOrder.member_discount_amount)" class="min-w-0 rounded-lg border-amber-200 bg-amber-50/50 shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-amber-700">{{ t('admin.orders.detailMemberDiscount') }}</div>
                  <div class="text-amber-700 font-mono mt-1">{{ formatDiscountMoney(selectedOrder.member_discount_amount, selectedOrder.currency) }}</div>
                </CardContent>
              </Card>
              <Card v-if="hasPositiveAmount(selectedOrder.wholesale_discount_amount)" class="min-w-0 rounded-lg border-emerald-200 bg-emerald-50/50 shadow-none">
                <CardContent class="p-3">
                  <div class="text-xs text-emerald-700">{{ t('admin.orders.detailWholesaleDiscount') }}</div>
                  <div class="text-emerald-700 font-mono mt-1">{{ formatDiscountMoney(selectedOrder.wholesale_discount_amount, selectedOrder.currency) }}</div>
                </CardContent>
              </Card>
            </div>
          </div>

          <div class="rounded-xl border border-border bg-muted/20 p-4">
            <h3 class="text-sm font-semibold text-foreground mb-3">{{ t('orderDetail.itemsTitle') }}</h3>
            <div v-if="selectedOrder.items && selectedOrder.items.length" class="space-y-3">
              <div v-for="item in selectedOrder.items" :key="item.id" class="flex flex-col gap-3 border-b border-border/60 pb-3 text-sm text-muted-foreground">
                <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
                  <div class="min-w-0">
                    <a :href="productLink(item.product_id)" target="_blank" rel="noopener" class="break-words font-medium text-primary underline-offset-4 hover:underline">
                      {{ getLocalizedText(item.title) }}
                    </a>
                    <div class="text-xs text-muted-foreground mt-1">#{{ item.product_id }}</div>
                    <div class="text-xs text-muted-foreground">{{ t('orderDetail.quantityLabel') }}：{{ item.quantity }}</div>
                    <div class="mt-2 rounded-lg border border-border/70 bg-background/90 px-3 py-2">
                      <div class="flex flex-wrap items-center gap-2">
                        <span class="inline-flex items-center gap-1 rounded-full border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700">
                          <Package class="h-3.5 w-3.5" />
                          {{ t('admin.orders.itemSkuLabel') }}
                        </span>
                        <span class="break-all font-mono text-xs text-foreground">{{ orderItemSkuCodeText(item) }}</span>
                      </div>
                      <div class="mt-1 break-words text-xs text-muted-foreground">{{ t('admin.orders.itemSkuSpec') }}：{{ orderItemSkuSpecText(item) }}</div>
                    </div>
                    <div class="text-xs text-muted-foreground mt-1">
                      {{ t('admin.orders.itemCouponCode') }}：
                      <a v-if="selectedOrder.coupon_code" :href="couponCodeLink(selectedOrder.coupon_code)" target="_blank" rel="noopener" class="text-primary underline-offset-4 hover:underline">
                          <span class="break-all">{{ selectedOrder.coupon_code }}</span>
                        </a>
                      <span v-else>-</span>
                    </div>
                    <div class="text-xs text-muted-foreground mt-1">
                      {{ t('admin.orders.itemPromotionName') }}：
                      <a v-if="item.promotion_id" :href="promotionLink(item.promotion_id)" target="_blank" rel="noopener" class="text-primary underline-offset-4 hover:underline">
                        <span class="break-words">{{ item.promotion_name || `#${item.promotion_id}` }}</span>
                      </a>
                      <span v-else>-</span>
                    </div>
                    <div v-if="item.tags && item.tags.length" class="mt-2 flex flex-wrap gap-2">
                      <span
                        v-for="(tag, index) in item.tags"
                        :key="index"
                        class="rounded-full border border-border/70 bg-background px-2 py-0.5 text-[11px] text-muted-foreground"
                      >
                        {{ tag }}
                      </span>
                    </div>
                    <div v-if="manualSubmissionRows(item.manual_form_submission, item.manual_form_schema_snapshot).length" class="mt-3 rounded-lg border border-border bg-background p-3">
                      <div class="text-xs font-semibold text-muted-foreground mb-2">{{ t('admin.orders.manualSubmissionTitle') }}</div>
                      <div class="space-y-1 text-xs text-muted-foreground">
                        <div v-for="row in manualSubmissionRows(item.manual_form_submission, item.manual_form_schema_snapshot)" :key="`${item.id}-${row.key}`" class="break-words">
                          <span class="text-foreground">{{ row.label }}</span>：<span class="break-all">{{ row.value }}</span>
                        </div>
                      </div>
                    </div>
                  </div>
                  <div class="space-y-1 text-left md:text-right">
                    <div>{{ t('orderDetail.unitPriceLabel') }}：{{ formatMoney(item.original_unit_price, selectedOrder.currency) }}</div>
                    <div>{{ t('admin.orders.costPrice') }}：{{ formatMoney(item.cost_price, selectedOrder.currency) }}</div>
                    <div>{{ t('orderDetail.totalPriceLabel') }}：{{ formatMoney(item.original_total_price, selectedOrder.currency) }}</div>
                    <div v-if="hasPositiveAmount(item.coupon_discount_amount)">
                      {{ t('orderDetail.couponDiscountLabel') }}：{{ formatDiscountMoney(item.coupon_discount_amount, selectedOrder.currency) }}
                    </div>
                    <div v-if="hasPositiveAmount(item.promotion_discount_amount)">
                      {{ t('orderDetail.promotionDiscountLabel') }}：{{ formatDiscountMoney(item.promotion_discount_amount, selectedOrder.currency) }}
                    </div>
                    <div v-if="hasPositiveAmount(item.wholesale_discount_amount)">
                      {{ t('orderDetail.wholesaleDiscountLabel') }}：{{ formatDiscountMoney(item.wholesale_discount_amount, selectedOrder.currency) }}
                    </div>
                    <div v-if="hasPositiveAmount(item.member_discount_amount)">
                      {{ t('orderDetail.memberDiscountLabel') }}：{{ formatDiscountMoney(item.member_discount_amount, selectedOrder.currency) }}
                    </div>
                    <div v-if="hasItemDiscount(item)" class="font-medium text-red-600">
                      {{ t('orderDetail.itemDiscountTotalLabel') }}：{{ formatItemDiscountTotal(item, selectedOrder.currency) }}
                    </div>
                    <div class="font-medium text-foreground">
                      {{ t('orderDetail.itemPaidAmountLabel') }}：{{ formatItemPaidAmount(item, selectedOrder.currency) }}
                    </div>
                    <div v-if="hasPositiveAmount(itemRefundAmount(selectedOrder, item))" class="text-blue-700">
                      {{ t('admin.orders.itemRefund') }}：{{ formatMoney(itemRefundAmount(selectedOrder, item).toFixed(2), selectedOrder.currency) }}
                    </div>
                    <div class="font-medium text-emerald-700">
                      {{ t('admin.orders.itemProfit') }}：{{ formatMoney(itemProfit(selectedOrder, item).toFixed(2), selectedOrder.currency) }}
                    </div>
                  </div>
                </div>
              </div>
            </div>
            <div v-if="selectedOrder.items && selectedOrder.items.length" class="mt-3 flex flex-wrap justify-end gap-2">
              <div v-if="hasPositiveAmount(selectedOrder.refunded_amount)" class="rounded-lg border border-blue-200 bg-blue-50/60 px-4 py-2 text-sm font-semibold text-blue-700">
                {{ t('admin.orders.itemRefund') }}：{{ formatMoney(selectedOrder.refunded_amount, selectedOrder.currency) }}
              </div>
              <div v-if="hasPositiveAmount(orderPaymentFee(selectedOrder))" class="rounded-lg border border-amber-200 bg-amber-50/60 px-4 py-2 text-sm font-semibold text-amber-700">
                {{ t('admin.payments.table.feeAmount') }}：{{ formatMoney(orderPaymentFee(selectedOrder).toFixed(2), selectedOrder.currency) }}
              </div>
              <div class="rounded-lg border border-emerald-200 bg-emerald-50/50 px-4 py-2 text-sm font-semibold text-emerald-700">
                {{ t('admin.orders.orderProfit') }}：{{ formatMoney(orderProfit(selectedOrder).toFixed(2), selectedOrder.currency) }}
              </div>
            </div>
            <div v-else class="text-xs text-muted-foreground">{{ t('orderDetail.noItems') }}</div>
          </div>

          <div v-if="selectedOrder.children && selectedOrder.children.length" class="rounded-xl border border-border bg-muted/20 p-4">
            <h3 class="text-sm font-semibold text-foreground mb-3">{{ t('orderDetail.childOrdersTitle') }}</h3>
            <div class="space-y-4">
              <div v-for="child in selectedOrder.children" :key="child.id" class="rounded-xl border border-border bg-background p-4">
                <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
                  <div class="min-w-0">
                    <div class="break-all text-xs text-muted-foreground">{{ t('orderDetail.childOrderNo') }}：{{ child.order_no }}</div>
                    <div class="text-xs text-muted-foreground mt-1">{{ t('orderDetail.childOrderAmount') }}：{{ formatMoney(child.total_amount, child.currency || selectedOrder.currency) }}</div>
                  </div>
                  <div class="flex w-full flex-wrap items-center gap-2 md:w-auto md:justify-end">
                    <span class="inline-flex rounded-full border px-2.5 py-1 text-xs" :class="statusClass(child.status)">
                      {{ statusLabel(child.status) }}
                    </span>
                    <Button v-if="canCreateChildFulfillment(child)" size="sm" variant="secondary" class="w-full sm:w-auto" @click="handleOpenFulfillment(child, selectedOrder.id)">
                      {{ t('admin.orders.fulfillmentCreate') }}
                    </Button>
                  </div>
                </div>
                <div class="mt-4">
                  <h4 class="text-xs font-semibold text-muted-foreground mb-2">{{ t('orderDetail.childItemsTitle') }}</h4>
                  <div v-if="child.items && child.items.length" class="space-y-3">
                    <div v-for="item in child.items" :key="item.id" class="flex flex-col gap-3 border-b border-border/60 pb-3 text-sm text-muted-foreground md:flex-row md:items-center md:justify-between">
                      <div class="min-w-0">
                        <a :href="productLink(item.product_id)" target="_blank" rel="noopener" class="break-words font-medium text-primary underline-offset-4 hover:underline">
                          {{ getLocalizedText(item.title) }}
                        </a>
                        <div class="text-xs text-muted-foreground mt-1">#{{ item.product_id }}</div>
                        <div class="text-xs text-muted-foreground">{{ t('orderDetail.quantityLabel') }}：{{ item.quantity }}</div>
                        <div class="mt-2 rounded-lg border border-border/70 bg-muted/20 px-3 py-2">
                          <div class="flex flex-wrap items-center gap-2">
                            <span class="inline-flex items-center gap-1 rounded-full border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700">
                              <Package class="h-3.5 w-3.5" />
                              {{ t('admin.orders.itemSkuLabel') }}
                            </span>
                            <span class="break-all font-mono text-xs text-foreground">{{ orderItemSkuCodeText(item) }}</span>
                          </div>
                          <div class="mt-1 break-words text-xs text-muted-foreground">{{ t('admin.orders.itemSkuSpec') }}：{{ orderItemSkuSpecText(item) }}</div>
                        </div>
                        <div v-if="manualSubmissionRows(item.manual_form_submission, item.manual_form_schema_snapshot).length" class="mt-3 rounded-lg border border-border bg-muted/20 p-3">
                          <div class="text-xs font-semibold text-muted-foreground mb-2">{{ t('admin.orders.manualSubmissionTitle') }}</div>
                          <div class="space-y-1 text-xs text-muted-foreground">
                            <div v-for="row in manualSubmissionRows(item.manual_form_submission, item.manual_form_schema_snapshot)" :key="`${item.id}-${row.key}`" class="break-words">
                              <span class="text-foreground">{{ row.label }}</span>：<span class="break-all">{{ row.value }}</span>
                            </div>
                          </div>
                        </div>
                      </div>
                      <div class="space-y-1 text-left md:text-right">
                        <div>{{ t('orderDetail.unitPriceLabel') }}：{{ formatMoney(item.original_unit_price, selectedOrder.currency) }}</div>
                        <div>{{ t('admin.orders.costPrice') }}：{{ formatMoney(item.cost_price, selectedOrder.currency) }}</div>
                        <div>{{ t('orderDetail.totalPriceLabel') }}：{{ formatMoney(item.original_total_price, selectedOrder.currency) }}</div>
                        <div v-if="hasPositiveAmount(item.coupon_discount_amount)">
                          {{ t('orderDetail.couponDiscountLabel') }}：{{ formatDiscountMoney(item.coupon_discount_amount, selectedOrder.currency) }}
                        </div>
                        <div v-if="hasPositiveAmount(item.promotion_discount_amount)">
                          {{ t('orderDetail.promotionDiscountLabel') }}：{{ formatDiscountMoney(item.promotion_discount_amount, selectedOrder.currency) }}
                        </div>
                        <div v-if="hasPositiveAmount(item.member_discount_amount)">
                          {{ t('orderDetail.memberDiscountLabel') }}：{{ formatDiscountMoney(item.member_discount_amount, selectedOrder.currency) }}
                        </div>
                        <div v-if="hasItemDiscount(item)" class="font-medium text-red-600">
                          {{ t('orderDetail.itemDiscountTotalLabel') }}：{{ formatItemDiscountTotal(item, selectedOrder.currency) }}
                        </div>
                        <div class="font-medium text-foreground">
                          {{ t('orderDetail.itemPaidAmountLabel') }}：{{ formatItemPaidAmount(item, selectedOrder.currency) }}
                        </div>
                        <div v-if="hasPositiveAmount(itemRefundAmount(selectedOrder, item))" class="text-blue-700">
                          {{ t('admin.orders.itemRefund') }}：{{ formatMoney(itemRefundAmount(selectedOrder, item).toFixed(2), selectedOrder.currency) }}
                        </div>
                        <div class="font-medium text-emerald-700">
                          {{ t('admin.orders.itemProfit') }}：{{ formatMoney(itemProfit(selectedOrder, item).toFixed(2), selectedOrder.currency) }}
                        </div>
                      </div>
                    </div>
                  </div>
                  <div v-else class="text-xs text-muted-foreground">{{ t('orderDetail.noItems') }}</div>
                </div>
                <div class="mt-4">
                  <h4 class="text-xs font-semibold text-muted-foreground mb-2">{{ t('orderDetail.childFulfillmentTitle') }}</h4>
                  <div v-if="child.fulfillment">
                    <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailFulfillmentType') }}：{{ fulfillmentTypeLabel(child.fulfillment.type) }}</div>
                    <div class="text-xs text-muted-foreground">{{ t('admin.orders.detailFulfillmentStatus') }}：{{ fulfillmentStatusLabel(child.fulfillment.status) }}</div>
                    <div v-if="isFulfillmentTruncated(child.fulfillment)" class="mt-3">
                      <div class="flex items-center justify-between mb-2">
                        <span class="text-xs text-muted-foreground">{{ t('admin.orders.fulfillmentTotalLines', { count: child.fulfillment.payload_line_count }) }}</span>
                        <Button size="xs" variant="outline" :disabled="fulfillmentDownloading" @click="handleDownloadFulfillment(child.id, child.order_no || selectedOrder?.order_no || '')">
                          {{ fulfillmentDownloading ? t('admin.orders.fulfillmentDownloading') : t('admin.orders.fulfillmentDownload') }}
                        </Button>
                      </div>
                      <div class="mb-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-700 dark:border-amber-800 dark:bg-amber-950/30 dark:text-amber-400">
                        {{ t('admin.orders.fulfillmentTruncatedHint') }}
                      </div>
                      <div class="rounded-lg border border-border bg-muted/30 p-3 text-xs text-foreground whitespace-pre-wrap break-all max-h-48 overflow-y-auto">{{ child.fulfillment.payload }}</div>
                    </div>
                    <div v-else-if="fulfillmentDeliveryLines(child.fulfillment).length" class="mt-3 rounded-lg border border-border bg-muted/30 p-3 text-xs text-foreground space-y-1">
                      <div v-for="(line, lineIndex) in fulfillmentDeliveryLines(child.fulfillment)" :key="`child-fulfillment-${child.id}-${lineIndex}`" class="break-all">{{ line }}</div>
                    </div>
                    <div v-else-if="child.fulfillment.payload" class="mt-3 rounded-lg border border-border bg-muted/30 p-3 text-xs text-foreground whitespace-pre-wrap break-all">
                      {{ child.fulfillment.payload }}
                    </div>
                  </div>
                  <div v-else class="text-xs text-muted-foreground">{{ t('orderDetail.childFulfillmentEmpty') }}</div>
                </div>
              </div>
            </div>
          </div>

          <div v-if="selectedOrder.fulfillment" class="rounded-xl border border-border bg-muted/20 p-4">
            <div class="flex items-center justify-between mb-3">
              <h3 class="text-sm font-semibold text-foreground">{{ t('admin.orders.detailFulfillmentTitle') }}</h3>
              <Button v-if="isFulfillmentTruncated(selectedOrder.fulfillment)" size="xs" variant="outline" :disabled="fulfillmentDownloading" @click="handleDownloadFulfillment(selectedOrder.id, selectedOrder.order_no)">
                {{ fulfillmentDownloading ? t('admin.orders.fulfillmentDownloading') : t('admin.orders.fulfillmentDownload') }}
              </Button>
            </div>
            <div class="text-sm text-muted-foreground">{{ t('admin.orders.detailFulfillmentType') }}：{{ fulfillmentTypeLabel(selectedOrder.fulfillment.type) }}</div>
            <div class="text-sm text-muted-foreground">{{ t('admin.orders.detailFulfillmentStatus') }}：{{ fulfillmentStatusLabel(selectedOrder.fulfillment.status) }}</div>
            <div v-if="isFulfillmentTruncated(selectedOrder.fulfillment)" class="mt-3">
              <div class="text-xs text-muted-foreground mb-2">{{ t('admin.orders.fulfillmentTotalLines', { count: selectedOrder.fulfillment.payload_line_count }) }}</div>
              <div class="mb-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-700 dark:border-amber-800 dark:bg-amber-950/30 dark:text-amber-400">
                {{ t('admin.orders.fulfillmentTruncatedHint') }}
              </div>
              <div class="rounded-lg border border-border bg-background p-3 text-xs text-muted-foreground whitespace-pre-wrap break-all max-h-64 overflow-y-auto">{{ selectedOrder.fulfillment.payload }}</div>
            </div>
            <div v-else-if="fulfillmentDeliveryLines(selectedOrder.fulfillment).length" class="mt-3 rounded-lg border border-border bg-background p-3 text-xs text-muted-foreground space-y-1">
              <div v-for="(line, lineIndex) in fulfillmentDeliveryLines(selectedOrder.fulfillment)" :key="`fulfillment-${selectedOrder.id}-${lineIndex}`" class="break-all">{{ line }}</div>
            </div>
            <div v-else class="mt-3 rounded-lg border border-border bg-background p-3 text-xs text-muted-foreground whitespace-pre-wrap break-all">
              {{ selectedOrder.fulfillment.payload }}
            </div>
          </div>

          <div v-if="procurementOrder" class="rounded-xl border border-indigo-200 bg-indigo-50/50 p-4">
            <h3 class="text-sm font-semibold text-indigo-800 mb-3">{{ t('orderDetail.procurementTitle') }}</h3>
            <div class="grid grid-cols-1 gap-3 text-sm sm:grid-cols-2">
              <div>
                <span class="text-xs text-muted-foreground">{{ t('procurement.columns.id') }}:</span>
                <span class="ml-1 font-mono">{{ procurementOrder.id }}</span>
              </div>
              <div>
                <span class="text-xs text-muted-foreground">{{ t('procurement.columns.status') }}:</span>
                <span
                  class="ml-1 inline-flex rounded-full border px-2 py-0.5 text-xs"
                  :class="{
                    'text-yellow-700 border-yellow-200 bg-yellow-50': procurementOrder.status === 'pending',
                    'text-blue-700 border-blue-200 bg-blue-50': ['submitted', 'accepted', 'refunded'].includes(procurementOrder.status),
                    'text-emerald-700 border-emerald-200 bg-emerald-50': ['fulfilled', 'completed'].includes(procurementOrder.status),
                    'text-orange-700 border-orange-200 bg-orange-50': procurementOrder.status === 'partially_refunded',
                    'text-red-700 border-red-200 bg-red-50': ['failed', 'rejected'].includes(procurementOrder.status),
                    'text-muted-foreground border-border bg-muted/30': procurementOrder.status === 'canceled',
                  }"
                >
                  {{ t('procurement.status.' + procurementOrder.status) }}
                </span>
              </div>
              <div>
                <span class="text-xs text-muted-foreground">{{ t('procurement.columns.connection') }}:</span>
                <span class="ml-1 break-words">{{ procurementOrder.connection?.name || procurementOrder.connection_id || '-' }}</span>
              </div>
              <div>
                <span class="text-xs text-muted-foreground">{{ t('procurement.columns.upstreamOrderNo') }}:</span>
                <span class="ml-1 break-all font-mono">{{ procurementOrder.upstream_order_no || '-' }}</span>
              </div>
              <div>
                <span class="text-xs text-muted-foreground">{{ t('procurement.columns.upstreamAmount') }}:</span>
                <span class="ml-1">{{ procurementOrder.upstream_amount || '-' }}</span>
              </div>
              <div v-if="procurementOrder.error_message">
                <span class="text-xs text-muted-foreground">{{ t('procurement.columns.errorMessage') }}:</span>
                <span class="ml-1 break-words text-xs text-red-600">{{ procurementOrder.error_message }}</span>
              </div>
            </div>
          </div>

          <div class="rounded-xl border border-border bg-muted/20 p-4">
            <h3 class="text-sm font-semibold text-foreground mb-3">{{ t('admin.orders.detailPayments') }}</h3>
            <div
              v-if="hasWalletPayment(selectedOrder) && (!selectedOrder.payments || selectedOrder.payments.length === 0)"
              class="mb-3 rounded-lg border border-amber-200 bg-amber-50 p-3 text-xs text-amber-700"
            >
              {{ t('admin.orders.detailWalletOnlyNoOnlinePayments') }}
            </div>
            <div v-if="selectedOrder.payments && selectedOrder.payments.length">
              <div class="overflow-x-auto">
                <Table class="min-w-[760px]">
                <TableHeader class="bg-muted/40 text-xs uppercase text-muted-foreground">
                  <TableRow>
                    <TableHead class="px-4 py-3">{{ t('admin.payments.table.paymentId') }}</TableHead>
                    <TableHead class="px-4 py-3">{{ t('admin.payments.table.channel') }}</TableHead>
                    <TableHead class="px-4 py-3">{{ t('admin.payments.table.status') }}</TableHead>
                    <TableHead class="px-4 py-3">{{ t('admin.payments.table.feeRate') }}</TableHead>
                    <TableHead class="px-4 py-3">{{ t('admin.payments.table.amount') }}</TableHead>
                    <TableHead class="px-4 py-3">{{ t('admin.payments.table.createdAt') }}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody class="divide-y divide-border">
                  <TableRow v-for="payment in selectedOrder.payments" :key="payment.id" class="hover:bg-muted/30">
                    <TableCell class="px-4 py-3">
                      <div class="flex items-center gap-2">
                        <IdCell :value="payment.id" />
                        <a :href="paymentLink(payment.id)" target="_blank" rel="noopener" class="text-primary underline-offset-4 hover:underline text-xs">
                          {{ t('admin.payments.view') }}
                        </a>
                      </div>
                    </TableCell>
                    <TableCell class="px-4 py-3 text-xs">
                      <div class="text-foreground">{{ payment.channel_name || '-' }}</div>
                      <div class="text-muted-foreground">{{ providerTypeLabel(payment.provider_type) }} / {{ paymentChannelTypeLabel(payment) }}</div>
                    </TableCell>
                    <TableCell class="px-4 py-3 text-xs">
                      <div class="space-y-1">
                        <span class="inline-flex rounded-full border px-2.5 py-1 text-xs" :class="paymentStatusClass(payment.status)">
                          {{ paymentStatusLabel(payment.status) }}
                        </span>
                        <div v-if="payment.exception_code" class="text-warning">
                          {{ paymentExceptionLabel(payment.exception_code) }}
                        </div>
                      </div>
                    </TableCell>
                    <TableCell class="px-4 py-3 text-xs text-muted-foreground">{{ formatFeeRate(payment) }}</TableCell>
                    <TableCell class="px-4 py-3 font-mono text-foreground">{{ formatMoney(payment.amount, payment.currency) }}</TableCell>
                    <TableCell class="px-4 py-3 text-xs text-muted-foreground">{{ formatDate(payment.created_at) }}</TableCell>
                  </TableRow>
                </TableBody>
                </Table>
              </div>
            </div>
            <div v-else class="text-xs text-muted-foreground">{{ t('admin.payments.empty') }}</div>
          </div>

          <div
            v-if="canManualConfirmPayment(selectedOrder)"
            class="rounded-xl border border-warning/40 bg-warning/5 p-4"
          >
            <h3 class="mb-2 text-sm font-semibold text-foreground">{{ t('admin.orders.manualConfirmTitle') }}</h3>
            <p class="mb-3 text-xs text-muted-foreground">{{ t('admin.orders.manualConfirmHint') }}</p>
            <div class="mb-3">
              <div class="mb-2 text-xs font-medium text-foreground">{{ t('admin.orders.manualConfirmSelectPayment') }}</div>
              <div v-if="selectedOrder.payments && selectedOrder.payments.length" class="space-y-2" role="radiogroup">
                <label
                  v-for="payment in selectedOrder.payments"
                  :key="payment.id"
                  class="flex items-start gap-3 rounded-lg border p-3 text-xs"
                  :class="[
                    manualConfirmPaymentId === payment.id ? 'border-primary bg-primary/5' : 'border-border',
                    isManualConfirmSelectable(payment) ? 'cursor-pointer' : 'cursor-not-allowed opacity-60',
                  ]"
                >
                  <input
                    v-model="manualConfirmPaymentId"
                    type="radio"
                    class="mt-0.5"
                    name="manual-confirm-payment"
                    :value="payment.id"
                    :disabled="!isManualConfirmSelectable(payment) || manualConfirmSubmitting"
                  />
                  <div class="min-w-0 flex-1 space-y-1">
                    <div class="flex flex-wrap items-center gap-2">
                      <span class="font-mono text-foreground">#{{ payment.id }}</span>
                      <span class="text-foreground">{{ payment.channel_name || '-' }}</span>
                      <span class="inline-flex rounded-full border px-2 py-0.5" :class="paymentStatusClass(payment.status)">
                        {{ paymentStatusLabel(payment.status) }}
                      </span>
                      <span class="font-mono text-foreground">{{ formatMoney(payment.amount, payment.currency) }}</span>
                    </div>
                    <div v-if="payment.exception_code" class="text-warning space-y-0.5">
                      <div>{{ paymentExceptionLabel(payment.exception_code) }}</div>
                      <template v-if="paymentIPCheck(payment) && !paymentIPCheck(payment)?.matched">
                        <div class="text-muted-foreground">{{ t('admin.payments.ipCheckReason') }}：{{ paymentIPCheckReason(payment) }}</div>
                        <div class="font-mono text-muted-foreground">
                          {{ t('admin.payments.ipCheckOrderIP') }}：{{ paymentIPCheck(payment)?.orderIP || t('admin.payments.ipCheckEmpty') }}
                          · {{ t('admin.payments.ipCheckPayerIP') }}：{{ paymentIPCheck(payment)?.payerIP || t('admin.payments.ipCheckEmpty') }}
                        </div>
                      </template>
                    </div>
                    <div v-if="!isManualConfirmSelectable(payment)" class="text-muted-foreground">
                      {{ t('admin.orders.manualConfirmUnderpaidDisabled') }}
                    </div>
                  </div>
                </label>
              </div>
              <div v-else class="text-xs text-muted-foreground">{{ t('admin.orders.manualConfirmNoPayments') }}</div>
            </div>
            <form
              class="grid grid-cols-1 gap-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]"
              @submit.prevent="submitManualConfirm"
            >
              <Input
                class="min-w-0"
                v-model="manualConfirmForm.providerRef"
                maxlength="255"
                :placeholder="t('admin.orders.manualConfirmProviderRefPlaceholder')"
                :disabled="manualConfirmSubmitting"
              />
              <Input
                class="min-w-0"
                v-model="manualConfirmForm.remark"
                maxlength="500"
                :placeholder="t('admin.orders.manualConfirmRemarkPlaceholder')"
                :disabled="manualConfirmSubmitting"
              />
              <Button class="w-full md:w-auto" type="submit" :disabled="manualConfirmSubmitting || !manualConfirmPaymentId">
                {{ manualConfirmSubmitting ? t('admin.orders.manualConfirmSubmitting') : t('admin.orders.manualConfirmSubmit') }}
              </Button>
            </form>
            <div
              v-if="manualConfirmError"
              class="mt-3 rounded-lg border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive"
            >
              {{ manualConfirmError }}
            </div>
            <div
              v-if="manualConfirmSuccess"
              class="mt-3 rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-sm text-emerald-700"
            >
              {{ manualConfirmSuccess }}
            </div>
          </div>

          <div v-if="!quefaRefundPending && shouldShowRefundCard(selectedOrder)" class="rounded-xl border border-border bg-muted/20 p-4">
            <h3 class="text-sm font-semibold text-foreground mb-3">{{ t('admin.orders.refundCardTitle') }}</h3>
            <div class="mb-3 text-xs text-muted-foreground">
              {{ t('admin.orders.refundableAmount') }}：{{ refundableAmountDisplay(selectedOrder) }}
            </div>
            <div class="mb-4 inline-flex rounded-lg border border-border bg-background p-1">
              <button
                v-if="canSelectWalletRefundTab(selectedOrder)"
                type="button"
                class="rounded-md px-3 py-1.5 text-xs transition-colors"
                :class="showWalletRefundForm ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:text-foreground'"
                @click="refundTab = 'wallet'"
              >
                {{ t('admin.orders.refundTabWallet') }}
              </button>
              <button
                v-if="canSelectManualRefundTab(selectedOrder)"
                type="button"
                class="rounded-md px-3 py-1.5 text-xs transition-colors"
                :class="showManualRefundForm ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:text-foreground'"
                @click="refundTab = 'manual'"
              >
                {{ t('admin.orders.refundTabManual') }}
              </button>
            </div>

            <form
              v-if="showWalletRefundForm"
              class="grid grid-cols-1 gap-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)_auto]"
              @submit.prevent="submitRefundToWallet"
            >
              <Input
                class="min-w-0"
                v-if="!selectedOrder.direct_recharge"
                v-model="refundForm.amount"
                :placeholder="t('admin.orders.refundAmountPlaceholder')"
                :disabled="refundSubmitting || !canRefundToWallet(selectedOrder)"
              />
                <Input v-else class="min-w-0" :model-value="refundableAmountValue(selectedOrder).toFixed(2)" readonly />
              <Input
                class="min-w-0"
                v-model="refundForm.remark"
                :placeholder="t('admin.orders.refundRemarkPlaceholder')"
                :disabled="refundSubmitting || !canRefundToWallet(selectedOrder)"
              />
              <Button
                class="w-full md:w-auto"
                type="submit"
                :disabled="refundSubmitting || !canRefundToWallet(selectedOrder)"
              >
                {{ refundSubmitting ? t('admin.orders.refunding') : t('admin.orders.refundSubmit') }}
              </Button>
            </form>
            <form
              v-else-if="showManualRefundForm"
              class="space-y-3"
              @submit.prevent="submitManualRefund"
            >
              <div class="grid grid-cols-1 gap-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)_auto]">
                <Input
                  class="min-w-0"
                  v-if="!selectedOrder.direct_recharge"
                  v-model="manualRefundForm.amount"
                  :placeholder="t('admin.orders.refundAmountPlaceholder')"
                  :disabled="manualRefundSubmitting || !canManualRefund(selectedOrder)"
                />
                  <Input v-else class="min-w-0" :model-value="refundableAmountValue(selectedOrder).toFixed(2)" readonly />
                <Input
                  class="min-w-0"
                  v-model="manualRefundForm.reason"
                  :placeholder="t('admin.orders.manualRefundReasonPlaceholder')"
                  :disabled="manualRefundSubmitting || !canManualRefund(selectedOrder)"
                />
                <Button
                  class="w-full md:w-auto"
                  type="submit"
                  :disabled="manualRefundSubmitting || !canManualRefund(selectedOrder)"
                >
                  {{ manualRefundSubmitting ? t('admin.orders.refunding') : t('admin.orders.manualRefundSubmit') }}
                </Button>
              </div>
              <label class="flex cursor-pointer items-start gap-2 rounded-lg border border-border bg-background px-3 py-2">
                <Checkbox
                  v-model="manualRefundForm.paymentFeeRefunded"
                  class="mt-0.5"
                  :disabled="manualRefundSubmitting || !canManualRefund(selectedOrder)"
                />
                <span class="space-y-0.5">
                  <span class="block text-sm font-medium text-foreground">{{ t('admin.orders.paymentFeeRefunded') }}</span>
                  <span class="block text-xs text-muted-foreground">{{ t('admin.orders.paymentFeeRefundedHint') }}</span>
                </span>
              </label>
            </form>
            <div
              v-if="showWalletRefundForm && !canRefundToWallet(selectedOrder)"
              class="mt-3 text-xs text-muted-foreground"
            >
              {{ t('admin.orders.refundNoRemaining') }}
            </div>
            <div
              v-if="showManualRefundForm && !canManualRefund(selectedOrder)"
              class="mt-3 text-xs text-muted-foreground"
            >
              {{ t('admin.orders.refundNoRemaining') }}
            </div>
            <div
              v-if="showWalletRefundForm && refundError"
              class="mt-3 rounded-lg border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive"
            >
              {{ refundError }}
            </div>
            <div
              v-if="showWalletRefundForm && refundSuccess"
              class="mt-3 rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-sm text-emerald-700"
            >
              {{ refundSuccess }}
            </div>
            <div
              v-if="showManualRefundForm && manualRefundError"
              class="mt-3 rounded-lg border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive"
            >
              {{ manualRefundError }}
            </div>
            <div
              v-if="showManualRefundForm && manualRefundSuccess"
              class="mt-3 rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-sm text-emerald-700"
            >
              {{ manualRefundSuccess }}
            </div>
          </div>
        </div>
      </div>
    </DialogScrollContent>
  </Dialog>
</template>
