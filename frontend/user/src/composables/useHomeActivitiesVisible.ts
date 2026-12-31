import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { getActiveTemplate } from '@/templates/registry'
import { homeActivitySlot } from '@/utils/homeActivities'
import { isMemberView } from '@/utils/memberView'

// Both the activity row and the header use this gate. Some storefronts also
// mount Home on catalog or product routes, where the row is absent.
export function useHomeActivitiesVisible(placement: 'home' | 'menu' = 'home') {
  const route = useRoute()
  const app = useAppStore()
  return computed(() => {
    if (!app.config || app.isResellerTenant || isMemberView()) return false
    return homeActivitySlot(getActiveTemplate(), app.config, route.name) === placement
  })
}
