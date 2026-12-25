<script setup lang="ts">
import { isMemberView } from '../../utils/memberView'
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, ChevronDown, Coins, Headset, ShieldCheck, Sparkles, Star } from 'lucide-vue-next'
import type { OrderReviews, ReviewItem } from '../../api/review'
import {
  AI_WEIGHT_MIN_CHARS,
  maxTags,
  reviewDraft,
  reviewQualifiesForAiWeight,
  reviewQualifiesForPoints,
  reviewRemainingAiChars,
  reviewTextError,
  selectRating,
  tagsForRating,
  toggleTag,
  type ReviewDraft,
  type ReviewPointsIncentive,
} from '../../utils/reviews'
import { Button } from '../ui/button'
import { Textarea } from '../ui/textarea'
import ReviewStars from './ReviewStars.vue'
import ReviewContent from './ReviewContent.vue'

const props = defineProps<{
  item: ReviewItem
  policy: OrderReviews
  saving: boolean
  support?: () => void
  pointsIncentive?: ReviewPointsIncentive | null
  guest?: boolean
  orderHasPublished?: boolean
  lotteryChances?: number
}>()
const emit = defineEmits<{ submit: [draft: ReviewDraft]; cancel: [] }>()
const { t } = useI18n()
const draft = ref(reviewDraft(props.item))
const editing = ref(!props.item.review)
const rulesOpen = ref(false)
const low = computed(() => draft.value.rating > 0 && draft.value.rating <= props.policy.low_rating)
const tags = computed(() => tagsForRating(draft.value.rating, props.policy.low_rating))
const size = computed(() => Array.from(draft.value.content).length)
const invalid = computed(() => reviewTextError(draft.value.content, props.policy.max_length))
const id = useId()

const canEarnOrderPoints = computed(() => Boolean(props.pointsIncentive && !props.guest && !props.orderHasPublished))
const qualifiesPoints = computed(() => reviewQualifiesForPoints(draft.value))
const qualifiesAiWeight = computed(() => reviewQualifiesForAiWeight(draft.value))
const remainingAiChars = computed(() => reviewRemainingAiChars(draft.value.content))
const pointsCenterPath = computed(() => (props.guest ? '/promotions/points' : '/me/points'))

function cancel() {
  editing.value = false
  draft.value = reviewDraft(props.item)
  emit('cancel')
}

function submit() {
  if (!props.saving && props.item.can_review && draft.value.rating && !invalid.value) {
    emit('submit', { ...draft.value, content: draft.value.content.trim() })
  }
}
</script>

