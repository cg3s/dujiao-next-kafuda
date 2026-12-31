<script setup lang="ts">
import { isMemberView } from '../utils/memberView'
import TicketServiceAction from '@/components/ticket/TicketServiceAction.vue'
import PromotionPosterDialog from '@/components/PromotionPosterDialog.vue'
import { lotteryGrid, lotteryPromotion } from '@/utils/lotteryPromotion'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { queryChoice, queryFlag, queryPage, usePageState } from '../composables/usePageQuery'
import { createReusableTemplate, useMediaQuery } from '@vueuse/core'
import {
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronUp,
  Copy,
  Gift,
  KeyRound,
  ShoppingBag,
  Smile,
  Sparkles,
  Ticket,
  Trophy,
  Wallet,
  X,
} from 'lucide-vue-next'
import { lotteryAPI } from '../api'
import { lotteryGrantSourceKey } from '../api/lottery'
import type {
  LotteryDrawResult,
  LotteryGrantItem,
  LotteryPrizePublic,
  LotteryPublicCampaign,
  LotteryRecordItem,
  LotteryUserCampaign,
  LotteryWinnerTickerItem,
} from '../api/lottery'
import { useAppStore } from '../stores/app'
import { useUserAuthStore } from '../stores/userAuth'
import { useLotteryEntry } from '../composables/useLotteryEntry'
import { getActiveTemplate } from '../templates/registry'
import giftArt from '../templates/spotlight/assets/lottery-gift.svg'
import mintGiftArt from '../templates/spotlight/assets/lottery-gift-mint.svg'
import thanksArt from '../templates/spotlight/assets/lottery-thanks.svg'
import coinArt from '../templates/spotlight/assets/lottery-coin.svg'
import couponArt from '../templates/spotlight/assets/lottery-coupon.svg'

const { t, locale } = useI18n()
const router = useRouter()
const appStore = useAppStore()
const userAuthStore = useUserAuthStore()
const lotteryEntry = useLotteryEntry()
const narrow = useMediaQuery('(max-width: 1023px)')
const spotlight = computed(() => getActiveTemplate() === 'spotlight')
const mobileSpotlight = computed(() => narrow.value && (spotlight.value || getActiveTemplate() === 'aurora'))
const rulesDialog = ref<HTMLDialogElement | null>(null)
const prizeArt = computed(() => ({
  wallet_balance: coinArt,
  coupon: couponArt,
  cdk: spotlight.value ? mintGiftArt : giftArt,
  thanks: spotlight.value || mobileSpotlight.value ? thanksArt : giftArt,
}))

function goBack() {
  if (window.history.state?.back) router.back()
  else void router.replace('/')
}

const loading = ref(true)
const campaign = ref<LotteryPublicCampaign | LotteryUserCampaign | null>(null)
const remainingChances = ref(0)
const todayDraws = ref(0)
const totalDraws = ref(0)
const myRecords = ref<LotteryRecordItem[]>([])
const myGrants = ref<LotteryGrantItem[]>([])
const activeHistoryTab = ref<'winners' | 'records' | 'grants'>(mobileSpotlight.value ? 'winners' : 'records')
const rulesExpanded = ref(false)
const winnersDialog = ref<HTMLDialogElement | null>(null)
const winnersOpen = ref(false)
watch([winnersDialog, winnersOpen], ([dialog, open]) => {
  if (!dialog) return
  if (open && !dialog.open) dialog.showModal()
  if (!open && dialog.open) dialog.close()
}, { flush: 'post' })
const [DefineWinners, WinnersList] = createReusableTemplate()

watch(mobileSpotlight, mobile => {
  if (!mobile && activeHistoryTab.value === 'winners') activeHistoryTab.value = 'records'
  if (mobile && !userAuthStore.isAuthenticated) activeHistoryTab.value = 'winners'
})

const sideWinnerMode = ref<'all' | 'highlight'>('all')
const sideHighlightWinners = ref<LotteryWinnerTickerItem[]>([])
const sideHighlightLoaded = ref(false)
const sideHighlightLoading = ref(false)

type WinnerFilterKey = 'all' | 'highlight' | 'wallet_balance' | 'cdk' | 'coupon'
const winnerFilter = ref<WinnerFilterKey>('all')
const publicWinners = ref<LotteryWinnerTickerItem[]>([])
const publicWinnersTotal = ref(0)
const publicWinnersPage = ref(1)
const publicWinnersLoading = ref(false)
const PUBLIC_WINNERS_PAGE_SIZE = 20

const spinning = ref(false)
const activeSlot = ref<number>(-1)
const errorBanner = ref('')
const resultModal = ref<LotteryRecordItem | null>(null)
const copiedCode = ref('')

let spinTimer: number | null = null
let winnerRequestSeq = 0

const localized = (map?: Record<string, string> | null) => {
  if (!map) return ''
  const cur = String(locale.value || appStore.locale || 'zh-CN')
  return map[cur] || map['zh-CN'] || map['zh-TW'] || map['en-US'] || Object.values(map).find(Boolean) || ''
}

const poster = computed(() => {
  if (!campaign.value || isMemberView() || appStore.isResellerTenant || typeof window === 'undefined') return
  const data = lotteryPromotion(campaign.value, window.location.origin, String(appStore.config?.brand?.site_name || ''), localized, t)
  const isSpotlight = spotlight.value
  const art = prizeArt.value
  return {
    largePreview: isSpotlight,
    label: t('lottery.poster'),
    hint: t('lottery.posterHint'),
    filename: 'lottery-' + campaign.value.id + '.png',
    title: data.title,
    url: data.url,
    generate: async () => {
      const { lotteryPoster } = await import('@/utils/lotteryPoster')
      return lotteryPoster(data, art, isSpotlight)
    },
  }
})

const prizeBySlot = computed(() => {
  const map = new Map<number, LotteryPrizePublic>()
  for (const prize of campaign.value?.prizes ?? []) {
    map.set(prize.slot_index, prize)
  }
  return map
})

const winnerSummary = computed(() => {
  const s = campaign.value?.winner_summary
  const recent = campaign.value?.recent_winners ?? []
  return {
    total_count: s ? Number(s.total_count || 0) : recent.length,
    highlight_count: s ? Number(s.highlight_count || 0) : recent.filter(item => item.is_highlight).length,
    by_prize_type: s?.by_prize_type ?? {},
  }
})

const sideWinnerItems = computed(() => {
  if (sideWinnerMode.value === 'highlight') {
    return sideHighlightWinners.value
  }
  return campaign.value?.recent_winners ?? []
})

const winnerFilterOptions = computed(() => {
  const summary = winnerSummary.value
  const byType = summary.by_prize_type
  const prizeTypes = new Set((campaign.value?.prizes ?? []).map(p => p.prize_type))
  const hasHighlightPrize = (campaign.value?.prizes ?? []).some(p => p.is_highlight)

  const options: Array<{ key: WinnerFilterKey; label: string; count: number }> = [
    { key: 'all', label: t('lottery.winnersFilterAll'), count: summary.total_count },
  ]
  if (hasHighlightPrize || summary.highlight_count > 0) {
    options.push({ key: 'highlight', label: t('lottery.winnersFilterGrandShort'), count: summary.highlight_count })
  }
  if (prizeTypes.has('wallet_balance') || Number(byType.wallet_balance || 0) > 0) {
    options.push({ key: 'wallet_balance', label: t('lottery.winnersFilterWallet'), count: Number(byType.wallet_balance || 0) })
  }
  if (prizeTypes.has('cdk') || Number(byType.cdk || 0) > 0) {
    options.push({ key: 'cdk', label: t('lottery.winnersFilterCdk'), count: Number(byType.cdk || 0) })
  }
  if (prizeTypes.has('coupon') || Number(byType.coupon || 0) > 0) {
    options.push({ key: 'coupon', label: t('lottery.winnersFilterCoupon'), count: Number(byType.coupon || 0) })
  }
  return options
})

