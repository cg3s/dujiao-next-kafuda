<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowLeftRight, ChevronDown, Info, Search } from 'lucide-vue-next'
import type { CatalogCostBreakdown, CatalogFeeConfig, CatalogFeePatch, KafudaCatalogData, KafudaCatalogOption } from '@/api/admin'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDate, formatMoney } from '@/utils/format'
import CatalogFeeSettings from './CatalogFeeSettings.vue'

const props = defineProps<{
  catalog: KafudaCatalogData | null
  loading: boolean
  syncing: boolean
  error: string
  title?: string
  showOpenFeeShares?: boolean
  provider: 'kafuda' | 'avanfinity'
  feeSettings: CatalogFeeConfig
  canEditFee: boolean
  saving: boolean
}>()
const emit = defineEmits<{ retry: []; saveFee: [patch: CatalogFeePatch] }>()

const { t, locale } = useI18n()
const search = ref('')
const activePlan = ref('')
const statusOptions = ['all', 'available', 'unavailable'] as const
const statusFilter = ref<typeof statusOptions[number]>('all')
const options = computed(() => props.catalog?.options ?? [])

// Prices and applied rates belong to the same saved snapshot. Draft or newly
// saved settings take effect together on the next successful sync.
const paymentBps = computed(() => options.value.find(option => option.cost_breakdown?.payment_fee_rate_bps != null)
  ?.cost_breakdown?.payment_fee_rate_bps)
const paymentFeeLabel = computed(() => t('kafuda.config.catalog.paymentFee', { rate: (paymentBps.value ?? 0) / 100 }))
const fundingHint = computed(() => t(props.provider === 'kafuda'
  ? 'kafuda.config.catalog.fundingFeeHint' : 'kafuda.config.catalog.avanfinityFundingHint'))
const fundingPercent = computed(() => new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 8 }))

const costColumns = [
  { field: 'base_cny', label: 'baseCny' },
  { field: 'service_fee_cny', label: 'serviceFee' },
  { field: 'open_fee_cny', label: 'openFee' },
  { field: 'funding_fee_cny', label: 'fundingFee' },
] as const
const hasLegacyCost = computed(() => options.value.some(option => option.estimated_cost_cny != null && option.cost_breakdown?.payment_fee_rate_bps == null))

const rateLimit = 5
const ratesExpanded = ref(false)
const snapshotRates = computed(() => {
  const rates = new Map<string, CatalogCostBreakdown>()
  for (const { cost_breakdown: cost } of options.value) {
    if (!cost?.fx_currency || cost.fx_currency === 'CNY' || !(cost.fx_rate > 0)) continue
    rates.set(cost.fx_currency, cost)
  }
  return [...rates.values()].sort((a, b) =>
    Number(b.fx_currency === 'USD') - Number(a.fx_currency === 'USD') || a.fx_currency.localeCompare(b.fx_currency),
  )
})
const visibleRates = computed(() => ratesExpanded.value ? snapshotRates.value : snapshotRates.value.slice(0, rateLimit))
const rateText = ({ fx_currency, fx_rate }: CatalogCostBreakdown, exact = false) =>
  t('kafuda.config.catalog.fxRate', { currency: fx_currency, rate: exact ? fx_rate : Number(fx_rate.toPrecision(8)) })
watch(options, () => { ratesExpanded.value = false })

const planGroups = computed(() => {
  const groups = new Map<string, { label: string; count: number }>()
  for (const option of options.value) {
    const group = groups.get(option.plan)
    if (group) {
      group.count++
    } else {
      groups.set(option.plan, { label: option.label || option.plan, count: 1 })
    }
  }
  return groups
})
watch(planGroups, groups => {
  if (activePlan.value && !groups.has(activePlan.value)) activePlan.value = ''
})

const regionNames = computed(() => new Intl.DisplayNames([locale.value], { type: 'region' }))
const regionLabel = (country: string) => {
  if (!country) return t('kafuda.unknownRegion')
  return /^[A-Z]{2}$/.test(country) ? regionNames.value.of(country) || country : country
}

const filteredOptions = computed(() => {
  const query = search.value.trim().toLowerCase()
  return options.value.filter(option => {
    if (activePlan.value && option.plan !== activePlan.value) return false
    if (statusFilter.value !== 'all' && option.available !== (statusFilter.value === 'available')) return false
    return !query || [option.sku_code, option.label, option.plan, option.country, regionLabel(option.country)]
      .some(value => value.toLowerCase().includes(query))
  })
})

