// Public IDs only. The storefront owns the corresponding Vue components.
export const gptDeliveryModules = [
  { id: 'gpt_standard', label: 'admin.products.form.deliveryUIStandard' },
] as const

export type GPTDeliveryModule = typeof gptDeliveryModules[number]['id']
export const defaultGPTDeliveryModule: GPTDeliveryModule = 'gpt_standard'

export function resolveGPTDeliveryModule(value: unknown): GPTDeliveryModule {
  return gptDeliveryModules.find(module => module.id === value)?.id ?? defaultGPTDeliveryModule
}

export const deliveryPreviewStages = ['waiting_submit', 'recharging', 'succeeded'] as const
