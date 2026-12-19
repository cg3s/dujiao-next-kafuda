import { computed, ref, watch } from 'vue'
import { defineStore } from 'pinia'
import { ticketAPI, type TicketPage } from '../api/ticket'
import { availableBusinesses, ticketEnabled, type BusinessOptions, type TicketBusiness } from '../utils/ticket'
import { useAppStore } from './app'
import { useUserAuthStore } from './userAuth'
import { isMemberView } from '../utils/memberView'

// Only keep counts and permissions in memory, never messages or business records.
export const useTicketStore = defineStore('tickets', () => {
  const app = useAppStore()
  const auth = useUserAuthStore()
  const active = computed(() => ticketEnabled(app.config?.tickets?.mode, app.isResellerTenant))
  const member = computed(() => active.value && auth.isAuthenticated)
  const unread = ref(0)
  const hasHistory = ref(false)
  const options = ref<BusinessOptions>()
  const policy = computed(() => app.config?.tickets)
  const enabled = computed<BusinessOptions>(() =>
    options.value ?? (policy.value?.gray ? {} : policy.value?.businesses ?? { order: true }))
  const canStart = (business: TicketBusiness) => member.value && !isMemberView() &&
    policy.value?.mode === 'open' && !!policy.value?.member_enabled && !!enabled.value[business]
  const visible = computed(() => member.value && (hasHistory.value ||
    (policy.value?.member_enabled && availableBusinesses(enabled.value).length > 0)))
  let revision = 0
  watch([member, () => auth.token, policy], () => {
    revision++
    unread.value = 0
    hasHistory.value = false
    options.value = undefined
    if (member.value && policy.value?.gray) void refresh()
  }, { immediate: true })

  function update(data: TicketPage) {
    revision++
    unread.value = data.unread_count
    hasHistory.value = data.total > 0
    options.value = data.businesses
  }

  async function refresh() {
    if (!member.value) return
    const request = ++revision
    try {
      const result = await ticketAPI().list(1, 'all', 1)
      if (request === revision) update(result)
    } catch { /* Optional menu count must not interrupt account navigation. */ }
  }
  return { active, member, visible, unread, refresh, update, canStart }
})
