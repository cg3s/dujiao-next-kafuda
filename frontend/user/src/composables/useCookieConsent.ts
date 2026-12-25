import { computed, ref } from 'vue'
import { useAppStore } from '@/stores/app'
import { isMemberView } from '@/utils/memberView'
import {
  buildConsentPreferences,
  isConsentGranted,
  purgeRevokedConsentStorage,
  readCookieConsent,
  resolveCookieConsentConfig,
  syncGoogleConsentMode,
  writeCookieConsent,
  type CookieConsentChoices,
  type CookieConsentPreferences,
} from '@/utils/cookieConsent'
import { captureOrderSource, clearOrderSource } from '@/utils/orderSource'
import { captureAffiliateFromRoute, clearAffiliateStorage } from '@/utils/affiliate'
import { applyCustomScripts, clearCustomScripts } from '@/utils/customScripts'
import router from '@/router'

const preferences = ref<CookieConsentPreferences | null>(null)
const dialogOpen = ref(false)
const hydratedVersion = ref<number | null>(null)

export function useCookieConsent() {
  const appStore = useAppStore()
  const config = computed(() => resolveCookieConsentConfig(appStore.config?.cookie_consent_config))

  const syncFromStorage = () => {
    const cfg = config.value
    if (hydratedVersion.value !== cfg.version || preferences.value === null) {
      preferences.value = readCookieConsent(cfg)
      hydratedVersion.value = cfg.version
      if (preferences.value) {
        syncGoogleConsentMode(preferences.value)
      }
    }
  }

  const enabled = computed(() => !isMemberView() && Boolean(appStore.config) && config.value.enabled)
  const hasDecided = computed(() => {
    if (!enabled.value) return true
    syncFromStorage()
    return preferences.value !== null && preferences.value.version === config.value.version
  })
  const bannerVisible = computed(() => enabled.value && !hasDecided.value && !dialogOpen.value)

  const applySideEffects = (next: CookieConsentPreferences) => {
    const cfg = config.value
    purgeRevokedConsentStorage(next, {
      clearOrderSource,
      clearAffiliate: clearAffiliateStorage,
    })

    if (next.analytics) {
      captureOrderSource()
    }
    if (next.marketing) {
      const current = router.currentRoute.value
      if (current && !isMemberView()) {
        void captureAffiliateFromRoute(current)
      }
    }
    if (isConsentGranted(cfg.default_scripts, cfg)) {
      applyCustomScripts(appStore.config?.scripts)
    } else {
      clearCustomScripts()
    }
  }

  const commit = (choices: CookieConsentChoices) => {
    const cfg = config.value
    const next = buildConsentPreferences(cfg.version, choices)
    preferences.value = next
    hydratedVersion.value = cfg.version
    writeCookieConsent(next)
    dialogOpen.value = false
    applySideEffects(next)
  }

  const acceptAll = () => {
    commit({ functional: true, analytics: true, marketing: true })
  }

  const rejectNonEssential = () => {
    commit({ functional: false, analytics: false, marketing: false })
  }

  const saveCustom = (choices: CookieConsentChoices) => {
    commit(choices)
  }

  const openPreferences = () => {
    syncFromStorage()
    dialogOpen.value = true
  }

  const closePreferences = () => {
    dialogOpen.value = false
  }

  return {
    config,
    enabled,
    preferences,
    hasDecided,
    bannerVisible,
    dialogOpen,
    syncFromStorage,
    acceptAll,
    rejectNonEssential,
    saveCustom,
    openPreferences,
    closePreferences,
  }
}
