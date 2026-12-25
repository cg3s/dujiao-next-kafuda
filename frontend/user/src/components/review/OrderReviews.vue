<script setup lang="ts">
import { computed, onScopeDispose, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CircleCheck, Coins, Gift, Sparkles } from 'lucide-vue-next'
import { ApiRequestError } from '../../api/client'
import type { TicketScope } from '../../api/ticket'
import { orderReviews, type OrderReviews, type ReviewItem } from '../../api/review'
import { useLotteryEntry } from '../../composables/useLotteryEntry'
import { usePointsSummary } from '../../composables/usePointsSummary'
import { toast } from '../../composables/useToast'
import { useAppStore } from '../../stores/app'
import { useUserAuthStore } from '../../stores/userAuth'
import { getLocalizedText } from '../../utils/resellerSiteConfig'
import { resolveReviewPointsIncentive, type ReviewDraft } from '../../utils/reviews'
import OrderReviewForm from './OrderReviewForm.vue'

const props = defineProps<{
  order: { order_no: string; status: string }
  guestAuth?: TicketScope['guest']
  support?: () => void
  adminAssist?: boolean
  assistData?: OrderReviews
}>()
const { t, locale } = useI18n()
const app = useAppStore()
const auth = useUserAuthStore()
const lottery = useLotteryEntry()
const data = ref<OrderReviews>()
const selected = ref(0)
const saving = ref(false)
const error = ref('')
const granted = ref(false)
const items = computed(() => data.value?.items?.filter(item => item.can_review || item.review) || [])
const scope = computed(() => ({ orderNo: props.order.order_no, guest: props.guestAuth }))
const points = usePointsSummary(() => Boolean(data.value?.enabled && items.value.length))
const pointsIncentive = computed(() => resolveReviewPointsIncentive(points.summary.value, locale.value))
const orderHasPublished = computed(() => items.value.some(item => item.review?.status === 'published'))
const lotteryChances = computed(() => (
  data.value?.reward_available && !data.value?.reward_granted && !props.guestAuth
    ? data.value.reward_chances
    : 0
))
let epoch = 0

function label(item: ReviewItem) {
  const name = getLocalizedText(item.title, locale.value) || t('reviews.product', { id: item.product_id })
  return [name, item.sku_label].filter(Boolean).join(' · ')
}

async function load() {
  const current = ++epoch
  error.value = ''
  data.value = undefined
  saving.value = false
  granted.value = false
  if (!scope.value.orderNo || app.isResellerTenant || !['completed', 'delivered'].includes(props.order.status)) return
  if (props.adminAssist) {
    if (!props.assistData) return
    data.value = props.assistData
    selected.value = (items.value.find(item => !item.review) || items.value[0])?.product_id ?? 0
    return
  }
  try {
    const result = await orderReviews(scope.value)
    if (current !== epoch) return
    data.value = result
    selected.value = (items.value.find(item => !item.review) || items.value[0])?.product_id ?? 0
  } catch {
    // Reviews must not block the order, delivery information or support actions.
  }
}

watch([() => props.order.order_no, () => props.order.status, () => app.isResellerTenant,
  () => props.guestAuth?.email, () => props.guestAuth?.order_password, () => auth.token,
  () => props.adminAssist, () => props.assistData], load, { immediate: true })
onScopeDispose(() => { ++epoch })

async function submit(draft: ReviewDraft) {
  if (props.adminAssist) {
    toast.info(t('orderDetail.adminAssistReadOnly'))
    return
  }
  if (saving.value || !data.value?.enabled) return
  const current = epoch
  saving.value = true
  error.value = ''
  try {
    const result = await orderReviews(scope.value, draft)
    if (current !== epoch) return
    if (!data.value.reward_granted && result.reward_granted && !props.guestAuth) {
      granted.value = true
      void lottery?.refresh()
    }
    if (pointsIncentive.value && !props.guestAuth) {
      void points.refresh()
    }
    data.value = result
  } catch (cause) {
    if (current !== epoch) return
    error.value = cause instanceof ApiRequestError ? cause.message : t('reviews.saveFailed')
  } finally {
    if (current === epoch) saving.value = false
  }
}
</script>

