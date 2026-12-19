<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useElementSize } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { ChevronDown, ChevronLeft, ChevronRight, PackageOpen, Search } from 'lucide-vue-next'
import type { OrbitCatalog } from '@/api/orbitcard'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDate, formatMoney } from '@/utils/format'

const props = defineProps<{ catalog?: OrbitCatalog; busy: boolean; enabled: boolean }>()
const { t, locale } = useI18n()
const group = ref('plans')
const search = ref('')
const expanded = ref('')
const page = ref(1)
const { width } = useElementSize(useTemplateRef<HTMLElement>('catalogSection'))
const pageSize = computed(() => width.value > 0 && width.value < 672 ? 2 : 4)
const plans = computed(() => props.catalog?.plans?.data.plans ?? [])
const products = computed(() => props.catalog?.products?.data ?? [])
const cards = computed(() => group.value === 'products')
const current = computed(() => cards.value ? props.catalog?.products : props.catalog?.plans)
const failed = computed(() => cards.value ? props.catalog?.failed.products : props.catalog?.failed.plans)
const failedRegions = computed(() => new Set(props.catalog?.failed.regions))
const names = computed(() => Intl.DisplayNames && new Intl.DisplayNames([locale.value], { type: 'region' }))
function regionName(code?: string) {
  if (!code) return '—'
  return /^[A-Z]{2}$/.test(code) ? names.value?.of(code) || code : code
}
const serviceName = (code: string) => {
  if (code === 'chatgpt') return 'ChatGPT'
  if (code === 'grok') return 'Grok'
  return code || t('orbitcard.unknown')
}
const groups = computed(() => {
  const counts = new Map<string, number>()
  for (const plan of plans.value) counts.set(plan.service_code, (counts.get(plan.service_code) ?? 0) + 1)
  return [
    { key: 'plans', label: t('orbitcard.catalogAll'), count: props.catalog?.plans ? plans.value.length : '—' },
    ...Array.from(counts, ([code, count]) => ({ key: 'service:' + code, label: serviceName(code), count })),
    { key: 'products', label: t('orbitcard.products'), count: props.catalog?.products ? products.value.length : '—' },
  ]
})
const syncTime = computed(() => {
  const time = current.value?.fetched_at
  if (!time || !Number.isFinite(Date.parse(time))) return ''
  return new Intl.DateTimeFormat(locale.value, {
    month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).format(new Date(time))
})

// Keep supplier decimals as text. A missing amount is different from a quoted zero.
function quote(amount?: string | null, currency?: string) {
  return amount?.trim() ? formatMoney(amount, currency || t('orbitcard.missingCurrency')) : undefined
}
const columns = computed(() => cards.value
  ? ['openCardFee', 'rechargeFee', 'minimum']
  : ['planCost', 'platformFee'])
const rows = computed(() => {
  const query = search.value.trim().toLowerCase()
  const matches = (...values: string[]) => values.some(v => v.toLowerCase().includes(query))
  if (cards.value) {
    return products.value.filter(p => matches(p.product_code, p.network, p.card_type)).map(product => ({
      key: product.product_code, name: product.product_code,
      code: [product.network, product.card_type].filter(Boolean).join(' · ') || '—',
      area: regionName(product.issuing_area), extra: 0, stale: false,
      prices: [product.open_card_fee, product.recharge_fee, product.min_initial_amount].map(v => quote(v, product.currency)),
      product,
    }))
  }
  return plans.value.filter(p => (group.value === 'plans' || group.value === 'service:' + p.service_code)
    && matches(p.type, p.name, p.service_code)).map(plan => {
    const snapshot = props.catalog?.regions[plan.type]
    const regions = snapshot?.data ?? []
    const preferred = regions.find(r => r.default) ?? regions[0]
    return {
      key: plan.type, name: plan.name, code: plan.type,
      area: regionName(preferred?.code), extra: regions.length - 1,
      stale: !snapshot || failedRegions.value.has(plan.type),
      prices: [
        quote(preferred?.quoted_amount, preferred?.quoted_currency),
        plan.fee_configured ? quote(plan.service_fee, 'USDT') : undefined,
      ],
      plan, regions, fetchedAt: snapshot?.fetched_at,
    }
  })
})
const pageCount = computed(() => Math.max(1, Math.ceil(rows.value.length / pageSize.value)))
const visible = computed(() => rows.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value))
watch(() => props.catalog, () => {
  if (!groups.value.some(g => g.key === group.value)) group.value = 'plans'
  if (page.value > pageCount.value) page.value = pageCount.value
  if (!visible.value.some(row => row.key === expanded.value)) expanded.value = ''
})
watch(group, () => { search.value = '' })
watch([group, search, pageSize], () => { page.value = 1; expanded.value = '' })
watch(page, () => { expanded.value = '' })
</script>

