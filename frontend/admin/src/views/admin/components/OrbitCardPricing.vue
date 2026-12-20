<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Calculator, LockKeyhole, Save } from 'lucide-vue-next'
import type { OrbitPricing, Product } from '@/api/orbitcard'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'

const props = defineProps<{
  settings: OrbitPricing
  products: Product[]
  editable: boolean
  busy: boolean
}>()
const emit = defineEmits<{ save: [settings: OrbitPricing] }>()
const { t } = useI18n()
const draft = reactive<OrbitPricing>({ ...props.settings })
const disabled = computed(() => props.busy || !props.editable)
const fields = [
  { key: 'service_fee_usdt', label: 'orbitcard.serviceFee', unit: 'USDT' },
  { key: 'open_card_fee', label: 'orbitcard.openCardFee', unit: 'USD' },
  { key: 'recharge_fee_percent', label: 'kafuda.config.catalog.fundingFeeRate', unit: '%' },
  { key: 'payment_fee_percent', label: 'kafuda.config.catalog.paymentFeeRate', unit: '%' },
] as const
const normalized = computed<OrbitPricing>(() => ({
  version: draft.version,
  sales_enabled: draft.sales_enabled,
  card_product_code: draft.card_product_code,
  accounts_per_card: draft.accounts_per_card,
  service_fee_usdt: draft.service_fee_usdt.trim(),
  open_card_fee: draft.open_card_fee.trim(),
  recharge_fee_percent: draft.recharge_fee_percent.trim(),
  payment_fee_percent: draft.payment_fee_percent.trim(),
}))
const changed = computed(() => (Object.keys(normalized.value) as (keyof OrbitPricing)[])
  .some(key => normalized.value[key] !== props.settings[key]))
// A scheduled snapshot refresh must not discard unfinished edits.
watch(() => props.settings.version, () => Object.assign(draft, props.settings))

const fees = computed(() => fields.map(field => {
  const text = normalized.value[field.key]
  const optional = field.key !== 'payment_fee_percent'
  const percent = field.unit === '%'
  const valid = (optional && !text) || (percent
    ? /^(0|[1-9]\d{0,2})(\.\d{1,2})?$/.test(text) && Number(text) <= 100
    : /^(0|[1-9]\d{0,5})(\.\d{1,6})?$/.test(text) && Number(text) <= 100000)
  return { ...field, optional, valid, error: percent ? 'kafuda.config.catalog.invalidFeeRate' : 'orbitcard.invalidFeeAmount' }
}))
const unknownCard = computed(() => draft.card_product_code && !props.products.some(card => card.product_code === draft.card_product_code))
const canSave = computed(() => !disabled.value && changed.value && fees.value.every(row => row.valid) &&
  [1, 2, 3].includes(draft.accounts_per_card))
function submit() {
  if (canSave.value) emit('save', { ...normalized.value })
}
</script>

<template>
  <form class="@container space-y-4 rounded-xl border bg-card p-4 sm:p-5" data-orbit-pricing @submit.prevent="submit">
    <header class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="flex items-center gap-2 text-base font-semibold">
        <Calculator class="size-4" aria-hidden="true" />{{ t('orbitcard.directPricing') }}
      </h2>
      <Button v-if="editable" data-save-pricing variant="outline" type="submit" size="sm" :disabled="!canSave">
        <Save />{{ t('orbitcard.savePricing') }}
      </Button>
    </header>

    <div class="flex items-center justify-between gap-4 rounded-lg border bg-muted/25 p-3">
      <div class="space-y-1">
        <div class="flex flex-wrap items-center gap-2">
          <label for="oc-sales" class="text-sm font-medium">{{ t('orbitcard.salesEnabled') }}</label>
          <Badge variant="secondary"><LockKeyhole class="size-3" />{{ t('orbitcard.draft') }}</Badge>
        </div>
        <p class="text-xs leading-relaxed text-muted-foreground">{{ t('orbitcard.salesHint') }}</p>
      </div>
      <Switch id="oc-sales" v-model="draft.sales_enabled" :disabled="disabled" :aria-label="t('orbitcard.salesEnabled')" />
    </div>

    <fieldset class="grid gap-4 text-xs @min-[25rem]:grid-cols-2 @min-[55rem]:grid-cols-4" :disabled="disabled">
      <div class="min-w-0 space-y-1.5 @min-[55rem]:col-span-2">
        <label for="oc-card-code" class="block font-medium">{{ t('orbitcard.pricingCard') }}</label>
        <select id="oc-card-code" v-model="draft.card_product_code" class="h-9 w-full rounded-md border border-input bg-card px-2 disabled:opacity-60">
          <option value="">{{ t('orbitcard.noCard') }}</option>
          <option v-if="unknownCard" :value="draft.card_product_code">{{ draft.card_product_code }} · {{ t('orbitcard.unready') }}</option>
          <option v-for="card in products" :key="card.product_code" :value="card.product_code">
            {{ [card.product_code, card.network, card.issuing_area].filter(Boolean).join(' · ') }}
          </option>
        </select>
      </div>
      <div class="min-w-0 space-y-1.5 @min-[55rem]:col-span-2">
        <label for="oc-shares" class="block font-medium">{{ t('orbitcard.accountsPerCard') }}</label>
        <select id="oc-shares" v-model="draft.accounts_per_card" class="h-9 w-full rounded-md border border-input bg-card px-2 disabled:opacity-60">
          <option v-for="count in 3" :key="count" :value="count">{{ count }}</option>
        </select>
      </div>
      <div v-for="field in fees" :key="field.key" class="min-w-0 space-y-1.5">
        <label :for="'oc-' + field.key" class="block font-medium">{{ t(field.label) }}</label>
        <div class="relative">
          <Input :id="'oc-' + field.key" v-model="draft[field.key]" inputmode="decimal" autocomplete="off"
            class="pr-12 tabular-nums" :placeholder="field.optional ? t('kafuda.config.catalog.followUpstream') : '0'"
            :disabled="disabled" :aria-invalid="!field.valid" :aria-describedby="field.valid ? 'oc-pricing-notes' : 'oc-error-' + field.key" />
          <span class="pointer-events-none absolute right-2 inset-y-0 flex items-center text-muted-foreground">{{ field.unit }}</span>
        </div>
        <p v-if="!field.valid" :id="'oc-error-' + field.key" role="alert" class="text-destructive">{{ t(field.error) }}</p>
      </div>
    </fieldset>
    <div id="oc-pricing-notes" class="space-y-1 text-xs leading-relaxed text-muted-foreground">
      <p>{{ t('orbitcard.feesHint') }}</p>
      <p>{{ t('kafuda.config.catalog.paymentFeeHint') }}</p>
    </div>
  </form>
</template>
