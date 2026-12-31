<script setup lang="ts">
import { computed, ref, watchPostEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check } from 'lucide-vue-next'
import type { AuroraMatrixRow } from '../utils/pricingMatrix'

const props = defineProps<{
  rows: AuroraMatrixRow[]
  regions: Array<{ code: string; label: string }>
  selected: number
  currency: string
  format: (price: number) => string
  note?: string
}>()
defineEmits<{ select: [id: number] }>()
const { t } = useI18n()
const columns = computed(() => props.regions.filter(r => props.rows.some(row => row.cells[r.code])))
const table = computed(() => props.rows.map(row => ({
  ...row,
  entries: columns.value.map(region => ({ region, cell: row.cells[region.code] })),
})))
const scroller = ref<HTMLElement>()
// Reveal restored selections horizontally without scrolling the whole page on every tap.
watchPostEffect(() => {
  const el = scroller.value
  if (!el || !props.selected || !columns.value.length) return
  const cell = el.querySelector('[aria-pressed="true"]')
  if (!cell) return
  const box = el.getBoundingClientRect()
  const left = box.left + (el.querySelector('th')?.clientWidth ?? 0)
  const pos = cell.getBoundingClientRect()
  if (pos.left < left) el.scrollLeft -= left - pos.left + 4
  else if (pos.right > box.right) el.scrollLeft += pos.right - box.right + 4
})
</script>

<template>
  <div class="min-w-0">
    <div ref="scroller" class="overflow-x-auto overscroll-x-contain">
      <table class="au-prices w-full text-center text-xs tabular-nums sm:text-sm">
        <thead>
          <tr class="text-xs text-muted-foreground">
            <th scope="col">{{ t('aurora.matrix.planCol') }}</th>
            <th v-for="region in columns" :key="region.code" scope="col">{{ region.label }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in table" :key="row.key">
            <th scope="row">{{ row.label }}</th>
            <td v-for="{ region, cell } in row.entries" :key="region.code">
              <template v-if="cell">
                <button
                  type="button" class="price-option"
                  :disabled="!cell.available"
                  :aria-pressed="cell.skuId === selected"
                  :class="{ lowest: cell.isLowest, selected: cell.skuId === selected }"
                  :aria-label="[row.label, region.label, format(cell.price), currency, cell.isLowest && t('aurora.matrix.lowest'), !cell.available && t('products.stockStatus.outOfStock')].filter(Boolean).join(' ')"
                  @click="$emit('select', cell.skuId)"
                >
                  {{ format(cell.price) }}
                  <span v-if="cell.skuId === selected" aria-hidden="true" class="absolute -right-px -top-1 rounded-full bg-primary p-0.5 text-primary-foreground">
                    <Check class="size-2.5" :stroke-width="3" />
                  </span>
                </button>
              </template>
              <span v-else class="text-muted-foreground">—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="mt-1.5 flex flex-wrap items-center justify-between gap-1 text-[11px] text-muted-foreground">
      <span>{{ currency }}</span>
      <span v-if="columns.length > 1" class="inline-flex items-center gap-1.5">
        <i class="size-2 rounded-full bg-emerald-600" />{{ t('aurora.matrix.lowestAvailable') }}
      </span>
    </div>
    <p v-if="note" class="mt-1 text-xs text-muted-foreground">{{ note }}</p>
  </div>
</template>

<style scoped>
.au-prices { border-collapse: separate; border-spacing: 0; }
.au-prices th { padding: 5px 3px; font-weight: 500; overflow-wrap: anywhere; }
.au-prices th:first-child { position: sticky; left: 0; z-index: 2; background: var(--au-bg-surface); text-align: left; width: 24%; min-width: 62px; max-width: 132px; }
.au-prices tbody th { font-weight: 700; }
.au-prices td { padding: 3px; min-width: 64px; }
.price-option { position: relative; width: 100%; min-height: 44px; padding: 4px; border-radius: 11px; background: var(--au-bg-subtle); font-weight: 600; }
.price-option.lowest { background: var(--au-emerald-soft); color: var(--au-emerald); }
.price-option.selected, .price-option:enabled:hover { background: var(--au-brand-soft); color: var(--au-brand); box-shadow: inset 0 0 0 1.5px currentColor; }
.price-option:disabled { opacity: .55; text-decoration: line-through; cursor: not-allowed; }
@media (max-width: 374px) {
  .au-prices td { padding: 3px 2px; min-width: 57px; }
  .price-option { padding: 2px; font-size: 11px; }
}
</style>