<template>
  <section v-if="data?.enabled && items.length" class="theme-float rounded-[22px] border border-border bg-card p-5 text-foreground md:p-6"
    :aria-label="t('reviews.title')">
    <div class="flex flex-wrap items-center justify-between gap-2.5">
      <div class="flex flex-wrap items-center gap-3">
        <h2 class="text-[17px] font-bold">{{ t('reviews.title') }}</h2>
        <span v-if="items.length === 1 && items[0]" class="min-w-0 text-sm text-muted-foreground [overflow-wrap:anywhere]">{{ label(items[0]) }}</span>
        <select v-else v-model="selected" class="max-w-full rounded-xl border border-border bg-card p-2 text-base sm:text-sm"
          :aria-label="t('reviews.chooseProduct')" :disabled="saving" @change="error = ''">
          <option v-for="item in items" :key="item.product_id" :value="item.product_id">{{ label(item) }}</option>
        </select>
      </div>
      <div class="flex flex-wrap items-center gap-1.5">
        <span
          v-if="pointsIncentive && !orderHasPublished"
          class="inline-flex items-center gap-1 rounded-full border border-amber-500/35 bg-amber-500/10 px-2.5 py-1 text-xs font-semibold text-amber-800 dark:text-amber-300"
        >
          <Coins class="size-3.5 shrink-0" aria-hidden="true" />
          <span>{{ t('reviews.pointsPill', { points: pointsIncentive.points }) }}</span>
        </span>
        <span
          class="inline-flex items-center gap-1 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-1 text-xs font-semibold text-emerald-700 dark:text-emerald-300"
        >
          <Sparkles class="size-3.5 shrink-0" aria-hidden="true" />
          <span>{{ t('reviews.aiWeightPill') }}</span>
        </span>
        <span
          v-if="lotteryChances > 0"
          class="inline-flex items-center gap-1 rounded-full border border-orange-500/30 bg-orange-500/10 px-2.5 py-1 text-xs font-semibold text-orange-700 dark:text-orange-300"
        >
          <Gift class="size-3.5 shrink-0" aria-hidden="true" />
          <span>{{ t('reviews.lotteryPill', { count: lotteryChances }) }}</span>
        </span>
      </div>
    </div>
    <div v-if="granted" role="status" class="mt-3 flex flex-wrap items-center gap-2 rounded-xl bg-emerald-500/10 px-3 py-2 text-sm text-emerald-800 dark:text-emerald-200">
      <CircleCheck class="size-4" aria-hidden="true" />{{ t('reviews.granted') }}
      <RouterLink v-if="!lottery" class="font-semibold underline underline-offset-4" to="/lottery">{{ t('lottery.drawButton') }}</RouterLink>
    </div>
    <p v-else-if="guestAuth && pointsIncentive" class="mt-3 text-sm text-muted-foreground">
      {{ t('reviews.guestPointsHint', { points: pointsIncentive.points }) }}
    </p>
    <p v-else-if="guestAuth && data.reward_enabled" class="mt-3 text-sm text-muted-foreground">{{ t('reviews.guestReward') }}</p>
    <p v-else-if="lotteryChances > 0 && !pointsIncentive"
      class="mt-3 flex items-center gap-2 rounded-xl bg-amber-500/10 px-3 py-2 text-sm text-amber-900 dark:text-amber-200">
      <Gift class="size-4 shrink-0" aria-hidden="true" />{{ t('reviews.reward', lotteryChances) }}
    </p>
    <OrderReviewForm v-for="item in items" v-show="item.product_id === selected"
      :key="item.product_id + ':' + (item.review?.version ?? 0)"
      :item="item"
      :policy="data"
      :saving="saving"
      :support="support"
      :points-incentive="pointsIncentive"
      :guest="Boolean(guestAuth)"
      :order-has-published="orderHasPublished"
      :lottery-chances="lotteryChances"
      @submit="submit"
      @cancel="error = ''" />
    <div v-if="error" role="alert" class="mt-3 flex flex-wrap items-center gap-2 text-sm text-destructive">
      {{ error }}
      <button type="button" class="underline underline-offset-4" :disabled="saving" @click="load">{{ t('reviews.reload') }}</button>
    </div>
  </section>
</template>
