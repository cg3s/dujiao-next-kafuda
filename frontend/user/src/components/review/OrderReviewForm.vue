<script setup lang="ts">
import { isMemberView } from '../../utils/memberView'
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Headset, ShieldCheck, Star } from 'lucide-vue-next'
import type { OrderReviews, ReviewItem } from '../../api/review'
import { maxTags, reviewDraft, reviewTextError, selectRating, tagsForRating, toggleTag, type ReviewDraft } from '../../utils/reviews'
import { Button } from '../ui/button'
import { Textarea } from '../ui/textarea'
import ReviewStars from './ReviewStars.vue'
import ReviewContent from './ReviewContent.vue'

const props = defineProps<{
  item: ReviewItem
  policy: OrderReviews
  saving: boolean
  support?: () => void
}>()
const emit = defineEmits<{ submit: [draft: ReviewDraft]; cancel: [] }>()
const { t } = useI18n()
const draft = ref(reviewDraft(props.item))
const editing = ref(!props.item.review)
const low = computed(() => draft.value.rating > 0 && draft.value.rating <= props.policy.low_rating)
const tags = computed(() => tagsForRating(draft.value.rating, props.policy.low_rating))
const size = computed(() => Array.from(draft.value.content).length)
const invalid = computed(() => reviewTextError(draft.value.content, props.policy.max_length))
const id = useId()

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
  <div class="mt-4 border-t pt-4">
    <template v-if="!editing && item.review">
      <div class="flex flex-wrap items-center gap-3">
        <ReviewStars :value="item.review.rating" class="text-lg" />
        <span role="status" class="text-sm text-muted-foreground">{{ t('reviews.status.' + item.review.status) }}</span>
        <Button v-if="policy.allow_edit && item.can_review && !isMemberView()" type="button" variant="outline" size="sm"
          class="ml-auto rounded-full" @click="editing = true">{{ t('reviews.edit') }}</Button>
      </div>
      <p v-if="item.review.reason" class="mt-3 text-sm text-amber-800 dark:text-amber-300 [overflow-wrap:anywhere]">
        {{ t('reviews.reason', { reason: item.review.reason }) }}
      </p>
      <ReviewContent :review="item.review" class="mt-3" />
    </template>
    <fieldset v-else-if="item.can_review" class="min-w-0 text-center" :disabled="saving || isMemberView()">
      <legend class="mx-auto font-semibold">{{ t('reviews.question') }}</legend>
      <div class="mt-1 flex justify-center">
        <button v-for="n in 5" :key="n" type="button" :aria-label="t('reviews.stars', { n }) + ' ' + t('reviews.rating.' + n)"
          :aria-pressed="draft.rating === n" class="grid size-11 place-items-center rounded-lg transition-transform motion-safe:hover:scale-110 sm:size-12"
          @click="selectRating(draft, n, policy.low_rating)">
          <Star aria-hidden="true" class="size-8 fill-current" :class="n <= draft.rating ? 'text-amber-500 dark:text-amber-400' : 'text-muted-foreground/25'" />
        </button>
      </div>
      <span class="text-sm text-muted-foreground" aria-live="polite">{{ t('reviews.rating.' + draft.rating) }}</span>
    </fieldset>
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
        <Textarea :id="id" v-model="draft.content" :placeholder="t('reviews.prompt')" :disabled="saving"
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
        <Button type="submit" class="h-11 rounded-full bg-foreground px-6 font-semibold text-background hover:bg-foreground/90"
          :disabled="saving || !!invalid">{{ t(saving ? 'reviews.saving' : item.review ? 'reviews.save' : 'reviews.submit') }}</Button>
      </div>
    </form>
  </div>
</template>
