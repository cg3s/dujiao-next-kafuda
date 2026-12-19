import { useRoute } from 'vue-router'
import { groupBuyAPI, type GroupEvent } from '../api/groupBuy'
import { useAppStore } from '../stores/app'
import { useUserAuthStore } from '../stores/userAuth'

export function useGroupEvents() {
  const app = useAppStore()
  const auth = useUserAuthStore()
  const route = useRoute()
  const seen = new Set<string>()
  return (event: GroupEvent) => {
    if (!auth.isAuthenticated || app.isResellerTenant || route.query.admin_assist !== undefined) return
    const key = JSON.stringify(event)
    if (seen.has(key)) return
    seen.add(key)
    void groupBuyAPI.event(event, auth.token).catch(() => {
      // Share and delivery must still work if reporting is unavailable.
      seen.delete(key)
    })
  }
}
