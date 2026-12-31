<template>
  <div class="au-card overflow-hidden">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-3.5 sm:px-5">
      <div class="flex items-center gap-2">
        <span class="h-2 w-2 rounded-full bg-emerald-500" />
        <h2 class="text-sm font-bold text-foreground">{{ title }}</h2>
      </div>
      <span class="text-[11px] font-medium text-muted-foreground">{{ t('aurora.matrix.clickHint') }}</span>
    </div>

    <!-- Service Tabs -->
    <div v-if="tabs.length > 1" class="flex items-center gap-1.5 overflow-x-auto border-b border-border bg-secondary/40 px-4 py-2.5 sm:px-5">
      <button
        v-for="tab in tabs"
        :key="tab.key"
        type="button"
        class="inline-flex shrink-0 items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-semibold transition-all"
        :class="activeTabKey === tab.key
          ? 'au-btn-gradient shadow-xs'
          : 'border border-border bg-card text-muted-foreground hover:text-foreground'"
        @click="selectTab(tab.key)"
      >
        <span>{{ tab.label }}</span>
        <span
          v-if="tab.regions.length > 1"
          class="rounded-full px-1.5 py-0.5 text-[10px]"
          :class="activeTabKey === tab.key ? 'bg-white/20 text-white' : 'bg-secondary text-muted-foreground'"
        >
          {{ t('aurora.matrix.regionCount', { count: tab.regions.length }) }}
        </span>
      </button>
    </div>

    <!-- Table Body -->
    <div v-if="activeTab" class="overflow-x-auto">
      <table class="w-full text-left border-collapse">
        <thead>
          <tr class="border-b border-border bg-secondary/25 text-[11px] font-semibold text-muted-foreground">
            <th class="px-4 py-2.5 sm:px-5">{{ t('aurora.matrix.planCol') }}</th>
            <th
              v-for="region in activeTab.regions"
              :key="region.code"
              class="px-2.5 py-2.5 text-right whitespace-nowrap sm:px-3.5"
            >
              {{ region.label }}
            </th>
          </tr>
        </thead>
        <tbody class="divide-y divide-border/70 text-xs">
          <!-- Subscription Group Label -->
          <tr v-if="activeTab.subscriptionRows.length && activeTab.creditRows.length" class="bg-secondary/20">
            <td :colspan="activeTab.regions.length + 1" class="px-4 py-1.5 text-[11px] font-semibold text-muted-foreground sm:px-5">
              {{ t('aurora.matrix.subscriptions') }}
            </td>
          </tr>

          <tr
            v-for="row in activeTab.subscriptionRows"
            :key="`sub-${row.key}`"
            class="transition-colors hover:bg-secondary/35"
          >
            <td class="px-4 py-2.5 font-medium text-foreground sm:px-5">{{ row.label }}</td>
            <td
              v-for="region in activeTab.regions"
              :key="`${row.key}-${region.code}`"
              class="px-2 py-2 text-right sm:px-3"
            >
              <button
                v-if="row.cells[region.code]"
                :disabled="!row.cells[region.code]!.available"
                type="button"
                class="inline-flex items-center justify-end gap-1 rounded-lg px-2 py-1 font-mono text-xs font-bold transition-all"
                :class="row.cells[region.code]!.isLowest
                  ? 'bg-emerald-500/12 text-emerald-700 ring-1 ring-emerald-500/30 hover:bg-emerald-500/20 dark:text-emerald-300'
                  : 'text-foreground hover:bg-primary/10 hover:text-primary'"
                @click="emit('select-cell', row.cells[region.code]!)"
              >
                <span>{{ formatPrice(row.cells[region.code]!.price, currency) }}</span>
                <span
                  v-if="row.cells[region.code]!.isLowest && activeTab.regions.length > 1"
                  class="hidden rounded bg-emerald-600 px-1 py-0.5 text-[9px] font-bold leading-none text-white sm:inline"
                >
                  {{ t('aurora.matrix.lowest') }}
                </span>
              </button>
              <span v-else class="text-muted-foreground/40">—</span>
            </td>
          </tr>

          <!-- Collapsible Credits Section -->
          <template v-if="activeTab.creditRows.length">
            <tr v-if="activeTab.collapsibleCredits && !creditsExpanded && activeTab.subscriptionRows.length">
              <td :colspan="activeTab.regions.length + 1" class="px-4 py-2 text-center sm:px-5">
                <button
                  type="button"
                  class="inline-flex items-center gap-1 rounded-full border border-border bg-secondary/50 px-3 py-1 text-[11px] font-semibold text-muted-foreground hover:border-primary/40 hover:text-primary"
                  @click="creditsExpanded = true"
                >
                  <span>{{ t('aurora.matrix.expandMore', { count: activeTab.creditRows.length }) }}</span>
                  <ChevronDown class="h-3.5 w-3.5" />
                </button>
              </td>
            </tr>
            <template v-else>
              <tr class="bg-secondary/20">
                <td :colspan="activeTab.regions.length + 1" class="px-4 py-1.5 text-[11px] font-semibold text-muted-foreground sm:px-5">
                  <div class="flex items-center justify-between">
                    <span>{{ t('aurora.matrix.credits') }}</span>
                    <button
                      v-if="activeTab.collapsibleCredits && activeTab.subscriptionRows.length"
                      type="button"
                      class="inline-flex items-center gap-0.5 text-[11px] font-medium text-primary hover:underline"
                      @click="creditsExpanded = false"
                    >
                      <span>{{ t('aurora.matrix.collapse') }}</span>
                      <ChevronUp class="h-3 w-3" />
                    </button>
                  </div>
                </td>
              </tr>
              <tr
                v-for="row in activeTab.creditRows"
                :key="`cred-${row.key}`"
                class="transition-colors hover:bg-secondary/35"
              >
                <td class="px-4 py-2.5 font-medium text-foreground sm:px-5">{{ row.label }}</td>
                <td
                  v-for="region in activeTab.regions"
                  :key="`${row.key}-${region.code}`"
                  class="px-2 py-2 text-right sm:px-3"
                >
                  <button
                    v-if="row.cells[region.code]"
                    :disabled="!row.cells[region.code]!.available"
                    type="button"
                    class="inline-flex items-center justify-end gap-1 rounded-lg px-2 py-1 font-mono text-xs font-bold transition-all"
                    :class="row.cells[region.code]!.isLowest
                      ? 'bg-emerald-500/12 text-emerald-700 ring-1 ring-emerald-500/30 hover:bg-emerald-500/20 dark:text-emerald-300'
                      : 'text-foreground hover:bg-primary/10 hover:text-primary'"
                    @click="emit('select-cell', row.cells[region.code]!)"
                  >
                    <span>{{ formatPrice(row.cells[region.code]!.price, currency) }}</span>
                    <span
                      v-if="row.cells[region.code]!.isLowest && activeTab.regions.length > 1"
                      class="hidden rounded bg-emerald-600 px-1 py-0.5 text-[9px] font-bold leading-none text-white sm:inline"
                    >
                      {{ t('aurora.matrix.lowest') }}
                    </span>
                  </button>
                  <span v-else class="text-muted-foreground/40">—</span>
                </td>
              </tr>
            </template>
          </template>
        </tbody>
      </table>
    </div>
    <div v-else class="px-5 py-10 text-center text-xs text-muted-foreground">
      {{ t('aurora.matrix.empty') }}
    </div>

    <!-- Footer -->
    <div class="flex flex-wrap items-center justify-between gap-2 border-t border-border bg-secondary/20 px-4 py-2.5 sm:px-5">
      <span v-if="resolvedFooterNote" class="inline-flex items-center gap-1.5 text-[11px] font-medium text-emerald-700 dark:text-emerald-300">
        <ShieldCheck class="h-3.5 w-3.5 shrink-0" />
        <span>{{ resolvedFooterNote }}</span>
      </span>
      <RouterLink
        to="/products"
        class="ml-auto inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline"
      >
        <span>{{ t('aurora.matrix.allProducts') }}</span>
        <ArrowRight class="h-3.5 w-3.5" />
      </RouterLink>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, ChevronDown, ChevronUp, ShieldCheck } from 'lucide-vue-next'
