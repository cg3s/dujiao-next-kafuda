<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div
        v-if="open"
        class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/55 p-4 backdrop-blur-xs"
        role="dialog"
        aria-modal="true"
        :aria-label="title"
        @click.self="close"
      >
        <div class="w-full max-w-lg overflow-hidden rounded-2xl border border-border bg-card text-card-foreground shadow-2xl">
          <div class="au-cta-banner rounded-none px-5 py-4 text-white flex items-center justify-between gap-3">
            <div class="flex items-center gap-2">
              <Sparkles class="h-4 w-4 shrink-0" />
              <h3 class="text-base font-bold leading-snug">{{ title }}</h3>
            </div>
            <button
              type="button"
              class="rounded-full p-1 text-white/80 hover:bg-white/15 hover:text-white"
              :aria-label="t('common.close')"
              @click="close"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          <div class="max-h-[60vh] overflow-y-auto px-5 py-4 text-sm leading-relaxed text-foreground whitespace-pre-line">
            {{ content }}
          </div>

          <div class="flex flex-wrap items-center justify-between gap-2 border-t border-border bg-secondary/40 px-5 py-3">
            <div class="flex items-center gap-3 text-xs text-muted-foreground">
              <button type="button" class="hover:text-foreground underline-offset-2 hover:underline" @click="dismissToday">
                {{ t('aurora.welcome.hideToday') }}
              </button>
              <button type="button" class="hover:text-foreground underline-offset-2 hover:underline" @click="dismissForever">
                {{ t('aurora.welcome.hideForever') }}
              </button>
            </div>
            <div class="flex items-center gap-2">
              <RouterLink
                v-if="ctaHref && ctaHref.startsWith('/')"
                :to="ctaHref"
                class="au-btn-gradient inline-flex h-8.5 items-center rounded-full px-4 text-xs font-semibold"
                @click="close"
              >
                {{ ctaLabel }}
              </RouterLink>
              <a
                v-else-if="ctaHref"
                :href="ctaHref"
                target="_blank"
                rel="noopener noreferrer"
                class="au-btn-gradient inline-flex h-8.5 items-center rounded-full px-4 text-xs font-semibold"
                @click="close"
              >
                {{ ctaLabel }}
              </a>
              <button
                type="button"
                class="inline-flex h-8.5 items-center rounded-full border border-border bg-card px-4 text-xs font-medium text-foreground hover:bg-secondary"
                @click="close"
              >
                {{ t('common.close') }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { preferenceStorage } from '../../../utils/memberView'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Sparkles, X } from 'lucide-vue-next'
import { useAppStore } from '../../../stores/app'
import { isSafeAuroraHref, readAuroraConfig, resolveAuroraLocalized } from '../utils/auroraConfig'

const STORAGE_KEY = 'aurora-welcome-dismiss'

const { t } = useI18n()
const appStore = useAppStore()
const open = ref(false)

const cfg = computed(() => readAuroraConfig(appStore.config).welcome_modal)
const version = computed(() => String(cfg.value?.version || 'v1').trim() || 'v1')
const title = computed(() => resolveAuroraLocalized(cfg.value?.title, appStore.locale, t('aurora.welcome.defaultTitle')))
const content = computed(() => resolveAuroraLocalized(cfg.value?.content_markdown, appStore.locale, ''))
const ctaLabel = computed(() => resolveAuroraLocalized(cfg.value?.cta_label, appStore.locale, t('aurora.welcome.learnMore')))
const ctaHref = computed(() => {
  const raw = String(cfg.value?.cta_href || '').trim()
  return isSafeAuroraHref(raw) ? raw : ''
})

const shouldShow = () => {
  if (!cfg.value?.enabled || !content.value) return false
  try {
    const raw = preferenceStorage().getItem(STORAGE_KEY)
    if (!raw) return true
    const saved = JSON.parse(raw) as { version?: string; forever?: boolean; until?: number }
    if (saved.version !== version.value) return true
    if (saved.forever) return false
    if (typeof saved.until === 'number' && Date.now() < saved.until) return false
  } catch {
    return true
  }
  return true
}

watch(
  () => [cfg.value?.enabled, version.value, content.value],
  () => {
    open.value = shouldShow()
  },
  { immediate: true },
)

const close = () => {
  open.value = false
}

const dismissToday = () => {
  try {
    const endOfDay = new Date()
    endOfDay.setHours(23, 59, 59, 999)
    preferenceStorage().setItem(STORAGE_KEY, JSON.stringify({ version: version.value, until: endOfDay.getTime() }))
  } catch {
    // Ignore storage failures.
  }
  open.value = false
}

const dismissForever = () => {
  try {
    preferenceStorage().setItem(STORAGE_KEY, JSON.stringify({ version: version.value, forever: true }))
  } catch {
    // Ignore storage failures.
  }
  open.value = false
}
</script>
