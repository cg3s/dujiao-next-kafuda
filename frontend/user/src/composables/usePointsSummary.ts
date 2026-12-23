import { computed, onScopeDispose, shallowRef, ref, watch, type InjectionKey } from 'vue'
import { pointsAPI, type PointsSummary } from '@/api/points'
import { useAppStore } from '@/stores/app'
import { useTelegramMiniAppStore } from '@/stores/telegramMiniApp'
import { useUserAuthStore } from '@/stores/userAuth'
import { detectGoogleIdentityUXMode } from '@/utils/googleIdentity'
import { tryBuildGoogleRedirectCredentialCallbackURL } from '@/utils/googleRedirect'
import { currentUserToken, isMemberView } from '@/utils/memberView'
import { bonusMethods, pointsVisible, registrationBonus } from '@/utils/points'
import { isTelegramUrlEnvironment } from '@/utils/telegramMiniApp'

export const pointsKey: InjectionKey<ReturnType<typeof usePointsSummary>> = Symbol('points-summary')

// Keep the summary within the current view. Never put card contents in a shared store.
export function usePointsSummary(active: () => boolean) {
  const app = useAppStore()
  const auth = useUserAuthStore()
  const miniApp = useTelegramMiniAppStore()
  const summary = shallowRef<PointsSummary>()
  const failed = ref(false)
  const resolved = ref(false)
  const visible = computed(() => pointsVisible(summary.value))
  const methods = computed(() => {
    const googleAvailable = !(miniApp.isMiniApp && miniApp.isReady) && !isTelegramUrlEnvironment()
      && (detectGoogleIdentityUXMode() === 'popup' || !!tryBuildGoogleRedirectCredentialCallbackURL())
    return bonusMethods(app.config, googleAvailable)
  })
  const bonus = computed(() => registrationBonus(summary.value, methods.value))
  let sequence = 0
  let disposed = false
  const allowed = computed(() => active() && !app.isResellerTenant && (!isMemberView() || auth.isAuthenticated))
  async function refresh() {
    const id = ++sequence
    if (disposed) return
    if (!allowed.value) {
      resolved.value = true
      return
    }
    const token = auth.token
    const valid = () => id === sequence && !disposed && token === auth.token && (currentUserToken() || '') === token
    failed.value = false
    try {
      const data = await pointsAPI.summary(token)
      if (valid()) summary.value = data
    } catch {
      if (valid()) failed.value = true
    } finally {
      if (valid()) resolved.value = true
    }
  }
  watch([allowed, () => auth.token], () => {
    summary.value = undefined
    failed.value = false
    resolved.value = !allowed.value
    void refresh()
  }, { immediate: true, flush: 'sync' })
  onScopeDispose(() => { disposed = true })
  return { summary, visible, methods, bonus, failed, resolved, refresh }
}
