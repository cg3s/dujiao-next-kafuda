<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Search } from 'lucide-vue-next'
import type { KafudaCatalogData, KafudaCatalogOption } from '@/api/admin'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDate, formatMoney } from '@/utils/format'

const props = defineProps<{
  catalog: KafudaCatalogData | null
  loading: boolean
  syncing: boolean
  error: string
  title?: string
}>()
const emit = defineEmits<{ retry: [] }>()

const { t, locale } = useI18n()
const search = ref('')
const activePlan = ref('')
const statusOptions = ['all', 'available', 'unavailable'] as const
const statusFilter = ref<typeof statusOptions[number]>('all')
const options = computed(() => props.catalog?.options ?? [])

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

const localPrice = ({ currency, estimated_local_minor: minor, local_exponent: exponent }: KafudaCatalogOption) => {
  const code = currency?.trim().toUpperCase()
  if (!code || !/^[A-Z]{3}$/.test(code) || minor == null || minor <= 0) return '-'
  // Kafuda defaults to two decimals when the catalog omits the exponent, except for zero-decimal currencies.
  const digits = exponent != null && Number.isInteger(exponent) && exponent >= 0 && exponent <= 6
    ? exponent
    : new Intl.NumberFormat(locale.value, { style: 'currency', currency: code }).resolvedOptions().maximumFractionDigits === 0 ? 0 : 2
  return formatMoney((minor / 10 ** digits).toFixed(digits), code)
}
</script>

<template>
  <section aria-labelledby="kafuda-catalog-title" class="rounded-lg border bg-card p-6 space-y-4" :aria-busy="loading || syncing">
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

    <template v-if="options.length">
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

      <div class="rounded-md border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{{ t('kafuda.config.catalog.skuCode') }}</TableHead>
              <TableHead>{{ t('kafuda.config.catalog.plan') }}</TableHead>
              <TableHead>{{ t('kafuda.config.catalog.region') }}</TableHead>
              <TableHead>{{ t('kafuda.config.catalog.localPrice') }}</TableHead>
              <TableHead>{{ t('kafuda.config.catalog.costCny') }}</TableHead>
              <TableHead>{{ t('kafuda.config.catalog.status') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-if="!filteredOptions.length">
              <TableCell colspan="6" class="py-6 text-center text-muted-foreground">
                <p>{{ t('kafuda.config.catalog.noMatches') }}</p>
                <Button type="button" size="sm" variant="outline" class="mt-2" @click="resetFilters">
                  {{ t('kafuda.config.catalog.reset') }}
                </Button>
              </TableCell>
            </TableRow>
            <TableRow v-for="option in filteredOptions" :key="option.sku_code">
              <TableCell class="whitespace-nowrap font-mono text-xs">{{ option.sku_code }}</TableCell>
              <TableCell class="font-medium">{{ option.label || option.plan }}</TableCell>
              <TableCell>{{ regionLabel(option.country) }}</TableCell>
              <TableCell class="whitespace-nowrap font-mono text-xs">{{ localPrice(option) }}</TableCell>
              <TableCell class="whitespace-nowrap font-mono text-xs">
                {{ formatMoney(option.estimated_cost_cny?.toFixed(2), 'CNY') }}
              </TableCell>
              <TableCell>
                <Badge :variant="option.available ? 'default' : 'outline'">
                  {{ t(option.available ? 'kafuda.config.catalog.available' : 'kafuda.config.catalog.unavailable') }}
                </Badge>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </template>
    <p v-else-if="loading || syncing" class="py-6 text-center text-sm text-muted-foreground" role="status">{{ t('admin.common.loading') }}</p>
    <p v-else-if="!error" class="py-6 text-center text-sm text-muted-foreground">{{ t('kafuda.config.catalog.empty') }}</p>
  </section>
</template>
