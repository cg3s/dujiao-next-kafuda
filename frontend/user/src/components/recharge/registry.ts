import { defineAsyncComponent, type Component } from 'vue'
import { resolveGPTDeliveryModule, type GPTDeliveryModule } from '../../../../shared/deliveryUI'

const panels = {
  gpt_standard: defineAsyncComponent(() => import('../HostedRechargePanel.vue')),
} satisfies Record<GPTDeliveryModule, Component>

export function resolveDeliveryPanel(module: unknown) {
  return panels[resolveGPTDeliveryModule(module)]
}
