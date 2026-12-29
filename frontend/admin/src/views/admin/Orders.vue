<script setup lang="ts">
import { queryFilters, queryPagination, queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import { useDebounceFn } from '@vueuse/core'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { groupBuys, type Action, type OrderReactivation } from '@/api/groupBuys'
import type { AdminOrder, AdminOrderItem } from '@/api/types'
import IdCell from '@/components/IdCell.vue'
import { Copy, Crown, ReceiptText, UsersRound } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import TableSkeleton from '@/components/TableSkeleton.vue'
import ListPagination from '@/components/ListPagination.vue'
import { useListRefresh, type ListFetchOptions } from '@/composables/useListRefresh'
import { pendingInvoiceQuery, useInvoiceUpdates } from '@/composables/usePendingInvoices'
import { copyText } from '@/utils/clipboard'
import {
  orderStatusClass,
  orderStatusLabel,
} from '@/utils/status'
import { formatDate, formatMoney, getLocalizedText, toRFC3339 } from '@/utils/format'
import { formatSkuDisplayLabel } from '@/utils/sku'
import OrderDetailDialog from './components/OrderDetailDialog.vue'
import OrderFulfillmentModal from './components/OrderFulfillmentModal.vue'
import OrderInvoiceReissueDialog from './components/OrderInvoiceReissueDialog.vue'
import { adminUrl } from '@/utils/adminBase'
import { useAdminAuthStore } from '@/stores/auth'
import { groupBuyPermission } from '@/utils/groupBuyPermissions'
import { memberAudience } from './groupBuys/campaign'
import ConfirmChange from './groupBuys/ConfirmChange.vue'

const auth = useAdminAuthStore()
const deliveryPageUrl = (orderNo: string) => `/orders/${encodeURIComponent(orderNo)}?admin_assist=1`

const loading = ref(true)
const { refreshing, refreshList } = useListRefresh()
const orders = ref<AdminOrder[]>([])
const pagination = ref({
  page: 1,
  page_size: 20,
  total: 0,
  total_page: 1,
})
const initialFilters = {
  orderNo: '',
  guestEmail: '',
  createdFrom: '',
  createdTo: '',
  status: '',
  invoiceStatus: '',
  userId: '',
  userKeyword: '',
  productKeyword: '',
  sourceDomain: '',
  sortBy: '',
  sortOrder: '',
  directReview: false,
}
const filters = reactive({ ...initialFilters })

const handleCopyOrderNo = async (orderNo: string) => {
  try { await copyText(orderNo) } catch {}
}
const statusEdits = reactive<Record<number, string>>({})
const showDetail = ref(false)
const showFulfillmentModal = ref(false)
const showInvoiceReissueDialog = ref(false)
const selectedOrder = ref<AdminOrder | null>(null)
const reissueOrder = ref<AdminOrder | null>(null)
const fulfillmentParentId = ref<number | null>(null)
const route = useRoute()
const { t, locale } = useI18n()
const userDetailLink = (userId: number) => adminUrl(`/users/${userId}`)

const canReactivate = computed(() => auth.hasPermission(groupBuyPermission('reactivations'))
  && auth.hasPermission(groupBuyPermission('reactivations', 'POST')))
const candidates = shallowRef(new Map<number, OrderReactivation>())
const reactivation = ref<Action>()
const eligibilityRefresh = ref(0)
watch([orders, canReactivate, eligibilityRefresh], async ([rows, allowed], _, onCleanup) => {
  candidates.value = new Map()
  if (!allowed || !rows.length) return
  let stale = false
  onCleanup(() => { stale = true })
  try {
    const { items } = await groupBuys.list<OrderReactivation>('reactivations', { order_ids: rows.map(row => row.id).join(',') })
    if (!stale) candidates.value = new Map(items.map(item => [item.order_id, item]))
  } catch {
    // 拼团资格单独加载。查询失败时保留正常的订单列表和操作。
  }
})

function reactivate(order: AdminOrder) {
  const item = candidates.value.get(order.id)
  if (!canReactivate.value || !item) return
  const { group_id, version, campaign_id, rule_version } = item
  reactivation.value = {
    path: 'reactivations',
    title: t('groupBuys.reactivateTitle'),
    body: { order_no: order.order_no, group_id, version, campaign_id, rule_version },
    description: [
      t('groupBuys.reactivateOrder', { order: order.order_no, name: item.name, group: group_id }),
      t('groupBuys.reactivateRules', { previous: item.previous_rule_version, current: rule_version, hours: item.invite_hours, size: item.size }),
      t('groupBuys.reactivateReward', { leader: item.leader_reward, member: item.member_reward }),
      t('groupBuys.reactivateBudget', { previous: item.previous_reserved, current: item.reserve_per_group }),
      memberAudience(item, t),
      t(item.public ? 'groupBuys.reactivatePublic' : 'groupBuys.reactivatePrivate'),
      t('groupBuys.reactivateHint'),
    ].join('\n'),
  }
}

const itemSkuLabel = (item: AdminOrderItem & Record<string, unknown>) =>
  formatSkuDisplayLabel((item as any)?.sku_snapshot, locale.value)

const normalizeFilterValue = (value: string) => (value === '__all__' ? '' : value)

const parseSortValue = (value: string) => {
  if (!value) return {}
  const lastUnderscore = value.lastIndexOf('_')
  if (lastUnderscore <= 0) return {}
  const order = value.slice(lastUnderscore + 1)
  if (order !== 'asc' && order !== 'desc') return {}
  const field = value.slice(0, lastUnderscore)
  return { sort_by: field, sort_order: order }
}

const toQueryText = (value: unknown) => {
  if (Array.isArray(value)) return String(value[0] || '').trim()
  if (value === undefined || value === null) return ''
  return String(value).trim()
}

let latestRequest = 0
const fetchOrders = async (page = 1, options: ListFetchOptions = {}): Promise<void> => {
  const request = ++latestRequest
  if (!options.preserveRows) loading.value = true
  try {
    const response = await adminAPI.getOrders({
      page,
      page_size: pagination.value.page_size,
      status: normalizeFilterValue(filters.status) || undefined,
      ...(filters.invoiceStatus === 'actionable'
        ? pendingInvoiceQuery
        : { invoice_status: normalizeFilterValue(filters.invoiceStatus) || undefined }),
      direct_review: filters.directReview ? 'true' : undefined,
      user_id: filters.userId || undefined,
      user_keyword: filters.userKeyword || undefined,
      order_no: filters.orderNo || undefined,
      guest_email: filters.guestEmail || undefined,
      product_keyword: filters.productKeyword || undefined,
      source_domain: filters.sourceDomain.trim().toLowerCase() || undefined,
      created_from: toRFC3339(filters.createdFrom),
      created_to: toRFC3339(filters.createdTo),
      ...parseSortValue(normalizeFilterValue(filters.sortBy)),
    })
    if (request !== latestRequest) return
    // 开票后当前页可能已不存在，回到仍有订单的最后一页。
    const lastPage = Math.max(1, response.data.pagination?.total_page ?? page)
    if (page > lastPage) return fetchOrders(lastPage, options)
    orders.value = response.data.data || []
    pagination.value = response.data.pagination || pagination.value
    orders.value.forEach((order) => {
      statusEdits[order.id] = order.status
    })
  } catch (error) {
    if (request === latestRequest && !options.preserveRows) {
      orders.value = []
      pagination.value = { page: 1, page_size: pagination.value.page_size, total: 0, total_page: 0 }
    }
  } finally {
    if (request === latestRequest) loading.value = false
  }
}

const handleSearch = () => {
  fetchOrders(1)
}
const debouncedSearch = useDebounceFn(handleSearch, 300)

const refresh = () => {
  refreshList(() => fetchOrders(pagination.value.page, { preserveRows: true }))
}

const changePage = (page: number) => {
  if (page < 1 || page > pagination.value.total_page) return
  fetchOrders(page)
}

const pageSizeOptions = [10, 20, 50, 100]

const changePageSize = (size: number) => {
  if (size === pagination.value.page_size) return
  pagination.value.page_size = size
  fetchOrders(1)
}

const canUpdateStatus = (order: AdminOrder) => {
  if (!order) return false
  return order.status !== 'refund_pending' && order.status !== 'completed' && order.status !== 'canceled' && order.status !== 'partially_refunded' && order.status !== 'refunded'
}

const updateStatus = async (order: AdminOrder) => {
  if (!canUpdateStatus(order)) return
  const status = statusEdits[order.id]
  if (!status || status === order.status) return
  await adminAPI.updateOrderStatus(order.id, { status })
  fetchOrders(pagination.value.page)
}

const markCompleted = async (order: AdminOrder) => {
  if (!order || order.status !== 'delivered') return
  await adminAPI.updateOrderStatus(order.id, { status: 'completed' })
  fetchOrders(pagination.value.page)
}

const canConfigureOrderInvoiceReissue = computed(() =>
  auth.hasPermission('PATCH:/admin/orders/:id/invoice-reissue'),
)
const PAID_REISSUE_STATUSES = new Set(['paid', 'fulfilling', 'partially_delivered', 'delivered', 'completed'])
const canConfigureInvoiceReissue = (order: AdminOrder | null) => {
  if (!order || !canConfigureOrderInvoiceReissue.value) return false
  if (order.parent_id != null || order.reseller_id != null) return false
  if (!order.paid_at || !PAID_REISSUE_STATUSES.has(order.status)) return false
  if (Number(order.total_amount || 0) <= 0 || Number(order.refunded_amount || 0) > 0) return false
  if (order.invoice_requested || order.invoice_status || order.invoice_reissue_no || Number(order.invoice_fee_amount || 0) > 0) {
    return false
  }
  if (Array.isArray(order.children) && order.children.some(child => !PAID_REISSUE_STATUSES.has(child.status) || Number(child.refunded_amount || 0) > 0)) {
    return false
  }
  return true
}

const openInvoiceReissue = (order: AdminOrder) => {
  reissueOrder.value = order
  showInvoiceReissueDialog.value = true
}

const handleInvoiceReissueClose = (value: boolean) => {
  showInvoiceReissueDialog.value = value
  if (!value) {
    reissueOrder.value = null
  }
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

const openDetail = (order: AdminOrder) => {
  showFulfillmentModal.value = false
  selectedOrder.value = order
  showDetail.value = true
}

const openDetailById = (orderId: number) => {
  if (!orderId || orderId <= 0) return
  showFulfillmentModal.value = false
  selectedOrder.value = { id: orderId } as AdminOrder
  showDetail.value = true
}

const openFulfillment = (order: AdminOrder, parentId?: number) => {
  showDetail.value = false
  fulfillmentParentId.value = parentId || null
  selectedOrder.value = order
  showFulfillmentModal.value = true
}

const handleDetailClose = (value: boolean) => {
  showDetail.value = value
  if (!value) {
    selectedOrder.value = null
  }
}

const handleFulfillmentClose = (value: boolean) => {
  showFulfillmentModal.value = value
  if (!value) {
    selectedOrder.value = null
    fulfillmentParentId.value = null
  }
}

const handleFulfillmentSuccess = (parentId?: number | null) => {
  showFulfillmentModal.value = false
  fulfillmentParentId.value = null
  if (parentId) {
    // Re-open detail dialog for the parent order
    selectedOrder.value = { id: parentId } as AdminOrder
    showDetail.value = true
  }
  fetchOrders(pagination.value.page)
}

const handleDetailOpenFulfillment = (order: AdminOrder, parentId?: number) => {
  openFulfillment(order, parentId)
}

const statusLabel = (status: string) => orderStatusLabel(t, status)

const statusClass = (status: string) => orderStatusClass(status)

// The pending-invoice shortcut uses two query keys for one selection.
const invoiceStatus = computed({
  get: () => filters.invoiceStatus === 'actionable' ? 'pending' : filters.invoiceStatus,
  set: value => { filters.invoiceStatus = value },
})
const invoiceActionable = computed({
  get: () => filters.invoiceStatus === 'actionable',
  set: value => {
    if (value && filters.invoiceStatus === 'pending') filters.invoiceStatus = 'actionable'
    else if (!value && filters.invoiceStatus === 'actionable') filters.invoiceStatus = 'pending'
  },
})
useAdminQuery({
  ...queryPagination(pagination, pageSizeOptions),
  ...queryFilters(filters, {
    status: ['pending_payment', 'paid', 'fulfilling', 'partially_delivered', 'refund_pending',
      'partially_refunded', 'delivered', 'completed', 'canceled', 'refunded'],
    sortBy: ['created_at_desc', 'created_at_asc', 'updated_at_desc', 'updated_at_asc', 'total_amount_desc', 'total_amount_asc'],
    createdFrom: 'date', createdTo: 'date', directReview: ['1'],
  }),
  invoice_status: queryValue(invoiceStatus, ['pending', 'issued']),
  invoice_actionable: queryValue(invoiceActionable, ['1']),
}, applyRouteFilters, ['user_id'])

function applyRouteFilters() {
  const invoice = toQueryText(route.query.invoice_status)
  if (invoice === 'pending' && route.query.invoice_actionable === '1') {
    filters.invoiceStatus = 'actionable'
  } else {
    filters.invoiceStatus = invoice === 'pending' || invoice === 'issued' ? invoice : ''
  }
  filters.userId = toQueryText(route.query.user_id)
  fetchOrders(pagination.value.page)
}
useInvoiceUpdates().on(event => {
  if (event !== 'open') return
  Object.assign(filters, initialFilters)
  pagination.value.page = 1
  applyRouteFilters()
})

onMounted(() => {
  applyRouteFilters()

  const orderId = Number(route.query.order_id)
  if (Number.isFinite(orderId) && orderId > 0) {
    openDetailById(orderId)
  }
})

watch(
  () => route.query.order_id,
  (value) => {
    const orderId = Number(value)
    if (Number.isFinite(orderId) && orderId > 0) {
      openDetailById(orderId)
    }
  }
)

</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <div>
        <h1 class="text-2xl font-semibold">{{ t('admin.orders.title') }}</h1>
      </div>
    </div>

    <div class="rounded-xl border border-border bg-card p-4 shadow-sm">
      <div class="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center">
        <div class="w-full md:w-32">
          <Input v-model="filters.userId" :placeholder="t('admin.orders.filterUserId')" @update:modelValue="debouncedSearch" />
        </div>
        <div class="w-full md:w-56">
          <Input v-model="filters.userKeyword" :placeholder="t('admin.orders.filterUserKeyword')" @update:modelValue="debouncedSearch" />
        </div>
        <label class="flex items-center gap-2 text-sm">
          <input v-model="filters.directReview" type="checkbox" @change="handleSearch" />
          {{ t('admin.orders.directReview.filter') }}
        </label>
        <div class="w-full md:w-48">
          <Input v-model="filters.orderNo" :placeholder="t('admin.orders.filterOrderNo')" @update:modelValue="debouncedSearch" />
        </div>
        <div class="w-full md:w-48">
          <Input v-model="filters.guestEmail" :placeholder="t('admin.orders.filterGuestEmail')" @update:modelValue="debouncedSearch" />
        </div>
        <div class="w-full md:w-48">
          <Input v-model="filters.productKeyword" :placeholder="t('admin.orders.filterProductKeyword')" @update:modelValue="debouncedSearch" />
        </div>
        <div class="w-full md:w-56">
          <Input
            v-model="filters.sourceDomain"
            type="search" name="source_domain" inputmode="url" autocapitalize="none" :spellcheck="false"
            :placeholder="t('admin.orders.filterSourceDomain')" :aria-label="t('admin.orders.filterSourceDomain')"
            @update:modelValue="debouncedSearch"
          />
        </div>
        <div class="flex w-full flex-col gap-2 md:w-auto md:flex-row md:flex-wrap md:items-center">
          <span class="text-xs text-muted-foreground whitespace-nowrap">{{ t('admin.orders.filterCreatedRange') }}</span>
          <Input
            v-model="filters.createdFrom"
            type="datetime-local"
            class="h-9 w-full md:w-auto"
            :placeholder="t('admin.orders.filterCreatedFrom')"
            @update:modelValue="handleSearch"
          />
          <span class="hidden text-muted-foreground md:inline">-</span>
          <Input
            v-model="filters.createdTo"
            type="datetime-local"
            class="h-9 w-full md:w-auto"
            :placeholder="t('admin.orders.filterCreatedTo')"
            @update:modelValue="handleSearch"
          />
        </div>
        <div class="w-full md:w-40">
          <Select v-model="filters.status" @update:modelValue="handleSearch">
            <SelectTrigger class="h-9 w-full">
              <SelectValue :placeholder="t('admin.orders.filterStatusAll')" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="__all__">{{ t('admin.orders.filterStatusAll') }}</SelectItem>
              <SelectItem value="pending_payment">{{ t('order.status.pending_payment') }}</SelectItem>
              <SelectItem value="paid">{{ t('order.status.paid') }}</SelectItem>
              <SelectItem value="fulfilling">{{ t('order.status.fulfilling') }}</SelectItem>
              <SelectItem value="partially_delivered">{{ t('order.status.partially_delivered') }}</SelectItem>
              <SelectItem value="refund_pending">{{ t('order.status.refund_pending') }}</SelectItem>
              <SelectItem value="partially_refunded">{{ t('order.status.partially_refunded') }}</SelectItem>
              <SelectItem value="delivered">{{ t('order.status.delivered') }}</SelectItem>
              <SelectItem value="completed">{{ t('order.status.completed') }}</SelectItem>
              <SelectItem value="canceled">{{ t('order.status.canceled') }}</SelectItem>
              <SelectItem value="refunded">{{ t('order.status.refunded') }}</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div class="w-full md:w-44">
          <Select v-model="filters.invoiceStatus" @update:modelValue="handleSearch">
            <SelectTrigger class="h-9 w-full" :aria-label="t('admin.orders.invoice.sectionTitle')">
              <SelectValue :placeholder="t('admin.orders.filterInvoiceAll')" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="__all__">{{ t('admin.orders.filterInvoiceAll') }}</SelectItem>
              <SelectItem value="actionable">{{ t('admin.orders.invoice.actionable') }}</SelectItem>
              <SelectItem value="pending">{{ t('admin.orders.filterInvoicePending') }}</SelectItem>
              <SelectItem value="issued">{{ t('admin.orders.invoice.status.issued') }}</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div class="w-full md:w-48">
          <Select v-model="filters.sortBy" @update:modelValue="handleSearch">
            <SelectTrigger class="h-9 w-full">
              <SelectValue :placeholder="t('admin.orders.sortDefault')" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="__all__">{{ t('admin.orders.sortDefault') }}</SelectItem>
              <SelectItem value="created_at_desc">{{ t('admin.orders.sortCreatedDesc') }}</SelectItem>
              <SelectItem value="created_at_asc">{{ t('admin.orders.sortCreatedAsc') }}</SelectItem>
              <SelectItem value="updated_at_desc">{{ t('admin.orders.sortUpdatedDesc') }}</SelectItem>
              <SelectItem value="updated_at_asc">{{ t('admin.orders.sortUpdatedAsc') }}</SelectItem>
              <SelectItem value="total_amount_desc">{{ t('admin.orders.sortAmountDesc') }}</SelectItem>
              <SelectItem value="total_amount_asc">{{ t('admin.orders.sortAmountAsc') }}</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div class="hidden flex-1 sm:block"></div>
        <Button size="sm" class="w-full sm:w-auto" :disabled="refreshing" @click="refresh">{{ t('admin.common.refresh') }}</Button>
      </div>
    </div>

    <div class="rounded-xl border border-border bg-card overflow-x-auto relative">
      <Table class="min-w-[880px] xl:max-2xl:[&_th]:px-2 xl:max-2xl:[&_td]:px-2">
        <TableHeader class="bg-muted/40 text-xs uppercase text-muted-foreground">
          <TableRow>
            <TableHead class="hidden px-4 py-3 sm:table-cell">{{ t('admin.orders.table.id') }}</TableHead>
            <TableHead class="px-4 py-3 min-w-[140px]">{{ t('admin.orders.table.orderNo') }}</TableHead>
            <TableHead class="px-4 py-3 min-w-[140px]">{{ t('admin.orders.table.items') }}</TableHead>
            <TableHead class="px-4 py-3 min-w-[140px]">{{ t('admin.orders.table.user') }}</TableHead>
            <TableHead class="px-4 py-3 hidden xl:table-cell">{{ t('admin.orders.table.ip') }}</TableHead>
            <TableHead class="px-4 py-3">{{ t('admin.orders.table.amount') }}</TableHead>
            <TableHead class="px-4 py-3">{{ t('admin.orders.table.status') }}</TableHead>
            <TableHead class="hidden min-w-32 px-4 py-3 xl:table-cell" :title="t('admin.orders.sourceHint')">{{ t('admin.orders.table.source') }}</TableHead>
            <TableHead class="px-4 py-3">{{ t('admin.orders.table.createdAt') }}</TableHead>
            <TableHead class="px-4 py-3">{{ t('admin.orders.table.updatedAt') }}</TableHead>
            <TableHead class="px-4 py-3 min-w-[140px] text-right sticky right-0 bg-muted z-10">{{ t('admin.orders.table.action') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody class="divide-y divide-border">
          <TableRow v-if="loading">
            <TableCell :colspan="11" class="p-0">
              <TableSkeleton :columns="11" :rows="5" />
            </TableCell>
          </TableRow>
          <TableRow v-else-if="orders.length === 0">
            <TableCell colspan="11" class="px-4 py-8 text-center text-muted-foreground">{{ t('admin.orders.empty') }}</TableCell>
          </TableRow>
          <TableRow v-for="order in orders" :key="order.id" class="hover:bg-muted/30">
            <TableCell class="hidden px-4 py-3 sm:table-cell">
              <IdCell :value="order.id" />
            </TableCell>
            <TableCell class="min-w-[140px] px-4 py-3 max-sm:min-w-[clamp(140px,calc(100vw-11rem),18rem)]">
              <div class="mb-1 sm:hidden"><IdCell :value="order.id" /></div>
              <div class="flex items-center gap-1.5">
                <span class="break-all font-medium text-foreground text-xs">{{ order.order_no }}</span>
                <button type="button" class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-md border border-border/60 text-muted-foreground hover:text-foreground hover:border-border" :title="t('admin.common.copy')" @click="handleCopyOrderNo(order.order_no)">
                  <Copy class="h-3 w-3" />
                </button>
              </div>
              <div v-if="order.group_buy_role === 'leader' || order.group_buy_role === 'member'" class="mt-1">
                <span
                  :data-group-buy-role="order.group_buy_role"
                  class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-semibold"
                  :class="order.group_buy_role === 'leader'
                    ? 'border-amber-300/80 bg-amber-50 text-amber-800 dark:border-amber-500/40 dark:bg-amber-500/15 dark:text-amber-200'
                    : 'border-indigo-300/80 bg-indigo-50 text-indigo-700 dark:border-indigo-500/40 dark:bg-indigo-500/15 dark:text-indigo-200'"
                >
                  <Crown v-if="order.group_buy_role === 'leader'" class="h-3 w-3 shrink-0" aria-hidden="true" />
                  <UsersRound v-else class="h-3 w-3 shrink-0" aria-hidden="true" />
                  {{ t(`admin.orders.groupBuyRole.${order.group_buy_role}`) }}
                </span>
              </div>
              <div data-order-source-compact class="mt-1 flex items-center gap-1 text-xs text-muted-foreground xl:hidden">
                <span class="shrink-0">{{ t('admin.orders.table.source') }}</span>
                <bdi dir="ltr" class="w-0 max-w-40 flex-1 truncate text-foreground" :title="order.source_domain">{{ order.source_domain || '—' }}</bdi>
              </div>
            </TableCell>
            <TableCell class="min-w-[140px] px-4 py-3">
              <div v-if="order.items && order.items.length > 0" class="space-y-1">
                <div v-for="item in order.items" :key="item.id" class="text-xs">
                  <span class="text-foreground">{{ getLocalizedText(item.title) || '-' }}</span>
                  <span v-if="itemSkuLabel(item)" class="ml-1 text-muted-foreground">
                    ({{ itemSkuLabel(item) }})
                  </span>
                  <span class="ml-1 text-muted-foreground">x{{ item.quantity }}</span>
                </div>
              </div>
              <span v-else class="text-xs text-muted-foreground">-</span>
            </TableCell>
            <TableCell class="min-w-[140px] px-4 py-3 text-xs text-muted-foreground">
              <div v-if="order.user_id">
                <div class="break-words text-foreground">{{ order.user_display_name || '-' }}</div>
                <div class="break-all text-muted-foreground">{{ order.user_email || '-' }}</div>
                <div class="mt-0.5">
                  <a :href="userDetailLink(order.user_id)" target="_blank" rel="noopener" class="text-primary underline-offset-4 hover:underline">
                    #{{ order.user_id }}
                  </a>
                </div>
              </div>
              <div v-else class="break-all">{{ t('admin.orders.guestLabel') }}: {{ order.guest_email || '-' }}</div>
            </TableCell>
            <TableCell class="px-4 py-3 text-xs text-muted-foreground hidden xl:table-cell">{{ order.client_ip || '-' }}</TableCell>
            <TableCell class="px-4 py-3 font-mono text-xs text-foreground">{{ formatMoney(order.total_amount, order.currency) }}</TableCell>
            <TableCell class="whitespace-nowrap px-4 py-3">
              <span class="inline-flex rounded-full border px-2 py-0.5 text-xs" :class="statusClass(order.status)">
                {{ statusLabel(order.status) }}
              </span>
              <div v-if="order.invoice_requested" class="mt-1 flex items-center gap-1 text-xs text-muted-foreground">
                <ReceiptText class="size-3.5" aria-hidden="true" />
                {{ !order.invoice_status || order.invoice_status === 'pending'
                  ? t('admin.orders.filterInvoicePending')
                  : t(`admin.orders.invoice.status.${order.invoice_status}`) }}
              </div>
              <div v-if="order.invoice_reissue_no" class="mt-1 text-xs font-medium text-blue-700 dark:text-blue-300">
                {{ t('admin.orders.invoice.reissue') }} · {{ formatMoney(order.invoice_reissue_fee_amount, order.currency) }}
              </div>
              <div v-else-if="!order.invoice_requested && order.invoice_reissue_enabled" class="mt-1 text-xs text-blue-700 dark:text-blue-300">
                {{ t('admin.orders.invoice.reissueEnabledTag') }}
              </div>
            </TableCell>
            <TableCell data-order-source class="hidden px-4 py-3 text-xs xl:table-cell">
              <bdi v-if="order.source_domain" dir="ltr" class="block max-w-28 truncate text-foreground 2xl:max-w-40" :title="order.source_domain">{{ order.source_domain }}</bdi>
              <span v-else class="text-muted-foreground">—</span>
            </TableCell>
            <TableCell class="px-4 py-3 text-xs text-muted-foreground whitespace-nowrap">{{ formatDate(order.created_at) }}</TableCell>
            <TableCell class="px-4 py-3 text-xs text-muted-foreground whitespace-nowrap">{{ formatDate(order.updated_at) }}</TableCell>
            <TableCell class="min-w-[140px] px-4 py-3 sticky right-0 bg-card z-10">
              <div class="flex flex-wrap items-center justify-end gap-1.5">
                <Select v-if="canUpdateStatus(order)" v-model="statusEdits[order.id]">
                  <SelectTrigger class="h-7 w-[130px] text-xs">
                    <SelectValue :placeholder="t('admin.orders.filterStatusAll')" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="pending_payment">{{ t('order.status.pending_payment') }}</SelectItem>
                    <SelectItem value="paid">{{ t('order.status.paid') }}</SelectItem>
                    <SelectItem value="fulfilling">{{ t('order.status.fulfilling') }}</SelectItem>
                    <SelectItem value="partially_delivered">{{ t('order.status.partially_delivered') }}</SelectItem>
                    <SelectItem value="partially_refunded">{{ t('order.status.partially_refunded') }}</SelectItem>
                    <SelectItem value="delivered">{{ t('order.status.delivered') }}</SelectItem>
                    <SelectItem value="completed">{{ t('order.status.completed') }}</SelectItem>
                    <SelectItem v-if="order.status === 'pending_payment'" value="canceled">{{ t('order.status.canceled') }}</SelectItem>
                    <SelectItem value="refunded">{{ t('order.status.refunded') }}</SelectItem>
                  </SelectContent>
                </Select>
                <Button v-if="canUpdateStatus(order)" size="xs" variant="outline" @click="updateStatus(order)">
                  {{ t('admin.orders.update') }}
                </Button>
                <Button v-if="canCreateFulfillment(order)" size="xs" variant="secondary" @click="openFulfillment(order)">
                  {{ t('admin.orders.fulfillmentCreate') }}
                </Button>
                <Button v-if="order.status === 'delivered'" size="xs" variant="outline" @click="markCompleted(order)">
                  {{ t('admin.orders.markCompleted') }}
                </Button>
                <Button v-if="candidates.has(order.id)" size="xs" variant="secondary" @click="reactivate(order)">
                  {{ t('groupBuys.reactivate') }}
                </Button>
                <Button v-if="canConfigureInvoiceReissue(order)" size="xs" variant="outline" @click="openInvoiceReissue(order)">
                  {{ t('admin.orders.invoiceReissueAction') }}
                </Button>
                <Button
                  v-if="order.order_no && auth.hasPermission('GET:/admin/order-delivery/:order_no')"
                  as-child
                  size="xs"
                  variant="outline"
                >
                  <a :href="deliveryPageUrl(order.order_no)" target="_blank" rel="noopener">
                    {{ t('admin.orders.openDeliveryPage') }}
                  </a>
                </Button>
                <Button size="xs" variant="outline" @click="openDetail(order)">
                  {{ t('admin.orders.view') }}
                </Button>
              </div>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>

      <ListPagination
        :page="pagination.page"
        :total-page="pagination.total_page"
        :total="pagination.total"
        :page-size="pagination.page_size"
        :page-size-options="pageSizeOptions"
        @change-page="changePage"
        @change-page-size="changePageSize"
      />
    </div>

    <ConfirmChange v-if="canReactivate && reactivation" :action="reactivation"
      @done="eligibilityRefresh++" @close="reactivation = undefined" />

    <OrderDetailDialog
      :model-value="showDetail"
      :order="selectedOrder"
      site-currency=""
      @update:model-value="handleDetailClose"
      @refresh="refresh"
      @open-fulfillment="handleDetailOpenFulfillment"
    />

    <OrderFulfillmentModal
      :model-value="showFulfillmentModal"
      :order="selectedOrder"
      site-currency=""
      :parent-id="fulfillmentParentId"
      @update:model-value="handleFulfillmentClose"
      @success="handleFulfillmentSuccess"
    />

    <OrderInvoiceReissueDialog
      :model-value="showInvoiceReissueDialog"
      :order="reissueOrder"
      @update:model-value="handleInvoiceReissueClose"
      @saved="refresh"
    />
  </div>
</template>
