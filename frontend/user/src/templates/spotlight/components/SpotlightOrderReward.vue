<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { ArrowRight, Clock, Gift, KeyRound, Sparkles, Ticket, Wallet } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { lotteryAPI, type LotteryPrizePublic, type LotteryPublicCampaign } from '../../../api/lottery'
import { useLotteryEntry } from '../../../composables/useLotteryEntry'
import { toast } from '../../../composables/useToast'
import { getLocalizedText } from '../../../utils/resellerSiteConfig'

const CAMPAIGN_CACHE_TTL_MS = 60_000
let cachedCampaign: LotteryPublicCampaign | null = null
let cachedAt = 0
let inflightCampaign: Promise<LotteryPublicCampaign | null> | null = null

async function loadActiveCampaign(): Promise<LotteryPublicCampaign | null> {
  if (cachedCampaign && Date.now() - cachedAt < CAMPAIGN_CACHE_TTL_MS) {
    return cachedCampaign
  }
  if (!inflightCampaign) {
    inflightCampaign = lotteryAPI.getActive()
      .then((res) => {
        const data = (res.data?.data ?? null) as LotteryPublicCampaign | null
        cachedCampaign = data
        cachedAt = Date.now()
        return data
      })
      .catch(() => null)
      .finally(() => {
        inflightCampaign = null
      })
  }
  return inflightCampaign
}

const props = defineProps<{ orderNo: string; adminAssist?: boolean; assistChances?: number }>()
const { t, locale } = useI18n()
const lottery = useLotteryEntry()
const campaign = ref<LotteryPublicCampaign | null>(cachedCampaign)

const chances = computed(() => props.adminAssist ? (props.assistChances ?? 0) : (lottery?.orderChances.value ?? 0))
const totalChances = computed(() => props.adminAssist ? 0 : (lottery?.chances.value ?? 0))

watch([() => props.orderNo, () => props.adminAssist], ([number, assist], _, onCleanup) => {
  if (!lottery || assist) return
  lottery.orderNo.value = number
  onCleanup(() => {
    if (lottery.orderNo.value === number) lottery.orderNo.value = ''
  })
}, { immediate: true })

watch(chances, (count) => {
  if (count <= 0) return
  void loadActiveCampaign().then((data) => {
    if (data) campaign.value = data
  })
}, { immediate: true })

const previewPrizes = computed(() => {
  const all = (campaign.value?.prizes ?? []).filter((prize) => prize.prize_type !== 'thanks')
  if (!all.length) return []
  const inStock = all.filter((prize) => prize.in_stock)
  const pool = inStock.length ? inStock : all
  return [...pool]
    .sort((a, b) => Number(b.is_highlight) - Number(a.is_highlight) || a.slot_index - b.slot_index)
    .slice(0, 3)
    .map((prize) => ({
      id: prize.id,
      type: prize.prize_type,
      name: getLocalizedText(prize.name, locale.value),
    }))
    .filter((prize) => Boolean(prize.name))
})

const countdownText = computed(() => {
  const raw = lottery?.endsAt.value || campaign.value?.ends_at || null
  if (!raw) return ''
  const remainingMs = Date.parse(raw) - Date.now()
  if (!Number.isFinite(remainingMs) || remainingMs <= 0) return ''
  const totalHours = Math.floor(remainingMs / 3_600_000)
  if (totalHours >= 24) {
    return t('lottery.orderCard.endsInDays', {
      days: Math.floor(totalHours / 24),
      hours: totalHours % 24,
    })
  }
  if (totalHours >= 1) {
    return t('lottery.orderCard.endsInHours', { hours: totalHours })
  }
  return t('lottery.orderCard.endsSoon')
})

const ctaHint = computed(() => {
  if (!props.adminAssist && totalChances.value > chances.value) {
    return t('lottery.orderCard.totalHint', { total: totalChances.value })
  }
  return t('lottery.orderCard.instantHint')
})

