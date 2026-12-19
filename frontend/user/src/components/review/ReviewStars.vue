<script setup lang="ts">
import { Star } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
defineProps<{ value: number }>()
const { t } = useI18n()
</script>

<template>
  <span class="inline-flex shrink-0 gap-0.5 text-amber-500 dark:text-amber-400" role="img"
    :aria-label="t('reviews.stars', { n: value })">
    <span v-for="n in 5" :key="n" class="relative">
      <Star aria-hidden="true" class="size-[1em] fill-current text-muted-foreground/25" />
      <Star v-if="value > n - 1" aria-hidden="true" class="absolute inset-0 size-[1em] fill-current"
        :style="{ clipPath: 'inset(0 ' + Math.max(0, n - value) * 100 + '% 0 0)' }" />
    </span>
  </span>
</template>
