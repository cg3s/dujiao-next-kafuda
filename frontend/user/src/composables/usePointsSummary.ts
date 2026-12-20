import { computed, onScopeDispose, shallowRef, ref, watch, type InjectionKey } from 'vue'
import { pointsAPI, type PointsSummary } from '@/api/points'
import { useAppStore } from '@/stores/app'
import { useUserAuthStore } from '@/stores/userAuth'
import { currentUserToken, isMemberView } from '@/utils/memberView'
import { pointsVisible, registrationBonus } from '@/utils/points'

export const pointsKey: InjectionKey<ReturnType<typeof usePointsSummary>> = Symbol('points-summary')

// Keep the summary within the current view. Never put card contents in a shared store.
export function usePointsSummary(active: () => boolean) {
  const app = useAppStore()
  const auth = useUserAuthStore()
  const summary = shallowRef<PointsSummary>()
  const failed = ref(false)
  const visible = computed(() => pointsVisible(summary.value))
  const bonus = computed(() => registrationBonus(summary.value,
    app.config?.registration_enabled !== false, app.config?.email_verification_enabled !== false))
  let sequence = 0
  let disposed = false
  const allowed = computed(() => active() && !app.isResellerTenant && !isMemberView())
  async function refresh() {
    const id = ++sequence
    if (!allowed.value || disposed) return
    const token = auth.token
    const valid = () => id === sequence && !disposed && token === auth.token && (currentUserToken() || '') === token
    failed.value = false
    try {
      const data = await pointsAPI.summary(token)
      if (valid()) summary.value = data
    } catch {
      if (valid()) failed.value = true
    }
  }
  watch([allowed, () => auth.token], () => {
    summary.value = undefined
    failed.value = false
    void refresh()
  }, { immediate: true, flush: 'sync' })
  onScopeDispose(() => { disposed = true })
  return { summary, visible, bonus, failed, refresh }
}