function prizeIcon(type: LotteryPrizePublic['prize_type']) {
  if (type === 'wallet_balance') return Wallet
  if (type === 'coupon') return Ticket
  return KeyRound
}

function notifyReadOnly() {
  toast.info(t('orderDetail.adminAssistReadOnly'))
}
</script>

<template>
  <component
    :is="adminAssist ? 'button' : RouterLink"
    v-if="chances > 0"
    :type="adminAssist ? 'button' : undefined"
    :to="adminAssist ? undefined : '/lottery'"
    class="sp-order-lottery group relative block w-full overflow-hidden rounded-[22px] p-4 text-left transition-all sm:px-6 sm:py-5"
    @click="adminAssist ? notifyReadOnly() : undefined"
  >
    <svg
      aria-hidden="true"
      class="pointer-events-none absolute right-2 top-2 h-24 w-24 text-orange-400/20 dark:text-orange-300/15"
      viewBox="0 0 100 100"
      fill="currentColor"
    >
      <path d="M58 10l4 12 12 4-12 4-4 12-4-12-12-4 12-4 4-12zM84 54l2.5 7.5L94 64l-7.5 2.5L84 74l-2.5-7.5L74 64l7.5-2.5L84 54zM28 62l2 6 6 2-6 2-2 6-2-6-6-2 6-2 2-6z" />
    </svg>

    <div class="relative z-10 flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
      <div class="flex min-w-0 items-start gap-3.5 sm:items-center">
        <div class="relative shrink-0">
          <span class="sp-order-lottery-gift grid size-[52px] place-items-center rounded-2xl bg-gradient-to-br from-[#ffb340] via-[#f97316] to-[#ea580c] text-white shadow-lg shadow-orange-500/30">
            <Gift aria-hidden="true" class="size-6" />
          </span>
          <span
            class="sp-order-lottery-count absolute -right-1.5 -top-1.5 inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-rose-500 px-1.5 text-[11px] font-bold tabular-nums text-white ring-2 ring-[#fff6ea] dark:ring-[#2a1a10]"
          >
            ×{{ chances }}
          </span>
        </div>

        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-1.5">
            <span class="inline-flex items-center gap-1 rounded-full bg-orange-500/15 px-2.5 py-0.5 text-[11px] font-bold text-orange-700 dark:bg-orange-400/20 dark:text-orange-200">
              <Sparkles aria-hidden="true" class="size-3" />
              {{ t('lottery.orderCard.badge') }}
            </span>
            <span
              v-if="countdownText"
              class="inline-flex items-center gap-1 rounded-full bg-white/80 px-2 py-0.5 text-[11px] font-medium text-amber-800 ring-1 ring-amber-200/80 dark:bg-orange-950/60 dark:text-amber-200 dark:ring-orange-400/25"
            >
              <Clock aria-hidden="true" class="size-3" />
              {{ countdownText }}
            </span>
          </div>

          <p class="mt-1.5 text-[15px] font-extrabold leading-snug tracking-tight text-slate-900 dark:text-orange-50 sm:text-[17px]">
            {{ t('lottery.orderCard.headline', { count: chances }, chances) }}
          </p>

          <div v-if="previewPrizes.length" class="mt-2.5 flex flex-wrap items-center gap-1.5">
            <span
              v-for="prize in previewPrizes"
              :key="prize.id"
              class="inline-flex max-w-full items-center gap-1 rounded-full bg-white/85 px-2.5 py-0.5 text-xs font-medium text-orange-900 ring-1 ring-orange-200/80 dark:bg-orange-950/65 dark:text-orange-100 dark:ring-orange-400/25"
            >
              <component :is="prizeIcon(prize.type)" aria-hidden="true" class="size-3 shrink-0 text-orange-600 dark:text-orange-300" />
              <span class="truncate">{{ prize.name }}</span>
            </span>
          </div>
          <p v-else class="mt-1 text-xs leading-5 text-amber-900/75 dark:text-orange-200/80">
            {{ t('lottery.orderCard.fallbackDesc') }}
          </p>
        </div>
      </div>

      <div class="flex shrink-0 flex-col items-stretch sm:items-end">
        <span class="sp-order-lottery-cta inline-flex items-center justify-center gap-1.5 rounded-full bg-gradient-to-r from-[#ff7a18] to-[#ea580c] px-5 py-2.5 text-sm font-bold text-white shadow-md shadow-orange-500/35 transition-transform group-hover:-translate-y-0.5">
          {{ t('lottery.orderCard.cta') }}
          <ArrowRight aria-hidden="true" class="size-4 motion-safe:transition-transform motion-safe:group-hover:translate-x-0.5" />
        </span>
        <span class="mt-1.5 text-center text-[11px] text-amber-900/65 dark:text-orange-200/70 sm:text-right">
          {{ ctaHint }}
        </span>
      </div>
    </div>
  </component>