<template>
  <section ref="catalogSection" class="@container min-w-0 space-y-4 rounded-xl border bg-card p-4 sm:p-5" :aria-busy="busy">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="flex items-center gap-2 text-base font-semibold">
        <PackageOpen class="size-4" aria-hidden="true" />{{ t('orbitcard.catalogTitle') }}
      </h2>
      <time v-if="enabled && syncTime" :datetime="current?.fetched_at" :title="formatDate(current?.fetched_at)" class="text-xs text-muted-foreground">
        {{ t('orbitcard.catalogLastSync', { time: syncTime }) }}
      </time>
    </div>
    <p v-if="!enabled" class="text-sm text-muted-foreground">{{ t('orbitcard.enableFirst') }}</p>
    <template v-else>
      <div class="flex flex-wrap items-center justify-between gap-2.5">
        <div class="flex min-w-0 flex-wrap gap-1.5" role="group" :aria-label="t('orbitcard.category')">
          <Button v-for="g in groups" :key="g.key" type="button" size="sm"
            class="h-auto min-h-8 max-w-full rounded-full px-2.5 py-1 text-xs whitespace-normal wrap-anywhere shadow-none"
            :data-catalog-filter="g.key" :aria-pressed="group === g.key" :variant="group === g.key ? 'default' : 'outline'"
            @click="group = g.key">{{ g.label }} {{ g.count }}</Button>
        </div>
        <div class="relative w-full @min-[38rem]:w-48">
          <Search class="pointer-events-none absolute top-2 left-2.5 size-4 text-muted-foreground" aria-hidden="true" />
          <Input v-model="search" type="search" class="h-8 pl-8 text-xs" :placeholder="t('orbitcard.catalogSearch')" :aria-label="t('orbitcard.catalogSearch')" />
        </div>
      </div>
      <p v-if="failed" role="status" class="text-xs text-amber-700 dark:text-amber-300">
        {{ t(current ? 'orbitcard.catalogStale' : 'orbitcard.catalogFailed') }}
      </p>
      <p v-if="!current && !failed && !busy" class="py-5 text-center text-sm text-muted-foreground">{{ t('orbitcard.catalogEmpty') }}</p>
      <template v-if="current">
        <p v-if="!cards && catalog?.plans" class="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <template v-if="catalog.plans.data.tier_name">{{ catalog.plans.data.tier_name }}</template>
          <Badge v-if="!catalog.plans.data.enabled" variant="secondary">{{ t('orbitcard.plans') }} · {{ t('orbitcard.disabled') }}</Badge>
          {{ t('orbitcard.regionHint') }}
        </p>
        <p v-else-if="cards" class="text-xs text-muted-foreground">{{ t('orbitcard.cardPriceHint') }}</p>
        <p v-if="!rows.length" class="py-5 text-center text-sm text-muted-foreground">{{ t(search.trim() ? 'orbitcard.catalogNoMatch' : 'orbitcard.empty') }}</p>
        <Table v-else class="table-fixed text-xs tabular-nums @max-[42rem]:block">
          <TableHeader class="@max-[42rem]:sr-only">
            <TableRow class="border-none bg-muted/60">
              <TableHead class="h-9 w-[24%] rounded-l-md">{{ t(cards ? 'orbitcard.product' : 'orbitcard.catalogPlan') }}</TableHead>
              <TableHead class="h-9 w-[16%]">{{ t(cards ? 'orbitcard.issuingRegion' : 'orbitcard.paymentRegion') }}</TableHead>
              <TableHead v-for="key in columns" :key="key" class="h-9 py-2 text-right">
                {{ t('orbitcard.' + key) }}
              </TableHead>
              <TableHead class="h-9 w-22 rounded-r-md text-right">{{ t('orbitcard.actions') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody class="@max-[42rem]:block">
            <template v-for="row in visible" :key="row.key">
              <TableRow class="wrap-anywhere @max-[42rem]:grid @max-[42rem]:grid-cols-[minmax(0,1fr)_auto] @max-[42rem]:items-center @max-[42rem]:gap-x-2 @max-[42rem]:gap-y-1.5 @max-[42rem]:py-3 @max-[42rem]:[&>td]:p-0">
                <TableCell>
                  <div class="font-semibold @max-[42rem]:text-sm">{{ row.name }}</div>
                  <div class="mt-0.5 font-mono text-muted-foreground">
                    <span class="sr-only">{{ t(cards ? 'orbitcard.network' : 'orbitcard.catalogCode') }}</span>
                    {{ row.code }}
                  </div>
                </TableCell>
                <TableCell class="@max-[42rem]:col-start-1">
                  <span class="flex flex-wrap items-center gap-1">
                    {{ row.area }}
                    <span v-if="row.extra > 0" class="rounded bg-muted px-1.5 text-[11px] text-muted-foreground">+{{ row.extra }}</span>
                    <span v-if="row.stale" class="text-amber-700 dark:text-amber-300">{{ t('orbitcard.regionStale') }}</span>
                  </span>
                </TableCell>
                <TableCell v-for="(key, index) in columns" :key="key" :data-quote="key"
                  class="text-right @max-[42rem]:col-span-full @max-[42rem]:flex @max-[42rem]:justify-between @max-[42rem]:gap-2">
                  <span class="text-left text-muted-foreground @min-[42rem]:hidden">{{ t('orbitcard.' + key) }}</span>
                  <span :class="row.prices[index] ? 'font-medium' : 'text-muted-foreground'">
                    {{ row.prices[index] ?? t('orbitcard.unquoted') }}
                    <span v-if="key === 'platformFee' && 'plan' in row && !row.plan.fee_configured" class="block text-[11px]">
                      {{ t('orbitcard.unready') }}
                    </span>
                  </span>
                </TableCell>
                <TableCell class="text-right @max-[42rem]:col-start-2 @max-[42rem]:row-start-1">
                  <Button type="button" size="sm" variant="ghost" class="gap-1 px-1"
                    :aria-expanded="expanded === row.key" :data-catalog-detail="row.key"
                    :aria-label="row.name + ' · ' + t(expanded === row.key ? 'orbitcard.collapse' : 'orbitcard.details')"
                    @click="expanded = expanded === row.key ? '' : row.key">
                    {{ t(expanded === row.key ? 'orbitcard.collapse' : 'orbitcard.details') }}
                    <ChevronDown aria-hidden="true" :class="{ 'rotate-180': expanded === row.key }" />
                  </Button>
                </TableCell>
              </TableRow>
              <TableRow v-if="expanded === row.key" class="bg-muted/35 @max-[42rem]:block">
                <TableCell :colspan="3 + columns.length" class="p-3 wrap-anywhere @max-[42rem]:block">
                  <div v-if="'plan' in row" class="flex flex-wrap gap-x-5 gap-y-2">
                    <span>{{ t('orbitcard.category') }} · {{ [serviceName(row.plan.service_code), row.plan.category].filter(Boolean).join(' / ') }}</span>
                    <span v-if="row.plan.requires_seat_quantity || row.plan.seat_configuration">{{ t('orbitcard.seats') }} · {{ row.plan.seat_configuration || t('orbitcard.variable') }}</span>
                    <div class="w-full space-y-2">
                      <span class="text-muted-foreground">{{ t('orbitcard.regions') }} · {{ t('orbitcard.planCost') }}</span>
                      <span v-if="!row.regions.length"> — {{ t('orbitcard.unquoted') }}</span>
                      <dl v-else class="grid gap-2 @min-[38rem]:grid-cols-2 @min-[58rem]:grid-cols-3">
                        <div v-for="region in row.regions" :key="region.code" :data-region="region.code"
                          class="flex flex-wrap items-center justify-between gap-1.5 rounded-md border bg-card px-2.5 py-2">
                          <dt class="flex flex-wrap items-center gap-1.5">
                            {{ regionName(region.code) }} {{ region.code }}
                            <Badge v-if="region.default" variant="secondary">{{ t('orbitcard.default') }}</Badge>
                          </dt>
                          <dd :class="region.quoted_amount ? 'font-medium' : 'text-muted-foreground'">
                            {{ quote(region.quoted_amount, region.quoted_currency) ?? t('orbitcard.unquoted') }}
                          </dd>
                        </div>
                      </dl>
                    </div>
                    <span v-if="row.fetchedAt" class="text-muted-foreground">{{ t('orbitcard.snapshotAt') }} {{ formatDate(row.fetchedAt) }}</span>
                  </div>
                  <div v-else class="flex flex-wrap gap-x-5 gap-y-2">
                    <span>{{ t('orbitcard.inventory') }} · {{ row.product.remaining_open_card_num ?? '—' }} {{ row.product.open_card_inventory_mode }}</span>
                    <span>{{ t('orbitcard.retained') }} · {{ quote(row.product.min_retained_balance, row.product.currency) ?? t('orbitcard.unquoted') }}</span>
                  </div>
                </TableCell>
              </TableRow>
            </template>
          </TableBody>
        </Table>
        <div v-if="rows.length" class="flex items-center justify-between gap-2 text-xs text-muted-foreground">
          <span aria-live="polite">{{ t('orbitcard.catalogTotal', { count: rows.length }) }}</span>
          <div class="flex items-center gap-2 tabular-nums">
            <Button type="button" variant="outline" size="icon-sm" data-catalog-prev :disabled="page <= 1" :aria-label="t('orbitcard.prev')" @click="page--"><ChevronLeft /></Button>
            {{ page }} / {{ pageCount }}
            <Button type="button" variant="outline" size="icon-sm" data-catalog-next :disabled="page >= pageCount" :aria-label="t('orbitcard.next')" @click="page++"><ChevronRight /></Button>
          </div>
        </div>
      </template>
    </template>
  </section>
</template>
