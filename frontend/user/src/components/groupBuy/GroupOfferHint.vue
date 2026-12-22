<template>
  <RouterLink v-if="findOnly && showPlaza" :to="plazaPath"
    class="mr-4 mt-5 inline-flex min-h-11 items-center gap-2 rounded-full bg-foreground px-4 text-sm font-semibold text-background">
    <UsersRound class="size-4" />{{ t('groupBuy.plaza') }}<ArrowUpRight class="size-4" />
  </RouterLink>
  <section v-else-if="offer && !findOnly && !checkout"
    class="rounded-2xl border border-indigo-500/25 bg-indigo-500/7 px-3 pt-3 text-sm text-indigo-800 dark:text-indigo-200">
    <div class="flex items-start gap-2.5">
      <UsersRound class="mt-0.5 size-5 shrink-0" aria-hidden="true" />
      <GroupRewardSummary :offer="offer" />
    </div>
    <p class="mt-1.5 text-[13px] leading-5 text-foreground">
      <RouterLink v-if="!auth.isAuthenticated" :to="loginLink" class="font-semibold text-indigo-700 underline underline-offset-2 dark:text-indigo-300">{{ t('groupBuy.guestHint') }}</RouterLink>
      <template v-else>{{ t('groupBuy.productHint') }}</template>
    </p>
    <div class="flex flex-wrap items-center justify-between gap-x-3">
      <button type="button" class="inline-flex min-h-11 items-center gap-1 text-xs font-medium hover:underline"
        :aria-expanded="rulesOpen" :aria-controls="rulesId" @click="rulesOpen = !rulesOpen">
        {{ t('groupBuy.rules') }}
        <ChevronDown class="size-3.5 motion-safe:transition-transform" :class="{ 'rotate-180': rulesOpen }" aria-hidden="true" />
      </button>
      <RouterLink :to="campaignRoute(offer.campaign_id, skuId)"
        class="inline-flex min-h-11 items-center gap-1 font-semibold hover:underline">
        {{ t('groupBuy.details') }}<ArrowUpRight class="size-4" aria-hidden="true" />
      </RouterLink>
    </div>
    <div v-show="rulesOpen" :id="rulesId" class="border-t border-indigo-500/15 py-3">
      <p class="mb-2 text-[13px]">{{ t('groupBuy.inviteTime', { hours: offer.invite_hours }) }}</p>
      <GroupRules :offer="offer" />
    </div>
  </section>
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
  <RouterLink v-else-if="joinOnly" :to="campaignRoute(joinOnly.campaign_id, skuId)"
    class="flex min-h-11 items-center gap-2.5 rounded-2xl border border-indigo-500/25 bg-indigo-500/7 px-3 py-2.5 text-sm text-indigo-800 hover:bg-indigo-500/12 dark:text-indigo-200">
    <UsersRound class="size-5 shrink-0" aria-hidden="true" />
    <span class="min-w-0 flex-1">
      <strong class="block">{{ t('groupBuy.openTeams') }}</strong>
      <span class="mt-0.5 block text-xs leading-relaxed text-foreground">{{ t('groupBuy.joinOnlyHint') }} {{ t(joinRuleKey(joinOnly)) }}</span>
    </span>
    <ArrowUpRight class="size-4 shrink-0" aria-hidden="true" />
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
import { computed, ref, useId, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ArrowUpRight, ChevronDown, UsersRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useUserAuthStore } from '@/stores/userAuth'
import { useGroupOfferHint } from '@/composables/useGroupOfferHint'
import { useLocalized } from '@/composables/useProduct'
import { joinRuleKey } from '@/utils/groupBuy'
import { campaignRoute, plazaPath } from '@/utils/groupBuyLink'
import GroupRewardSummary from './GroupRewardSummary.vue'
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
const { showPlaza, offers, offer, joinOnly } = useGroupOfferHint(props)
const alternatives = computed(() => {
  if (props.findOnly || props.checkout || !props.skuId || offer.value) return []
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
const rulesId = useId()
const rulesOpen = ref(false)
watch([() => props.productId, () => props.skuId], () => { rulesOpen.value = false })
</script>
