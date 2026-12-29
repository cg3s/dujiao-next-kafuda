<template>
  <div class="pb-14">
    <section class="au-page-hero border-b border-border bg-card/40">
      <div class="au-grid-bg" aria-hidden="true" />
      <div class="mx-auto max-w-[1240px] px-4 py-8 sm:px-6 relative">
        <RouterLink to="/products" class="inline-flex items-center gap-1 text-xs font-semibold text-muted-foreground hover:text-primary">
          <ArrowLeft class="h-3.5 w-3.5" />
          <span>{{ t('tutorial.backToStore') }}</span>
        </RouterLink>
        <h1 class="mt-3 text-2xl font-extrabold tracking-tight text-foreground sm:text-3xl">
          {{ tutorial ? getLocalizedText(tutorial.title) : t('tutorial.title') }}
        </h1>
        <p v-if="tutorial && getLocalizedText(tutorial.summary)" class="mt-2 max-w-3xl text-sm text-muted-foreground">
          {{ getLocalizedText(tutorial.summary) }}
        </p>
      </div>
    </section>

    <div class="mx-auto max-w-[1240px] px-4 pt-7 sm:px-6">
      <div v-if="loading" class="grid grid-cols-1 gap-6 lg:grid-cols-12">
        <div class="h-80 rounded-2xl border bg-card animate-pulse lg:col-span-8" />
        <div class="h-80 rounded-2xl border bg-card animate-pulse lg:col-span-4" />
      </div>

      <EmptyState
        v-else-if="!tutorial"
        icon="inbox"
        :title="t('tutorial.notFound')"
        :action-label="t('tutorial.backToStore')"
        action-to="/products"
      />

      <div v-else class="space-y-8">
        <!-- Video Player + Chapter Playlist -->
        <div v-if="videoSrc || chapters.length" class="grid grid-cols-1 items-start gap-6 lg:grid-cols-12">
          <!-- Player -->
          <div :class="cardClass" class="rounded-2xl border border-border bg-card overflow-hidden shadow-sm lg:col-span-8">
            <div v-if="videoSrc" class="aspect-video bg-black">
              <video
                ref="videoRef"
                :src="videoSrc"
                :poster="posterSrc || undefined"
                controls
                playsinline
                class="h-full w-full"
                @loadedmetadata="handleVideoLoaded"
                @timeupdate="handleTimeUpdate"
                @pause="saveTime"
                @seeked="saveTime"
              />
            </div>
            <div v-else class="flex aspect-video items-center justify-center bg-secondary/40 text-xs text-muted-foreground">
              {{ t('tutorial.noVideo') }}
            </div>

            <!-- Playback Speed Controls -->
            <div v-if="videoSrc" class="flex flex-wrap items-center justify-between gap-2 border-t border-border bg-secondary/30 px-4 py-2.5 text-xs">
              <span class="font-medium text-muted-foreground">{{ t('tutorial.playbackSpeed') }}</span>
              <div :class="railClass" class="inline-flex items-center gap-1">
                <button
                  v-for="speed in speeds"
                  :key="speed"
                  type="button"
                  class="rounded-full px-2.5 py-1 font-mono text-xs font-semibold transition-colors"
                  :class="playbackRate === speed
                    ? 'bg-primary text-primary-foreground'
                    : 'border border-border bg-card text-muted-foreground hover:text-foreground'"
                  @click="setSpeed(speed)"
                >
                  {{ speed }}×
                </button>
              </div>
            </div>
          </div>

          <!-- Chapter Playlist Sidebar -->
          <aside :class="cardClass" class="rounded-2xl border border-border bg-card p-4 shadow-sm lg:col-span-4">
            <div class="flex items-center justify-between gap-2 border-b border-border pb-3">
              <h2 class="text-sm font-bold text-foreground">{{ t('tutorial.chaptersTitle') }}</h2>
              <span class="rounded-full bg-emerald-500/12 px-2.5 py-0.5 font-mono text-[11px] font-bold text-emerald-700 dark:text-emerald-300">
                {{ watchedCount }} / {{ chapters.length }} {{ t('tutorial.watched') }}
              </span>
            </div>

            <div class="mt-3 space-y-1.5 max-h-[360px] overflow-y-auto">
              <button
                v-for="(ch, idx) in chapters"
                :key="idx"
                type="button"
                class="flex w-full items-center justify-between gap-2 rounded-xl border px-3 py-2.5 text-left text-xs transition-all"
                :class="activeChapterIndex === idx
                  ? 'border-primary bg-primary/10 text-primary font-semibold'
                  : 'border-transparent bg-secondary/40 text-foreground hover:border-border'"
                @click="jumpToTime(ch.start_seconds, idx)"
              >
                <div class="flex items-center gap-2 min-w-0">
                  <CheckCircle2
                    v-if="watchedSet.has(idx)"
                    class="h-4 w-4 shrink-0 text-emerald-600 dark:text-emerald-400"
                  />
                  <PlayCircle v-else class="h-4 w-4 shrink-0 text-muted-foreground" />
                  <span class="truncate">{{ getLocalizedText(ch.title) }}</span>
                </div>
                <span class="shrink-0 font-mono text-[11px] text-muted-foreground">
                  {{ ch.duration_label || formatTimestamp(ch.start_seconds) }}
                </span>
              </button>
            </div>
          </aside>
        </div>

        <!-- Step-by-Step Guide with Timestamp Jumps & Copy Buttons -->
        <section v-if="steps.length" class="space-y-4">
          <h2 class="text-lg font-extrabold tracking-tight text-foreground">{{ t('tutorial.stepsTitle') }}</h2>
          <div class="space-y-3">
            <div
              v-for="(step, idx) in steps"
              :key="idx"
              class="rounded-2xl border border-border bg-card p-5 shadow-xs space-y-2.5"
            >
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex items-center gap-2.5">
                  <span class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-primary text-xs font-bold text-primary-foreground">
                    {{ idx + 1 }}
                  </span>
                  <h3 class="text-sm font-bold text-foreground">{{ getLocalizedText(step.title) }}</h3>
                </div>
                <button
                  v-if="videoSrc && step.timestamp_seconds >= 0"
                  type="button"
                  class="inline-flex items-center gap-1 rounded-full border border-primary/30 bg-primary/10 px-2.5 py-1 font-mono text-xs font-semibold text-primary hover:bg-primary/15"
                  @click="jumpToTime(step.timestamp_seconds)"
                >
                  <Play class="h-3 w-3" />
                  <span>{{ formatTimestamp(step.timestamp_seconds) }}</span>
                </button>
              </div>

              <p v-if="getLocalizedText(step.body)" class="text-sm leading-relaxed text-muted-foreground whitespace-pre-line">
                {{ getLocalizedText(step.body) }}
              </p>

              <div
                v-if="step.copy_value"
                class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-secondary/50 px-3 py-2"
              >
                <code class="break-all font-mono text-xs text-foreground">{{ step.copy_value }}</code>
                <button
                  type="button"
                  class="inline-flex shrink-0 items-center gap-1 rounded-lg border border-border bg-card px-2.5 py-1 text-xs font-semibold text-foreground hover:border-primary/40 hover:text-primary"
                  @click="copySnippet(step.copy_value, idx)"
                >
                  <Check v-if="copiedStepIndex === idx" class="h-3.5 w-3.5 text-emerald-600" />
                  <Copy v-else class="h-3.5 w-3.5" />
                  <span>{{ copiedStepIndex === idx ? t('aurora.support.copied') : t('aurora.support.copy') }}</span>
                </button>
              </div>
            </div>
          </div>
        </section>

        <!-- 2-Column Collapsible FAQ Accordion -->
        <section v-if="faqs.length" class="space-y-4">
          <h2 class="text-lg font-extrabold tracking-tight text-foreground">{{ t('tutorial.faqTitle') }}</h2>
          <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
            <div
              v-for="(faq, idx) in faqs"
              :key="idx"
              class="rounded-2xl border border-border bg-card overflow-hidden"
            >
              <button
                type="button"
                class="flex w-full items-center justify-between gap-3 px-4 py-3.5 text-left text-sm font-semibold text-foreground hover:bg-secondary/40"
                @click="toggleFaq(idx)"
              >
                <span>{{ getLocalizedText(faq.q) }}</span>
                <ChevronDown
                  class="h-4 w-4 shrink-0 text-muted-foreground transition-transform"
                  :class="openFaqs.has(idx) ? 'rotate-180' : ''"
                />
              </button>
              <div
                v-if="openFaqs.has(idx)"
                class="border-t border-border px-4 py-3 text-xs leading-relaxed text-muted-foreground whitespace-pre-line"
              >
                {{ getLocalizedText(faq.a) }}
              </div>
            </div>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
