<template>
  <RouterLink v-if="findOnly && showPlaza" :to="plazaPath"
    class="mr-4 mt-5 inline-flex min-h-11 items-center gap-2 rounded-full bg-foreground px-4 text-sm font-semibold text-background">
    <UsersRound class="size-4" />{{ t('groupBuy.plaza') }}<ArrowUpRight class="size-4" />
  </RouterLink>
  <details v-else-if="offer && !findOnly && checkout" class="rounded-2xl bg-indigo-500/7 px-3 text-sm text-indigo-800 dark:text-indigo-200">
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
  <RouterLink v-else-if="activeDeal && !findOnly && !checkout" :to="campaignRoute(activeDeal.campaignId, skuId)"
    class="group flex min-h-14 items-center gap-3 rounded-[14px] border border-indigo-500/25 bg-gradient-to-r from-indigo-50 via-violet-50/90 to-indigo-50/60 px-3 py-2.5 text-left transition-colors hover:border-indigo-500/45 hover:from-indigo-100/70 hover:to-indigo-50/80 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500/60 focus-visible:ring-offset-2 dark:border-indigo-400/25 dark:from-indigo-950/60 dark:via-violet-950/50 dark:to-indigo-950/40 dark:hover:border-indigo-400/45">
    <span class="relative flex shrink-0 -space-x-1.5" aria-hidden="true">
      <span class="flex size-7 items-center justify-center rounded-full border-2 border-card bg-indigo-500 text-white">
        <UsersRound class="size-3.5" />
      </span>
      <span class="flex size-7 items-center justify-center rounded-full border-2 border-card bg-indigo-100 text-xs font-bold text-indigo-700 dark:bg-indigo-900 dark:text-indigo-200">
        +
      </span>
      <span class="absolute -right-0.5 -top-0.5 size-2.5 rounded-full border-2 border-card bg-emerald-500 motion-safe:animate-pulse" />
    </span>
    <span class="min-w-0 flex-1">
      <span class="block text-[13px] font-semibold leading-snug text-indigo-950 dark:text-indigo-100">
        {{ t('groupBuy.activeDealsCount', { count: activeDeal.count }) }}
      </span>
      <i18n-t keypath="groupBuy.joinSaveMax" scope="global" tag="span"
        class="mt-0.5 block text-xs text-indigo-700 tabular-nums dark:text-indigo-300">
        <template #amount><strong class="font-bold">¥{{ activeDeal.maxSaving }}</strong></template>
      </i18n-t>
    </span>
    <span class="inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-full bg-indigo-600 px-3 py-1.5 text-xs font-semibold text-white shadow-xs transition-colors group-hover:bg-indigo-700 dark:bg-indigo-500 dark:group-hover:bg-indigo-400">
      {{ t('groupBuy.joinAction') }}
      <ArrowRight class="size-3 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
    </span>
  </RouterLink>
  <section v-else-if="alternatives.length" :aria-label="t('groupBuy.otherVariants')"
    class="divide-y divide-indigo-500/15 rounded-2xl border border-indigo-500/25 bg-indigo-500/7 text-sm text-indigo-800 dark:text-indigo-200">
    <RouterLink v-for="(item, index) in alternatives" :key="item.campaign" :to="campaignRoute(item.campaign, item.sku)"
      class="flex min-h-11 items-center gap-2.5 rounded-2xl px-3 py-2.5 hover:bg-indigo-500/5">
      <UsersRound class="size-5 shrink-0" :class="{ invisible: index > 0 }" aria-hidden="true" />
      <span class="min-w-0 flex-1">
        <strong v-if="index === 0" class="mb-0.5 block">{{ t('groupBuy.otherVariants') }}</strong>
        <span class="block text-balance break-words text-xs leading-relaxed text-foreground">{{ item.label }}</span>
      </span>
      <span class="inline-flex shrink-0 items-center gap-1 text-xs font-semibold">
        {{ t('groupBuy.viewVariants') }}<ArrowUpRight class="size-4" aria-hidden="true" />
      </span>
    </RouterLink>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { ArrowRight, ArrowUpRight, ChevronDown, UsersRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useUserAuthStore } from '@/stores/userAuth'
import { useGroupOfferHint } from '@/composables/useGroupOfferHint'
import { useLocalized } from '@/composables/useProduct'
import { resolveActiveGroupDeal } from '@/utils/groupBuy'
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
const { getLocalizedText } = useLocalized()
const auth = useUserAuthStore()
const route = useRoute()
const loginLink = computed(() => ({ path: '/auth/login', query: { redirect: route.fullPath } }))
const { showPlaza, offers, matchingOffers, offer, joinOnly } = useGroupOfferHint(props)
const activeDeal = computed(() => resolveActiveGroupDeal(matchingOffers.value, joinOnly.value))

const alternatives = computed(() => {
  if (props.findOnly || props.checkout || !props.skuId || activeDeal.value) return []
  const variantLabel = props.variantLabel
  return offers.value.flatMap(row => {
    const name = getLocalizedText(row.names) || row.name
    const options = variantLabel ? row.sku_ids.map(sku => ({ sku, label: variantLabel(sku) }))
      .filter(option => option.label !== undefined) : []
    const first = options[0]
    if (variantLabel && !first) return []
    const label = first?.label || name
    return [{
      campaign: row.campaign_id, sku: first?.sku,
      label: options.length > 1 ? t('groupBuy.variantCount', { label, count: options.length }) : label,
    }]
  })
})
</script>