const hasMorePublicWinners = computed(() => publicWinnersPage.value * PUBLIC_WINNERS_PAGE_SIZE < publicWinnersTotal.value)

const clearTimers = () => {
  if (spinTimer !== null) {
    window.clearTimeout(spinTimer)
    spinTimer = null
  }
}

const seedWinnersFromCampaign = (data: LotteryPublicCampaign | null) => {
  sideHighlightWinners.value = []
  sideHighlightLoaded.value = false
  const recent = Array.isArray(data?.recent_winners) ? data.recent_winners : []
  publicWinners.value = [...recent]
  publicWinnersTotal.value = data?.winner_summary ? Number(data.winner_summary.total_count || 0) : recent.length
  if (data) restoreWinners()
}

const loadSideHighlightWinners = async () => {
  if (!campaign.value) return
  sideHighlightLoading.value = true
  try {
    const res = await lotteryAPI.listPublicWinners({
      campaign_id: campaign.value.id,
      highlight_only: true,
      page: 1,
      page_size: PUBLIC_WINNERS_PAGE_SIZE,
    })
    sideHighlightWinners.value = Array.isArray(res.data?.data) ? res.data.data : []
    sideHighlightLoaded.value = true
  } catch {
    sideHighlightWinners.value = []
  } finally {
    sideHighlightLoading.value = false
  }
}

const setSideWinnerMode = (mode: 'all' | 'highlight') => {
  sideWinnerMode.value = mode
  if (mode === 'highlight' && !sideHighlightLoaded.value && !sideHighlightLoading.value) {
    void loadSideHighlightWinners()
  }
}

const loadPublicWinners = async (reset = true, page = 1) => {
  if (!campaign.value) return
  const reqId = ++winnerRequestSeq
  const nextPage = reset ? page : publicWinnersPage.value + 1
  publicWinnersLoading.value = true
  try {
    const filter = winnerFilter.value
    const res = await lotteryAPI.listPublicWinners({
      campaign_id: campaign.value.id,
      highlight_only: filter === 'highlight' ? true : undefined,
      prize_type: filter === 'wallet_balance' || filter === 'cdk' || filter === 'coupon' ? filter : undefined,
      page: reset && nextPage === 2 ? 1 : nextPage,
      page_size: reset && nextPage === 2 ? 2 * PUBLIC_WINNERS_PAGE_SIZE : PUBLIC_WINNERS_PAGE_SIZE,
    })
    if (reqId !== winnerRequestSeq) return
    const rows = Array.isArray(res.data?.data) ? (res.data.data as LotteryWinnerTickerItem[]) : []
    const total = Number(res.data?.pagination?.total ?? rows.length)
    if (reset) {
      publicWinners.value = rows
    } else {
      const seen = new Set(publicWinners.value.map(item => item.record_no))
      const appended = rows.filter(item => !seen.has(item.record_no))
      publicWinners.value = [...publicWinners.value, ...appended]
    }
    publicWinnersTotal.value = total
    publicWinnersPage.value = nextPage
  } catch {
    if (reset && reqId === winnerRequestSeq) {
      publicWinners.value = []
      publicWinnersTotal.value = 0
    }
  } finally {
    if (reqId === winnerRequestSeq) {
      publicWinnersLoading.value = false
    }
  }
}

const selectWinnerFilter = (filter: WinnerFilterKey) => {
  if (winnerFilter.value === filter && publicWinners.value.length > 0) return
  winnerFilter.value = filter
  publicWinnersPage.value = 1
  if (filter === 'all' && campaign.value) {
    const recent = Array.isArray(campaign.value.recent_winners) ? campaign.value.recent_winners : []
    publicWinners.value = [...recent]
    publicWinnersTotal.value = campaign.value.winner_summary
      ? Number(campaign.value.winner_summary.total_count || 0)
      : recent.length
    publicWinnersPage.value = 1
    if (recent.length === 0 && publicWinnersTotal.value > 0) {
      void loadPublicWinners(true)
    }
    return
  }
  void loadPublicWinners(true)
}

const refreshPublicWinnersAfterDraw = async () => {
  if (!campaign.value) return
  try {
    const res = await lotteryAPI.getActive()
    const fresh = res.data?.data as LotteryPublicCampaign | null
    if (fresh && campaign.value && fresh.id === campaign.value.id) {
      campaign.value = {
        ...campaign.value,
        recent_winners: fresh.recent_winners,
        winner_summary: fresh.winner_summary,
      }
      sideHighlightLoaded.value = false
      if (sideWinnerMode.value === 'highlight') {
        void loadSideHighlightWinners()
      }
      if (winnerFilter.value === 'all' && publicWinnersPage.value === 1) {
        publicWinners.value = Array.isArray(fresh.recent_winners) ? [...fresh.recent_winners] : []
        publicWinnersTotal.value = fresh.winner_summary
          ? Number(fresh.winner_summary.total_count || 0)
          : publicWinners.value.length
      } else {
        void loadPublicWinners(true)
      }
    }
  } catch {
    // ignore background refresh failures
  }
}

const restoreWinners = () => {
  if (!campaign.value) return
  setSideWinnerMode(sideWinnerMode.value)
  if (winnerFilter.value !== 'all' || publicWinnersPage.value > 1 || publicWinners.value.length === 0) {
    void loadPublicWinners(true, publicWinnersPage.value)
  }
}

usePageState({
  history: queryChoice(activeHistoryTab, () => mobileSpotlight.value ? ['records', 'grants', 'winners'] : ['records', 'grants']),
  rules: queryFlag(rulesExpanded),
  winners: queryFlag(winnersOpen),
})
usePageState({
  highlights: queryChoice(sideWinnerMode, ['all', 'highlight']),
}, { onRestore: () => setSideWinnerMode(sideWinnerMode.value) })
usePageState({
  prize: queryChoice(winnerFilter, ['all', 'highlight', 'wallet_balance', 'cdk', 'coupon']),
  page: queryPage(publicWinnersPage),
}, { onRestore: () => { void loadPublicWinners(true, publicWinnersPage.value) } })

