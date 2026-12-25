<template>
  <RouterLink v-if="findOnly && showPlaza" :to="plazaPath"
    class="mr-4 mt-5 inline-flex min-h-11 items-center gap-2 rounded-full bg-foreground px-4 text-sm font-semibold text-background">
    <UsersRound class="size-4" />{{ t('groupBuy.plaza') }}<ArrowUpRight class="size-4" />
  </RouterLink>
  <details v-else-if="offer && !findOnly && checkout" class="rounded-2xl bg-emerald-500/7 px-3 text-sm text-emerald-800 dark:text-emerald-200">
    <summary class="flex min-h-11 cursor-pointer list-none items-center gap-2 py-2">
      <UsersRound class="size-5 shrink-0" />
      <span class="flex-1 font-semibold">{{ t('groupBuy.afterDelivery') }}</span>
      <ChevronDown class="size-4 shrink-0" />
    </summary>
    <GroupRules :offer="offer" class="pb-3" />
    <div class="flex flex-wrap gap-x-4 border-t border-current/10">
      <RouterLink :to="campaignRoute(offer.campaign_id, skuId)" class="inline-flex min-h-11 items-center gap-1 font-semibold">
        {{ t('groupBuy.details') }}<ArrowUpRight class="size-4" />
      </RouterLink>
      <RouterLink v-if="!auth.isAuthenticated" :to="loginLink" class="inline-flex min-h-11 items-center">{{ t('groupBuy.login') }}</RouterLink>
    </div>
  </details>
  <RouterLink v-else-if="publicJoinDeal && !findOnly && !checkout" :to="campaignRoute(publicJoinDeal.campaignId, skuId)"
    class="group flex min-h-12 items-center gap-2.5 rounded-[14px] border border-emerald-500/25 bg-emerald-500/7 px-3 py-2 text-left transition-colors hover:border-emerald-500/45 hover:bg-emerald-500/12 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/60 focus-visible:ring-offset-2 dark:border-emerald-400/25 dark:bg-emerald-500/12 dark:hover:border-emerald-400/45">
    <span class="relative flex shrink-0 -space-x-1.5" aria-hidden="true">
      <span class="flex size-6 items-center justify-center rounded-full border-2 border-card bg-emerald-600 text-white">
        <UsersRound class="size-3" />
      </span>
      <span class="flex size-6 items-center justify-center rounded-full border-2 border-card bg-emerald-100 text-[11px] font-bold text-emerald-700 dark:bg-emerald-900 dark:text-emerald-200">
        +
      </span>
      <span class="absolute -right-0.5 -top-0.5 size-2 rounded-full border border-card bg-emerald-500 motion-safe:animate-pulse" />
    </span>
    <span class="min-w-0 flex-1">
      <span class="block text-xs font-semibold leading-snug text-emerald-950 dark:text-emerald-100 sm:text-[13px]">
        {{ t('groupBuy.activeDealsCount', { count: publicJoinDeal.count }, publicJoinDeal.count) }}
      </span>
      <i18n-t keypath="groupBuy.joinSaveMax" scope="global" tag="span"
        class="mt-0.5 block text-[11.5px] text-emerald-700 tabular-nums dark:text-emerald-300">
        <template #amount><strong class="font-bold">¥{{ publicJoinDeal.maxSaving }}</strong></template>
      </i18n-t>
    </span>
    <span class="inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-full bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white shadow-xs transition-colors group-hover:bg-emerald-700 dark:bg-emerald-500 dark:group-hover:bg-emerald-400">
      {{ t('groupBuy.joinAction') }}
      <ArrowRight class="size-3 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
    </span>
  </RouterLink>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { ArrowRight, ArrowUpRight, ChevronDown, UsersRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useUserAuthStore } from '@/stores/userAuth'
import { useGroupOfferHint } from '@/composables/useGroupOfferHint'
import { resolvePublicGroupJoinBanner } from '@/utils/groupBuy'
import { campaignRoute, plazaPath } from '@/utils/groupBuyLink'
import GroupRules from './GroupRules.vue'

const props = defineProps<{
  productId?: number
  skuId?: number
  findOnly?: boolean
  checkout?: boolean
  variantLabel?: (id: number) => string | undefined
}>()
const { t } = useI18n()
const auth = useUserAuthStore()
const route = useRoute()
const loginLink = computed(() => ({ path: '/auth/login', query: { redirect: route.fullPath } }))
const { showPlaza, offer, publicGroups, publicTotal } = useGroupOfferHint(props)
const publicJoinDeal = computed(() => resolvePublicGroupJoinBanner(publicGroups.value, publicTotal.value))
</script>
