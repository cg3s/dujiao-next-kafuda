<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AdminPaymentChannel } from '@/api/types'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  filterInvoiceReissueChannels,
  resolveSelectedReissueChannels,
  type InvoiceReissueSiteConfig,
} from './invoiceReissue'

const props = withDefaults(defineProps<{
  enabled: boolean
  custom: boolean
  channelIds: number[]
  paymentChannels: AdminPaymentChannel[]
  inheritChannelIds?: number[]
  invoiceConfig?: InvoiceReissueSiteConfig
  siteCurrency?: string
  switchId?: string
  modeName?: string
  channelName?: string
  title?: string
  tip?: string
  paymentTip?: string
}>(), {
  inheritChannelIds: () => [],
  siteCurrency: 'CNY',
  switchId: 'invoice_reissue_enabled',
  modeName: 'invoice-reissue-mode',
  channelName: 'invoice-reissue-channel',
})

const emit = defineEmits<{
  'update:enabled': [value: boolean]
  'update:custom': [value: boolean]
  'update:channelIds': [value: number[]]
}>()

const { t } = useI18n()

const enabledModel = computed({
  get: () => props.enabled,
  set: (value: boolean) => emit('update:enabled', value),
})

const customModel = computed({
  get: () => props.custom,
  set: (value: boolean) => emit('update:custom', value),
})

const channelIdsModel = computed({
  get: () => props.channelIds,
  set: (value: number[]) => emit('update:channelIds', value),
})

const tipId = computed(() => `${props.switchId}_tip`)

const reissueChannels = computed(() => filterInvoiceReissueChannels(props.paymentChannels))

const selectedReissueChannels = computed(() =>
  resolveSelectedReissueChannels(
    props.paymentChannels,
    props.custom,
    props.channelIds,
    props.inheritChannelIds,
  ),
)
</script>

<template>
  <div class="space-y-3 rounded-xl border border-border bg-muted/20 p-4">
    <div class="flex items-start justify-between gap-4">
      <div>
        <Label :for="switchId">{{ title || t('admin.products.form.invoiceReissueEnabled') }}</Label>
        <p :id="tipId" class="mt-1 text-xs leading-relaxed text-muted-foreground">
          {{ tip || t('admin.products.form.invoiceReissueTip') }}
        </p>
      </div>
      <Switch :id="switchId" v-model="enabledModel" :aria-describedby="tipId" class="mt-0.5 shrink-0" />
    </div>
    <fieldset v-if="enabledModel" class="space-y-2 text-xs">
      <legend class="font-medium">{{ t('admin.products.form.invoiceReissuePayment') }}</legend>
      <div class="grid gap-2 sm:grid-cols-2">
        <label
          v-for="mode in [false, true]"
          :key="String(mode)"
          class="flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-2"
          :class="customModel === mode ? 'border-primary bg-primary/5' : 'border-border bg-background'"
        >
          <input v-model="customModel" type="radio" :name="modeName" :value="mode" class="accent-primary">
          {{ t(mode ? 'admin.products.form.invoiceReissueCustom' : 'admin.products.form.invoiceReissueInherit') }}
        </label>
      </div>
      <div v-if="customModel" class="flex flex-wrap gap-3 rounded-lg border bg-background p-3">
        <label v-for="channel in reissueChannels" :key="channel.id" class="inline-flex cursor-pointer items-center gap-1.5">
          <input v-model="channelIdsModel" type="checkbox" :name="channelName" :value="channel.id" class="accent-primary">
          {{ channel.name }}
        </label>
        <p v-if="!reissueChannels.length" class="text-muted-foreground">{{ t('admin.products.form.invoiceReissueEmpty') }}</p>
      </div>
      <p class="leading-relaxed text-muted-foreground">{{ paymentTip || t('admin.products.form.invoiceReissuePaymentTip') }}</p>
      <div class="space-y-1.5 rounded-lg bg-muted px-3 py-2.5 leading-relaxed" aria-live="polite">
        <p v-if="invoiceConfig && !invoiceConfig.enabled" class="text-amber-700 dark:text-amber-300">{{ t('admin.products.form.invoiceReissueSiteOff') }}</p>
        <template v-else>
          <div class="flex flex-wrap items-center gap-1.5">
            <span class="font-medium">{{ t('admin.products.form.invoiceReissuePreview') }}</span>
            <span v-for="channel in selectedReissueChannels" :key="channel.id" class="rounded-md border bg-background px-2 py-0.5">{{ channel.name }}</span>
            <span v-if="!selectedReissueChannels.length" class="text-muted-foreground">{{ t('admin.products.form.invoiceReissueUnavailable') }}</span>
          </div>
          <p v-if="invoiceConfig" class="text-muted-foreground">
            {{ t('admin.products.form.invoiceReissueRates', { premium: invoiceConfig.premium, normal: invoiceConfig.normal, special: invoiceConfig.special }) }}
            <span v-if="invoiceConfig.premiumMaxAmount > 0"> · {{ t('admin.settings.invoice.premiumMaxAmount') }} {{ invoiceConfig.premiumMaxAmount.toFixed(2) }} {{ siteCurrency }}</span>
            <span v-if="invoiceConfig.minimum > 0"> · {{ t('admin.settings.invoice.minAmount') }} {{ invoiceConfig.minimum }} {{ siteCurrency }}</span>
          </p>
        </template>
      </div>
    </fieldset>
  </div>
</template>