const resetFilters = () => {
  search.value = ''
  activePlan.value = ''
  statusFilter.value = 'all'
}

const localAmount = ({ currency, estimated_local_minor: minor, local_exponent: exponent }: KafudaCatalogOption) => {
  const code = currency?.trim().toUpperCase()
  if (!code || !/^[A-Z]{3}$/.test(code) || minor == null || minor <= 0) return
  // Kafuda defaults to two decimals when the catalog omits the exponent, except for zero-decimal currencies.
  const digits = exponent != null && Number.isInteger(exponent) && exponent >= 0 && exponent <= 6
    ? exponent
    : new Intl.NumberFormat(locale.value, { style: 'currency', currency: code }).resolvedOptions().maximumFractionDigits === 0 ? 0 : 2
  return (minor / 10 ** digits).toFixed(digits)
}

const rows = computed(() => filteredOptions.value.map(option => {
  const local = localAmount(option)
  const code = option.currency?.trim().toUpperCase()
  const cost = option.cost_breakdown
  // Keep the exact supplier amount if a different currency or a more precise quote was used.
  const basis = cost?.fx_amount && (code !== cost.fx_currency || Number(local) !== Number(cost.fx_amount))
    ? formatMoney(cost.fx_amount, cost.fx_currency) : ''
  // Older Kafuda snapshots applied the full fee. Never infer shares from the current form.
  const shares = props.showOpenFeeShares && cost?.open_fee_cny != null ? cost.open_fee_shares ?? 1 : null
  const fundingBasis = cost?.funding_fee_cny != null && cost.funding_amount_usd && cost.funding_fee_rate_bps != null
    ? `${formatMoney(cost.funding_amount_usd, 'USD')} × ${fundingPercent.value.format(cost.funding_fee_rate_bps / 10_000)}` : ''
  return { option, quote: local ? formatMoney(local, code) : '—', basis, shares, fundingBasis }
}))
useAdminQuery({ plan: queryValue(activePlan, 'token'), status: queryValue(statusFilter, statusOptions) })
</script>

