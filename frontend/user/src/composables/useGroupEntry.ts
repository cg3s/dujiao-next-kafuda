import { ref, watch } from 'vue'
import { groupBuyAPI } from '../api/groupBuy'
import { useAppStore } from '../stores/app'
import { useUserAuthStore } from '../stores/userAuth'
import { showGroupEntry, showGroupMenu } from '../utils/groupBuy'

// Once a campaign stops taking new customers, participants retain their history.
export function useGroupEntry() {
  const app = useAppStore()
  const auth = useUserAuthStore()
  const visible = ref<boolean>()
  const menuVisible = ref<boolean>()
  watch([() => auth.token, () => app.isResellerTenant], ([token, reseller], _, cleanup) => {
    visible.value = undefined
    menuVisible.value = undefined
    if (!token || reseller) return
    let current = true
    cleanup(() => { current = false })
    groupBuyAPI.list({ page: 1, page_size: 1 }).then(result => {
      if (current) {
        visible.value = showGroupEntry(result)
        menuVisible.value = showGroupMenu(result)
      }
    }).catch(() => { /* Never hide the history page on a transient query failure. */ })
  }, { immediate: true })
  return { visible, menuVisible }
}