</template>

<style scoped>
.sp-order-lottery {
  background:
    radial-gradient(circle at 92% 18%, rgba(255, 180, 73, 0.30) 0%, rgba(255, 180, 73, 0) 48%),
    radial-gradient(circle at 12% 100%, rgba(255, 145, 56, 0.14) 0%, rgba(255, 145, 56, 0) 42%),
    linear-gradient(135deg, #fffaf2 0%, #fff2e0 55%, #ffe9cf 100%);
  border: 1px solid rgba(237, 105, 12, 0.24);
  box-shadow: 0 14px 32px -20px rgba(234, 88, 12, 0.38), inset 0 1px 0 rgba(255, 255, 255, 0.85);
}

.sp-order-lottery:hover {
  border-color: rgba(237, 105, 12, 0.48);
}

:global(.dark) .sp-order-lottery {
  background:
    radial-gradient(circle at 92% 18%, rgba(251, 146, 60, 0.22) 0%, rgba(251, 146, 60, 0) 52%),
    linear-gradient(135deg, rgba(154, 52, 18, 0.34) 0%, rgba(124, 45, 18, 0.24) 55%, rgba(67, 20, 7, 0.32) 100%);
  border-color: rgba(251, 146, 60, 0.34);
  box-shadow: 0 14px 32px -20px rgba(0, 0, 0, 0.55), inset 0 1px 0 rgba(255, 237, 213, 0.08);
}

:global(.dark) .sp-order-lottery:hover {
  border-color: rgba(251, 146, 60, 0.56);
}

.sp-order-lottery-cta {
  position: relative;
  overflow: hidden;
}

.sp-order-lottery-cta::after {
  content: '';
  position: absolute;
  inset: 0;
  width: 45%;
  background: linear-gradient(90deg, transparent, rgba(255, 255, 255, 0.36), transparent);
  animation: spLotteryShimmer 3.4s ease-in-out infinite;
  pointer-events: none;
}

.sp-order-lottery-gift {
  animation: spLotteryFloat 3.2s ease-in-out infinite;
}

.sp-order-lottery-count {
  animation: spLotteryPulse 2.6s ease-out infinite;
}

@keyframes spLotteryShimmer {
  0% { transform: translateX(-140%) skewX(-18deg); }
  45%, 100% { transform: translateX(240%) skewX(-18deg); }
}

@keyframes spLotteryFloat {
  0%, 100% { transform: translateY(0px) rotate(0deg); }
  50% { transform: translateY(-3px) rotate(-3deg); }
}

@keyframes spLotteryPulse {
  0% { box-shadow: 0 0 0 0 rgba(237, 105, 12, 0.35); }
  70% { box-shadow: 0 0 0 8px rgba(237, 105, 12, 0); }
  100% { box-shadow: 0 0 0 0 rgba(237, 105, 12, 0); }
}

@media (prefers-reduced-motion: reduce) {
  .sp-order-lottery-cta::after,
  .sp-order-lottery-gift,
  .sp-order-lottery-count {
    animation: none;
  }
}
</style>
