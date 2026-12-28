import { createApp, h, nextTick, reactive, type App } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { AdminOrder } from '@/api/types'
import OrderDetailDialog from './OrderDetailDialog.vue'

const api = vi.hoisted(() => ({
  getOrder: vi.fn(),
  getProcurementOrders: vi.fn(),
  reconcileDirectOrder: vi.fn(),
  confirmDirectUpstreamCompletion: vi.fn(),
  refundOrderToWallet: vi.fn(),
  manualRefundOrder: vi.fn(),
  refundDirectOrderToWallet: vi.fn(),
  manualRefundDirectOrder: vi.fn(),
  updateOrderInvoiceStatus: vi.fn(),
  updateOrderInvoiceInfo: vi.fn(),
  searchInvoiceTitles: vi.fn(),
  uploadOrderInvoiceFile: vi.fn(),
  downloadOrderInvoiceFile: vi.fn(),
  resendOrderInvoiceEmail: vi.fn(),
  getOrderQuefaStatus: vi.fn(),
  syncOrderQuefaStatus: vi.fn(),
}))
const confirmAction = vi.hoisted(() => vi.fn())
const hasPermission = vi.hoisted(() => vi.fn())

vi.mock('@/api/admin', () => ({ adminAPI: api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission }) }))
vi.mock('@/utils/confirm', () => ({ confirmAction }))
vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  const { ref } = await import('vue')
  return { ...actual, useI18n: () => ({ t: (key: string) => key, te: () => true, locale: ref('en-US') }) }
})
vi.mock('@/components/ui/dialog', async () => {
  const { defineComponent } = await import('vue')
  const passthrough = defineComponent({
    inheritAttrs: false,
    setup: (_, { slots }) => () => slots.default?.(),
  })
  return {
    Dialog: defineComponent({
      props: { open: Boolean },
      setup: (props, { slots }) => () => props.open ? slots.default?.() : null,
    }),
    DialogScrollContent: passthrough,
    DialogHeader: passthrough,
    DialogTitle: passthrough,
  }
})

const orderFixture = (id: number, status = 'fulfilling', stage = 'manual_delivery', active = false): AdminOrder => {
  const timestamp = '2026-11-18T08:00:00Z'
  return {
    id,
    order_no: `DIRECT-${id}`,
    user_id: 1,
    status,
    currency: 'USD',
    original_amount: 10,
    discount_amount: 0,
    promotion_discount_amount: 0,
    total_amount: 10,
    wallet_paid_amount: 10,
    online_paid_amount: 0,
    refunded_amount: status === 'refunded' ? 10 : 0,
    created_at: timestamp,
    paid_at: timestamp,
    refund_window_expired: false,
    updated_at: timestamp,
    direct_recharge: {
      child_id: id + 100,
      stage,
      updated_at: timestamp,
      reason: stage === 'manual_review' ? 'outcome_unknown' : undefined,
      attempt: { id: id + 200, sequence: 1, active },
    },
  }
}

const upstreamCompletionFixture = (id: number, status = 'fulfilling', active = false): AdminOrder => {
  const order = orderFixture(id, status, 'manual_review', active)
  const recharge = order.direct_recharge!
  recharge.reason = 'cost_limit_exceeded'
  recharge.can_confirm_upstream_completion = true
  recharge.cost_limit_usd = '12.50'
  recharge.attempt!.upstream_order_id = '9007199254740993'
  recharge.attempt!.card_charged_usd = '15.46'
  return order
}

const response = <T>(data: T) => ({ data: { data } })

const deferred = <T>() => {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((callback) => { resolve = callback })
  return { promise, resolve }
}

let host: HTMLDivElement
let app: App | undefined

beforeEach(() => {
  vi.resetAllMocks()
  api.getProcurementOrders.mockResolvedValue({ data: { data: [] } })
  confirmAction.mockResolvedValue(true)
  hasPermission.mockReturnValue(true)
  host = document.createElement('div')
  document.body.append(host)
})

afterEach(() => {
  app?.unmount()
  app = undefined
  host.remove()
})

const mountDialog = () => {
  const context = reactive({ open: false, order: null as AdminOrder | null })
  const onRefresh = vi.fn()
  app = createApp({
    render: () => h(OrderDetailDialog, {
      modelValue: context.open,
      order: context.order,
      siteCurrency: 'USD',
      onRefresh,
      'onUpdate:modelValue': (open: boolean) => {
        context.open = open
        if (!open) context.order = null
      },
    }),
  })
  app.mount(host)
  return { context, onRefresh }
}

const findButton = (label: string) => Array.from(host.querySelectorAll('button'))
  .find((button) => button.textContent?.trim() === label)

const settle = async () => {
  await new Promise<void>((resolve) => setTimeout(resolve, 0))
  await nextTick()
}

const reconcileInput = () => host.querySelector<HTMLInputElement>('#direct-reconcile-id')

it.each(['a.long.referral.example.com', undefined])('displays the full source domain or a dash in order details (%s)', async source => {
  const order = orderFixture(42)
  api.getOrder.mockResolvedValue(response({ ...order, source_domain: source }))
  const { context } = mountDialog()
  context.order = order
  context.open = true
  await vi.waitFor(() => expect(host.querySelector('[data-order-source-detail]')?.textContent).toBe(source || '—'))
  expect(host.textContent).toContain('admin.orders.sourceHint')
})

const enterReconciliationID = async (id: string) => {
  const input = reconcileInput()
  expect(input).not.toBeNull()
  input!.value = id
  input!.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  return input!
}

it.each([
  { status: 'paid', stage: 'manual_delivery', active: false, canResolve: true, canReconcile: false },
  { status: 'fulfilling', stage: 'manual_delivery', active: false, canResolve: true, canReconcile: false },
  { status: 'fulfilling', stage: 'manual_delivery', active: true, canResolve: false, canReconcile: false },
  { status: 'fulfilling', stage: 'manual_review', active: true, canResolve: false, canReconcile: true },
  { status: 'refunded', stage: 'manual_delivery', active: false, canResolve: false, canReconcile: false },
])('shows eligible Direct actions for $status / $stage / active=$active', async ({ status, stage, active, canResolve, canReconcile }) => {
  const order = orderFixture(42, status, stage, active)
  api.getOrder.mockResolvedValue(response(order))
  const { context } = mountDialog()
  context.order = order
  context.open = true

  await vi.waitFor(() => expect(host.textContent).toContain(order.order_no))
  expect(Boolean(findButton('admin.orders.directReview.complete'))).toBe(canResolve)
  expect(Boolean(findButton('admin.orders.directReview.release'))).toBe(canResolve)
  expect(Boolean(findButton('admin.orders.refundSubmit'))).toBe(canResolve)
  expect(Boolean(findButton('admin.orders.directReview.reconcile'))).toBe(canReconcile)
})

