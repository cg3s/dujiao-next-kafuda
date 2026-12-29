<script setup lang="ts">
import { computed, inject, onMounted, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, CalendarCheck, CalendarDays, CircleCheck, CircleHelp, Gift, ShieldCheck, X, Zap } from 'lucide-vue-next'
import { DialogRoot, DialogPortal, DialogContent, DialogOverlay, DialogDescription, DialogTitle } from 'reka-ui'
import { ApiRequestError } from '@/api/client'
import { pointsAPI, type PointsCampaign, type PointsCard } from '@/api/points'
import { pointsKey, usePointsSummary } from '@/composables/usePointsSummary'
import { queryChoice, queryFlag, usePageState } from '@/composables/usePageQuery'
import { toast } from '@/composables/useToast'
import { useUserAuthStore } from '@/stores/userAuth'
import { currentUserToken, isMemberView } from '@/utils/memberView'
import { getImageUrl } from '@/utils/image'
import { campaignOffer, earningRules, pointsName, pointsPeriod } from '@/utils/points'
import SmartImage from '@/components/SmartImage.vue'
import PointsHistory from '@/components/points/PointsHistory.vue'
import PointsRules from '@/components/points/PointsRules.vue'
import PointsRedeem from '@/components/points/PointsRedeem.vue'
import PointsCardSecret from '@/components/points/PointsCardSecret.vue'
import coin from '@/components/points/pointsCoin.svg'
import gift from '@/components/points/pointsGift.svg'

const props = defineProps<{ preview?: boolean }>()
const { t, locale } = useI18n()
const router = useRouter()
const auth = useUserAuthStore()
const readOnly = isMemberView()
const { summary, bonus, methods, failed, visible, refresh } = inject(pointsKey, null) ?? usePointsSummary(() => true)
const signupMethods = computed(() => methods.value.map(key => t('points.methods.' + key)).join(' / '))
const rules = computed(() => earningRules(summary.value))
const checkin = computed(() => !props.preview && summary.value?.verified
  ? rules.value.find(rule => rule.kind === 'checkin') : undefined)
const checking = ref(false)
const tabs = ['shop', 'cards', 'ledger'] as const
const tab = ref<typeof tabs[number]>('shop')
const balance = computed(() => summary.value?.balance ?? 0)
const offers = computed(() => {
  const data = summary.value
  if (!data?.enabled) return []
  return data.campaigns.map(campaign => campaignOffer(campaign, data, !!props.preview))
})
const modal = shallowRef<'rules' | { card: PointsCard } | { campaign: PointsCampaign; balance: number }>()
const locked = ref(false)
const showRules = computed({
  get: () => modal.value === 'rules',
  set: (open: boolean) => {
    if (open && !modal.value) modal.value = 'rules'
    if (!open && modal.value === 'rules') modal.value = undefined
  },
})
if (!props.preview) usePageState({ tab: queryChoice(tab, tabs) })
usePageState({ rules: queryFlag(showRules) })
const memberLogin = { path: '/auth/login', query: { redirect: '/me/points' } }
// The social signup buttons are on the login page. The registration form is email-only.
const signupLink = computed(() => bonus.value && methods.value.every(key => key === 'email')
  ? { path: '/auth/register', query: memberLogin.query }
  : memberLogin)

function selectTab(next: typeof tab.value) {
  if (props.preview && next !== 'shop') return void router.push(memberLogin)
  modal.value = undefined
  tab.value = next
  void refresh()
}

function act(offer: ReturnType<typeof campaignOffer>) {
  if (failed.value || !offer.canAct) return
  if (offer.action === 'viewAll') return selectTab('cards')
  if (offer.action === 'verifyAction') return void router.push('/me/security')
  if (offer.action === 'login') return void router.push(memberLogin)
  // Keep the quote the customer actually confirmed, even if the catalog refreshes.
  modal.value = { campaign: offer.campaign, balance: balance.value }
}

function close() {
  if (!locked.value) modal.value = undefined
}

