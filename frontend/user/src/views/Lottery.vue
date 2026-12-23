<script setup lang="ts">
import { isMemberView } from '../utils/memberView'
import TicketServiceAction from '@/components/ticket/TicketServiceAction.vue'
import PromotionPosterDialog from '@/components/PromotionPosterDialog.vue'
import { lotteryGrid, lotteryPromotion } from '@/utils/lotteryPromotion'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useMediaQuery } from '@vueuse/core'
import {
  Check,
  ChevronLeft,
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
} from '../api/lottery'
import { useAppStore } from '../stores/app'
import { useUserAuthStore } from '../stores/userAuth'
import { useLotteryEntry } from '../composables/useLotteryEntry'
import { getActiveTemplate } from '../templates/registry'
import giftArt from '../templates/spotlight/assets/lottery-gift.svg'
import coinArt from '../templates/spotlight/assets/lottery-coin.svg'
import couponArt from '../templates/spotlight/assets/lottery-coupon.svg'

const { t, locale } = useI18n()
const router = useRouter()
const appStore = useAppStore()
const userAuthStore = useUserAuthStore()
const lotteryEntry = useLotteryEntry()
const narrow = useMediaQuery('(max-width: 1023px)')
const mobileSpotlight = computed(() => narrow.value && getActiveTemplate() === 'spotlight')
const rulesDialog = ref<HTMLDialogElement | null>(null)
const prizeArt = { wallet_balance: coinArt, coupon: couponArt, cdk: giftArt, thanks: giftArt }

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
const activeHistoryTab = ref<'records' | 'grants'>('records')

const spinning = ref(false)
const activeSlot = ref<number>(-1)
const errorBanner = ref('')
const resultModal = ref<LotteryRecordItem | null>(null)
const copiedCode = ref('')

let spinTimer: number | null = null
let tickerTimer: number | null = null
const tickerIndex = ref(0)

const localized = (map?: Record<string, string> | null) => {
  if (!map) return ''
  const cur = String(locale.value || appStore.locale || 'zh-CN')
  return map[cur] || map['zh-CN'] || map['zh-TW'] || map['en-US'] || Object.values(map).find(Boolean) || ''
}

