import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { getActiveTemplate } from '@/templates/registry'
import { isMemberView } from '@/utils/memberView'

// Both the activity row and the header use this gate. Some storefronts also
// mount Home on catalog or product routes, where the row is absent.
export function useHomeActivitiesVisible() {
  const route = useRoute()
  const app = useAppStore()
  return computed(() => {
    if (route.name !== 'home' || !app.config || app.isResellerTenant || isMemberView()) return false
    if (getActiveTemplate() === 'spotlight') {
      const cfg = app.config.spotlight_config as Record<string, unknown> | undefined
      if (cfg?.activities_position === 'hidden') return false
    }
    return true
  })
}