defineProps<{ cardClass?: string; railClass?: string }>()

import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Check, CheckCircle2, ChevronDown, Copy, Play, PlayCircle } from 'lucide-vue-next'
import { tutorialAPI } from '../api'
import { useLocalized } from '../composables/useProduct'
import { queryChoice, usePageQuery, usePageState } from '../composables/usePageQuery'
import { getImageUrl } from '../utils/image'
import { preferenceStorage } from '../utils/memberView'
import EmptyState from '../components/EmptyState.vue'

const { t } = useI18n()
const route = useRoute()
const { getLocalizedText } = useLocalized()

const loading = ref(true)
const tutorial = ref<any>(null)
const videoRef = ref<HTMLVideoElement | null>(null)
const playbackRate = ref(1)
const speeds = [1, 1.25, 1.5, 2]
const patchQuery = usePageQuery()
usePageState({ speed: queryChoice(playbackRate, speeds) })
const activeChapterIndex = ref(0)
const watchedSet = ref<Set<number>>(new Set())
const openFaqs = ref<Set<number>>(new Set())
const copiedStepIndex = ref<number | null>(null)
const pendingSeekSeconds = ref<number | null>(null)

const slug = computed(() => String(route.params.slug || '').trim().toLowerCase())
const watchedStorageKey = computed(() => `tutorial-watched-${slug.value}`)

