<script setup lang="ts">
import { deliveryPreviewStages } from '../../../../shared/deliveryUI'
import { resolveDeliveryPanel } from './registry'
import type { RechargePanelStatus } from '../../composables/useOrderRechargePanel'

const { params } = defineProps<{ params: URLSearchParams }>()
const panel = resolveDeliveryPanel(params.get('delivery_ui_preview'))
const mode = params.get('mode') === 'hosted' ? 'hosted' : 'direct'
const stage = deliveryPreviewStages.find(value => value === params.get('stage')) ?? 'waiting_submit'
const updated = new Date().toISOString()
const status: RechargePanelStatus = {
  stage,
  updated_at: updated,
  can_submit_redemption: stage === 'waiting_submit',
  can_open_fulfillment: false,
  progress_stage: stage === 'recharging' ? 'processing' : undefined,
  completed_at: mode === 'hosted' && stage === 'succeeded' ? updated : undefined,
}
</script>

<template>
  <fieldset inert disabled class="min-w-0 bg-secondary/40 p-3">
    <component :is="panel" :mode="mode" order-no="" hide-order-no tier="Plus"
      :status="status" :unavailable="false" :chatgpt-billing="params.get('billing') === '1'"
      :format-date="value => new Date(value).toLocaleString()" :submit="async () => {}" />
  </fieldset>
</template>