it.each(['completed', 'known upstream ID'])('loads authoritative %s after a rejected Direct reconciliation', async (result) => {
  const order = orderFixture(42, 'fulfilling', 'manual_review', true)
  const completed = result === 'completed'
  const latest = orderFixture(42, completed ? 'completed' : 'fulfilling', completed ? 'completed' : 'manual_review', !completed)
  const upstreamID = '9007199254740993'
  latest.direct_recharge!.attempt!.upstream_order_id = upstreamID
  api.getOrder.mockResolvedValueOnce(response(order)).mockResolvedValueOnce(response(latest))
  api.reconcileDirectOrder.mockRejectedValueOnce(new Error(completed ? 'Response lost' : 'Order status invalid'))
  const { context, onRefresh } = mountDialog()
  context.order = order
  context.open = true

  await vi.waitFor(() => expect(reconcileInput()).not.toBeNull())
  const input = await enterReconciliationID(upstreamID)
  input.form!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(host.textContent).toContain(upstreamID))

  expect(host.textContent).toContain(`admin.orders.directReview.stages.${latest.direct_recharge!.stage}`)
  expect(reconcileInput()).toBeNull()
  expect(api.getOrder.mock.calls).toEqual([[order.id], [order.id]])
  expect(api.reconcileDirectOrder.mock.calls).toEqual([[order.direct_recharge!.child_id, order.direct_recharge!.attempt!.id, upstreamID]])
  expect(onRefresh).toHaveBeenCalledOnce()
})

it.each([true, false])('preserves the typed ID when the attempt remains eligible (refresh succeeds=%s)', async (readSucceeded) => {
  const order = orderFixture(42, 'fulfilling', 'manual_review', true)
  const pending = deferred<ReturnType<typeof response<AdminOrder>>>()
  api.getOrder.mockResolvedValueOnce(response(order))
  if (readSucceeded) api.getOrder.mockReturnValueOnce(pending.promise)
  else api.getOrder.mockRejectedValueOnce(new Error('Refresh failed'))
  api.reconcileDirectOrder.mockRejectedValueOnce(new Error('Lookup failed'))
  const { context, onRefresh } = mountDialog()
  context.order = order
  context.open = true

  await vi.waitFor(() => expect(reconcileInput()).not.toBeNull())
  const input = await enterReconciliationID('123456789')
  input.form!.dispatchEvent(new Event('submit', { cancelable: true }))
  if (readSucceeded) {
    await vi.waitFor(() => expect(reconcileInput()?.disabled).toBe(true))
    pending.resolve(response(orderFixture(42, 'fulfilling', 'manual_review', true)))
  }
  await vi.waitFor(() => expect(reconcileInput()?.disabled).toBe(false))

  expect(reconcileInput()?.value).toBe('123456789')
  expect(api.getOrder.mock.calls).toEqual([[order.id], [order.id]])
  expect(api.reconcileDirectOrder).toHaveBeenCalledOnce()
  expect(onRefresh).not.toHaveBeenCalled()
})

it('discards the reconciliation refresh if the operator switches orders', async () => {
  const previous = orderFixture(42, 'fulfilling', 'manual_review', true)
  const current = orderFixture(84, 'fulfilling', 'manual_review', true)
  const pending = deferred<ReturnType<typeof response<AdminOrder>>>()
  api.getOrder.mockResolvedValueOnce(response(previous)).mockReturnValueOnce(pending.promise).mockResolvedValueOnce(response(current))
  api.reconcileDirectOrder.mockRejectedValueOnce(new Error('Response lost'))
  const { context, onRefresh } = mountDialog()
  context.order = previous
  context.open = true

  await vi.waitFor(() => expect(reconcileInput()).not.toBeNull())
  const original = await enterReconciliationID('9007199254740993')
  original.form!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(api.getOrder.mock.calls).toEqual([[previous.id], [previous.id]]))
  context.order = current
  await vi.waitFor(() => expect(host.textContent).toContain(current.order_no))
  await enterReconciliationID('4321')
  pending.resolve(response(orderFixture(previous.id, 'completed', 'completed')))
  await settle()

  expect(host.textContent).toContain(current.order_no)
  expect(host.textContent).not.toContain(previous.order_no)
  expect(reconcileInput()?.value).toBe('4321')
  expect(api.getOrder.mock.calls).toEqual([[previous.id], [previous.id], [current.id]])
  expect(api.reconcileDirectOrder).toHaveBeenCalledOnce()
  expect(onRefresh).not.toHaveBeenCalled()
})

it.each([
  { direct: false, expired: false, canRefund: true },
  { direct: false, expired: true, canRefund: false },
  { direct: false, expired: undefined, canRefund: false },
  { direct: true, expired: true, canRefund: false },
  { direct: true, expired: undefined, canRefund: false },
])('uses the server refund window for direct=$direct / expired=$expired', async ({ direct, expired, canRefund }) => {
  const order = orderFixture(42)
  if (!direct) delete order.direct_recharge
  order.refund_window_expired = expired
  api.getOrder.mockResolvedValue(response(order))
  const { context } = mountDialog()
  context.order = order
  context.open = true

  await vi.waitFor(() => expect(host.textContent).toContain(order.order_no))
  expect(Boolean(findButton('admin.orders.refundSubmit'))).toBe(canRefund)
  expect(Boolean(findButton('admin.orders.refundTabManual'))).toBe(canRefund)
  expect(Boolean(findButton('admin.orders.directReview.complete'))).toBe(direct)
})

