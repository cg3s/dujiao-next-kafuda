<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Review } from '../../api/review'
defineProps<{ review: Review }>()
const { t } = useI18n()
</script>

<template>
  <div class="space-y-2 text-sm leading-relaxed [overflow-wrap:anywhere]">
    <p v-if="review.content" class="whitespace-pre-wrap">{{ review.content }}</p>
    <div v-if="review.tags?.length" class="flex flex-wrap gap-1.5">
      <span v-for="tag in review.tags" :key="tag" class="rounded-md bg-muted px-2 py-1 text-xs text-foreground/75">
        {{ t('reviews.tags.' + tag) }}
      </span>
    </div>
    <div v-if="review.reply" class="rounded-xl rounded-tl-sm bg-muted/70 px-3 py-2.5">
      <strong class="text-xs font-semibold text-emerald-700 dark:text-emerald-300">{{ t('reviews.reply') }}</strong>
      <p class="whitespace-pre-wrap">{{ review.reply }}</p>
    </div>
  </div>
</template>