const loadCampaign = async () => {
  loading.value = true
  errorBanner.value = ''
  try {
    if (userAuthStore.isAuthenticated) {
      try {
        const res = await lotteryAPI.getUserCampaign('active')
        const data = res.data?.data as LotteryUserCampaign | null
        campaign.value = data
        if (data) {
          remainingChances.value = Number(data.remaining_chances || 0)
          todayDraws.value = Number(data.today_draws || 0)
          totalDraws.value = Number(data.total_draws || 0)
          myRecords.value = Array.isArray(data.my_recent_records) ? data.my_recent_records : []
          void loadUserGrants(data.id)
        }
        seedWinnersFromCampaign(data)
        return
      } catch {
        // Fallback to public view if campaign not found or auth expired
      }
    }
    const res = await lotteryAPI.getActive()
    const data = res.data?.data as LotteryPublicCampaign | null
    campaign.value = data
    remainingChances.value = 0
    todayDraws.value = 0
    totalDraws.value = 0
    myRecords.value = []
    myGrants.value = []
    activeHistoryTab.value = mobileSpotlight.value ? 'winners' : 'records'
    seedWinnersFromCampaign(data)
  } catch (err: any) {
    errorBanner.value = err?.message || ''
    campaign.value = null
  } finally {
    loading.value = false
  }
}

const loadUserGrants = async (campaignId: number) => {
  if (!userAuthStore.isAuthenticated) return
  try {
    const res = await lotteryAPI.listGrants({ campaign_id: campaignId, page: 1, page_size: 20 })
    myGrants.value = Array.isArray(res.data?.data) ? res.data.data : []
  } catch {
    myGrants.value = []
  }
}

const generateIdempotencyKey = () => {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `ltr-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`
}

const runSpinAnimation = (targetSlot: number): Promise<void> => {
  if (mobileSpotlight.value && window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    activeSlot.value = targetSlot
    return Promise.resolve()
  }
  return new Promise((resolve) => {
    const startSlot = activeSlot.value >= 0 ? activeSlot.value : 0
    const delta = (targetSlot - startSlot + 8) % 8
    const totalSteps = 24 + delta // At least 3 full clockwise laps before landing
    let step = 0

    const tick = () => {
      activeSlot.value = (startSlot + step) % 8
      if (step >= totalSteps) {
        spinTimer = null
        resolve()
        return
      }
      step++
      const progress = step / totalSteps
      // Fast cruise then smooth cubic deceleration
      const delay = progress < 0.55
        ? 62
        : Math.round(62 + Math.pow((progress - 0.55) / 0.45, 2.2) * 240)
      spinTimer = window.setTimeout(tick, delay)
    }
    tick()
  })
}

const handleCenterAction = async () => {
  if (spinning.value || !campaign.value) return
  if (!userAuthStore.isAuthenticated) {
    await router.push({ path: '/auth/login', query: { redirect: '/lottery' } })
    return
  }
  if (remainingChances.value <= 0) {
    if (mobileSpotlight.value) {
      rulesDialog.value?.showModal()
      return
    }
    await router.push('/products')
    return
  }

  spinning.value = true
  errorBanner.value = ''
  resultModal.value = null

  try {
    const res = await lotteryAPI.draw(campaign.value.id, generateIdempotencyKey())
    const draw = res.data?.data as LotteryDrawResult
    void lotteryEntry?.refresh()
    await runSpinAnimation(draw.slot_index)

    remainingChances.value = Number(draw.remaining_chances || 0)
    todayDraws.value = Number(draw.today_draws || 0)
    totalDraws.value = Number(draw.total_draws || 0)
    if (draw.record) {
      myRecords.value = [draw.record, ...myRecords.value.filter(r => r.id !== draw.record.id)].slice(0, 20)
      resultModal.value = draw.record
      if (draw.record.prize_type !== 'thanks') {
        void refreshPublicWinnersAfterDraw()
      }
    }
    void loadUserGrants(campaign.value.id)
  } catch (err: any) {
    errorBanner.value = err?.response?.data?.msg || err?.message || ''
    activeSlot.value = -1
  } finally {
    spinning.value = false
  }
}

const copyCode = async (code: string) => {
  if (!code) return
  try {
    await navigator.clipboard.writeText(code)
    copiedCode.value = code
    window.setTimeout(() => {
      if (copiedCode.value === code) copiedCode.value = ''
    }, 1800)
  } catch {
    // ignore clipboard errors
  }
}

const formatTime = (iso?: string | null) => {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleString()
}

const formatRelativeTime = (iso?: string | null) => {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const diffSec = Math.max(0, Math.floor((Date.now() - d.getTime()) / 1000))
  if (diffSec < 60) return t('lottery.timeJustNow')
  if (diffSec < 3600) return t('lottery.timeMinutesAgo', { count: Math.floor(diffSec / 60) })
  if (diffSec < 86400) return t('lottery.timeHoursAgo', { count: Math.floor(diffSec / 3600) })
  if (diffSec < 86400 * 30) return t('lottery.timeDaysAgo', { count: Math.floor(diffSec / 86400) })
  return d.toLocaleDateString()
}

const winnerValueText = (item: LotteryWinnerTickerItem) => {
  const cur = item.reward_currency || campaign.value?.currency || 'CNY'
  if (item.prize_type === 'wallet_balance') return `+${item.reward_amount} ${cur}`
  if (item.prize_type === 'coupon') {
    return item.coupon_type === 'percent'
      ? `${item.reward_amount}% OFF`
      : `-${item.reward_amount} ${cur}`
  }
  return t(`lottery.prizeTypes.${item.prize_type}`)
}

const prizeIconComponent = (type: string) => {
  if (type === 'wallet_balance') return Wallet
  if (type === 'coupon') return Ticket
  if (type === 'cdk') return KeyRound
  return Smile
}

const prizeBadgeText = (prize: LotteryPrizePublic) => {
  const cur = campaign.value?.currency || 'CNY'
  if (prize.prize_type === 'wallet_balance') return `+${prize.reward_amount} ${cur}`
  if (prize.prize_type === 'coupon') {
    return prize.coupon_type === 'percent'
      ? `${prize.reward_amount}% OFF`
      : `-${prize.reward_amount} ${cur}`
  }
  return t(`lottery.prizeTypes.${prize.prize_type}`)
}

const prizeDetail = (prize: LotteryPrizePublic) => {
  const subtitle = localized(prize.subtitle)
  if (subtitle) return subtitle
  if (mobileSpotlight.value && (prize.prize_type === 'thanks' || prize.prize_type === 'cdk')) return ''
  return prizeBadgeText(prize)
}

const grantRemaining = (g: LotteryGrantItem) => Math.max(0, g.total_chances - g.used_chances - g.revoked_chances)

watch(() => userAuthStore.isAuthenticated, () => {
  void loadCampaign()
})

onMounted(() => {
  void loadCampaign()
})

onBeforeUnmount(() => {
  clearTimers()
})
</script>