it.each([false, true])('keeps claimed guest orders on manual refunds for direct=%s', async direct => {
  const order = orderFixture(42)
  if (!direct) delete order.direct_recharge
  order.guest_email = 'buyer@example.com'
  order.wallet_paid_amount = 0
  order.online_paid_amount = order.total_amount
  api.getOrder.mockResolvedValue(response(order))
  const { context } = mountDialog()
  context.order = order
  context.open = true

  await vi.waitFor(() => expect(findButton('admin.orders.manualRefundSubmit')).toBeDefined())
  expect(findButton('admin.orders.refundTabWallet')).toBeUndefined()
  expect(findButton('admin.orders.refundSubmit')).toBeUndefined()
})

it.each([
  { direct: false, action: 'refund-to-wallet' },
  { direct: false, action: 'manual-refund' },
  { direct: true, action: 'refund-to-wallet' },
  { direct: true, action: 'manual-refund' },
])('shows only the granted refund action and skips procurement for direct=$direct / $action', async ({ direct, action }) => {
  const order = orderFixture(42)
  if (!direct) delete order.direct_recharge
  const endpoint = direct ? `direct-${action}` : action
  hasPermission.mockImplementation((permission: string) => permission === `POST:/admin/orders/${order.id}/${endpoint}`)
  api.getOrder.mockResolvedValue(response(order))
  const { context } = mountDialog()
  context.order = order
  context.open = true

  await vi.waitFor(() => expect(host.textContent).toContain(order.order_no))
  expect(hasPermission).toHaveBeenCalledWith('GET:/admin/procurement-orders')
  expect(api.getProcurementOrders).not.toHaveBeenCalled()
  const wallet = action === 'refund-to-wallet'
  expect(Boolean(findButton('admin.orders.refundTabWallet'))).toBe(wallet)
  expect(Boolean(findButton('admin.orders.refundTabManual'))).toBe(!wallet)
  expect(Boolean(findButton('admin.orders.refundSubmit'))).toBe(wallet)
  expect(Boolean(findButton('admin.orders.manualRefundSubmit'))).toBe(!wallet)
})

it.each([undefined, '0.00', '15.46'])('shows a reported card charge in USD (%s)', async (cardCharge) => {
  const order = orderFixture(42, 'completed', 'completed')
  order.currency = 'CNY'
  order.direct_recharge!.attempt!.card_charged_usd = cardCharge
  api.getOrder.mockResolvedValue(response(order))
  const { context } = mountDialog()
  context.order = order
  context.open = true

  await vi.waitFor(() => expect(host.textContent).toContain(order.order_no))
  const chargeLabel = Array.from(host.querySelectorAll('dt')).find((label) => label.textContent === 'admin.orders.directReview.cardCharged')
  expect(chargeLabel?.nextElementSibling?.textContent).toBe(cardCharge === undefined ? undefined : `${cardCharge} USD`)
})

it('confirms upstream activation once and refreshes the completed order', async () => {
  const order = upstreamCompletionFixture(42)
  order.currency = 'CNY'
  const completed = orderFixture(order.id, 'completed', 'completed')
  const confirmation = deferred<boolean>()
  const request = deferred<void>()
  confirmAction.mockReturnValueOnce(confirmation.promise)
  api.confirmDirectUpstreamCompletion.mockReturnValueOnce(request.promise)
  api.getOrder.mockResolvedValueOnce(response(order)).mockResolvedValueOnce(response(completed))
  const { context, onRefresh } = mountDialog()
  context.order = order
  context.open = true

  const action = 'admin.orders.directReview.confirmUpstream'
  await vi.waitFor(() => expect(findButton(action)).toBeDefined())
  const amountLabels = Array.from(host.querySelectorAll('dt'))
  expect(amountLabels.find((node) => node.textContent === 'admin.orders.directReview.cardCharged')?.nextElementSibling?.textContent).toBe('15.46 USD')
  expect(amountLabels.find((node) => node.textContent === 'admin.orders.directReview.costLimit')?.nextElementSibling?.textContent).toBe('12.50 USD')
  expect(findButton('admin.orders.directReview.complete')).toBeUndefined()
  expect(findButton('admin.orders.directReview.release')).toBeUndefined()
  expect(findButton('admin.orders.refundSubmit')).toBeUndefined()
  findButton(action)!.click()
  findButton(action)!.click()
  expect(confirmAction).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ title: action, description: `${action}Prompt` }))
  expect(api.confirmDirectUpstreamCompletion).not.toHaveBeenCalled()

  confirmation.resolve(true)
  await vi.waitFor(() => expect(api.confirmDirectUpstreamCompletion).toHaveBeenCalledExactlyOnceWith(order.direct_recharge!.child_id, order.direct_recharge!.attempt!.id))
  expect(findButton(action)?.disabled).toBe(true)
  request.resolve()
  await vi.waitFor(() => expect(onRefresh).toHaveBeenCalledTimes(1))
  expect(api.getOrder.mock.calls).toEqual([[order.id], [order.id]])
  expect(findButton(action)).toBeUndefined()
})

it.each([
  { situation: 'the backend did not flag the order', eligible: undefined },
  { situation: 'the operator lacks permission', authorized: false, eligible: true },
  { situation: 'the shop order is complete', status: 'completed', eligible: true },
  { situation: 'the current attempt is still active', active: true, eligible: true },
  { situation: 'the supplier ID is missing', missingUpstreamID: true, eligible: true },
])('omits the upstream confirmation action when $situation', async ({ authorized = true, status, active, eligible, missingUpstreamID }) => {
  const order = upstreamCompletionFixture(42, status, active)
  const recharge = order.direct_recharge!
  recharge.can_confirm_upstream_completion = eligible
  if (missingUpstreamID) delete recharge.attempt!.upstream_order_id
  hasPermission.mockImplementation((permission: string) => authorized || permission !== 'POST:/admin/orders/:id/direct-confirm-upstream')
  api.getOrder.mockResolvedValue(response(order))
  const { context } = mountDialog()
  context.order = order
  context.open = true

  await vi.waitFor(() => expect(host.textContent).toContain(order.order_no))
  expect(findButton('admin.orders.directReview.confirmUpstream')).toBeUndefined()
})