import type { AuroraMatrixCell, AuroraMatrixTab } from '../utils/pricingMatrix'

const props = defineProps<{
  title: string
  footerNote?: string
  tabs: AuroraMatrixTab[]
  currency: string
  formatPrice: (amount: unknown, currency: string) => string
}>()

const emit = defineEmits<{
  (e: 'select-cell', cell: AuroraMatrixCell): void
}>()

const { t } = useI18n()
const resolvedFooterNote = computed(() => {
  const custom = typeof props.footerNote === 'string' ? props.footerNote.trim() : ''
  return custom || t('aurora.matrix.noExtraFeeHint')
})
const activeTabKey = ref('')
const creditsExpanded = ref(false)

watch(
  () => props.tabs,
  (list) => {
    if (!list.length) {
      activeTabKey.value = ''
      return
    }
    if (!list.some((tab) => tab.key === activeTabKey.value)) {
      activeTabKey.value = list[0]!.key
      creditsExpanded.value = false
    }
  },
  { immediate: true },
)

const activeTab = computed(() => props.tabs.find((tab) => tab.key === activeTabKey.value) || props.tabs[0] || null)

const selectTab = (key: string) => {
  activeTabKey.value = key
  creditsExpanded.value = false
}
</script>

<style scoped>
button:disabled { opacity: .55; cursor: not-allowed; text-decoration: line-through; }
th:first-child, td:first-child:not([colspan]) { position: sticky; left: 0; background: var(--au-bg-surface); }
</style>