<template>
  <div class="mx-auto max-w-5xl px-4 py-8 sm:px-6 sm:py-12" :class="{ 'sp-lucky': mobileSpotlight }">
    <!-- Loading -->
    <div v-if="loading" class="flex min-h-[360px] items-center justify-center">
      <div class="h-10 w-10 animate-spin rounded-full border-4 border-primary/25 border-t-primary" />
    </div>

    <!-- Empty state -->
    <div
      v-else-if="!campaign"
      class="mx-auto max-w-lg rounded-2xl border border-border bg-card p-10 text-center shadow-sm"
    >
      <div class="mx-auto mb-4 grid h-14 w-14 place-items-center rounded-2xl bg-primary/10 text-primary">
        <Sparkles class="h-7 w-7" />
      </div>
      <h1 class="text-xl font-bold text-foreground">{{ t('lottery.emptyTitle') }}</h1>
      <p class="mt-2 text-sm text-muted-foreground">{{ t('lottery.emptyDesc') }}</p>
      <RouterLink
        to="/products"
        class="mt-6 inline-flex h-10 items-center gap-2 rounded-full bg-primary px-6 text-sm font-semibold text-primary-foreground transition-opacity hover:opacity-90"
      >
        <ShoppingBag class="h-4 w-4" />
        {{ t('lottery.goShopping') }}
      </RouterLink>
    </div>

    <!-- Active Campaign -->
    <div v-else :class="mobileSpotlight ? 'space-y-3' : 'space-y-8'">
      <!-- Hero Header -->
      <section v-if="mobileSpotlight">
        <div class="flex items-center justify-between text-[13px] text-muted-foreground">
          <button type="button" class="inline-flex min-h-11 items-center gap-1 pr-3" @click="goBack">
            <ChevronLeft class="size-4" aria-hidden="true" />{{ t('lottery.ticket.back') }}
          </button>
          <div class="flex items-center gap-4">
            <PromotionPosterDialog v-if="poster" v-bind="poster" :disabled="spinning"
              class="inline-flex min-h-11 items-center gap-1.5 font-semibold text-[var(--sp-accent)] disabled:opacity-50" />
            <button type="button" class="min-h-11" aria-haspopup="dialog" @click="rulesDialog?.showModal()">
              {{ t('lottery.rulesTitle') }}
            </button>
          </div>
        </div>
        <div class="flex items-center justify-between gap-2 px-1">
          <div class="min-w-0 space-y-1 wrap-anywhere">
            <h1 class="text-2xl font-extrabold tracking-tight">{{ localized(campaign.title) || t('lottery.navLabel') }}</h1>
            <p v-if="localized(campaign.subtitle)" class="text-xs text-muted-foreground">{{ localized(campaign.subtitle) }}</p>
            <p class="sp-lucky-chances text-sm font-semibold" aria-live="polite">
              <template v-if="!userAuthStore.isAuthenticated">{{ t('lottery.loginToPlay') }}</template>
              <template v-else-if="remainingChances > 0">{{ t('lottery.ticket.remaining', { count: remainingChances }, remainingChances) }}</template>
              <template v-else>{{ t('lottery.ticket.empty') }}</template>
            </p>
          </div>
          <img :src="prizeArt.cdk" alt="" class="w-20 shrink-0" />
        </div>
      </section>
      <section v-else class="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between lg:gap-8">
        <div class="min-w-0 space-y-2 wrap-anywhere">
          <h1 class="text-2xl font-extrabold tracking-tight text-balance text-foreground sm:text-3xl">
            {{ localized(campaign.title) || t('lottery.navLabel') }}
          </h1>
          <p v-if="localized(campaign.subtitle)" class="max-w-2xl text-sm leading-relaxed text-ink-secondary">
            {{ localized(campaign.subtitle) }}
          </p>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 lg:shrink-0 lg:justify-end">
          <div v-if="userAuthStore.isAuthenticated" class="lg:text-right" aria-live="polite">
            <div class="flex flex-wrap items-baseline gap-x-2 text-sm text-ink-secondary lg:justify-end">
              {{ t('lottery.remainingChances') }}
              <strong class="text-xl font-bold text-primary tabular-nums">
                {{ t('lottery.chancesUnit', { count: remainingChances }) }}
              </strong>
            </div>
            <div v-if="campaign.daily_draw_limit > 0" class="mt-1 text-xs text-ink-secondary">
              {{ t('lottery.todayProgress', { used: todayDraws, limit: campaign.daily_draw_limit }) }}
            </div>
          </div>
          <RouterLink
            v-else
            :to="{ path: '/auth/login', query: { redirect: '/lottery' } }"
            class="inline-flex min-h-11 items-center gap-1.5 text-sm font-semibold text-primary hover:underline"
          >
            {{ t('lottery.loginToPlay') }}
          </RouterLink>
          <PromotionPosterDialog v-if="poster" v-bind="poster" :disabled="spinning"
            class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full border border-border bg-card px-4 text-sm font-semibold text-foreground shadow-sm transition-colors hover:bg-secondary disabled:opacity-50" />
        </div>
      </section>

      <!-- Error Alert -->
      <div
        v-if="errorBanner"
        role="alert"
        class="flex items-center justify-between gap-3 rounded-xl border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-destructive"
      >
        <span>{{ errorBanner }}</span>
        <button type="button" class="shrink-0 opacity-75 hover:opacity-100" @click="errorBanner = ''">
          <X class="h-4 w-4" />
        </button>
      </div>

      <!-- Main 9-Grid Board + Sidebar -->
      <div class="grid gap-6 lg:grid-cols-12 items-stretch">
        <!-- 9-Grid Lucky Draw Board -->
        <div class="lg:col-span-7 flex flex-col">
          <div :class="mobileSpotlight ? 'sp-lucky-board' : 'flex-1 flex flex-col justify-center rounded-3xl border-2 border-primary/25 bg-gradient-to-br from-primary/10 via-card to-amber-500/10 p-3.5 sm:p-5 shadow-md'">
            <div class="grid grid-cols-3 gap-2.5 sm:gap-3.5">
              <template v-for="(slotIndex, cellIdx) in lotteryGrid" :key="cellIdx">
                <!-- Center Spin Trigger -->
                <button
                  v-if="slotIndex === null"
                  type="button"
                  :disabled="spinning || (isMemberView() && remainingChances > 0)"
                  data-lottery-draw-btn
                  class="group relative flex aspect-square flex-col items-center justify-center rounded-2xl bg-gradient-to-br from-emerald-600 via-emerald-700 to-teal-700 p-2 text-center text-white shadow-lg transition-all duration-200 hover:scale-[1.02] hover:shadow-xl active:scale-[0.98] disabled:cursor-wait disabled:opacity-80"
                  @click="handleCenterAction"
                >
                  <Sparkles v-if="!mobileSpotlight" class="h-6 w-6 sm:h-7 sm:w-7 transition-transform group-hover:rotate-12" :class="spinning ? 'animate-spin' : ''" />
                  <span class="text-sm font-extrabold tracking-tight sm:text-base" :class="{ 'mt-1.5': !mobileSpotlight }">
                    <template v-if="spinning">{{ t('lottery.drawing') }}</template>
                    <template v-else-if="!userAuthStore.isAuthenticated">{{ t('lottery.loginBtn') }}</template>
                    <template v-else-if="remainingChances <= 0">{{ t(mobileSpotlight ? 'lottery.ticket.earn' : 'lottery.noChancesBtn') }}</template>
                    <template v-else>{{ t('lottery.drawButton') }}</template>
                  </span>
                  <span
                    v-if="!mobileSpotlight && userAuthStore.isAuthenticated && !spinning"
                    class="mt-1 rounded-full bg-white/20 px-2 py-0.5 text-[11px] font-semibold"
                  >
                    {{ t('lottery.chancesUnit', { count: remainingChances }) }}
                  </span>
                </button>

                <!-- Prize Slot Cell -->
                <div
                  v-else
                  :data-lottery-slot="slotIndex"
                  class="relative flex aspect-square flex-col items-center justify-center rounded-2xl border p-2 text-center transition-all duration-150 sm:p-3"
                  :class="[
                    activeSlot === slotIndex
                      ? 'scale-[1.03] border-amber-400 bg-amber-50/90 ring-4 ring-amber-400/50 shadow-lg dark:bg-amber-950/60'
                      : prizeBySlot.get(slotIndex)?.is_highlight
                        ? 'border-amber-400/50 bg-card/95 shadow-xs'
                        : 'border-border bg-card/90 shadow-xs',
                    prizeBySlot.get(slotIndex) && !prizeBySlot.get(slotIndex)!.in_stock ? 'opacity-55' : '',
                  ]"
                >
                  <template v-if="prizeBySlot.get(slotIndex)">
                    <span
                      v-if="prizeBySlot.get(slotIndex)!.is_highlight && (!mobileSpotlight || prizeBySlot.get(slotIndex)!.in_stock)"
                      class="absolute right-1.5 top-1.5 rounded-full bg-amber-500 px-1.5 py-0.5 text-[9px] font-bold text-white"
                    >
                      {{ t('lottery.grandBadge') }}
                    </span>
                    <span
                      v-else-if="!prizeBySlot.get(slotIndex)!.in_stock"
                      class="absolute right-1.5 top-1.5 rounded-full bg-muted px-1.5 py-0.5 text-[9px] font-semibold text-muted-foreground"
                    >
                      {{ t('lottery.soldOut') }}
                    </span>

                    <img
                      v-if="mobileSpotlight"
                      :src="prizeArt[prizeBySlot.get(slotIndex)!.prize_type]"
                      alt="" class="sp-lucky-icon"
                    />
                    <div
                      v-else
                      class="grid h-9 w-9 place-items-center rounded-xl sm:h-11 sm:w-11"
                      :class="
                        prizeBySlot.get(slotIndex)!.prize_type === 'thanks'
                          ? 'bg-muted text-muted-foreground'
                          : prizeBySlot.get(slotIndex)!.is_highlight
                            ? 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
                            : 'bg-primary/10 text-primary'
                      "
                    >
                      <component :is="prizeIconComponent(prizeBySlot.get(slotIndex)!.prize_type)" class="h-5 w-5 sm:h-6 sm:w-6" />
                    </div>
                    <div class="mt-1.5 line-clamp-2 text-xs font-bold leading-tight text-foreground sm:text-sm" :class="{ 'sp-lucky-name': mobileSpotlight }">
                      {{ localized(prizeBySlot.get(slotIndex)!.name) }}
                    </div>
                    <div class="mt-0.5 line-clamp-1 text-[10px] font-medium text-muted-foreground sm:text-[11px] empty:hidden">
                      {{ prizeDetail(prizeBySlot.get(slotIndex)!) }}
                    </div>
                  </template>
                </div>
              </template>
            </div>
          </div>
          <div v-if="mobileSpotlight" class="mt-3 space-y-2 text-center text-xs text-muted-foreground">
            <p v-if="userAuthStore.isAuthenticated && remainingChances > 0">{{ t('lottery.ticket.cost') }}</p>
            <p v-if="userAuthStore.isAuthenticated && campaign.daily_draw_limit > 0">
              {{ t('lottery.todayProgress', { used: todayDraws, limit: campaign.daily_draw_limit }) }}
            </p>
          </div>
        </div>

        <!-- Rules, Earn Chances & Minimalist Winner Board -->
        <component
          :is="mobileSpotlight ? 'dialog' : 'div'" ref="rulesDialog"
          :class="mobileSpotlight ? 'sp-lucky-rules' : 'flex flex-col gap-4 lg:col-span-5'"
          :aria-label="mobileSpotlight ? t('lottery.rulesTitle') : undefined"
        >
          <div v-if="mobileSpotlight" class="flex items-center justify-between pl-5">
            <h2 class="font-bold">{{ t('lottery.rulesTitle') }}</h2>
            <button type="button" class="grid size-11 place-items-center" :aria-label="t('common.close')" @click="rulesDialog?.close()">
              <X class="size-5" />
            </button>
          </div>
          <div class="rounded-2xl border border-border bg-card p-4 sm:p-5 space-y-3">
            <div class="flex items-center justify-between gap-2">
              <h2 class="flex items-center gap-2 text-sm font-bold text-foreground">
                <Gift class="h-4 w-4 text-primary" />
                {{ t('lottery.orderRuleCardTitle') }}
              </h2>
              <button
                v-if="!mobileSpotlight && localized(campaign.rules)"
                type="button"
                class="inline-flex items-center gap-0.5 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
                @click="rulesExpanded = !rulesExpanded"
              >
                <span>{{ rulesExpanded ? t('lottery.rulesToggleCollapse') : t('lottery.rulesToggleExpand') }}</span>
                <ChevronUp v-if="rulesExpanded" class="h-3.5 w-3.5" />
                <ChevronDown v-else class="h-3.5 w-3.5" />
              </button>
            </div>
            <p class="text-xs leading-relaxed text-muted-foreground sm:text-sm">
              <template v-if="Number(campaign.order_step_amount) > 0">
                {{
                  t('lottery.orderRuleStep', {
                    step: campaign.order_step_amount,
                    currency: campaign.currency,
                    chances: campaign.chances_per_order,
                    max: campaign.max_chances_per_order,
                  })
                }}
              </template>
              <template v-else>
                {{
                  t('lottery.orderRuleFlat', {
                    min: campaign.min_order_amount,
                    currency: campaign.currency,
                    chances: campaign.chances_per_order,
                  })
                }}
              </template>
            </p>
            <div
              v-if="campaign.guarantee_after > 0"
              class="rounded-xl border border-border/80 bg-muted/50 px-3.5 py-2 text-xs font-medium text-foreground/85"
            >
              {{ t('lottery.guaranteeTip', { count: campaign.guarantee_after }) }}
            </div>
            <div
              v-if="!mobileSpotlight && rulesExpanded && localized(campaign.rules)"
              class="whitespace-pre-line border-t border-border/70 pt-2.5 text-xs leading-relaxed text-muted-foreground"
            >
              {{ localized(campaign.rules) }}
            </div>
            <RouterLink
              to="/products"
              class="inline-flex h-9 w-full items-center justify-center gap-2 rounded-xl border border-border bg-background text-xs font-semibold text-foreground transition-colors hover:bg-muted"
            >
              <ShoppingBag class="h-3.5 w-3.5" />
              {{ t('lottery.goShopping') }}
            </RouterLink>
          </div>

          <div v-if="mobileSpotlight && localized(campaign.rules)" class="rounded-2xl border border-border bg-card p-5 space-y-2.5">
            <div class="whitespace-pre-line text-xs leading-relaxed text-muted-foreground">
              {{ localized(campaign.rules) }}
            </div>
          </div>

          <!-- Minimalist Public Winner Feed Card (Desktop / Standard Layout) -->
          <div
            v-if="!mobileSpotlight"
            class="flex flex-1 flex-col overflow-hidden rounded-2xl border border-border bg-card min-h-[300px]"
          >
            <div class="flex items-center justify-between gap-2 border-b border-border/70 px-5 py-3.5">
              <div class="flex items-baseline gap-2">
                <h2 class="text-sm font-bold text-foreground">{{ t('lottery.winnersBoardTitle') }}</h2>
                <span class="text-xs text-muted-foreground tabular-nums">
                  {{ t('lottery.winnersCount', { count: winnerSummary.total_count }) }}
                </span>
              </div>
              <div class="flex items-center gap-3 text-xs">
                <button
                  type="button"
                  class="transition-colors"
                  :class="sideWinnerMode === 'all' ? 'font-semibold text-foreground' : 'font-medium text-muted-foreground hover:text-foreground'"
                  @click="setSideWinnerMode('all')"
                >
                  {{ t('lottery.winnersFilterAll') }}
                </button>
                <button
                  type="button"
                  class="transition-colors"
                  :class="sideWinnerMode === 'highlight' ? 'font-semibold text-amber-700 dark:text-amber-400' : 'font-medium text-muted-foreground hover:text-foreground'"
                  @click="setSideWinnerMode('highlight')"
                >
                  {{ t('lottery.winnersFilterHighlight') }}
                </button>
              </div>
            </div>

            <div class="flex-1 overflow-y-auto divide-y divide-border/60 max-h-[290px]">
              <div v-if="sideHighlightLoading" class="py-12 text-center text-xs text-muted-foreground">
                {{ t('lottery.winnersLoading') }}
              </div>
              <div v-else-if="sideWinnerItems.length === 0" class="px-5 py-12 text-center text-xs text-muted-foreground">
                {{ sideWinnerMode === 'highlight' ? t('lottery.winnersEmptyFilter') : t('lottery.tickerEmpty') }}
              </div>
              <div
                v-for="item in sideWinnerItems"
                v-else
                :key="item.record_no"
                class="relative flex items-center justify-between gap-3 px-5 py-3"
                :class="item.is_highlight ? 'bg-amber-50/50 dark:bg-amber-950/20' : ''"
              >
                <span
                  v-if="item.is_highlight"
                  class="absolute bottom-2 left-0 top-2 w-[2.5px] rounded-r bg-amber-700 dark:bg-amber-400"
                />
                <div class="min-w-0">
                  <div class="flex items-center gap-1.5">
                    <span
                      class="truncate text-[13px]"
                      :class="item.is_highlight ? 'font-bold text-foreground' : 'font-medium text-foreground/90'"
                    >
                      {{ localized(item.prize_name) }}
                    </span>
                    <span
                      v-if="item.is_highlight"
                      class="shrink-0 rounded border border-amber-300/80 bg-amber-50 px-1.5 py-0.5 text-[10px] font-semibold leading-none text-amber-800 dark:border-amber-500/35 dark:bg-amber-500/15 dark:text-amber-300"
                    >
                      {{ t('lottery.grandBadge') }}
                    </span>
                  </div>
                  <div class="mt-0.5 truncate text-[11px] text-muted-foreground">
                    {{ item.masked_user }}
                  </div>
                </div>
                <div class="shrink-0 text-right">
                  <div
                    class="text-xs font-semibold tabular-nums"
                    :class="item.is_highlight ? 'text-amber-800 dark:text-amber-300' : 'text-foreground/80'"
                  >
                    {{ winnerValueText(item) }}
                  </div>
                  <div class="mt-0.5 text-[11px] text-muted-foreground">
                    {{ formatRelativeTime(item.created_at) }}
                  </div>
                </div>
              </div>
            </div>

            <div class="flex items-center justify-between border-t border-border/70 px-5 py-3 text-xs">
              <span class="text-muted-foreground">{{ t('lottery.winnersScrollHint') }}</span>
              <button
                type="button"
                class="font-medium text-foreground transition-colors hover:text-primary"
                aria-haspopup="dialog"
                @click="winnersOpen = true"
              >
                {{ t('lottery.winnersViewAll') }}
              </button>
            </div>
          </div>
        </component>
      </div>

      <DefineWinners>
        <div class="space-y-4">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div class="flex flex-wrap items-center gap-1.5 text-xs">
              <button
                v-for="opt in winnerFilterOptions"
                :key="opt.key"
                type="button"
                class="rounded-full px-3 py-1 transition-colors"
                :class="
                  winnerFilter === opt.key
                    ? 'bg-foreground text-background font-medium'
                    : 'bg-muted text-muted-foreground hover:text-foreground'
                "
                @click="selectWinnerFilter(opt.key)"
              >
                {{ opt.label }}
                <span class="ml-0.5 opacity-65 tabular-nums">{{ opt.count }}</span>
              </button>
            </div>
            <div v-if="winnerSummary.highlight_count > 0" class="text-xs text-muted-foreground">
              {{ t('lottery.winnersGrandTotal', { count: winnerSummary.highlight_count }) }}
            </div>
          </div>

          <div class="overflow-hidden rounded-2xl border border-border">
            <div class="hidden sm:grid grid-cols-12 gap-3 border-b border-border bg-muted/35 px-4 py-2.5 text-[11px] font-medium text-muted-foreground">
              <div class="col-span-5">{{ t('lottery.winnersColPrize') }}</div>
              <div class="col-span-2">{{ t('lottery.winnersColValue') }}</div>
              <div class="col-span-3">{{ t('lottery.winnersColUser') }}</div>
              <div class="col-span-2 text-right">{{ t('lottery.winnersColTime') }}</div>
            </div>

            <div v-if="publicWinnersLoading && publicWinners.length === 0" class="py-10 text-center text-xs text-muted-foreground">
              {{ t('lottery.winnersLoading') }}
            </div>
            <div v-else-if="publicWinners.length === 0" class="py-10 text-center text-xs text-muted-foreground">
              {{ winnerFilter === 'all' ? t('lottery.tickerEmpty') : t('lottery.winnersEmptyFilter') }}
            </div>
            <div v-else class="divide-y divide-border/60 bg-card">
              <div
                v-for="item in publicWinners"
                :key="item.record_no"
                class="relative flex items-center justify-between gap-3 px-4 py-3 text-xs transition-colors sm:grid sm:grid-cols-12"
                :class="item.is_highlight ? 'bg-amber-50/45 dark:bg-amber-950/20' : 'hover:bg-muted/30'"
              >
                <span
                  v-if="item.is_highlight"
                  class="absolute bottom-2 left-0 top-2 w-[2.5px] rounded-r bg-amber-700 dark:bg-amber-400"
                />
                <div class="min-w-0 sm:col-span-5">
                  <div class="flex items-center gap-2 min-w-0">
                    <span
                      class="truncate"
                      :class="item.is_highlight ? 'font-bold text-foreground' : 'font-medium text-foreground/90'"
                    >
                      {{ localized(item.prize_name) }}
                    </span>
                    <span
                      v-if="item.is_highlight"
                      class="shrink-0 rounded border border-amber-300/80 bg-amber-50 px-1.5 py-0.5 text-[10px] font-semibold leading-none text-amber-800 dark:border-amber-500/35 dark:bg-amber-500/15 dark:text-amber-300"
                    >
                      {{ t('lottery.grandBadge') }}
                    </span>
                  </div>
                  <div class="mt-0.5 truncate text-[11px] text-muted-foreground sm:hidden">
                    {{ item.masked_user }} · {{ formatRelativeTime(item.created_at) }}
                  </div>
                </div>
                <div
                  class="shrink-0 font-semibold tabular-nums sm:col-span-2"
                  :class="item.is_highlight ? 'text-amber-800 dark:text-amber-300' : 'text-foreground/80'"
                >
                  {{ winnerValueText(item) }}
                </div>
                <div class="hidden truncate text-muted-foreground sm:col-span-3 sm:block">
                  {{ item.masked_user }}
                </div>
                <div
                  class="hidden text-right text-muted-foreground tabular-nums sm:col-span-2 sm:block"
                  :title="formatTime(item.created_at)"
                >
                  {{ formatRelativeTime(item.created_at) }}
                </div>
              </div>
            </div>
          </div>

          <div v-if="publicWinners.length > 0" class="flex justify-center pt-1">
            <button
              v-if="hasMorePublicWinners"
              type="button"
              :disabled="publicWinnersLoading"
              class="rounded-full border border-border bg-background px-5 py-2 text-xs font-medium text-foreground transition-colors hover:border-foreground/50 disabled:opacity-60"
              @click="loadPublicWinners(false)"
            >
              {{
                publicWinnersLoading
                  ? t('lottery.winnersLoading')
                  : t('lottery.winnersLoadMore', { loaded: publicWinners.length, total: publicWinnersTotal })
              }}
            </button>
            <span v-else class="text-xs text-muted-foreground">
              {{ t('lottery.winnersAllLoaded') }}
            </span>
          </div>
        </div>
      </DefineWinners>

      <dialog
        v-if="!mobileSpotlight"
        ref="winnersDialog"
        @close="winnersOpen = false"
        :aria-label="t('lottery.winnersTabAll')"
        class="m-auto max-h-[85dvh] w-[calc(100%-2rem)] max-w-3xl overflow-y-auto overscroll-contain rounded-3xl border border-border bg-card px-5 pb-5 text-foreground shadow-xl backdrop:bg-black/50"
      >
        <div class="sticky top-0 z-10 flex items-center justify-between bg-card py-2">
          <h2 class="text-sm font-bold">{{ t('lottery.winnersTabAll') }}</h2>
          <button type="button" class="grid size-11 place-items-center" :aria-label="t('common.close')" @click="winnersDialog?.close()">
            <X class="size-5" />
          </button>
        </div>
        <WinnersList />
      </dialog>

      <section
        v-if="mobileSpotlight || userAuthStore.isAuthenticated"
        :class="mobileSpotlight ? 'sp-lucky-history space-y-3' : 'rounded-3xl border border-border bg-card p-5 sm:p-6 space-y-5'"
      >
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-3.5">
          <div class="flex flex-wrap items-center gap-1.5">
            <button
              v-if="mobileSpotlight"
              type="button"
              class="rounded-full px-4 py-1.5 text-xs font-semibold transition-colors"
              :class="activeHistoryTab === 'winners' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:text-foreground'"
              @click="activeHistoryTab = 'winners'"
            >
              {{ t('lottery.winnersTabAll') }} ({{ winnerSummary.total_count }})
            </button>
            <button
              v-if="userAuthStore.isAuthenticated"
              type="button"
              class="rounded-full px-3.5 py-1.5 text-xs font-semibold transition-colors"
              :class="activeHistoryTab === 'records' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:text-foreground'"
              @click="activeHistoryTab = 'records'"
            >
              {{ t('lottery.tabRecords') }} ({{ myRecords.length }})
            </button>
            <button
              v-if="userAuthStore.isAuthenticated"
              type="button"
              class="rounded-full px-3.5 py-1.5 text-xs font-semibold transition-colors"
              :class="activeHistoryTab === 'grants' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:text-foreground'"
              @click="activeHistoryTab = 'grants'"
            >
              {{ t('lottery.tabGrants') }} ({{ myGrants.length }})
            </button>
          </div>
          <TicketServiceAction v-if="userAuthStore.isAuthenticated" business="lottery" />
        </div>

        <WinnersList v-if="mobileSpotlight && activeHistoryTab === 'winners'" />

        <!-- My Records -->
        <div v-else-if="activeHistoryTab === 'records'" class="space-y-2.5">
          <p v-if="myRecords.length === 0" class="py-8 text-center text-xs text-muted-foreground">
            {{ t('lottery.recordsEmpty') }}
          </p>
          <div
            v-for="rec in myRecords"
            :key="rec.id"
            class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border/70 bg-background/60 px-4 py-3"
          >
            <div class="space-y-0.5">
              <div class="flex items-center gap-2">
                <span class="text-sm font-semibold text-foreground">{{ localized(rec.prize_name) }}</span>
                <span class="rounded-full bg-muted px-2 py-0.5 text-[10px] font-medium text-muted-foreground">
                  {{ t(`lottery.prizeTypes.${rec.prize_type}`) }}
                </span>
              </div>
              <div class="text-[11px] text-muted-foreground">
                {{ formatTime(rec.created_at) }} · {{ rec.record_no }}
              </div>
            </div>

            <div class="flex items-center gap-2">
              <span
                v-if="rec.prize_type === 'wallet_balance'"
                class="rounded-lg bg-emerald-500/10 px-2.5 py-1 text-xs font-bold text-emerald-600 dark:text-emerald-400"
              >
                +{{ rec.reward_amount }} {{ rec.reward_currency }}
              </span>
              <template v-else-if="rec.reward_code">
                <code class="rounded-lg bg-muted px-2.5 py-1 font-mono text-xs text-foreground">{{ rec.reward_code }}</code>
                <button
                  type="button"
                  class="inline-flex h-7 items-center gap-1 rounded-lg border border-border px-2.5 text-xs font-medium text-foreground hover:bg-muted"
                  @click="copyCode(rec.reward_code)"
                >
                  <Check v-if="copiedCode === rec.reward_code" class="h-3.5 w-3.5 text-emerald-500" />
                  <Copy v-else class="h-3.5 w-3.5" />
                  {{ copiedCode === rec.reward_code ? t('lottery.copied') : t('lottery.copyCode') }}
                </button>
              </template>
            </div>
            <TicketServiceAction business="lottery" reference-type="draw" :reference="rec.record_no" />
          </div>
        </div>

        <!-- My Grants -->
        <div v-else class="space-y-2.5">
          <p v-if="myGrants.length === 0" class="py-8 text-center text-xs text-muted-foreground">
            {{ t('lottery.grantsEmpty') }}
          </p>
          <div
            v-for="g in myGrants"
            :key="g.id"
            class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border/70 bg-background/60 px-4 py-3 text-xs"
          >
            <div class="space-y-0.5">
              <div class="font-semibold text-foreground">
                {{ t(lotteryGrantSourceKey(g.source)) }}
                <span v-if="g.remark" class="ml-1.5 font-mono text-muted-foreground">{{ g.remark }}</span>
              </div>
              <div class="text-[11px] text-muted-foreground">{{ formatTime(g.created_at) }}</div>
            </div>
            <div class="flex items-center gap-2 text-muted-foreground">
              <span>{{ t('lottery.grantDetail', { total: g.total_chances, used: g.used_chances, rem: grantRemaining(g) }) }}</span>
              <span v-if="g.revoked_chances > 0" class="rounded-full bg-destructive/10 px-2 py-0.5 text-[10px] text-destructive">
                {{ t('lottery.grantRevoked', { count: g.revoked_chances }) }}
              </span>
            </div>
            <TicketServiceAction business="lottery" reference-type="grant" :reference="g.id" />
          </div>
        </div>
      </section>
    </div>

    <!-- Draw Result Modal -->
    <div
      v-if="resultModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4 backdrop-blur-xs"
      @click.self="resultModal = null"
    >
      <div class="w-full max-w-md rounded-3xl border border-border bg-card p-6 text-center shadow-2xl space-y-4" :class="{ 'sp-lucky-result': mobileSpotlight }">
        <img v-if="mobileSpotlight && resultModal.prize_type !== 'thanks'" :src="prizeArt[resultModal.prize_type]" alt="" class="mx-auto w-20" />
        <div
          v-else
          class="mx-auto grid h-14 w-14 place-items-center rounded-2xl"
          :class="resultModal.prize_type === 'thanks' ? 'bg-muted text-muted-foreground' : 'bg-amber-500/15 text-amber-500'"
        >
          <Smile v-if="resultModal.prize_type === 'thanks'" class="h-8 w-8" />
          <Trophy v-else class="h-8 w-8" />
        </div>

        <h3 class="text-xl font-extrabold text-foreground">
          {{ resultModal.prize_type === 'thanks' ? t('lottery.result.thanksTitle') : t('lottery.result.winTitle') }}
        </h3>
        <div class="text-lg font-bold text-primary">{{ localized(resultModal.prize_name) }}</div>

        <p v-if="resultModal.prize_type === 'thanks'" class="text-sm text-muted-foreground">
          {{ t('lottery.result.thanksDesc') }}
        </p>
        <p v-else-if="resultModal.prize_type === 'wallet_balance'" class="text-sm font-medium text-emerald-600 dark:text-emerald-400">
          {{ t('lottery.result.walletCredited', { amount: resultModal.reward_amount, currency: resultModal.reward_currency }) }}
        </p>
        <div v-else-if="resultModal.reward_code" class="space-y-2 rounded-2xl border border-border bg-muted/40 p-4">
          <p class="text-xs text-muted-foreground">
            {{ resultModal.prize_type === 'coupon' ? t('lottery.result.couponIssued') : t('lottery.result.cdkIssued') }}
          </p>
          <div class="flex items-center justify-center gap-2">
            <code class="rounded-lg bg-background px-3 py-1.5 font-mono text-sm font-bold text-foreground">{{ resultModal.reward_code }}</code>
            <button
              type="button"
              class="inline-flex h-8 items-center gap-1 rounded-lg bg-primary px-3 text-xs font-semibold text-primary-foreground"
              @click="copyCode(resultModal.reward_code)"
            >
              <Check v-if="copiedCode === resultModal.reward_code" class="h-3.5 w-3.5" />
              <Copy v-else class="h-3.5 w-3.5" />
              {{ copiedCode === resultModal.reward_code ? t('lottery.copied') : t('lottery.copyCode') }}
            </button>
          </div>
        </div>

        <p v-if="mobileSpotlight && remainingChances > 0" class="text-sm text-muted-foreground">
          {{ t('lottery.ticket.remaining', { count: remainingChances }, remainingChances) }}
        </p>
        <div class="flex flex-wrap justify-center gap-2 pt-2">
          <RouterLink
            v-if="resultModal.prize_type === 'wallet_balance'"
            to="/me/wallet"
            class="inline-flex h-10 items-center rounded-full border border-border px-5 text-xs font-semibold text-foreground hover:bg-muted"
          >
            {{ t('lottery.result.viewWallet') }}
          </RouterLink>
          <RouterLink
            v-if="resultModal.prize_type === 'coupon'"
            to="/me/coupons"
            class="inline-flex h-10 items-center rounded-full border border-border px-5 text-xs font-semibold text-foreground hover:bg-muted"
          >
            {{ t('lottery.result.viewCoupons') }}
          </RouterLink>
          <RouterLink
            v-if="resultModal.prize_type === 'coupon'"
            to="/products"
            class="inline-flex h-10 items-center rounded-full border border-border px-5 text-xs font-semibold text-foreground hover:bg-muted"
          >
            {{ t('lottery.result.useNow') }}
          </RouterLink>
          <button
            v-if="remainingChances > 0"
            type="button"
            class="inline-flex h-10 items-center rounded-full bg-primary px-6 text-xs font-semibold text-primary-foreground hover:opacity-90"
            @click="resultModal = null; handleCenterAction()"
          >
            {{ t('lottery.result.spinAgain') }}
          </button>
          <button
            type="button"
            class="inline-flex h-10 items-center rounded-full border border-border px-5 text-xs font-semibold text-foreground hover:bg-muted"
            @click="resultModal = null"
          >
            {{ t('lottery.result.close') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.sp-lucky {
  width: 100%;
  max-width: 32rem;
  padding: 0 clamp(10px, 4vw, 18px) 2rem;
  color: var(--sp-ink);
}
.sp-lucky-chances { color: #0c7c59; }
.dark .sp-lucky-chances { color: #34d399; }
.sp-lucky-board {
  padding: 10px;
  border-radius: 22px;
  background: linear-gradient(135deg, color-mix(in srgb, var(--sp-emerald) 22%, transparent), var(--sp-accent-soft) 48%, color-mix(in srgb, var(--sp-emerald) 22%, transparent));
}
.sp-lucky-board > div { gap: 7px; }
.sp-lucky-board :is([data-lottery-slot], [data-lottery-draw-btn]) {
  aspect-ratio: auto;
  min-width: 0;
  min-height: clamp(78px, 23vw, 106px);
  border-radius: 14px;
  padding: 6px 4px;
  overflow-wrap: anywhere;
}
.sp-lucky-board [data-lottery-draw-btn] {
  color: white;
  background: linear-gradient(145deg, #10966b, #0b7a56 72%);
  box-shadow: 0 3px 0 #07583e;
  translate: 0 -2px;
}
.sp-lucky-board [data-lottery-draw-btn] span { font-size: clamp(14px, 4.3vw, 17px); }
.sp-lucky-icon { width: clamp(36px, 11vw, 48px); }
.sp-lucky-name { margin-top: 2px; font-size: clamp(12px, 3.4vw, 14px); }
.sp-lucky-board [data-lottery-slot]:has(> span) { padding-top: 17px; }
.sp-lucky-board [data-lottery-slot] > span { top: 3px; right: 4px; font-size: 9px; line-height: 11px; }
.sp-lucky-rules {
  width: min(92vw, 26rem);
  max-height: 84dvh;
  margin: auto;
  padding: 8px;
  background: var(--sp-bg-surface);
  color: var(--sp-ink);
  border-radius: 22px;
  overflow-wrap: anywhere;
  overscroll-behavior: contain;
}
.sp-lucky-rules::backdrop { background: #12152866; backdrop-filter: blur(3px); }
.sp-lucky-rules > div:not(:first-child) { border: none; padding: 12px; }
.sp-lucky-history { border-top: 1px solid var(--sp-line); padding-top: 12px; }
.sp-lucky-history > div:first-child button { min-height: 40px; padding-inline: 8px; }
.sp-lucky-result { max-height: 90dvh; overflow-y: auto; padding: 20px; }
.sp-lucky-result, .sp-lucky-history { overflow-wrap: anywhere; }
.sp-lucky-result code, .sp-lucky-history code { min-width: 0; white-space: pre-wrap; }
.sp-lucky-result button, .sp-lucky-history code + button { flex-shrink: 0; min-height: 44px; }
</style>
