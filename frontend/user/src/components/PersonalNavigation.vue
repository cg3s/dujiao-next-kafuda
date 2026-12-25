<script setup lang="ts">
import { computed } from 'vue'
import { ChevronRight } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import type { PersonalSection, PersonalSectionItem } from '../composables/usePersonalCenter'

const props = defineProps<{
  items: PersonalSectionItem[]
  current: PersonalSection
  unread: number
  availableCoupons?: number
}>()
const emit = defineEmits<{ select: [section: PersonalSection] }>()
const { t } = useI18n()

// Group only the entries allowed by the current tenant and feature settings.
const groups = computed(() => {
  const grouped = new Map<PersonalSectionItem['group'], PersonalSectionItem[]>()
  for (const item of props.items) {
    const entries = grouped.get(item.group)
    if (entries) entries.push(item)
    else grouped.set(item.group, [item])
  }
  return grouped
})
</script>

<template>
  <nav
    class="account-nav grid grid-cols-2 gap-2 rounded-[21px] border border-border/70 bg-card p-3.5 lg:flex lg:flex-col lg:gap-0 lg:p-3"
    :aria-label="t('personalCenter.title')"
  >
    <div v-for="[group, entries] in groups" :key="group" class="contents lg:flex lg:flex-col lg:gap-0.5">
      <h2 v-if="group !== 'overview'" class="mx-3.5 mt-3.5 mb-1 hidden text-xs font-medium tracking-wide text-ink-secondary/80 lg:block">
        {{ t('personalCenter.navGroups.' + group) }}
      </h2>
      <button
        v-for="item in entries"
        :key="item.key"
        type="button"
        :data-section="item.key"
        :aria-current="current === item.key ? 'page' : undefined"
        class="entry relative flex min-w-0 items-center font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-emerald-600 lg:min-h-10 lg:flex-row lg:justify-start lg:gap-3 lg:rounded-[11px] lg:px-3.5 lg:py-2 lg:text-left lg:text-sm"
        :class="{
          'col-span-2 mb-0.5 min-h-12 flex-row justify-start gap-2.5 rounded-[14px] px-4 text-[15px] font-semibold lg:mb-0': item.key === 'overview',
          'min-h-[74px] flex-col justify-center gap-1.5 rounded-[14px] px-2 py-2 text-[13px]': item.key !== 'overview',
          'lg:order-last': item.key === 'tickets',
          'col-span-2': items.length % 2 === 0 && item === items[items.length - 1],
        }"
        @click="emit('select', item.key)"
      >
        <component :is="item.icon" class="entry-icon size-[21px] shrink-0 lg:size-[18px]" :stroke-width="1.75" aria-hidden="true" />
        <span class="min-w-0 leading-snug [overflow-wrap:anywhere]">{{ t(item.label) }}</span>
        <span v-if="item.key === 'tickets' && unread"
          class="unread absolute top-2 right-2 min-w-5 rounded-full bg-emerald-600 px-1.5 text-center text-[11px] leading-5 font-semibold text-white lg:static lg:ml-auto">
          {{ unread }}
        </span>
        <span v-else-if="item.key === 'coupons' && availableCoupons"
          class="unread absolute top-2 right-2 min-w-5 rounded-full bg-amber-500 px-1.5 text-center text-[11px] leading-5 font-semibold text-white lg:static lg:ml-auto">
          {{ availableCoupons }}
        </span>
        <ChevronRight v-if="current === item.key" aria-hidden="true" class="hidden size-4 shrink-0 lg:block"
          :class="(item.key === 'tickets' && unread) || (item.key === 'coupons' && availableCoupons) ? '-ml-1' : 'ml-auto'" />
      </button>
    </div>
  </nav>
</template>

<style scoped>
.account-nav {
  --active-ink: #3654cd;
  --active-bg: #edf2ff;
  box-shadow: 0 12px 32px -10px rgb(20 37 83 / 8%), 0 2px 6px rgb(20 37 83 / 2%);
}
:global(.dark .account-nav) {
  --active-ink: #adc1ff;
  --active-bg: #293554;
}
.entry { color: var(--ui-text-secondary); }
.entry[data-section="overview"] { color: var(--ui-text-primary); }
.entry-icon { color: color-mix(in srgb, var(--ui-text-secondary) 70%, var(--ui-bg-elevated)); }
@media (hover: hover) {
  .entry:not([aria-current]):hover {
    color: var(--ui-text-primary);
    background: var(--ui-bg-soft);
  }
}
.entry[aria-current] {
  color: var(--active-ink);
  background: var(--active-bg);
  font-weight: 600;
}
.entry[aria-current] .entry-icon { color: inherit; }
.entry[aria-current]::before {
  content: '';
  position: absolute;
  background: currentColor;
  left: 0;
  width: 3px;
  height: 40%;
  border-radius: 3px;
}
@media (width < 64rem) {
  .entry:not([aria-current]) { background: color-mix(in srgb, var(--ui-bg-soft) 72%, var(--ui-bg-elevated)); }
  .entry[aria-current] { box-shadow: inset 0 0 0 1px color-mix(in srgb, currentColor 22%, transparent); }
  .entry[aria-current]::before { inset: 12px 12px auto auto; width: 6px; height: 6px; }
  .entry:has(.unread)::before { display: none; }
  [data-section="orders"] { --tint: #405dce; }
  [data-section="wallet"] { --tint: #10866d; }
  [data-section="coupons"] { --tint: #d97706; }
  [data-section="points"] { --tint: #ca7804; }
  [data-section="groupBuys"] { --tint: #b45309; }
  [data-section="vcards"] { --tint: #0e7490; }
  [data-section="tickets"] { --tint: #0a8d81; }
  [data-section="giftCard"] { --tint: #c45567; }
  [data-section="affiliate"] { --tint: #b96b18; }
  [data-section="reseller"] { --tint: #805abe; }
  [data-section="enterprise"] { --tint: #516bd8; }
  [data-section="security"] { --tint: #147c9d; }
  [data-section="api"] { --tint: #6e5cb5; }
  .entry-icon { color: var(--tint, #52678f); }
  :global(.dark .account-nav .entry:not([aria-current]) .entry-icon) { color: color-mix(in srgb, var(--tint, #52678f), white 45%); }
}
</style>
