<template>
  <div class="blog-meta">
    <template v-if="post.category">
      <RouterLink
        :to="{ name: 'blog', query: { ...query, category: post.category.slug, page: undefined } }"
        class="topic"
        :style="{ '--topic-color': blogTopicColor(post.category.slug) }"
      >{{ blogText(post.category.name, locale) }}</RouterLink>
      <i v-if="date || minutes" />
    </template>
    <time v-if="date" :datetime="date">{{ date }}</time>
    <i v-if="date && minutes" />
    <span v-if="minutes" class="inline-flex items-center gap-1">
      <Clock3 :size="14" aria-hidden="true" />{{ t('blog.minutes', { n: minutes }) }}
    </span>
    <span v-if="language !== locale" class="fallback">{{ t('blog.original.' + language) }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Clock3 } from 'lucide-vue-next'
import type { LocationQuery } from 'vue-router'
import { blogDate, blogLocale, blogText, blogTopicColor, type BlogCard } from '../../utils/blog'

const props = defineProps<{ post: BlogCard; query?: LocationQuery }>()
const { t, locale } = useI18n()
const language = computed(() => blogLocale(props.post, locale.value))
const minutes = computed(() => props.post.reading_minutes?.[language.value])
const date = computed(() => blogDate(props.post.published_at))
</script>

<style scoped>
.blog-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 9px;
  font-size: 12.5px;
  font-variant-numeric: tabular-nums;
  color: var(--blog-muted);
}
.blog-meta i { width: 3px; height: 3px; border-radius: 50%; background: #a5b0b4; }
.topic {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-weight: 600;
  color: var(--topic-color);
  overflow-wrap: anywhere;
}
.dark .topic { color: color-mix(in srgb, var(--topic-color) 42%, white); }
.topic::before { content: ''; width: 7px; height: 7px; flex: none; border-radius: 50%; background: currentColor; }
.topic:hover { text-decoration: underline; }
.fallback { border-radius: 5px; background: #fff2dc; color: #945603; padding: 3px 6px; font-size: 11.5px; }
@media (max-width: 600px) {
  .blog-meta { gap: 7px; font-size: 12px; }
}
</style>