const poster = computed(() => {
  if (!campaign.value || isMemberView() || appStore.isResellerTenant || typeof window === 'undefined') return
  const data = lotteryPromotion(campaign.value, window.location.origin, String(appStore.config?.brand?.site_name || ''), localized, t)
  return {
    label: t('lottery.poster'),
    hint: t('lottery.posterHint'),
    filename: 'lottery-' + campaign.value.id + '.png',
    title: data.title,
    url: data.url,
    generate: async () => {
      const { lotteryPoster } = await import('@/utils/lotteryPoster')
      return lotteryPoster(data, prizeArt)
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

const currentTicker = computed(() => {
  const list = campaign.value?.recent_winners ?? []
  if (list.length === 0) return null
  return list[tickerIndex.value % list.length]
})

const clearTimers = () => {
  if (spinTimer !== null) {
    window.clearTimeout(spinTimer)
    spinTimer = null
  }
  if (tickerTimer !== null) {
    window.clearInterval(tickerTimer)
    tickerTimer = null
  }
}

const startTicker = () => {
  if (tickerTimer !== null) {
    window.clearInterval(tickerTimer)
    tickerTimer = null
  }
  const list = campaign.value?.recent_winners ?? []
  if (list.length <= 1) return
  tickerTimer = window.setInterval(() => {
    tickerIndex.value = (tickerIndex.value + 1) % list.length
  }, 3500)
}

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
        startTicker()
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
    startTicker()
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
          <img :src="giftArt" alt="" class="w-20 shrink-0" />
        </div>
      </section>
      <section v-else class="relative overflow-hidden rounded-3xl border border-border bg-card p-6 sm:p-8 shadow-sm">
        <div class="pointer-events-none absolute -right-24 -top-24 h-64 w-64 rounded-full bg-primary/10 blur-3xl" />
        <div class="pointer-events-none absolute -bottom-24 -left-24 h-64 w-64 rounded-full bg-amber-400/10 blur-3xl" />

        <div class="relative flex flex-col gap-5 sm:flex-row sm:items-center sm:justify-between">
          <div class="space-y-2">
            <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
              <span class="inline-flex items-center gap-1.5 rounded-full border border-primary/25 bg-primary/10 px-3 py-1 text-xs font-semibold text-primary">
                <Sparkles class="h-3.5 w-3.5" />
                {{ t('lottery.badge') }}
              </span>
              <PromotionPosterDialog v-if="poster" v-bind="poster" :disabled="spinning"
                class="inline-flex min-h-11 items-center gap-1.5 text-sm font-semibold text-primary hover:underline disabled:opacity-50" />
            </div>
            <h1 class="text-2xl font-extrabold tracking-tight text-foreground sm:text-3xl">
              {{ localized(campaign.title) }}
            </h1>
            <p v-if="localized(campaign.subtitle)" class="max-w-2xl text-sm text-muted-foreground">
              {{ localized(campaign.subtitle) }}
            </p>
          </div>

          <!-- Chances Summary Pill -->
          <div class="shrink-0 rounded-2xl border border-border bg-background/80 px-5 py-3.5 text-center backdrop-blur-xs">
            <template v-if="userAuthStore.isAuthenticated">
              <div class="text-xs font-medium text-muted-foreground">{{ t('lottery.remainingChances') }}</div>
              <div class="mt-0.5 text-2xl font-extrabold text-primary">
                {{ t('lottery.chancesUnit', { count: remainingChances }) }}
              </div>
              <div v-if="campaign.daily_draw_limit > 0" class="mt-1 text-[11px] text-muted-foreground">
                {{ t('lottery.todayProgress', { used: todayDraws, limit: campaign.daily_draw_limit }) }}
              </div>
            </template>
            <template v-else>
              <div class="text-xs text-muted-foreground">{{ t('lottery.loginToPlay') }}</div>
              <RouterLink
                :to="{ path: '/auth/login', query: { redirect: '/lottery' } }"
                class="mt-2 inline-flex h-8 items-center rounded-full bg-primary px-4 text-xs font-semibold text-primary-foreground"
              >
                {{ t('lottery.goLogin') }}
              </RouterLink>
            </template>
          </div>
        </div>

        <!-- Winner Ticker -->
        <div class="relative mt-5 flex items-center gap-2.5 rounded-xl border border-border/80 bg-muted/50 px-4 py-2.5 text-xs">
          <Trophy class="h-4 w-4 shrink-0 text-amber-500" />
          <span class="shrink-0 font-semibold text-foreground">{{ t('lottery.tickerTitle') }}:</span>
          <span v-if="currentTicker" class="truncate text-muted-foreground">
            {{ t('lottery.tickerItem', { user: currentTicker.masked_user, prize: localized(currentTicker.prize_name) }) }}
          </span>
          <span v-else class="truncate text-muted-foreground">{{ t('lottery.tickerEmpty') }}</span>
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

      <!-- Main 9-Grid Board + Rules Sidebar -->
      <div class="grid gap-6 lg:grid-cols-12">
        <!-- 9-Grid Lucky Draw Board -->
        <div class="lg:col-span-7">
          <div :class="mobileSpotlight ? 'sp-lucky-board' : 'rounded-3xl border-2 border-primary/25 bg-gradient-to-br from-primary/10 via-card to-amber-500/10 p-3.5 sm:p-5 shadow-md'">
            <div class="grid grid-cols-3 gap-2.5 sm:gap-3.5">
              <template v-for="(slotIndex, cellIdx) in lotteryGrid" :key="cellIdx">
                <!-- Center Spin Trigger -->
                <button
                  v-if="slotIndex === null"
                  type="button"
                  :disabled="spinning || (isMemberView() && remainingChances > 0)"
                  data-lottery-draw-btn
                  class="group relative flex aspect-square flex-col items-center justify-center rounded-2xl bg-gradient-to-br from-primary via-primary to-indigo-600 p-2 text-center text-primary-foreground shadow-lg transition-all duration-200 hover:scale-[1.02] hover:shadow-xl active:scale-[0.98] disabled:cursor-wait disabled:opacity-80"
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
            <div v-if="currentTicker" class="flex items-center justify-center gap-2 rounded-xl bg-card p-2.5">
              <Trophy class="size-4 shrink-0 text-amber-500" aria-hidden="true" />
              <span class="truncate">{{ t('lottery.tickerItem', { user: currentTicker.masked_user, prize: localized(currentTicker.prize_name) }) }}</span>
            </div>
          </div>
        </div>

        <!-- Rules & Earn Chances Card -->
        <component
          :is="mobileSpotlight ? 'dialog' : 'div'" ref="rulesDialog"
          :class="mobileSpotlight ? 'sp-lucky-rules' : 'space-y-4 lg:col-span-5'"
          :aria-label="mobileSpotlight ? t('lottery.rulesTitle') : undefined"
        >
          <div v-if="mobileSpotlight" class="flex items-center justify-between pl-5">
            <h2 class="font-bold">{{ t('lottery.rulesTitle') }}</h2>
            <button type="button" class="grid size-11 place-items-center" :aria-label="t('common.close')" @click="rulesDialog?.close()">
              <X class="size-5" />
            </button>
          </div>
          <div class="rounded-2xl border border-border bg-card p-5 space-y-3">
            <h2 class="flex items-center gap-2 text-sm font-bold text-foreground">
              <Gift class="h-4 w-4 text-primary" />
              {{ t('lottery.orderRuleCardTitle') }}
            </h2>
            <p class="text-sm leading-relaxed text-muted-foreground">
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
              class="rounded-xl border border-amber-400/30 bg-amber-500/10 px-3.5 py-2 text-xs font-medium text-amber-700 dark:text-amber-300"
            >
              {{ t('lottery.guaranteeTip', { count: campaign.guarantee_after }) }}
            </div>
            <RouterLink
              to="/products"
              class="inline-flex h-9 w-full items-center justify-center gap-2 rounded-xl border border-primary/30 bg-primary/5 text-xs font-semibold text-primary transition-colors hover:bg-primary/10"
            >
              <ShoppingBag class="h-3.5 w-3.5" />
              {{ t('lottery.goShopping') }}
            </RouterLink>
          </div>

          <div v-if="localized(campaign.rules)" class="rounded-2xl border border-border bg-card p-5 space-y-2.5">
            <h2 v-if="!mobileSpotlight" class="text-sm font-bold text-foreground">{{ t('lottery.rulesTitle') }}</h2>
            <div class="whitespace-pre-line text-xs leading-relaxed text-muted-foreground">
              {{ localized(campaign.rules) }}
            </div>
          </div>
        </component>
      </div>

      <!-- Personal History Tabs (Authenticated) -->
      <section v-if="userAuthStore.isAuthenticated" :class="mobileSpotlight ? 'sp-lucky-history space-y-3' : 'rounded-2xl border border-border bg-card p-5 sm:p-6 space-y-4'">
        <div class="flex flex-wrap items-center gap-2 border-b border-border pb-3">
          <button
            type="button"
            class="rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-colors"
            :class="activeHistoryTab === 'records' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted'"
            @click="activeHistoryTab = 'records'"
          >
            {{ t('lottery.tabRecords') }} ({{ myRecords.length }})
          </button>
          <button
            type="button"
            class="rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-colors"
            :class="activeHistoryTab === 'grants' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted'"
            @click="activeHistoryTab = 'grants'"
          >
            {{ t('lottery.tabGrants') }} ({{ myGrants.length }})
          </button>
          <TicketServiceAction business="lottery" />
        </div>

        <!-- My Records -->
        <div v-if="activeHistoryTab === 'records'" class="space-y-2.5">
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
  background: radial-gradient(ellipse 85% 300px at 88% 0, var(--sp-accent-soft), transparent);
}
.sp-lucky-chances { color: #444fc5; }
.dark .sp-lucky-chances { color: #b7bfff; }
.sp-lucky-board {
  padding: 10px;
  border-radius: 22px;
  background: linear-gradient(135deg, #797bff30, var(--sp-accent-soft) 48%, #797bff30);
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
  background: linear-gradient(145deg, #7477f5, #5054ce 72%);
  box-shadow: 0 3px 0 #393eb2;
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
