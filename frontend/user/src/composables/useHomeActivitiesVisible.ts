import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { getActiveTemplate } from '@/templates/registry'
import { isMemberView } from '@/utils/memberView'

// Both the activity row and the header use this gate. Some storefronts also
// mount Home on catalog or product routes, where the row is absent.
export function useHomeActivitiesVisible(placement: 'home' | 'menu' = 'home') {
  const route = useRoute()
  const app = useAppStore()
  return computed(() => {
    if (!app.config || app.isResellerTenant || isMemberView()) return false
    const spotlight = getActiveTemplate() === 'spotlight'
    const cfg = app.config.spotlight_config as Record<string, unknown> | undefined
    if (placement === 'menu') return spotlight && cfg?.activities_position === 'menu'
    if (route.name !== 'home') return false
    return !spotlight || (cfg?.activities_position !== 'hidden' && cfg?.activities_position !== 'menu')
  })
}