it('discards an upstream confirmation after reopening the same order', async () => {
  const order = upstreamCompletionFixture(42)
  const confirmation = deferred<boolean>()
  confirmAction.mockReturnValueOnce(confirmation.promise)
  api.getOrder.mockResolvedValue(response(order))
  const { context } = mountDialog()
  const action = 'admin.orders.directReview.confirmUpstream'
  context.order = order
  context.open = true
  await vi.waitFor(() => expect(findButton(action)).toBeDefined())
  findButton(action)!.click()

  context.open = false
  await nextTick()
  context.open = true
  await vi.waitFor(() => expect(findButton(action)?.disabled).toBe(false))
  confirmation.resolve(true)
  await settle()

  expect(api.confirmDirectUpstreamCompletion).not.toHaveBeenCalled()
  expect(findButton(action)?.disabled).toBe(false)
})

it.each([
  { situation: 'legacy order', quoted: false, cardCharge: '15.46' },
  { situation: 'submission before upstream acknowledgement', quoted: true, cardCharge: undefined },
  { situation: 'completed order with an actual card charge', quoted: true, cardCharge: '15.46' },
])('shows the USD quote breakdown only when present for $situation', async ({ quoted, cardCharge }) => {
  const order = cardCharge ? orderFixture(42, 'completed', 'completed') : orderFixture(42, 'paid', 'submitting', true)
  order.currency = 'CNY'
  const attempt = order.direct_recharge!.attempt!
  attempt.card_charged_usd = cardCharge
  if (cardCharge) attempt.upstream_order_id = '1234'
  if (quoted) {
    attempt.quote_costs = {
      service_fee_usd: '0.00',
      card_open_fee_usd: '1.25',
      card_load_usd: '15.00',
      total_usd: '16.25',
    }
  }
  api.getOrder.mockResolvedValue(response(order))
  const { context } = mountDialog()
  context.order = order
  context.open = true

  await vi.waitFor(() => expect(host.textContent).toContain(order.order_no))
  const quoteTitle = Array.from(host.querySelectorAll('h4')).find((node) => node.textContent === 'admin.orders.directReview.quoteCosts.title')
  expect(Boolean(quoteTitle)).toBe(quoted)
  const quoteLabels = Array.from(quoteTitle?.nextElementSibling?.querySelectorAll('dt') ?? [])
  expect(quoteLabels.map((label) => [label.textContent, label.nextElementSibling?.textContent])).toEqual(quoted ? [
    ['admin.orders.directReview.quoteCosts.serviceFee', '0.00 USD'],
    ['admin.orders.directReview.quoteCosts.cardOpenFee', '1.25 USD'],
    ['admin.orders.directReview.quoteCosts.cardLoad', '15.00 USD'],
    ['admin.orders.directReview.quoteCosts.total', '16.25 USD'],
  ] : [])
  const cardLabel = Array.from(host.querySelectorAll('dt')).find((node) => node.textContent === 'admin.orders.directReview.cardCharged')
  expect(cardLabel?.nextElementSibling?.textContent).toBe(cardCharge ? `${cardCharge} USD` : undefined)
})

it('ignores an earlier order detail when switching orders while the dialog is open', async () => {
  const previous = orderFixture(42)
  const current = orderFixture(84, 'refunded')
  const pendingDetail = deferred<ReturnType<typeof response<AdminOrder>>>()
  api.getOrder.mockReturnValueOnce(pendingDetail.promise).mockResolvedValueOnce(response(current))
  const { context } = mountDialog()
  context.order = previous
  context.open = true
  await nextTick()
  expect(api.getOrder.mock.calls).toEqual([[previous.id]])

  context.order = current
  await vi.waitFor(() => expect(host.textContent).toContain(current.order_no))
  pendingDetail.resolve(response(previous))
  await settle()

  expect(host.textContent).toContain(current.order_no)
  expect(host.textContent).not.toContain(previous.order_no)
  expect(findButton('admin.orders.directReview.complete')).toBeUndefined()
  expect(api.getOrder.mock.calls).toEqual([[previous.id], [current.id]])
  expect(api.getProcurementOrders.mock.calls).toEqual([[{ order_no: current.order_no, page_size: 1 }]])
})

it('does not mix procurement details from an earlier order into the reopened dialog', async () => {
  const previous = orderFixture(42)
  const current = orderFixture(84)
  const previousProcurement = [{ upstream_order_no: 'PREVIOUS-PROCUREMENT' }]
  const currentProcurement = [{ upstream_order_no: 'CURRENT-PROCUREMENT' }]
  const pendingProcurement = deferred<ReturnType<typeof response<typeof previousProcurement>>>()
  api.getOrder.mockResolvedValueOnce(response(previous)).mockResolvedValueOnce(response(current))
  api.getProcurementOrders.mockReturnValueOnce(pendingProcurement.promise).mockResolvedValueOnce(response(currentProcurement))
  const { context } = mountDialog()
  context.order = previous
  context.open = true
  await vi.waitFor(() => expect(api.getProcurementOrders).toHaveBeenCalledWith({ order_no: previous.order_no, page_size: 1 }))

  context.open = false
  await nextTick()
  context.order = current
  context.open = true
  await vi.waitFor(() => expect(host.textContent).toContain('CURRENT-PROCUREMENT'))
  pendingProcurement.resolve(response(previousProcurement))
  await settle()

  expect(host.textContent).toContain(current.order_no)
  expect(host.textContent).toContain('CURRENT-PROCUREMENT')
  expect(host.textContent).not.toContain('PREVIOUS-PROCUREMENT')
})

