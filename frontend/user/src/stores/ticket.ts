import { computed, ref, watch } from 'vue'
import { defineStore } from 'pinia'
import { ticketAPI, type TicketPage } from '../api/ticket'
import { ticketEnabled } from '../utils/ticket'
import { useAppStore } from './app'
import { useUserAuthStore } from './userAuth'

// Store only a count for the menu. Guest tickets and message content stay inside their order page.
export const useTicketStore = defineStore('tickets', () => {
  const app = useAppStore()
  const auth = useUserAuthStore()
  const active = computed(() => ticketEnabled(app.config?.tickets?.mode, app.isResellerTenant))
  const member = computed(() => active.value && auth.isAuthenticated)
  const unread = ref(0)
  const hasHistory = ref(false)
  const visible = computed(() => member.value && (hasHistory.value ||
    (app.config?.tickets?.member_enabled && !app.config?.tickets?.gray)))
  let revision = 0
  watch([member, () => auth.token], () => {
    revision++
    unread.value = 0
    hasHistory.value = false
  })

  function update(data: TicketPage) {
    revision++
    unread.value = data.unread_count
    hasHistory.value = data.total > 0
  }

  async function refresh() {
    if (!member.value) return
    const request = ++revision
    try {
      const result = await ticketAPI().list(1, 'all', 1)
      if (request === revision) update(result)
    } catch { /* Optional menu count must not interrupt account navigation. */ }
  }
  return { active, member, visible, unread, refresh, update }
})
