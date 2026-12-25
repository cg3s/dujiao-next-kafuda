<template>
  <!-- Bottom floating consent banner (GDPR / ePrivacy / CCPA compliant) -->
  <Transition name="cookie-banner">
    <aside
      v-if="bannerVisible"
      role="region"
      :aria-label="bannerTitle"
      data-cookie-consent-banner
      class="fixed inset-x-3 bottom-3 z-[60] mx-auto max-w-[960px] max-lg:bottom-[4.5rem] sm:inset-x-6 sm:bottom-5"
    >
      <div class="rounded-2xl border border-border/80 bg-card/95 p-4 shadow-xl backdrop-blur-md sm:p-5">
        <div class="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
          <div class="flex min-w-0 items-start gap-3">
            <span
              class="mt-0.5 grid size-9 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary"
              aria-hidden="true"
            >
              <ShieldCheck class="size-4.5" />
            </span>
            <div class="min-w-0 space-y-1">
              <h2 class="text-sm font-semibold text-foreground">{{ bannerTitle }}</h2>
              <p class="text-xs leading-relaxed text-muted-foreground">
                {{ bannerDescription }}
                <RouterLink
                  to="/privacy"
                  class="ml-1 font-medium text-primary underline underline-offset-2 hover:opacity-85"
                >
                  {{ t('footer.privacy') }}
                </RouterLink>
              </p>
            </div>
          </div>

          <div class="flex shrink-0 flex-wrap items-center gap-2 sm:justify-end">
            <Button
              type="button"
              variant="outline"
              size="sm"
              class="h-9 rounded-full px-3.5 text-xs font-medium"
              data-cookie-action="preferences"
              @click="openPreferences"
            >
              <SlidersHorizontal class="mr-1.5 size-3.5" aria-hidden="true" />
              {{ t('cookieConsent.manage') }}
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              class="h-9 rounded-full px-3.5 text-xs font-semibold"
              data-cookie-action="reject"
              @click="rejectNonEssential"
            >
              {{ t('cookieConsent.rejectNonEssential') }}
            </Button>
            <Button
              type="button"
              size="sm"
              class="h-9 rounded-full px-4 text-xs font-semibold"
              data-cookie-action="accept"
              @click="acceptAll"
            >
              {{ t('cookieConsent.acceptAll') }}
            </Button>
          </div>
        </div>
      </div>
    </aside>
  </Transition>

  <!-- Preferences modal -->
  <Teleport to="body">
    <Transition name="cookie-modal">
      <div
        v-if="dialogOpen"
        class="fixed inset-0 z-[100] flex items-end justify-center bg-black/50 p-3 backdrop-blur-[2px] sm:items-center sm:p-6"
        role="dialog"
        aria-modal="true"
        :aria-label="t('cookieConsent.modalTitle')"
        data-cookie-consent-modal
        @click.self="closePreferences"
      >
        <div class="flex max-h-[88vh] w-full max-w-lg flex-col overflow-hidden rounded-2xl border border-border bg-card shadow-2xl">
          <div class="flex items-start justify-between gap-3 border-b border-border px-5 py-4">
            <div class="min-w-0 space-y-1">
              <div class="flex items-center gap-2">
                <ShieldCheck class="size-4.5 shrink-0 text-primary" aria-hidden="true" />
                <h2 class="text-base font-semibold text-foreground">{{ t('cookieConsent.modalTitle') }}</h2>
              </div>
              <p class="text-xs leading-relaxed text-muted-foreground">
                {{ t('cookieConsent.modalSubtitle') }}
                <RouterLink
                  to="/privacy"
                  class="ml-1 font-medium text-primary underline underline-offset-2"
                  @click="closePreferences"
                >
                  {{ t('footer.privacy') }}
                </RouterLink>
              </p>
            </div>
            <button
              type="button"
              class="inline-flex size-8 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
              :aria-label="t('common.close')"
              @click="closePreferences"
            >
              <X class="size-4" />
            </button>
          </div>

          <div class="min-h-0 flex-1 space-y-3 overflow-y-auto px-5 py-4">
            <!-- Necessary (locked ON) -->
            <div class="rounded-xl border border-border bg-secondary/35 p-3.5">
              <div class="flex items-center justify-between gap-3">
                <div class="text-sm font-semibold text-foreground">
                  {{ t('cookieConsent.categories.necessary.title') }}
                </div>
                <span class="rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-700 dark:text-emerald-300">
                  {{ t('cookieConsent.alwaysActive') }}
                </span>
              </div>
              <p class="mt-1.5 text-xs leading-relaxed text-muted-foreground">
                {{ t('cookieConsent.categories.necessary.desc') }}
              </p>
            </div>

            <!-- Functional -->
            <div class="rounded-xl border border-border bg-card p-3.5">
              <div class="flex items-center justify-between gap-3">
                <label for="cookie-toggle-functional" class="cursor-pointer text-sm font-semibold text-foreground">
                  {{ t('cookieConsent.categories.functional.title') }}
                </label>
                <Switch id="cookie-toggle-functional" v-model="draft.functional" />
              </div>
              <p class="mt-1.5 text-xs leading-relaxed text-muted-foreground">
                {{ t('cookieConsent.categories.functional.desc') }}
              </p>
            </div>

            <!-- Analytics -->
            <div class="rounded-xl border border-border bg-card p-3.5">
              <div class="flex items-center justify-between gap-3">
                <label for="cookie-toggle-analytics" class="cursor-pointer text-sm font-semibold text-foreground">
                  {{ t('cookieConsent.categories.analytics.title') }}
                </label>
                <Switch id="cookie-toggle-analytics" v-model="draft.analytics" />
              </div>
              <p class="mt-1.5 text-xs leading-relaxed text-muted-foreground">
                {{ t('cookieConsent.categories.analytics.desc') }}
              </p>
            </div>

            <!-- Marketing -->
            <div class="rounded-xl border border-border bg-card p-3.5">
              <div class="flex items-center justify-between gap-3">
                <label for="cookie-toggle-marketing" class="cursor-pointer text-sm font-semibold text-foreground">
                  {{ t('cookieConsent.categories.marketing.title') }}
                </label>
                <Switch id="cookie-toggle-marketing" v-model="draft.marketing" />
              </div>
              <p class="mt-1.5 text-xs leading-relaxed text-muted-foreground">
                {{ t('cookieConsent.categories.marketing.desc') }}
              </p>
            </div>
          </div>

          <div class="flex flex-wrap items-center justify-between gap-2 border-t border-border bg-muted/30 px-5 py-3.5">
            <Button
              type="button"
              variant="outline"
              size="sm"
              class="h-9 rounded-full px-3.5 text-xs font-semibold"
              @click="rejectNonEssential"
            >
              {{ t('cookieConsent.rejectNonEssential') }}
            </Button>
            <div class="flex flex-wrap items-center gap-2">
              <Button
                type="button"
                variant="outline"
                size="sm"
                class="h-9 rounded-full px-3.5 text-xs font-semibold"
                @click="handleSaveCustom"
              >
                {{ t('cookieConsent.savePreferences') }}
              </Button>
              <Button
                type="button"
                size="sm"
                class="h-9 rounded-full px-4 text-xs font-semibold"
                @click="acceptAll"
              >
                {{ t('cookieConsent.acceptAll') }}
              </Button>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ShieldCheck, SlidersHorizontal, X } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { useCookieConsent } from '@/composables/useCookieConsent'