it.each([
  { action: 'wallet refund on a different order', manual: false, currentId: 84 },
  { action: 'manual refund after reopening the same order', manual: true, currentId: 42 },
])('ignores late dialog updates from a $action while still refreshing the list', async ({ manual, currentId }) => {
  const previous = orderFixture(42)
  const current = orderFixture(currentId)
  const previousRefund = deferred<void>()
  const currentRefund = deferred<void>()
  const submitRefund = manual ? api.manualRefundDirectOrder : api.refundDirectOrderToWallet
  submitRefund.mockReturnValueOnce(previousRefund.promise).mockReturnValueOnce(currentRefund.promise)
  api.getOrder.mockResolvedValueOnce(response(previous)).mockResolvedValue(response(current))
  const { context, onRefresh } = mountDialog()

  const enterAndSubmit = async (note: string) => {
    if (manual) {
      findButton('admin.orders.refundTabManual')!.click()
      await nextTick()
    }
    const placeholder = manual ? 'manualRefundReasonPlaceholder' : 'refundRemarkPlaceholder'
    const field = host.querySelector<HTMLInputElement>(`input[placeholder="admin.orders.${placeholder}"]`)!
    field.value = note
    field.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    field.form!.dispatchEvent(new Event('submit', { cancelable: true }))
    await settle()
    return field
  }

  context.order = previous
  context.open = true
  await vi.waitFor(() => expect(host.textContent).toContain(previous.order_no))
  await enterAndSubmit('previous refund')
  expect(submitRefund).toHaveBeenNthCalledWith(1, previous.id, expect.objectContaining({ remark: 'previous refund' }))

  context.open = false
  await nextTick()
  context.order = current
  context.open = true
  await vi.waitFor(() => expect(host.textContent).toContain(current.order_no))
  const currentField = await enterAndSubmit('current refund')
  expect(submitRefund).toHaveBeenNthCalledWith(2, current.id, expect.objectContaining({ remark: 'current refund' }))

  previousRefund.resolve()
  await settle()
  expect(onRefresh).toHaveBeenCalledTimes(1)
  expect(api.getOrder.mock.calls).toEqual([[previous.id], [current.id]])
  expect(currentField.value).toBe('current refund')
  expect(currentField.disabled).toBe(true)
  expect(host.textContent).not.toContain(manual ? 'admin.orders.manualRefundSuccess' : 'admin.orders.refundSuccess')

  currentRefund.resolve()
  await vi.waitFor(() => expect(onRefresh).toHaveBeenCalledTimes(2))
  expect(api.getOrder.mock.calls).toEqual([[previous.id], [current.id], [current.id]])
})

it('shows the customer delivery page link only when permitted for GET:/admin/order-delivery/:order_no', async () => {
  const order = orderFixture(77)
  api.getOrder.mockResolvedValue(response(order))
  hasPermission.mockImplementation((permission: string) => permission === 'GET:/admin/order-delivery/:order_no')
  const { context } = mountDialog()

  context.order = order
  context.open = true
  await vi.waitFor(() => expect(host.textContent).toContain(order.order_no))
  const link = host.querySelector<HTMLAnchorElement>(`a[href="/orders/${order.order_no}?admin_assist=1"]`)
  expect(link).not.toBeNull()
  expect(link?.textContent?.trim()).toBe('admin.orders.openDeliveryPage')

  context.open = false
  await nextTick()
  hasPermission.mockReturnValue(false)
  context.open = true
  await vi.waitFor(() => expect(host.textContent).toContain(order.order_no))
  expect(host.querySelector(`a[href="/orders/${order.order_no}?admin_assist=1"]`)).toBeNull()
})

it.each([
  { label: 'no attempt submitted', hasAttempt: false, manual: false },
  { label: 'no attempt submitted (manual)', hasAttempt: false, manual: true },
  { label: 'inactive rejected attempt back in waiting_session', hasAttempt: true, manual: false },
])('allows standard refund for direct waiting_session order with $label', async ({ hasAttempt, manual }) => {
  const order = orderFixture(91, 'paid', 'waiting_session', false)
  if (!hasAttempt) delete order.direct_recharge!.attempt
  const submitRefund = manual ? api.manualRefundOrder : api.refundOrderToWallet
  submitRefund.mockResolvedValueOnce({ data: { data: {} } })
  api.getOrder.mockResolvedValueOnce(response(order)).mockResolvedValueOnce(response(orderFixture(91, 'refunded', 'waiting_session', false)))
  const { context, onRefresh } = mountDialog()
  context.order = order
  context.open = true

  await vi.waitFor(() => expect(host.textContent).toContain(order.order_no))
  expect(findButton('admin.orders.directReview.complete')).toBeUndefined()
  expect(findButton('admin.orders.directReview.release')).toBeUndefined()
  expect(findButton('admin.orders.directReview.reconcile')).toBeUndefined()
  expect(findButton('admin.orders.refundSubmit')).toBeDefined()
  expect(findButton('admin.orders.refundTabManual')).toBeDefined()

  if (manual) {
    findButton('admin.orders.refundTabManual')!.click()
    await nextTick()
  }
  const placeholder = manual ? 'manualRefundReasonPlaceholder' : 'refundRemarkPlaceholder'
  const field = host.querySelector<HTMLInputElement>(`input[placeholder="admin.orders.${placeholder}"]`)!
  field.value = 'unsubmitted refund'
  field.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  field.form!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(submitRefund).toHaveBeenCalledOnce())

  expect(submitRefund).toHaveBeenCalledWith(order.id, expect.objectContaining({
    amount: '10.00',
    remark: 'unsubmitted refund',
  }))
  expect(api.refundDirectOrderToWallet).not.toHaveBeenCalled()
  expect(api.manualRefundDirectOrder).not.toHaveBeenCalled()
  await vi.waitFor(() => expect(onRefresh).toHaveBeenCalledOnce())
})

it('presents the reissue payment separately without showing the original zero surcharge', async () => {
  const order: AdminOrder = {
    ...orderFixture(104, 'completed'),
    direct_recharge: undefined,
    invoice_requested: true,
    invoice_status: 'pending',
    invoice_fee_amount: '0.00',
    invoice_reissue_no: 'IR-TEST-104',
    invoice_reissue_fee_amount: '0.60',
    invoice_reissue_fee_rate_percent: '6.00',
    invoice_info: { title: 'Acme', email: 'finance@example.test' },
  }
  api.getOrder.mockResolvedValueOnce(response(order))
  const { context } = mountDialog()
  context.order = order
  context.open = true
  await vi.waitFor(() => expect(host.textContent).toContain('IR-TEST-104'))
  expect(host.textContent).toContain('0.60 USD (6.00%)')
  expect(host.textContent).toContain('admin.orders.invoice.reissue')
  expect(host.textContent).not.toContain('admin.orders.invoice.surcharge')
  expect(host.querySelector('[data-testid="invoice-upload-btn"]')).not.toBeNull()
})

