<template>
  <div class="@container">
    <div class="success-banner relative isolate overflow-hidden rounded-2xl p-4 @min-[19rem]:p-5 @lg:px-8 @lg:py-7">
      <div class="@2xl:w-2/3">
        <h3 class="text-balance text-lg font-bold leading-snug tracking-tight @min-[19rem]:text-xl @lg:text-2xl @3xl:text-3xl">
          <i18n-t v-if="tier && tier !== 'credits'" keypath="hostedRecharge.success.subscription" scope="global">
            <template #tier><span class="text-green-600 dark:text-emerald-400">{{ tier }}</span></template>
          </i18n-t>
          <template v-else>{{ t(tier === 'credits' ? 'hostedRecharge.success.credits' : 'hostedRecharge.success.title') }}</template>
        </h3>
        <p class="mt-1.5 text-pretty text-sm leading-relaxed text-zinc-600 dark:text-emerald-50/80 @lg:text-base">
          {{ t(tier === 'credits' ? 'hostedRecharge.success.coding' : 'hostedRecharge.success.prompt') }}
        </p>
        <Button as-child class="group mt-5 h-11 rounded-full bg-zinc-950 px-5 font-semibold text-white hover:bg-zinc-800 dark:bg-white dark:text-zinc-950 dark:hover:bg-emerald-50 @lg:px-6 @lg:text-base">
          <a href="https://chatgpt.com/" target="_blank" rel="noopener noreferrer">
            {{ t('hostedRecharge.success.open') }}
            <ArrowUpRight class="motion-safe:transition-transform motion-safe:group-hover:translate-x-0.5 motion-safe:group-hover:-translate-y-0.5" aria-hidden="true" />
          </a>
        </Button>
      </div>

      <svg viewBox="0 0 440 190" fill="none" aria-hidden="true"
        class="pointer-events-none absolute bottom-4 right-0 -z-10 w-1/3 select-none @min-[17rem]:bottom-2 @min-[17rem]:w-1/2 @2xl:bottom-1/2 @2xl:right-[3%] @2xl:w-[40%] @2xl:max-w-[480px] @2xl:translate-y-1/2">
        <path d="M6 155C86 171 172 141 161 102C151 69 104 98 131 130C153 156 227 139 264 110"
          stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-dasharray="6 7" class="text-emerald-500/70" />
        <g class="drop-shadow-[0_12px_12px_rgba(16,185,129,0.23)]">
          <path d="M224 68 409 20 271 91Z" fill="#f8fefc" />
          <path d="m271 91-5 39 143-110Z" fill="#79e6b4" />
          <path d="m266 130 20-32 36 3Z" fill="#12b57a" />
          <path d="M409 20 286 98 340 121Z" fill="#fff" />
        </g>
        <path d="M204 69q1 13 13 14-12 1-13 14-1-13-13-14 12-1 13-14Z" fill="#64e2b1" />
        <path d="M254 24q1 11 11 12-10 1-11 12-1-11-11-12 10-1 11-12ZM400 107q1 9 9 10-8 1-9 10-1-9-9-10 8-1 9-10Z" fill="#efc454" />
      </svg>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ArrowUpRight } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import type { HostedRechargeTier } from '../utils/orderPresentation'

defineProps<{ tier: HostedRechargeTier }>()
const { t } = useI18n()
</script>

<style scoped>
.success-banner {
  background: radial-gradient(ellipse at 84% 65%, #bff9de, transparent 48%),
    linear-gradient(110deg, #f1fcf6, #e4fcf1);
}

.dark .success-banner {
  background: radial-gradient(ellipse at 84% 65%, #105c45, transparent 50%),
    linear-gradient(110deg, #12241f, #0b332a);
}
</style>