<template>
  <div class="mt-4 border-t border-border/70 pt-4">
    <!-- Submitted Review View -->
    <template v-if="!editing && item.review">
      <div class="flex flex-wrap items-center gap-3">
        <ReviewStars :value="item.review.rating" class="text-lg" />
        <span role="status" class="text-sm text-muted-foreground">{{ t('reviews.status.' + item.review.status) }}</span>
        <Button v-if="policy.allow_edit && item.can_review && !isMemberView()" type="button" variant="outline" size="sm"
          class="ml-auto rounded-full" @click="editing = true">{{ t('reviews.edit') }}</Button>
      </div>

      <!-- Rating-only nudge: help buyer complete tag/comment to claim review points -->
      <div
        v-if="item.review.status === 'rating' && canEarnOrderPoints && pointsIncentive"
        class="mt-3 flex flex-wrap items-center justify-between gap-2.5 rounded-xl border border-amber-500/35 bg-amber-500/10 px-3.5 py-2.5 text-xs"
      >
        <span class="font-medium text-amber-900 dark:text-amber-200">
          {{ t('reviews.ratingOnlyPointsNudge', { points: pointsIncentive.points }) }}
        </span>
        <button
          v-if="policy.allow_edit && item.can_review && !isMemberView()"
          type="button"
          class="shrink-0 rounded-full bg-amber-500 px-3 py-1 font-semibold text-white transition-opacity hover:opacity-90"
          @click="editing = true"
        >
          {{ t('reviews.completeToClaimPoints', { points: pointsIncentive.points }) }}
        </button>
      </div>

      <!-- Published / Pending points feedback -->
      <div
        v-else-if="item.review.status === 'published' && pointsIncentive && !guest"
        class="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-3.5 py-2 text-xs text-emerald-800 dark:text-emerald-200"
      >
        <span class="inline-flex items-center gap-1.5 font-medium">
          <Coins class="size-3.5 shrink-0" aria-hidden="true" />
          <span>{{ t('reviews.pointsEarnedNotice', { points: pointsIncentive.points }) }}</span>
        </span>
        <RouterLink :to="pointsCenterPath" class="shrink-0 font-semibold underline underline-offset-4">
          {{ t('reviews.goPointsCenter') }} →
        </RouterLink>
      </div>

      <div
        v-else-if="item.review.status === 'pending' && pointsIncentive && !guest"
        class="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3.5 py-2 text-xs text-amber-900 dark:text-amber-200"
      >
        <span class="inline-flex items-center gap-1.5 font-medium">
          <Coins class="size-3.5 shrink-0" aria-hidden="true" />
          <span>{{ t('reviews.pointsPendingNotice', { points: pointsIncentive.points }) }}</span>
        </span>
        <RouterLink :to="pointsCenterPath" class="shrink-0 font-semibold underline underline-offset-4">
          {{ t('reviews.viewPointsCenter') }} →
        </RouterLink>
      </div>

      <p v-if="item.review.reason" class="mt-3 text-sm text-amber-800 dark:text-amber-300 [overflow-wrap:anywhere]">
        {{ t('reviews.reason', { reason: item.review.reason }) }}
      </p>
      <ReviewContent :review="item.review" class="mt-3" />
    </template>

    <!-- Scheme C: Minimal 3-Step Task Micro-Stepper + Expandable Rules -->
    <template v-else-if="item.can_review">
      <div class="mb-4 rounded-2xl border border-border/80 bg-muted/35 px-3.5 py-2.5 text-xs">
        <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
          <div class="flex flex-wrap items-center gap-1.5 sm:gap-2">
            <span
              class="inline-flex items-center gap-1 font-medium"
              :class="draft.rating > 0 ? 'text-emerald-700 dark:text-emerald-300' : 'text-foreground'"
            >
              <span
                class="grid size-4 place-items-center rounded-full text-[10px] font-bold"
                :class="draft.rating > 0 ? 'bg-emerald-500 text-white' : 'bg-border text-foreground'"
              >
                <Check v-if="draft.rating > 0" class="size-2.5" :stroke-width="3" aria-hidden="true" />
                <template v-else>1</template>
              </span>
              <span>{{ t('reviews.stepper.rate') }}</span>
            </span>

            <template v-if="canEarnOrderPoints && pointsIncentive">
              <span class="text-muted-foreground" aria-hidden="true">→</span>
              <span
                class="inline-flex items-center gap-1 font-medium"
                :class="qualifiesPoints ? 'text-emerald-700 dark:text-emerald-300' : 'text-foreground'"
              >
                <span
                  class="grid size-4 place-items-center rounded-full text-[10px] font-bold"
                  :class="qualifiesPoints ? 'bg-emerald-500 text-white' : 'bg-border text-foreground'"
                >
                  <Check v-if="qualifiesPoints" class="size-2.5" :stroke-width="3" aria-hidden="true" />
                  <template v-else>2</template>
                </span>
                <span>{{ t('reviews.stepper.tagOrText', { points: pointsIncentive.points }) }}</span>
              </span>
            </template>

            <span class="text-muted-foreground" aria-hidden="true">→</span>
            <span
              class="inline-flex items-center gap-1 font-semibold"
              :class="qualifiesAiWeight ? 'text-emerald-700 dark:text-emerald-300' : 'text-muted-foreground'"
            >
              <Sparkles class="size-3.5 shrink-0" aria-hidden="true" />
              <span>{{ t('reviews.stepper.aiWeight', { min: AI_WEIGHT_MIN_CHARS }) }}</span>
            </span>
          </div>

          <RouterLink
            v-if="pointsIncentive && !guest"
            :to="pointsCenterPath"
            class="shrink-0 font-semibold text-amber-700 transition-opacity hover:opacity-80 dark:text-amber-300"
          >
            {{
              pointsIncentive.targetGift
                ? t('reviews.pointsBalanceGift', { balance: pointsIncentive.balance, gift: pointsIncentive.targetGift.name })
                : t('reviews.pointsBalanceLink', { balance: pointsIncentive.balance })
            }} →
          </RouterLink>
        </div>

        <div class="mt-2 border-t border-border/60 pt-2">
          <button
            type="button"
            class="inline-flex items-center gap-1 text-[11.5px] font-medium text-muted-foreground transition-colors hover:text-foreground"
            :aria-expanded="rulesOpen"
            @click="rulesOpen = !rulesOpen"
          >
            <span>{{ t('reviews.rulesToggle') }}</span>
            <ChevronDown class="size-3.5 transition-transform duration-200" :class="rulesOpen ? 'rotate-180' : ''" aria-hidden="true" />
          </button>

          <ul v-if="rulesOpen" class="mt-2 space-y-1.5 text-[11.5px] leading-relaxed text-muted-foreground">
            <li v-if="pointsIncentive">
              <strong class="text-foreground">{{ t('reviews.rules.pointsTitle') }}</strong>
              {{ t('reviews.rules.pointsDesc', { points: pointsIncentive.points }) }}
            </li>
            <li>
              <strong class="text-foreground">{{ t('reviews.rules.aiTitle') }}</strong>
              {{ t('reviews.rules.aiDesc') }}
            </li>
            <li v-if="lotteryChances && lotteryChances > 0">
              <strong class="text-foreground">{{ t('reviews.rules.lotteryTitle') }}</strong>
              {{ t('reviews.reward', lotteryChances) }}
            </li>
          </ul>
        </div>
      </div>

      <fieldset class="min-w-0 text-center" :disabled="saving || isMemberView()">
        <legend class="mx-auto font-semibold">{{ t('reviews.question') }}</legend>
        <div class="mt-1 flex justify-center">
          <button v-for="n in 5" :key="n" type="button" :aria-label="t('reviews.stars', { n }) + ' ' + t('reviews.rating.' + n)"
            :aria-pressed="draft.rating === n" class="grid size-11 place-items-center rounded-lg transition-transform motion-safe:hover:scale-110 sm:size-12"
            @click="selectRating(draft, n, policy.low_rating)">
            <Star aria-hidden="true" class="size-8 fill-current" :class="n <= draft.rating ? 'text-amber-500 dark:text-amber-400' : 'text-muted-foreground/25'" />
          </button>
        </div>
        <span class="text-sm text-muted-foreground" aria-live="polite">{{ t('reviews.rating.' + draft.rating) }}</span>

        <!-- Live Unlock Status Pill -->
        <div v-if="draft.rating > 0 && !guest" class="mt-2.5 flex flex-wrap items-center justify-center gap-1.5">
          <span
            v-if="canEarnOrderPoints && pointsIncentive && !qualifiesPoints"
            class="inline-flex items-center gap-1 rounded-full border border-amber-500/40 bg-amber-500/12 px-3 py-1 text-xs font-medium text-amber-900 dark:text-amber-200"
          >
            <Coins class="size-3.5 shrink-0" aria-hidden="true" />
            <span>{{ t('reviews.unlockNeedTagOrText', { points: pointsIncentive.points }) }}</span>
          </span>
          <span
            v-else-if="canEarnOrderPoints && pointsIncentive && qualifiesPoints"
            class="inline-flex items-center gap-1 rounded-full border border-emerald-500/40 bg-emerald-500/12 px-3 py-1 text-xs font-semibold text-emerald-700 dark:text-emerald-300"
          >
            <Check class="size-3.5 shrink-0" aria-hidden="true" />
            <span>{{ t(policy.moderation === 'auto' ? 'reviews.unlockReadyAuto' : 'reviews.unlockReadyManual', { points: pointsIncentive.points }) }}</span>
          </span>
          <span
            v-if="qualifiesAiWeight"
            class="inline-flex items-center gap-1 rounded-full border border-emerald-500/35 bg-emerald-500/12 px-3 py-1 text-xs font-semibold text-emerald-700 dark:text-emerald-300"
          >
            <Sparkles class="size-3.5 shrink-0" aria-hidden="true" />
            <span>{{ t('reviews.aiWeightActive') }}</span>
          </span>
          <span
            v-else-if="qualifiesPoints"
            class="inline-flex items-center gap-1 rounded-full border border-emerald-500/25 bg-emerald-500/8 px-3 py-1 text-xs font-medium text-emerald-700 dark:text-emerald-300"
          >
            <Sparkles class="size-3.5 shrink-0" aria-hidden="true" />
            <span>{{ t('reviews.aiWeightHint', { n: remainingAiChars }) }}</span>
          </span>
        </div>
      </fieldset>
    </template>

    <div v-if="low && support" class="mt-3 flex flex-wrap items-center justify-between gap-x-2 rounded-xl bg-amber-500/10 px-3 py-1 text-sm text-amber-900 dark:text-amber-200">
      <span>{{ t('reviews.help') }}</span>
      <button type="button" class="inline-flex min-h-10 items-center gap-1.5 font-semibold underline-offset-4 hover:underline"
        aria-haspopup="dialog" @click="support()"><Headset aria-hidden="true" class="size-4" />{{ t('reviews.contact') }}</button>
    </div>

    <form v-if="editing && item.can_review && draft.rating" class="mt-4 space-y-4" @submit.prevent="submit">
      <fieldset :disabled="saving">
        <legend class="mb-2 text-sm font-medium">{{ t('reviews.tagLabel', { n: maxTags }) }}</legend>
        <div class="flex flex-wrap gap-2">
          <button v-for="tag in tags" :key="tag" type="button" :aria-pressed="draft.tags.includes(tag)"
            :disabled="draft.tags.length >= maxTags && !draft.tags.includes(tag)"
            class="inline-flex min-h-10 items-center gap-1 rounded-full border border-transparent bg-muted px-3 text-sm aria-pressed:border-emerald-600/50 aria-pressed:bg-emerald-500/10 aria-pressed:text-emerald-800 disabled:opacity-50 dark:aria-pressed:text-emerald-200"
            @click="toggleTag(draft.tags, tag)">
            <Check v-if="draft.tags.includes(tag)" aria-hidden="true" class="size-3.5" />{{ t('reviews.tags.' + tag) }}
          </button>
        </div>
      </fieldset>
      <div>
        <div class="mb-2 flex items-center justify-between gap-2 text-sm">
          <label :for="id" class="font-medium">{{ t('reviews.content') }}</label>
          <span class="text-xs tabular-nums text-muted-foreground">{{ size }} / {{ policy.max_length }}</span>
        </div>
        <Textarea :id="id" v-model="draft.content" :placeholder="t('reviews.promptWithAi')" :disabled="saving"
          class="min-h-24 rounded-2xl bg-muted/50 p-3 text-base sm:text-sm" :aria-invalid="!!invalid" :aria-describedby="id + '-info'" />
        <div :id="id + '-info'">
          <p v-if="invalid" role="alert" class="mt-2 text-sm text-destructive">{{ t('reviews.errors.' + invalid, { n: policy.max_length }) }}</p>
          <p class="mt-2 text-xs leading-relaxed text-muted-foreground">
            <ShieldCheck class="mr-1 inline size-4" aria-hidden="true" />{{ t(policy.moderation === 'auto' ? 'reviews.auto' : 'reviews.manual') }}
            {{ t('reviews.privacy') }}
          </p>
        </div>
      </div>
      <div class="flex flex-wrap justify-end gap-2">
        <Button v-if="item.review" type="button" class="rounded-full" variant="ghost" :disabled="saving" @click="cancel">{{ t('common.cancel') }}</Button>
        <Button
          type="submit"
          class="h-11 rounded-full px-6 font-semibold"
          :class="canEarnOrderPoints && pointsIncentive && qualifiesPoints
            ? 'bg-amber-500 text-white hover:bg-amber-600'
            : 'bg-foreground text-background hover:bg-foreground/90'"
          :disabled="saving || !!invalid"
        >
          {{
            saving
              ? t('reviews.saving')
              : canEarnOrderPoints && pointsIncentive && qualifiesPoints
                ? t('reviews.submitWithPoints', { points: pointsIncentive.points })
                : t(item.review ? 'reviews.save' : 'reviews.submit')
          }}
        </Button>
      </div>
    </form>
  </div>
</template>