it.each([false, true])('shows the recorded premium and tax separately for an invoiced order (reissue=%s)', async reissue => {
  const order: AdminOrder = {
    ...orderFixture(105, 'paid'),
    direct_recharge: undefined,
    invoice_requested: true,
    invoice_status: 'pending',
    invoice_fee_rate_percent: reissue ? '0.00' : '6.00',
    invoice_fee_amount: reissue ? '0.00' : '17.03',
    invoice_reissue_no: reissue ? 'IR-TEST-105' : '',
    invoice_reissue_fee_amount: reissue ? '17.03' : '0.00',
    invoice_reissue_fee_rate_percent: reissue ? '6.00' : '0.00',
    invoice_info: { premium_rate_percent: '10.00', premium_amount: '10.00', tax_amount: '7.03' },
  }
  api.getOrder.mockResolvedValueOnce(response(order))
  const { context } = mountDialog()
  context.order = order
  context.open = true
  await vi.waitFor(() => expect(host.textContent).toContain('17.03 USD'))
  expect(host.textContent).toContain('admin.orders.invoice.premium (10.00%)10.00 USD')
  expect(host.textContent).toContain('admin.orders.invoice.tax (6.00%)7.03 USD')
  expect(host.textContent).not.toContain('17.03 USD (6.00%)')
})

it('uploads invoice file, updates order state, shows email failure warning, and supports resend', async () => {
  const baseOrder: AdminOrder = {
    ...orderFixture(105, 'paid', 'waiting_session', false),
    direct_recharge: undefined,
    invoice_requested: true,
    invoice_fee_rate_percent: '10.00',
    invoice_fee_amount: '1.00',
    invoice_status: 'pending',
    invoice_info: {
      title: 'Acme Inc.',
      tax_no: '91110105MA0012345X',
      email: 'finance@acme.test',
    },
  }
  const uploadedOrder: AdminOrder = {
    ...baseOrder,
    invoice_status: 'issued',
    invoice_info: {
      ...baseOrder.invoice_info,
      file_name: 'invoice-105.pdf',
      file_storage_key: '2026/12/order-105-abc.pdf',
      file_uploaded_at: '2026-12-11T10:00:00Z',
    },
  }
  const sentOrder: AdminOrder = {
    ...uploadedOrder,
    invoice_info: {
      ...uploadedOrder.invoice_info,
      email_sent_at: '2026-12-11T10:05:00Z',
      email_sent_to: 'finance@acme.test',
    },
  }

  api.getOrder.mockResolvedValueOnce(response(baseOrder))
  api.uploadOrderInvoiceFile.mockResolvedValueOnce(response({
    order: uploadedOrder,
    email_sent: false,
    email_error: 'SMTP email service is disabled',
  }))
  api.resendOrderInvoiceEmail.mockResolvedValueOnce(response({
    order: sentOrder,
    email_sent: true,
  }))

  const { context, onRefresh } = mountDialog()
  context.order = baseOrder
  context.open = true

  await vi.waitFor(() => expect(host.querySelector('[data-testid="invoice-upload-btn"]')).not.toBeNull())
  expect(host.querySelector('[data-testid="invoice-download-btn"]')).toBeNull()
  expect(host.querySelector('[data-testid="invoice-resend-btn"]')).toBeNull()

  const fileInput = host.querySelector<HTMLInputElement>('[data-testid="invoice-file-input"]')!
  const file = new File([new Uint8Array([0x25, 0x50, 0x44, 0x46, 0x2d])], 'invoice-105.pdf', { type: 'application/pdf' })
  Object.defineProperty(fileInput, 'files', { configurable: true, value: [file] })
  fileInput.dispatchEvent(new Event('change'))

  await vi.waitFor(() => expect(api.uploadOrderInvoiceFile).toHaveBeenCalledOnce())
  const [calledOrderId, formData] = api.uploadOrderInvoiceFile.mock.calls[0]!
  expect(calledOrderId).toBe(105)
  expect(formData).toBeInstanceOf(FormData)
  expect((formData as FormData).get('auto_mark_issued')).toBe('true')
  expect((formData as FormData).get('send_email')).toBe('true')

  await vi.waitFor(() => expect(host.textContent).toContain('invoice-105.pdf'))
  expect(host.querySelector('[data-testid="invoice-download-btn"]')).not.toBeNull()
  expect(host.querySelector('[data-testid="invoice-resend-btn"]')).not.toBeNull()
  expect(host.textContent).toContain('admin.orders.invoice.uploadSavedEmailFailed')

  host.querySelector<HTMLButtonElement>('[data-testid="invoice-resend-btn"]')!.click()
  await vi.waitFor(() => expect(api.resendOrderInvoiceEmail).toHaveBeenCalledWith(105))
  await vi.waitFor(() => expect(host.textContent).toContain('finance@acme.test'))
  expect(onRefresh).toHaveBeenCalledTimes(2)
})

