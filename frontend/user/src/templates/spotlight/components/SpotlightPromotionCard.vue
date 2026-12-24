<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { RouteLocationRaw } from 'vue-router'
import { ChevronRight, TicketPercent } from 'lucide-vue-next'

defineProps<{ promotion: { name: string; hint: string; count: number; to: RouteLocationRaw } }>()
const { t } = useI18n()
</script>

<template>
  <RouterLink
    :to="promotion.to"
    class="group flex items-center gap-3 rounded-[15px] border border-emerald-600/15 bg-[var(--sp-emerald-soft)] px-3 py-2.5 text-emerald-800 transition-colors hover:border-emerald-500/50 dark:text-emerald-300"
  >
    <TicketPercent class="size-5 shrink-0 -rotate-12" />
    <div class="min-w-0 flex-1 border-l border-dashed border-current/25 pl-3">
      <div class="truncate text-[13px] font-semibold">{{ promotion.name }}</div>
      <div class="mt-0.5 text-xs leading-relaxed">{{ promotion.hint }}</div>
    </div>
    <span class="flex shrink-0 items-center gap-0.5 text-xs font-medium">
      {{ promotion.count > 1 ? t('spotlight.promotions.more', { count: promotion.count }) : t('spotlight.promotions.details') }}
      <ChevronRight class="size-3.5 transition-transform group-hover:translate-x-0.5" />
    </span>
  </RouterLink>
</template>