async function checkInToday() {
  if (checking.value || !checkin.value || summary.value?.checked_in) return
  if (readOnly) {
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  const token = auth.token
  const current = () => !!panel.value && auth.token === token && currentUserToken() === token
  checking.value = true
  try {
    const result = await pointsAPI.checkin(token)
    if (!current() || !summary.value) return
    summary.value = { ...summary.value, checked_in: result.checked_in, balance: result.balance, debt: result.debt }
    if (result.awarded) toast.success(t('points.checkedReward', { n: result.awarded }, result.awarded))
    else toast.info(t('points.checked'))
  } catch (e) {
    if (current()) toast.error(e instanceof ApiRequestError && e.kind === 'business' ? e.message : t('points.checkinFailed'))
  } finally {
    if (current()) {
      checking.value = false
      void refresh()
    }
  }
}

watch([summary, tab], ([data]) => {
  if (!data) return
  if (!visible.value) void router.replace(props.preview ? '/products' : '/me/orders')
  else if (!data.enabled && tab.value === 'shop') tab.value = 'cards'
}, { immediate: true })
watch(() => auth.token, () => {
  checking.value = false
  locked.value = false
  modal.value = undefined
  tab.value = 'shop'
}, { flush: 'sync' })

// Recheck the server's daily allowance at midnight UTC+8 if this tab stays open.
watch(() => checkin.value && summary.value?.checked_in, (done, _, cleanup) => {
  if (!done) return
  const day = 86400000
  const timer = window.setTimeout(refresh, day - (Date.now() + 8 * 3600000) % day + 1000)
  cleanup(() => window.clearTimeout(timer))
}, { immediate: true })

// Direct links from the menu and signup land below a tall mobile account navigation.
const panel = ref<HTMLElement>()
watch(() => visible.value && panel.value, element => {
  if (!element || props.preview || window.scrollY > 0 || !window.matchMedia('(width < 64rem)').matches) return
  element.scrollIntoView({ block: 'start', behavior: 'instant' })
}, { flush: 'post' })

function resume() {
  if (!document.hidden && !locked.value) void refresh()
}
onMounted(() => {
  if (summary.value) void refresh()
  document.addEventListener('visibilitychange', resume)
})
onScopeDispose(() => document.removeEventListener('visibilitychange', resume))
</script>

<template>
  <section ref="panel" class="@container min-w-0 scroll-mt-[calc(5rem+var(--member-view-height,0px))] text-foreground" :class="{ 'mx-auto w-full max-w-4xl px-4 pt-24 pb-16': preview }">
    <header class="mb-4 flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-[22px] font-bold tracking-tight">{{ t('points.title') }}</h2>
      <button v-if="visible" type="button" class="flex min-h-11 items-center gap-1.5 text-sm font-medium text-ink-secondary hover:text-foreground"
        @click="modal = 'rules'; refresh()"><CircleHelp class="size-4" aria-hidden="true" />{{ t('points.rules') }}</button>
    </header>
    <div v-if="failed" role="alert" class="mb-4 rounded-xl border bg-card px-4 text-sm">
      {{ t('points.loadFailed') }}
      <button type="button" class="min-h-11 px-2 font-semibold underline" @click="refresh">{{ t('points.retry') }}</button>
    </div>
    <p v-else-if="!summary" role="status" class="py-8 text-center text-sm text-ink-secondary">{{ t('common.loading') }}</p>
    <template v-if="visible && summary">
      <div class="points-hero relative isolate flex min-h-40 items-center overflow-hidden rounded-[21px] p-5 text-white @lg:min-h-[180px] @lg:px-7">
        <img :src="coin" alt="" class="pointer-events-none absolute top-1/2 right-[-8%] -z-10 h-full w-[58%] -translate-y-1/2 object-contain @lg:right-1 @lg:w-[48%]" />
        <div class="max-w-[65%] space-y-2.5">
          <p class="flex items-center gap-1.5 text-sm font-medium text-emerald-50/90">
            <Zap aria-hidden="true" class="size-4 fill-[#ffd263] text-[#ffd263]" />
            {{ t(preview ? bonus ? 'points.registration' : 'points.member' : 'points.balance') }}
          </p>
          <p v-if="!preview || bonus" class="flex flex-wrap items-baseline gap-x-2 font-semibold">
            <strong class="break-all text-[42px] leading-none tracking-tight tabular-nums @lg:text-[54px]">{{ (preview ? bonus : balance).toLocaleString(locale) }}</strong>
            {{ t('points.unitName') }}
          </p>
          <template v-if="preview">
            <p v-if="bonus" class="text-xs text-emerald-50/90">{{ t('points.signup', { n: bonus, methods: signupMethods }) }}</p>
            <RouterLink :to="signupLink"
              class="inline-flex min-h-10 items-center gap-2 rounded-full bg-white px-4 text-sm font-bold text-[#0a5a46]">
              {{ t(bonus ? 'auth.register.create' : 'auth.login.submit') }}<ArrowRight class="size-4" />
            </RouterLink>
          </template>
          <button v-else-if="checkin" type="button" :disabled="checking || summary.checked_in" :aria-busy="checking"
            class="inline-flex min-h-11 max-w-full flex-wrap items-center justify-center gap-x-2 gap-y-0.5 rounded-full px-4 py-2 text-sm font-bold disabled:cursor-not-allowed"
            :class="summary.checked_in ? 'bg-white/12 text-emerald-50/90' : 'bg-white text-[#0a5a46] shadow-md enabled:hover:bg-emerald-50'"
            @click="checkInToday">
            <CalendarCheck class="size-4 shrink-0" aria-hidden="true" />
            {{ t(summary.checked_in ? 'points.checked' : checking ? 'common.loading' : 'points.signInToday') }}
            <span v-if="!summary.checked_in && !checking" class="tabular-nums text-[#0c7c59]">+{{ checkin.points.toLocaleString(locale) }}</span>
          </button>
          <div v-else class="flex items-start gap-1.5 text-xs leading-relaxed text-emerald-50/90 @lg:text-sm">
            <span v-if="!summary.enabled">{{ t('points.disabled') }}</span>
            <RouterLink v-else-if="!summary.verified" to="/me/security" class="underline underline-offset-4">{{ t('points.verify') }}</RouterLink>
            <template v-else-if="summary.registration_awarded">
              <CircleCheck class="mt-0.5 size-4 shrink-0 text-[#88edcd]" aria-hidden="true" />{{ t('points.awarded') }}
            </template>
            <span v-else>{{ t('points.member') }}</span>
          </div>
        </div>
      </div>
      <p v-if="!preview && summary.debt" class="mt-3 rounded-xl bg-amber-500/10 px-4 py-3 text-sm text-amber-900 dark:text-amber-200" role="status">
        {{ t('points.debt', { n: summary.debt.toLocaleString(locale) }) }}
      </p>

      <nav class="my-5 flex gap-x-4 overflow-x-auto border-b text-sm font-semibold @lg:gap-x-8 @lg:text-base" :aria-label="t('points.title')">
        <button v-for="key in tabs" :key="key" type="button" class="min-h-12 shrink-0 border-b-[3px] pb-1 transition-colors"
          :class="tab === key ? 'border-emerald-600 text-emerald-700 dark:border-emerald-400 dark:text-emerald-300' : 'border-transparent text-ink-secondary hover:text-foreground'"
          :aria-current="tab === key ? 'page' : undefined" @click="selectTab(key)">{{ t('points.' + key) }}</button>
      </nav>

      <template v-if="tab === 'shop'">
        <div v-if="offers.length" class="grid gap-4 @[720px]:gap-5" :class="{ '@[720px]:grid-cols-2': offers.length > 1 }">
          <article v-for="offer in offers" :key="offer.campaign.id" :aria-labelledby="'points-offer-' + offer.campaign.id"
            class="@container flex min-w-0 flex-col rounded-[20px] border bg-card p-4 shadow-sm @sm:p-5">
            <header class="flex flex-1 items-start gap-3 @md:gap-4">
              <div class="relative grid h-14 w-16 shrink-0 place-items-center rounded-2xl bg-gradient-to-br from-emerald-50 to-teal-50 dark:from-emerald-950/60 dark:to-teal-950/60 @sm:h-16 @sm:w-20">
                <SmartImage :src="getImageUrl(offer.image)" alt="" :adaptive-icon="false" img-class="absolute inset-0 size-full object-contain object-center p-1">
                  <template #fallback>
                    <img :src="gift" alt="" class="w-full scale-110" />
                  </template>
                </SmartImage>
              </div>
              <div class="my-auto min-w-0 space-y-2">
                <h3 :id="'points-offer-' + offer.campaign.id" class="text-base leading-snug font-bold text-balance [overflow-wrap:anywhere] @sm:text-lg">
                  {{ pointsName(offer.campaign.name, locale) }}
                </h3>
                <div class="flex flex-wrap items-center gap-x-2 gap-y-1.5 text-xs @sm:gap-x-3">
                  <span class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 font-semibold"
                    :class="offer.campaign.status === 'active' ? 'bg-[#e5f7ef] text-[#157456] dark:bg-[#163c34] dark:text-[#8ce8be]' : 'bg-secondary text-ink-secondary'">
                    <span aria-hidden="true" class="size-1.5 rounded-full bg-current"></span>
                    {{ t('points.' + offer.campaign.status) }}
                  </span>
                  <span class="inline-flex items-center gap-1.5 text-ink-secondary">
                    <CalendarDays class="hidden size-3.5 shrink-0 @sm:block" aria-hidden="true" />{{ pointsPeriod(offer.campaign, locale) }}
                  </span>
                </div>
              </div>
            </header>
            <div class="mt-5 space-y-2">
              <div class="flex flex-wrap justify-between gap-x-3 gap-y-1 text-xs text-ink-secondary tabular-nums @sm:text-sm">
                <span v-if="preview">{{ t('points.quota', { n: offer.campaign.per_user_limit }) }}</span>
                <span v-else>{{ t('points.claimed', { n: offer.campaign.claimed, max: offer.campaign.per_user_limit }) }}</span>
                <span>{{ t('points.stock', { remaining: offer.campaign.remaining_stock, total: offer.campaign.total_stock }) }}</span>
              </div>
              <div class="h-1.5 overflow-hidden rounded-full bg-secondary" aria-hidden="true">
                <div class="h-full rounded-full bg-gradient-to-r from-emerald-600 to-teal-400" :style="{ width: offer.stock + '%' }" />
              </div>
            </div>
            <footer class="mt-4 flex flex-wrap items-center justify-between gap-2 border-t pt-4">
              <i18n-t keypath="points.unit" scope="global" tag="span" class="text-sm font-semibold text-emerald-700 dark:text-emerald-300">
                <template #n><strong class="text-2xl tracking-tight tabular-nums @sm:text-[28px]">{{ offer.campaign.cost.toLocaleString(locale) }}</strong></template>
              </i18n-t>
              <button type="button" class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full bg-emerald-600 px-4 text-sm font-bold text-white transition-colors enabled:hover:bg-emerald-700 disabled:bg-secondary disabled:text-ink-secondary @sm:px-5"
                :aria-describedby="'points-offer-' + offer.campaign.id" :disabled="failed || !offer.canAct" @click="act(offer)">
                {{ t('points.' + offer.action) }}
                <ArrowRight v-if="offer.canAct && !failed" class="size-4" aria-hidden="true" />
              </button>
            </footer>
          </article>
        </div>
        <div v-else class="grid justify-items-center gap-3 rounded-[18px] border bg-card py-8 text-sm">
          <Gift aria-hidden="true" class="size-8 text-emerald-600/80 dark:text-emerald-400/80" />{{ t(summary.enabled ? 'points.empty' : 'points.disabled') }}
        </div>
        <p v-if="offers.length" class="mt-4 flex items-start gap-2 text-xs leading-relaxed text-ink-secondary @lg:text-sm">
          <ShieldCheck class="mt-0.5 size-4 shrink-0" aria-hidden="true" />{{ t('points.keep') }}
        </p>
      </template>
      <PointsHistory v-else :key="tab === 'ledger' && summary.checked_in ? 'checked-ledger' : tab" :tab="tab" :shop-available="summary.enabled" @show="readOnly ? toast.info(t('memberView.readOnlyAction')) : (modal = { card: $event })" @shop="selectTab('shop')" />

      <DialogRoot :open="!!modal" @update:open="!$event && close()">
        <DialogPortal>
          <DialogOverlay class="fixed inset-0 z-[10002] bg-black/40 backdrop-blur-sm" />
          <DialogContent class="fixed top-1/2 left-1/2 z-[10003] max-h-[90dvh] w-[calc(100%-2rem)] -translate-x-1/2 -translate-y-1/2 rounded-3xl border bg-card text-card-foreground shadow-xl"
            :class="modal === 'rules' ? 'flex max-w-[560px] flex-col overflow-hidden' : 'max-w-md overflow-y-auto p-5 sm:p-6'">
            <button type="button" class="absolute top-2 right-2 z-10 grid size-11 place-items-center rounded-full hover:bg-secondary focus-visible:outline-2 focus-visible:outline-inset focus-visible:outline-emerald-600 sm:top-3 sm:right-3" :aria-label="t('common.close')" :disabled="locked" @click="close"><X class="size-5" /></button>
            <PointsRules v-if="modal === 'rules'" :rules="rules" :bonus="bonus" :methods="signupMethods" :enabled="summary.enabled" />
            <template v-else-if="modal && 'card' in modal">
              <DialogTitle class="break-words pr-9 text-lg font-bold">{{ pointsName(modal.card.name, locale) }}</DialogTitle>
              <DialogDescription class="my-3 text-center text-sm text-ink-secondary">{{ t('points.viewCode') }}</DialogDescription>
              <PointsCardSecret :id="modal.card.id" />
            </template>
            <PointsRedeem v-else-if="modal" :campaign="modal.campaign" :balance="modal.balance"
              @lock="locked = $event" @refresh="refresh" @close="close" @records="selectTab('cards')" />
          </DialogContent>
        </DialogPortal>
      </DialogRoot>
    </template>
  </section>
</template>

<style scoped>
.points-hero {
  background: radial-gradient(ellipse 50% 170% at 79% 35%, #169870, #0b5a46 53%, transparent 87%),
    linear-gradient(112deg, #0b1815, #0a4638 85%, #0d5444);
}
/* The mobile auto-scroll would otherwise place the floating control over Redeem or View code. */
@media (width < 64rem) {
  :global(body:has(#personal-content .points-hero) .back-to-top) { display: none; }
}
</style>