const chapters = computed<any[]>(() => Array.isArray(tutorial.value?.chapters) ? tutorial.value.chapters : [])
const steps = computed<any[]>(() => Array.isArray(tutorial.value?.steps) ? tutorial.value.steps : [])
const faqs = computed<any[]>(() => Array.isArray(tutorial.value?.faqs) ? tutorial.value.faqs : [])
const watchedCount = computed(() => watchedSet.value.size)

const videoSrc = computed(() => {
  const raw = String(tutorial.value?.video_url || '').trim()
  if (!raw) return ''
  return raw.startsWith('/uploads/') ? getImageUrl(raw) : raw
})

const posterSrc = computed(() => {
  const raw = String(tutorial.value?.poster_url || '').trim()
  if (!raw) return ''
  return raw.startsWith('/uploads/') ? getImageUrl(raw) : raw
})

const formatTimestamp = (seconds: unknown) => {
  const sec = Math.max(0, Math.floor(Number(seconds || 0)))
  const m = Math.floor(sec / 60)
  const s = sec % 60
  return `${m}:${String(s).padStart(2, '0')}`
}

const loadWatchedProgress = () => {
  try {
    const raw = preferenceStorage().getItem(watchedStorageKey.value)
    if (!raw) {
      watchedSet.value = new Set()
      return
    }
    const parsed = JSON.parse(raw)
    if (Array.isArray(parsed)) {
      watchedSet.value = new Set(parsed.map(Number).filter(Number.isFinite))
    }
  } catch {
    watchedSet.value = new Set()
  }
}

const markWatched = (idx: number) => {
  if (idx < 0 || idx >= chapters.value.length) return
  if (watchedSet.value.has(idx)) return
  const next = new Set(watchedSet.value)
  next.add(idx)
  watchedSet.value = next
  try {
    preferenceStorage().setItem(watchedStorageKey.value, JSON.stringify([...next]))
  } catch {
    // Ignore storage error.
  }
}

