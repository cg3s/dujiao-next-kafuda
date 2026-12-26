import { computed, ref, type Ref } from 'vue'
import { adminAssistOrderAPI, guestOrderAPI, userOrderAPI } from '../api'
import { resolveDeliveryPanel } from '../components/recharge/registry'
import type { GuestOrderAuth } from '../utils/guestOrderAuth'
import { directStatusOrderNo, type DirectOrderStage, type DirectOrderStatus } from '../utils/directOrderStatus'
import { hostedRechargeStatusOrderNo, type HostedRechargeStage, type HostedRechargeStatus } from '../utils/hostedRechargeStatus'
import type { OrderDisplayData } from '../utils/orderPresentation'

const directStages: Record<DirectOrderStage, HostedRechargeStage> = {
  waiting_session: 'waiting_submit',
  checking: 'recharging',
  submitting: 'recharging',
  processing: 'recharging',
  manual_review: 'manual_review',
  completed: 'succeeded',
  refunded: 'refunded',
}

export type RechargePanelStatus = HostedRechargeStatus & { renewal_cancelled?: boolean }
export type OrderPriceAdjustment = { amount: string; currency: string }

// Only translate for display. The pollers still see their own stages and terminal states.
function directPanelStatus(status: DirectOrderStatus | null): RechargePanelStatus | null {
  if (!status) return null
  const stage = directStages[status.stage]
  return {
    stage,
    progress_stage: stage === 'recharging' ? status.stage : undefined,
    updated_at: status.updated_at,
    renewal_cancelled: status.renewal_cancelled,
    can_submit_redemption: status.stage === 'waiting_session',
    can_open_fulfillment: false,
  }
}

type RechargeAccess = { adminAssist: Ref<boolean> } | { guestAuth: Ref<GuestOrderAuth> }

export function useOrderRechargePanel(order: Readonly<Ref<OrderDisplayData | null>>, access: RechargeAccess) {
  const directOrderNo = computed(() => directStatusOrderNo(order.value))
  const directStatus = ref<DirectOrderStatus | null>(null)
  const directStatusRefresh = ref(0)
  const directStatusUnavailable = ref(false)
  const hostedRechargeOrderNo = computed(() => hostedRechargeStatusOrderNo(order.value))
  const hostedRechargeStatus = ref<HostedRechargeStatus | null>(null)
  const hostedRechargeRefresh = ref(0)
  const hostedRechargeUnavailable = ref(false)

  const deliveryPanel = computed(() => {
    const child = order.value?.children?.[0]
    const item = child?.items?.[0] ?? order.value?.items?.[0]
    return resolveDeliveryPanel(item?.sku_snapshot?.delivery_ui_module)
  })

  const rechargePanel = computed(() => {
    if (!order.value || ['refund_pending', 'refunded'].includes(order.value.status)) return null
    const { order_no: orderNo } = order.value
    const isAdminPreview = 'adminAssist' in access && access.adminAssist.value
    const api = isAdminPreview ? adminAssistOrderAPI : userOrderAPI
    if (directOrderNo.value) {
      return {
        mode: 'direct' as const,
        orderNo,
        readOnly: isAdminPreview,
        status: directPanelStatus(directStatus.value),
        unavailable: directStatusUnavailable.value,
        submit: (session: string) => {
          if (isAdminPreview) return Promise.resolve()
          return 'guestAuth' in access
            ? guestOrderAPI.authorizeDirect(orderNo, session, access.guestAuth.value)
            : api.authorizeDirect(orderNo, session)
        },
        onRefresh: () => { directStatusRefresh.value++ },
      }
    }
    if (!hostedRechargeOrderNo.value) return null
    return {
      mode: 'hosted' as const,
      orderNo,
      readOnly: isAdminPreview,
      status: hostedRechargeStatus.value,
      unavailable: hostedRechargeUnavailable.value,
      submit: (session: string) => {
        if (isAdminPreview) return Promise.resolve()
        const payload = { credential_mode: 'session', session, customer_confirmed_email: true }
        return 'guestAuth' in access
          ? guestOrderAPI.submitHostedRecharge(orderNo, payload, access.guestAuth.value)
          : api.submitHostedRecharge(orderNo, payload)
      },
      onRefresh: () => { hostedRechargeRefresh.value++ },
    }
  })

  // A synced upgrade adjustment does not change the original payment or the store's refund total.
  const priceAdjustment = computed<OrderPriceAdjustment | null>(() => {
    const panel = rechargePanel.value
    if (panel?.mode !== 'hosted' || panel.status?.stage !== 'succeeded') return null
    const { price_adjustment_amount: amount, price_adjustment_currency: currency } = panel.status
    return amount && currency ? { amount, currency } : null
  })

  return {
    rechargePanel, deliveryPanel, priceAdjustment,
    directOrderNo, directStatus, directStatusRefresh, directStatusUnavailable,
    hostedRechargeOrderNo, hostedRechargeStatus, hostedRechargeRefresh, hostedRechargeUnavailable,
  }
}
