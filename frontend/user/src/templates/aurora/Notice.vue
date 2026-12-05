<template>
  <div class="pb-12">
    <section class="au-page-hero">
      <div class="au-grid-bg" aria-hidden="true" />
      <div class="au-container relative py-8">
        <h1 class="text-2xl font-extrabold tracking-tight text-foreground sm:text-3xl">{{ t('nav.notice') }}</h1>
        <p class="mt-1.5 text-sm text-muted-foreground">{{ t('aurora.updates.subtitle') }}</p>
      </div>
    </section>

    <section class="au-container mt-8">
      <div v-if="loading" class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div v-for="n in 4" :key="n" class="au-card h-44 animate-pulse" />
      </div>
      <div v-else-if="posts.length === 0" class="au-card py-14 text-center text-sm text-muted-foreground">
        {{ t('blog.empty') }}
      </div>
      <div v-else class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <RouterLink
          v-for="post in posts"
          :key="post.id"
          :to="`/blog/${post.slug}`"
          class="au-card au-card-hover flex flex-col justify-between p-5"
        >
          <div>
            <div class="flex items-center justify-between gap-2">
              <span class="rounded-full bg-amber-500/15 px-2.5 py-0.5 text-[10px] font-bold text-amber-700 dark:text-amber-300">
                {{ t('aurora.updates.noticeTag') }}
              </span>
              <span class="font-mono text-[11px] text-muted-foreground">{{ formatDate(post.created_at) }}</span>
            </div>
            <h2 class="mt-3 line-clamp-2 text-sm font-bold text-foreground">{{ getLocalizedText(post.title) }}</h2>
            <p v-if="getLocalizedText(post.summary)" class="mt-2 line-clamp-3 text-xs leading-relaxed text-muted-foreground">
              {{ getLocalizedText(post.summary) }}
            </p>
          </div>
          <div class="mt-4 text-xs font-semibold text-primary">{{ t('aurora.updates.readMore') }} →</div>
        </RouterLink>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { postAPI } from '../../api'
import { useLocalized } from '../../composables/useProduct'

const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const loading = ref(true)
const posts = ref<any[]>([])

const formatDate = (raw?: string) => {
  if (!raw) return ''
  const dt = new Date(raw)
  return Number.isFinite(dt.getTime()) ? dt.toISOString().slice(0, 10) : ''
}

onMounted(async () => {
  loading.value = true
  try {
    const res = await postAPI.list({ type: 'notice', page: 1, page_size: 24 })
    const data = res.data?.data
    posts.value = Array.isArray(data) ? data : (Array.isArray(data?.items) ? data.items : [])
  } finally {
    loading.value = false
  }
})
</script>
