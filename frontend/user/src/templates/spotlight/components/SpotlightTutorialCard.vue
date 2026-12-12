<template>
  <section class="sp-card-subtle space-y-4 p-5">
    <div class="flex items-center gap-3">
      <PlayCircle class="h-6 w-6 shrink-0" />
      <h3 class="min-w-0 flex-1 text-base font-semibold">{{ entry.title }}</h3>
      <span v-if="entry.duration" class="rounded-full bg-secondary px-2.5 py-1 font-mono text-xs">
        {{ entry.duration }}
      </span>
    </div>
    <ol v-if="steps.length" class="list-decimal space-y-2 pl-5 text-sm text-muted-foreground">
      <li v-for="(step, index) in steps" :key="index">{{ step }}</li>
    </ol>
    <RouterLink
      :to="{ name: 'tutorial-detail', params: { slug: entry.slug } }"
      class="sp-btn-primary inline-flex min-h-10 items-center gap-2 px-5 py-2 text-xs font-semibold"
    >
      {{ t('spotlight.drawer.openTutorial') }}
      <ArrowRight class="h-3.5 w-3.5 shrink-0" />
    </RouterLink>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, PlayCircle } from 'lucide-vue-next'
import { tutorialAPI } from '../../../api'
import { useLocalized } from '../../../composables/useProduct'

export interface SpotlightTutorialEntry {
  slug: string
  title: string
  duration?: string
}

const props = defineProps<{ entry: SpotlightTutorialEntry }>()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const preview = ref<any[]>([])
const steps = computed(() => preview.value.map((step) => getLocalizedText(step.title)).filter(Boolean))

watch(() => props.entry.slug, async (slug, _, onCleanup) => {
  let active = true
  onCleanup(() => { active = false })
  preview.value = []
  try {
    const { data } = await tutorialAPI.detail(slug)
    if (active && Array.isArray(data.data?.steps)) preview.value = data.data.steps.slice(0, 3)
  } catch {
    // Keep the direct link available if the optional preview fails.
  }
}, { immediate: true })
</script>