it('allows admin to manually edit invoice info inline and updates order display', async () => {
  const baseOrder: AdminOrder = {
    ...orderFixture(106, 'paid', 'waiting_session', false),
    direct_recharge: undefined,
    invoice_requested: true,
    invoice_fee_rate_percent: '10.00',
    invoice_fee_amount: '1.00',
    invoice_status: 'pending',
    invoice_info: {
      title: 'Old Title',
      tax_no: 'OLD123',
      email: 'old@acme.test',
      remark: 'old note',
    },
  }
  const updatedOrder: AdminOrder = {
    ...baseOrder,
    invoice_info: {
      invoice_type: 'special',
      title: 'New Corp Ltd',
      tax_no: '91310115MA1K88888X',
      email: 'billing@newcorp.test',
      remark: 'fixed title',
    },
  }

  api.getOrder.mockResolvedValueOnce(response(baseOrder))
  api.searchInvoiceTitles.mockResolvedValue({
    data: {
      data: [
        { title: 'New Corp Ltd', tax_no: '91310115MA1K88888X', source: 'external' },
      ],
    },
  })
  api.updateOrderInvoiceInfo.mockResolvedValueOnce(response(updatedOrder))

  const { context, onRefresh } = mountDialog()
  context.order = baseOrder
  context.open = true

  await vi.waitFor(() => expect(host.querySelector('[data-testid="invoice-edit-info-btn"]')).not.toBeNull())
  host.querySelector<HTMLButtonElement>('[data-testid="invoice-edit-info-btn"]')!.click()
  await nextTick()

  // Normal invoice also requires a non-empty tax_no.
  const taxNoInput = host.querySelector<HTMLInputElement>('[data-testid="invoice-info-taxno-input"]')!
  taxNoInput.value = ''
  taxNoInput.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  host.querySelector<HTMLFormElement>('[data-testid="invoice-info-form"]')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await nextTick()
  expect(api.updateOrderInvoiceInfo).not.toHaveBeenCalled()

  host.querySelector<HTMLButtonElement>('[data-testid="invoice-info-type-special"]')!.click()
  await nextTick()

  const titleInput = host.querySelector<HTMLInputElement>('[data-testid="invoice-info-title-input"]')!
  const emailInput = host.querySelector<HTMLInputElement>('[data-testid="invoice-info-email-input"]')!
  const remarkInput = host.querySelector<HTMLInputElement>('[data-testid="invoice-info-remark-input"]')!

  titleInput.dispatchEvent(new Event('focus'))
  await vi.waitFor(() => expect(host.querySelector('[data-testid="invoice-title-suggestions"]')).not.toBeNull())
  const suggestionBtn = host.querySelector<HTMLButtonElement>('[data-testid="invoice-title-suggestions"] button')!
  expect(suggestionBtn.textContent).toContain('New Corp Ltd')
  expect(suggestionBtn.textContent).toContain('91310115MA1K88888X')
  suggestionBtn.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
  await nextTick()

  emailInput.value = 'billing@newcorp.test'
  emailInput.dispatchEvent(new Event('input', { bubbles: true }))
  remarkInput.value = 'fixed title'
  remarkInput.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()

  host.querySelector<HTMLFormElement>('[data-testid="invoice-info-form"]')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(api.updateOrderInvoiceInfo).toHaveBeenCalledWith(106, {
    invoice_type: 'special',
    title: 'New Corp Ltd',
    tax_no: '91310115MA1K88888X',
    email: 'billing@newcorp.test',
    remark: 'fixed title',
  }))

  await vi.waitFor(() => expect(host.textContent).toContain('New Corp Ltd'))
  expect(host.textContent).toContain('billing@newcorp.test')
  expect(host.querySelector('[data-testid="invoice-info-form"]')).toBeNull()
  expect(onRefresh).toHaveBeenCalledOnce()
})

const quefaOrderFixture = (id: number, status = 'paid'): AdminOrder => {
  const timestamp = '2026-12-24T08:00:00Z'
  return {
    id,
    order_no: `QF-${id}`,
    user_id: 2,
    status,
    currency: 'CNY',
    original_amount: 660,
    discount_amount: 0,
    promotion_discount_amount: 0,
    total_amount: 660,
    wallet_paid_amount: 0,
    online_paid_amount: 660,
    refunded_amount: 0,
    created_at: timestamp,
    paid_at: timestamp,
    refund_window_expired: false,
    updated_at: timestamp,
    items: [
      {
        id: 1,
        order_id: id,
        product_id: 10,
        sku_id: 11,
        title: { 'zh-CN': 'ChatGPT Pro' },
        quantity: 1,
        unit_price: 660,
        original_unit_price: 660,
        cost_price: 600,
        total_price: 660,
        original_total_price: 660,
        fulfillment_type: 'quefa_hosted',
        created_at: timestamp,
      },
    ],
  }
}

const reportedRefund = { collection_mode: 'platform_collect', stage: 'refunding', upstream_status: 'refunded', poll_stopped: true }
const quefaInput = () => host.querySelector<HTMLInputElement>('#quefa-refund-id')
const enterQuefaReceipt = async (id: string) => {
  const input = quefaInput()!
  input.value = id
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
}

it('checks an existing Quefa refund receipt without submitting a new refund, then refreshes the order and list', async () => {
  const order = quefaOrderFixture(301)
  const verified = { ...reportedRefund, stage: 'refunded', refund_ref: 'rf_1-Test_A' }
  api.getOrder.mockResolvedValueOnce(response(order)).mockResolvedValueOnce(response({ ...order, status: 'refunded', refunded_amount: 660 }))
  api.getOrderQuefaStatus.mockResolvedValueOnce(response(reportedRefund)).mockResolvedValueOnce(response(verified))
  api.syncOrderQuefaStatus.mockResolvedValueOnce(response(verified))
  const { context, onRefresh } = mountDialog()
  context.order = order
  context.open = true
  await vi.waitFor(() => expect(quefaInput()).not.toBeNull())
  expect(host.textContent).toContain('quefa.refundAwaitingVerification')
  expect(host.textContent).not.toContain('admin.orders.refundCardTitle')
  for (const receipt of ['rf_', 'other', 'rf_abc/123', 'rf_' + 'x'.repeat(126)]) {
    await enterQuefaReceipt(receipt)
    expect(findButton('quefa.syncOrderAction')?.disabled).toBe(true)
    expect(host.textContent).toContain('quefa.invalidRefundId')
    quefaInput()!.form!.dispatchEvent(new Event('submit', { cancelable: true }))
  }
  expect(api.syncOrderQuefaStatus).not.toHaveBeenCalled()
  await enterQuefaReceipt('  rf_1-Test_A  ')
  findButton('quefa.syncOrderAction')!.click()
  await vi.waitFor(() => expect(host.textContent).toContain('quefa.orderStages.refunded'))
  expect(api.syncOrderQuefaStatus.mock.calls).toEqual([[order.id, { refund_id: verified.refund_ref }]])
  expect(api.getOrder.mock.calls).toEqual([[order.id], [order.id]])
  expect(onRefresh).toHaveBeenCalledOnce()
  expect(quefaInput()).toBeNull()
  expect(api.refundOrderToWallet).not.toHaveBeenCalled()
  expect(api.manualRefundOrder).not.toHaveBeenCalled()
})

