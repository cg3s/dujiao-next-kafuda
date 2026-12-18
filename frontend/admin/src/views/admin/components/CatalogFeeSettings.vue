<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CatalogFeeConfig, CatalogFeePatch } from '@/api/admin'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

const props = defineProps<{
  provider: 'kafuda' | 'avanfinity'
  settings: CatalogFeeConfig
  canEdit: boolean
  busy: boolean
}>()
const emit = defineEmits<{ save: [patch: CatalogFeePatch] }>()
const { t } = useI18n()

const fields = [
  { key: 'service_fee_cents', id: 'catalog-service-fee', label: 'serviceFee', unit: 'USD', clear: 'clear_service_fee' },
  { key: 'open_fee_cents', id: 'catalog-open-fee', label: 'openFee', unit: 'USD', clear: 'clear_open_fee' },
  { key: 'funding_fee_rate_bps', id: 'catalog-funding-fee', label: 'fundingFeeRate', unit: '%', clear: 'clear_funding_fee_rate' },
  { key: 'payment_fee_rate_bps', id: 'catalog-payment-fee', label: 'paymentFeeRate', unit: '%', clear: null },
] as const
type Field = typeof fields[number]
type Key = Field['key']

const available = computed(() => {
  const rate = props.settings.payment_fee_rate_bps
  return rate != null && Number.isInteger(rate) && rate >= 0 && rate <= 10_000
})
const saved = computed(() => ({
  service_fee_cents: props.settings.service_fee_cents ?? null,
  open_fee_cents: props.settings.open_fee_cents ?? null,
  funding_fee_rate_bps: props.settings.funding_fee_rate_bps ?? (props.provider === 'kafuda' ? 100 : null),
  payment_fee_rate_bps: props.settings.payment_fee_rate_bps,
}))
const draft = reactive<Partial<Record<Key, string>>>({})
const format = (value: number | null | undefined) => value == null ? '' : (value / 100).toFixed(2)
const optional = (field: Field) => field.clear && (field.unit === 'USD' || props.provider === 'avanfinity')

// Fixed fees and percentage rates both use hundredths. Parse without floating-point multiplication.
const parse = (field: Field, raw: string) => {
  const text = raw.trim()
  if (!text && optional(field)) return null
  const match = /^(\d{1,7})(?:\.(\d{1,2}))?$/.exec(text)
  if (!match) return undefined
  const value = Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'))
  return value <= (field.unit === 'USD' ? 100_000_000 : 10_000) ? value : undefined
}

// An unrelated configuration refresh must not overwrite a pending fee edit.
watch(saved, (current, previous) => {
  for (const field of fields) {
    const raw = draft[field.key]
    if (raw == null) continue
    const value = parse(field, raw)
    if (value === current[field.key] || value === previous[field.key]) delete draft[field.key]
  }
})
watch(() => [props.provider, props.canEdit], () => {
  for (const field of fields) delete draft[field.key]
})

const rows = computed(() => fields.map(field => {
  const raw = draft[field.key] ?? format(saved.value[field.key])
  return { ...field, raw, value: parse(field, raw), optional: optional(field) }
}))
const patch = computed(() => {
  const changes: CatalogFeePatch = {}
  for (const { key, value, clear } of rows.value) {
    if (value === undefined) return
    if (value === saved.value[key]) continue
    if (value !== null) changes[key] = value
    else if (clear) changes[clear] = true
  }
  return Object.keys(changes).length ? changes : undefined
})
const submitting = ref(false)
const disabled = computed(() => props.busy || submitting.value || !props.canEdit || !available.value)
const save = async () => {
  if (disabled.value || !patch.value) return
  submitting.value = true
  emit('save', patch.value)
  await nextTick()
  submitting.value = false
}
</script>

<template>
  <form v-if="available" class="space-y-3 rounded-lg border bg-muted/30 p-3" @submit.prevent="save">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-medium">{{ t('kafuda.config.catalog.feeSettings') }}</h3>
      <Button v-if="canEdit" type="submit" size="sm" variant="outline" :disabled="disabled || !patch">
        {{ t('kafuda.config.catalog.saveFee') }}
      </Button>
    </div>
    <div class="grid gap-3 @min-[20rem]:grid-cols-2 @min-[46rem]:grid-cols-4">
      <div v-for="field in rows" :key="field.key" class="min-w-0 space-y-1">
        <label :for="field.id" class="block text-xs font-medium">{{ t(`kafuda.config.catalog.${field.label}`) }}</label>
        <div class="relative">
          <Input
            :id="field.id"
            :model-value="field.raw"
            inputmode="decimal"
            class="h-8 bg-card pr-11 tabular-nums"
            :placeholder="field.optional ? t('kafuda.config.catalog.followUpstream') : undefined"
            :aria-invalid="field.value === undefined"
            :aria-describedby="field.value === undefined ? `${field.id}-error` : 'catalog-fee-hint'"
            :disabled="disabled"
            @update:model-value="draft[field.key] = String($event)"
          />
          <span class="pointer-events-none absolute inset-y-0 right-2 flex items-center text-xs text-muted-foreground">{{ field.unit }}</span>
        </div>
        <p v-if="field.value === undefined" :id="`${field.id}-error`" role="alert" class="text-xs text-destructive">
          {{ t(field.unit === 'USD' ? 'kafuda.config.catalog.invalidFixedFee' : 'kafuda.config.catalog.invalidFeeRate') }}
        </p>
      </div>
    </div>
    <div id="catalog-fee-hint" class="space-y-0.5 text-xs leading-relaxed text-muted-foreground">
      <p>{{ t(provider === 'kafuda' ? 'kafuda.config.catalog.kafudaFeeDefaults' : 'kafuda.config.catalog.avanfinityFeeDefaults') }}</p>
      <p>{{ t('kafuda.config.catalog.paymentFeeHint') }}</p>
    </div>
  </form>
  <p v-else-if="!busy" class="text-xs text-amber-600" role="status">{{ t('kafuda.config.catalog.feeRateUnavailable') }}</p>
</template>