const { t, locale } = useI18n()
const {
  config,
  preferences,
  bannerVisible,
  dialogOpen,
  acceptAll,
  rejectNonEssential,
  saveCustom,
  openPreferences,
  closePreferences,
} = useCookieConsent()

const draft = reactive({
  functional: false,
  analytics: false,
  marketing: false,
})

const pickLocalized = (map: Record<string, string>) => {
  const current = map[locale.value] || map['zh-CN'] || map['en-US'] || Object.values(map)[0] || ''
  return current.trim()
}

const bannerTitle = computed(() => pickLocalized(config.value.title) || t('cookieConsent.bannerTitle'))
const bannerDescription = computed(() => pickLocalized(config.value.description) || t('cookieConsent.bannerDesc'))

watch(dialogOpen, (isOpen) => {
  if (!isOpen) return
  draft.functional = preferences.value?.functional ?? false
  draft.analytics = preferences.value?.analytics ?? false
  draft.marketing = preferences.value?.marketing ?? false
})

const handleSaveCustom = () => {
  saveCustom({
    functional: draft.functional,
    analytics: draft.analytics,
    marketing: draft.marketing,
  })
}

const onKeydown = (event: KeyboardEvent) => {
  if (event.key === 'Escape' && dialogOpen.value) {
    closePreferences()
  }
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
})
</script>

<style scoped>
.cookie-banner-enter-active,
.cookie-banner-leave-active,
.cookie-modal-enter-active,
.cookie-modal-leave-active {
  transition: opacity 0.18s ease, transform 0.18s ease;
}
.cookie-banner-enter-from,
.cookie-banner-leave-to {
  opacity: 0;
  transform: translateY(12px);
}
.cookie-modal-enter-from,
.cookie-modal-leave-to {
  opacity: 0;
}
</style>