<template>
  <section aria-labelledby="kafuda-catalog-title" class="@container min-w-0 space-y-4 rounded-lg border bg-card p-4 sm:p-6" :aria-busy="loading || syncing">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="space-y-1">
        <h2 id="kafuda-catalog-title" class="text-base font-semibold">{{ title || t('kafuda.config.catalog.title') }}</h2>
        <p class="text-xs text-muted-foreground">
          {{ catalog?.synced_at ? t('kafuda.lastSync', { time: formatDate(catalog.synced_at) }) : t('kafuda.neverSynced') }}
        </p>
      </div>
      <Badge v-if="catalog" :variant="catalog.stale || !catalog.enabled ? 'secondary' : 'default'">
        {{
          catalog.stale ? t('kafuda.config.status.catalogStale')
            : catalog.enabled ? t('kafuda.config.status.catalogFresh', { count: options.length })
            : t('kafuda.config.alerts.catalogDisabledText')
        }}
      </Badge>
    </div>

    <div v-if="error" class="flex flex-wrap items-center gap-2 text-sm text-destructive">
      <p role="alert">{{ error }}</p>
      <Button type="button" size="sm" variant="outline" :disabled="loading || syncing" @click="emit('retry')">
        {{ t('kafuda.retryRead') }}
      </Button>
    </div>
    <p v-if="catalog?.fx_unavailable" class="text-xs text-amber-600" role="status">
      {{ t('kafuda.config.catalog.fxUnavailable') }}
    </p>
    <p v-if="catalog?.fees_incomplete" class="text-xs text-amber-600" role="status">
      {{ t('kafuda.config.catalog.feesIncomplete') }}
    </p>

    <CatalogFeeSettings
      :provider="provider"
      :settings="feeSettings"
      :can-edit="canEditFee"
      :busy="loading || syncing || saving"
      @save="emit('saveFee', $event)"
    />

    <template v-if="options.length">
      <div v-if="snapshotRates.length" class="space-y-2 rounded-lg border bg-muted/40 p-3 text-xs">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-muted-foreground">
          <h3 class="flex items-center gap-2 font-semibold text-foreground">
            <ArrowLeftRight class="size-4 text-primary" aria-hidden="true" />
            {{ t('kafuda.config.catalog.fxTitle') }}
          </h3>
          <span v-if="snapshotRates[0]?.fx_source">{{ t('kafuda.config.catalog.fxSource', { source: snapshotRates[0].fx_source }) }}</span>
          <span v-if="snapshotRates[0]?.fx_updated_at">{{ t('kafuda.config.catalog.fxUpdated', { time: formatDate(snapshotRates[0].fx_updated_at) }) }}</span>
        </div>
        <div class="flex flex-wrap items-center gap-1.5">
          <span v-for="rate in visibleRates" :key="rate.fx_currency" :title="rateText(rate, true)" class="rounded-md border bg-card px-2 py-1 font-medium tabular-nums">
            {{ rateText(rate) }}
          </span>
          <Button v-if="snapshotRates.length > rateLimit" type="button" size="sm" variant="ghost" class="h-6 text-xs" :aria-expanded="ratesExpanded" @click="ratesExpanded = !ratesExpanded">
            {{ ratesExpanded ? t('kafuda.config.catalog.fxLess') : t('kafuda.config.catalog.fxMore', { count: snapshotRates.length }) }}
            <ChevronDown class="size-3.5" :class="{ 'rotate-180': ratesExpanded }" aria-hidden="true" />
          </Button>
        </div>
      </div>
      <p v-if="hasLegacyCost" class="flex items-start gap-1.5 text-xs text-muted-foreground">
        <Info class="mt-px size-3.5 shrink-0" aria-hidden="true" />
        {{ t('kafuda.config.catalog.legacyCost') }}
      </p>

      <div role="group" :aria-label="t('kafuda.skuPlans')" class="flex flex-wrap gap-1.5">
        <Button type="button" size="sm" class="rounded-full" :variant="activePlan === '' ? 'default' : 'outline'" :aria-pressed="activePlan === ''" @click="activePlan = ''">
          {{ t('kafuda.config.catalog.all') }} ({{ options.length }})
        </Button>
        <Button
          v-for="[plan, group] in planGroups"
          :key="plan"
          type="button"
          size="sm"
          class="rounded-full"
          :variant="activePlan === plan ? 'default' : 'outline'"
          :aria-pressed="activePlan === plan"
          @click="activePlan = plan"
        >
          {{ group.label }} ({{ group.count }})
        </Button>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="relative w-full sm:max-w-80">
          <Search class="pointer-events-none absolute left-2.5 top-2.5 h-3.5 w-3.5 text-muted-foreground" />
          <Input v-model="search" class="h-8 pl-8 text-xs" :placeholder="t('kafuda.config.catalog.search')" :aria-label="t('kafuda.config.catalog.search')" />
        </div>
        <div class="flex flex-wrap gap-1.5" role="group" :aria-label="t('kafuda.config.catalog.status')">
          <Button
            v-for="status in statusOptions"
            :key="status"
            type="button"
            size="sm"
            :variant="statusFilter === status ? 'secondary' : 'outline'"
            :aria-pressed="statusFilter === status"
            @click="statusFilter = status"
          >
            {{ t(`kafuda.config.catalog.${status}`) }}
          </Button>
        </div>
      </div>

      <div class="overflow-hidden rounded-lg border">
        <Table class="text-xs tabular-nums @max-[58rem]:block">
          <TableHeader class="whitespace-nowrap bg-muted/50 @max-[58rem]:sr-only">
            <TableRow>
              <TableHead>{{ t('kafuda.config.catalog.skuCode') }}</TableHead>
              <TableHead>{{ t('kafuda.config.catalog.plan') }}</TableHead>
              <TableHead>{{ t('kafuda.config.catalog.region') }}</TableHead>
              <TableHead class="text-right">{{ t('kafuda.config.catalog.localPrice') }}</TableHead>
              <TableHead v-for="col in costColumns" :key="col.field" class="text-right">{{ t(`kafuda.config.catalog.${col.label}`) }}</TableHead>
              <TableHead v-if="paymentBps != null" class="text-right">{{ paymentFeeLabel }}</TableHead>
              <TableHead class="text-right text-foreground">{{ t('kafuda.config.catalog.costCny') }}</TableHead>
              <TableHead class="text-center">{{ t('kafuda.config.catalog.status') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody class="@max-[58rem]:block">
            <TableRow v-if="!rows.length" class="@max-[58rem]:block">
              <TableCell :colspan="6 + costColumns.length + (paymentBps != null ? 1 : 0)" class="py-6 text-center text-muted-foreground @max-[58rem]:block">
                <p>{{ t('kafuda.config.catalog.noMatches') }}</p>
                <Button type="button" size="sm" variant="outline" class="mt-2" @click="resetFilters">
                  {{ t('kafuda.config.catalog.reset') }}
                </Button>
              </TableCell>
            </TableRow>
            <TableRow v-for="{ option, quote, basis, shares, fundingBasis } in rows" :key="option.sku_code" class="@max-[58rem]:grid @max-[58rem]:grid-cols-2 @max-[58rem]:p-1 @min-[33rem]:@max-[58rem]:grid-cols-4">
              <TableCell class="break-all font-mono @max-[58rem]:self-center @min-[33rem]:@max-[58rem]:col-span-3">{{ option.sku_code }}</TableCell>
              <TableCell class="font-medium" :data-label="t('kafuda.config.catalog.plan')">{{ option.label || option.plan }}</TableCell>
              <TableCell :data-label="t('kafuda.config.catalog.region')">{{ regionLabel(option.country) }}</TableCell>
              <TableCell class="@min-[58rem]:text-right" :data-label="t('kafuda.config.catalog.localPrice')">
                <span class="whitespace-nowrap">{{ quote }}</span>
                <span v-if="basis" class="mt-0.5 block wrap-anywhere text-[11px] text-muted-foreground">{{ t('kafuda.config.catalog.fxAmount', { amount: basis }) }}</span>
              </TableCell>
              <TableCell
                v-for="col in costColumns"
                :key="col.field"
                class="@min-[58rem]:text-right"
                :data-label="t(`kafuda.config.catalog.${col.label}`)"
                :class="{ 'text-muted-foreground': option.cost_breakdown?.[col.field] == null }"
              >
                {{ option.cost_breakdown?.[col.field] ?? '—' }}
                <span v-if="col.field === 'open_fee_cny' && shares" class="mt-0.5 block text-[11px] text-muted-foreground">
                  {{ shares === 1 ? t('kafuda.config.catalog.fullOpenFee') : t('kafuda.config.catalog.sharedOpenFee', { count: shares }) }}
                </span>
                <span v-if="col.field === 'funding_fee_cny' && fundingBasis" class="mt-0.5 block text-[11px] text-muted-foreground" :title="fundingHint">
                  {{ fundingBasis }}
                </span>
              </TableCell>
              <TableCell v-if="paymentBps != null" class="@min-[58rem]:text-right" :data-label="paymentFeeLabel">
                {{ option.cost_breakdown?.payment_fee_cny ?? '—' }}
              </TableCell>
              <TableCell class="whitespace-nowrap rounded-md bg-primary/5 font-semibold @min-[58rem]:text-right" :data-label="t('kafuda.config.catalog.costCny')">
                {{ option.estimated_cost_cny != null ? formatMoney(option.estimated_cost_cny.toFixed(2), 'CNY') : '—' }}
              </TableCell>
              <TableCell class="text-center @max-[58rem]:col-start-2 @max-[58rem]:row-start-1 @max-[58rem]:text-right @min-[33rem]:@max-[58rem]:col-start-4">
                <Badge :variant="option.available ? 'default' : 'outline'">
                  {{ t(option.available ? 'kafuda.config.catalog.available' : 'kafuda.config.catalog.unavailable') }}
                </Badge>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
      <p class="text-xs leading-relaxed text-muted-foreground">{{ t('kafuda.config.catalog.costNote') }}</p>
    </template>
    <p v-else-if="loading || syncing" class="py-6 text-center text-sm text-muted-foreground" role="status">{{ t('admin.common.loading') }}</p>
    <p v-else-if="!error" class="py-6 text-center text-sm text-muted-foreground">{{ t('kafuda.config.catalog.empty') }}</p>
  </section>
</template>

<style scoped>
@container (width < 58rem) {
  [data-label]::before {
    display: block;
    margin-bottom: 0.125rem;
    color: hsl(var(--muted-foreground));
    font-weight: 400;
    content: attr(data-label);
  }
}
</style>
