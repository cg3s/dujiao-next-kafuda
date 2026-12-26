<script setup lang="ts">
import { ChevronRight, CircleDollarSign, KeyRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import type { RefundPolicy } from '@/utils/refundGuidance'

defineProps<{ hosted: boolean; policy?: RefundPolicy }>()
const { t } = useI18n()
</script>

<template>
  <div class="min-w-0 text-xs leading-relaxed [overflow-wrap:anywhere] sm:text-[13px]">
    <div class="flex items-start gap-2 py-2">
      <KeyRound class="mt-0.5 size-4 shrink-0 text-emerald-700 dark:text-emerald-400" aria-hidden="true" />
      <div class="min-w-0 space-y-1.5">
        <p class="font-semibold">{{ t(hosted ? 'spotlight.card.sessionNotice' : 'spotlight.card.authorizationNotice') }}</p>
        <p class="text-foreground/75">{{ t(hosted ? 'spotlight.card.sessionPrivacy' : 'spotlight.card.authorizationPrivacy') }}</p>
      </div>
    </div>
    <details v-if="policy" class="group">
      <summary class="flex min-h-11 cursor-pointer list-none items-center gap-2 rounded-lg font-semibold hover:text-emerald-700 dark:hover:text-emerald-300 [&::-webkit-details-marker]:hidden">
        <CircleDollarSign class="size-4 shrink-0 text-emerald-700 dark:text-emerald-400" aria-hidden="true" />
        {{ t('refundGuidance.title') }}
        <ChevronRight class="ml-auto size-4 shrink-0 text-muted-foreground group-open:rotate-90" aria-hidden="true" />
      </summary>
      <div class="space-y-2 rounded-xl bg-secondary/60 px-3 py-2.5 text-foreground/80" aria-live="polite" aria-atomic="true">
        <p>{{ t(`refundGuidance.${policy === 'split' ? 'online' : policy}.detail`) }}</p>
        <p v-if="policy === 'split'">{{ t('refundGuidance.balance.detail') }}</p>
      </div>
    </details>
  </div>
</template>