const playbackSeconds = (): number | null => {
  if (typeof route.query.t === 'string' && /^\d{1,7}$/.test(route.query.t)) return Number(route.query.t)
  const match = /^#t=(\d{1,7})$/i.exec(route.hash)
  if (!match) return null
  const val = Number(match[1])
  return Number.isFinite(val) && val >= 0 ? val : null
}

const setSpeed = (speed: number) => {
  playbackRate.value = speed
}
watch(playbackRate, speed => {
  if (videoRef.value) {
    videoRef.value.playbackRate = speed
  }
})

const saveTime = () => {
  const el = videoRef.value
  if (el && el.readyState && Number.isFinite(el.currentTime)) patchQuery({ t: String(Math.floor(el.currentTime)) })
}

watch(playbackSeconds, value => {
  if (route.name !== 'tutorial-detail') return
  const target = value ?? 0
  const el = videoRef.value
  if (!el?.readyState) pendingSeekSeconds.value = target
  else if (Math.abs(el.currentTime - target) >= 1) el.currentTime = target
})

const jumpToTime = (seconds: number, chapterIdx?: number) => {
  const target = Math.max(0, Math.floor(Number(seconds || 0)))
  if (typeof chapterIdx === 'number') {
    activeChapterIndex.value = chapterIdx
    markWatched(chapterIdx)
  }
  patchQuery({ t: String(target) })
  const el = videoRef.value
  if (el) {
    el.currentTime = target
    el.playbackRate = playbackRate.value
    void el.play().catch(() => undefined)
    el.scrollIntoView({ behavior: 'smooth', block: 'center' })
  } else {
    pendingSeekSeconds.value = target
  }
}

const handleVideoLoaded = () => {
  const el = videoRef.value
  if (!el) return
  el.playbackRate = playbackRate.value
  const target = pendingSeekSeconds.value ?? playbackSeconds()
  if (target !== null) {
    el.currentTime = target
    pendingSeekSeconds.value = null
  }
}

const handleTimeUpdate = () => {
  const el = videoRef.value
  if (!el) return
  const current = el.currentTime
  if (Math.abs(current - (playbackSeconds() ?? 0)) >= 5) saveTime()
  if (!chapters.value.length) return
  let matched = 0
  for (let i = 0; i < chapters.value.length; i++) {
    if (current >= Number(chapters.value[i]?.start_seconds || 0)) {
      matched = i
    }
  }
  activeChapterIndex.value = matched
  markWatched(matched)
}

watch([faqs, () => route.query.faq], ([items, raw]) => {
  const indices = typeof raw === 'string' && /^\d{1,4}(,\d{1,4}){0,99}$/.test(raw) ? raw.split(',').map(Number) : []
  openFaqs.value = new Set(indices.filter(i => i < items.length))
}, { immediate: true })

const toggleFaq = (idx: number) => {
  const next = new Set(openFaqs.value)
  if (next.has(idx)) next.delete(idx)
  else next.add(idx)
  openFaqs.value = next
  patchQuery({ faq: [...next].join(',') || undefined })
}

const copySnippet = async (text: string, idx: number) => {
  try {
    await navigator.clipboard.writeText(text)
    copiedStepIndex.value = idx
    window.setTimeout(() => {
      if (copiedStepIndex.value === idx) copiedStepIndex.value = null
    }, 2000)
  } catch {
    // Ignore clipboard error.
  }
}

const loadTutorial = async () => {
  loading.value = true
  tutorial.value = null
  loadWatchedProgress()
  pendingSeekSeconds.value = playbackSeconds()
  try {
    const res = await tutorialAPI.detail(slug.value)
    tutorial.value = res.data?.data || null
  } catch {
    tutorial.value = null
  } finally {
    loading.value = false
  }
}

watch(slug, () => {
  void loadTutorial()
})

onMounted(() => {
  void loadTutorial()
})
</script>
