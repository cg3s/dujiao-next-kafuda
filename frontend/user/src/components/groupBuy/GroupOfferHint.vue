<template>
  <RouterLink v-if="findOnly && publicEnabled" :to="findLink"
    class="mr-4 mt-5 inline-flex min-h-11 items-center gap-2 rounded-full bg-foreground px-4 text-sm font-semibold text-background">
    <UsersRound class="size-4" />{{ t('groupBuy.find') }}<ArrowUpRight class="size-4" />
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
      <RouterLink v-if="publicEnabled && offer.allow_public" :to="findLink"
        class="inline-flex min-h-11 items-center gap-1 font-semibold hover:underline">
        {{ t('groupBuy.find') }}<ArrowUpRight class="size-4" aria-hidden="true" />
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
      <RouterLink v-if="publicEnabled && offer.allow_public" :to="findLink" class="inline-flex min-h-11 items-center gap-1 font-semibold">
        {{ t('groupBuy.find') }}<ArrowUpRight class="size-4" />
      </RouterLink>
      <RouterLink v-if="!auth.isAuthenticated" :to="loginLink" class="inline-flex min-h-11 items-center">{{ t('groupBuy.login') }}</RouterLink>
    </div>
  </details>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ArrowUpRight, ChevronDown, UsersRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useUserAuthStore } from '@/stores/userAuth'
import { groupBuyAPI } from '@/api/groupBuy'
import type { Offer } from '@/utils/groupBuy'
import { teamPath } from '@/utils/groupBuyLink'
import GroupRewardSummary from './GroupRewardSummary.vue'
import GroupRules from './GroupRules.vue'

const props = defineProps<{ productId?: number; skuId?: number; findOnly?: boolean; checkout?: boolean }>()
const { t } = useI18n()
const app = useAppStore()
const auth = useUserAuthStore()
const route = useRoute()
const loginLink = computed(() => ({ path: '/auth/login', query: { redirect: route.fullPath } }))
const publicEnabled = ref(false)
const offer = ref<Offer>()
const rulesId = useId()
const rulesOpen = ref(false)
const findLink = computed(() => ({ path: teamPath, query: { find: '1', product: props.productId, sku: props.skuId } }))
watch(() => [props.productId, props.skuId, app.isResellerTenant], (_, __, cleanup) => {
  offer.value = undefined
  publicEnabled.value = false
  rulesOpen.value = false
  if (app.isResellerTenant || (!props.findOnly && (!props.productId || !props.skuId))) return
  let current = true
  const timer = setTimeout(async () => {
    try {
      const data = await groupBuyAPI.offers(props.productId, props.skuId)
      if (!current || !data.enabled) return
      publicEnabled.value = data.public_enabled
      offer.value = data.items?.find(row => row.product_id === props.productId && row.sku_ids.includes(Number(props.skuId)))
    } catch { /* Marketing must never block a purchase. */ }
  }, 180)
  cleanup(() => { current = false; clearTimeout(timer) })
}, { immediate: true })
</script>