it('clears receipt input and ignores stale Quefa responses when changing orders', async () => {
  const pending = deferred<ReturnType<typeof response>>()
  api.getOrder.mockImplementation((id: number) => response(quefaOrderFixture(id)))
  api.getOrderQuefaStatus.mockResolvedValue(response(reportedRefund))
  api.syncOrderQuefaStatus.mockReturnValueOnce(pending.promise).mockRejectedValueOnce(new Error('Lookup failed'))
  const { context } = mountDialog()
  context.order = quefaOrderFixture(302)
  context.open = true
  await vi.waitFor(() => expect(quefaInput()).not.toBeNull())
  await enterQuefaReceipt('rf_first')
  findButton('quefa.syncOrderAction')!.click()
  await nextTick()
  expect(quefaInput()?.disabled).toBe(true)
  context.order = quefaOrderFixture(303)
  await vi.waitFor(() => expect(host.textContent).toContain('QF-303'))
  expect(quefaInput()?.value).toBe('')
  expect(quefaInput()?.disabled).toBe(false)
  pending.resolve(response({ ...reportedRefund, stage: 'refunded' }))
  await settle()
  expect(host.textContent).toContain('quefa.refundAwaitingVerification')
  expect(api.getOrder.mock.calls).toEqual([[302], [303]])
  findButton('quefa.syncOrderAction')!.click()
  await vi.waitFor(() => expect(host.textContent).toContain('Lookup failed'))
  expect(api.syncOrderQuefaStatus.mock.calls).toEqual([[302, { refund_id: 'rf_first' }], [303]])
  expect(quefaInput()?.disabled).toBe(false)
})

it.each([
  { status: reportedRefund, allowed: false },
  { status: { ...reportedRefund, collection_mode: 'agent_collect' }, allowed: true },
  { status: { ...reportedRefund, upstream_status: 'partially_refunded' }, allowed: true },
])('only accepts receipt IDs for reported platform refunds with sync permission ($status.collection_mode, $status.upstream_status, $allowed)', async ({ status, allowed }) => {
  const order = quefaOrderFixture(304)
  hasPermission.mockImplementation((key: string) => allowed || key !== 'POST:/admin/orders/:id/quefa/sync')
  api.getOrder.mockResolvedValue(response(order))
  api.getOrderQuefaStatus.mockResolvedValue(response(status))
  const { context } = mountDialog()
  context.order = order
  context.open = true
  await vi.waitFor(() => expect(host.textContent).toContain('quefa.orderCardTitle'))
  expect(quefaInput()).toBeNull()
  expect(Boolean(findButton('quefa.syncOrderAction'))).toBe(allowed)
  expect(host.textContent?.includes('quefa.refundAwaitingVerification')).toBe(status === reportedRefund)
})

it('renders Quefa upgrade price adjustment and upstream charge fields and allows syncing succeeded orders', async () => {
  const quefaOrder = quefaOrderFixture(208, 'completed')
  const timestamp = quefaOrder.updated_at
  const initialQuefaStatus = {
    order_id: 208,
    parent_order_id: 208,
    product_code: 'chatgpt_pro_5x_us_1m',
    collection_mode: 'agent_collect',
    delivery_mode: 'in_page_direct',
    cost_floor_amount: '600.00',
    sale_amount: '660.00',
    settlement_currency: 'CNY',
    merchant_order_no: 'QF-208',
    upstream_order_id: 'ord_qf_208',
    latest_redemption_id: 'red_qf_208',
    attempt_no: 1,
    progress_version: 2,
    stage: 'succeeded',
    retry_allowed: false,
    price_adjustment_amount: '42.50',
    price_adjustment_synced_at: '2026-12-24T08:05:00Z',
    upstream_refund_type: 'price_adjustment',
    upstream_refund_amount: '42.50',
    charge_amount_minor: 8000,
    charge_currency: 'USD',
    card_last_four: '4242',
    poll_stopped: true,
    updated_at: timestamp,
    completed_at: timestamp,
  }
  const syncedQuefaStatus = {
    ...initialQuefaStatus,
    price_adjustment_amount: '48.00',
    charge_amount_minor: 18500,
    charge_currency: 'CLP',
  }

  api.getOrder.mockResolvedValue(response(quefaOrder))
  api.getOrderQuefaStatus.mockResolvedValueOnce(response(initialQuefaStatus)).mockResolvedValueOnce(response(syncedQuefaStatus))
  api.syncOrderQuefaStatus.mockResolvedValueOnce(response(syncedQuefaStatus))

  const { context } = mountDialog()
  context.order = quefaOrder
  context.open = true

  await vi.waitFor(() => expect(host.querySelector('[data-testid="quefa-price-adjustment"]')).not.toBeNull())
  expect(host.querySelector('[data-testid="quefa-price-adjustment"]')?.textContent).toContain('42.50 CNY')
  expect(host.querySelector('[data-testid="quefa-upstream-charge"]')?.textContent).toContain('80.00 USD')
  expect(host.querySelector('[data-testid="quefa-card-last-four"]')?.textContent).toContain('**** 4242')
  expect(host.querySelector('[data-testid="quefa-upstream-refund"]')?.textContent).toContain('quefa.orderFields.refundTypes.price_adjustment')
  expect(host.querySelector('[data-testid="quefa-upstream-refund"]')?.textContent).toContain('42.50 CNY')

  const syncButton = findButton('quefa.syncOrderAction')
  expect(syncButton).toBeTruthy()
  expect(syncButton!.disabled).toBe(false)
  syncButton!.click()

  await vi.waitFor(() => expect(api.syncOrderQuefaStatus).toHaveBeenCalledWith(208))
  await vi.waitFor(() => expect(host.querySelector('[data-testid="quefa-price-adjustment"]')?.textContent).toContain('48.00 CNY'))
  expect(host.querySelector('[data-testid="quefa-upstream-charge"]')?.textContent).toContain('18500 CLP')
})

it.each(['leader', 'member'] as const)('displays group-buy %s role badge in order detail', async (role) => {
  const order: AdminOrder = { ...orderFixture(301), group_buy_role: role }
  api.getOrder.mockResolvedValue(response(order))
  const { context } = mountDialog()
  context.order = order
  context.open = true

  await vi.waitFor(() => expect(host.querySelector(`[data-group-buy-role="${role}"]`)).not.toBeNull())
  expect(host.querySelector(`[data-group-buy-role="${role}"]`)?.textContent).toContain(`admin.orders.groupBuyRole.${role}`)
})
