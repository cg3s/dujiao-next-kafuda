import { onScopeDispose, ref, watch, type Ref } from 'vue'
import { useEventListener } from '@vueuse/core'
import { ticketAPI, type TicketPage, type TicketScope } from '../api/ticket'
import { useTicketStore } from '../stores/ticket'
import { ticketBusinesses, ticketFilters, type TicketBusiness, type TicketFilter } from '../utils/ticket'
import { queryChoice, queryPage, usePageState } from './usePageQuery'

export function useTicketPolling(enabled: () => boolean, guest: boolean, refresh: () => Promise<boolean>) {
  let timer: ReturnType<typeof setTimeout> | undefined
  let failures = 0
  let stopped = false
  const schedule = () => {
    clearTimeout(timer)
    if (stopped || !enabled() || document.hidden) return
    timer = setTimeout(async () => {
      if (!enabled() || document.hidden) return
      failures = await refresh() ? 0 : Math.min(failures + 1, 3)
      schedule()
    }, (guest ? 60_000 : 30_000) * 2 ** failures)
  }
  watch(enabled, schedule, { immediate: true })
  useEventListener(document, 'visibilitychange', schedule)
  onScopeDispose(() => {
    stopped = true
    clearTimeout(timer)
  })
}

export function useTicketList(scope: TicketScope | undefined, enabled: () => boolean, poll: () => boolean) {
  const store = useTicketStore()
  const data = ref<TicketPage>()
  const loading = ref(false)
  const error = ref('')
  const page = ref(1)
  const filter: Ref<TicketFilter> = ref('all')
  const business = ref<TicketBusiness | ''>('')
  let request = 0

  async function refresh() {
    if (!enabled()) return false
    const id = ++request
    loading.value = true
    try {
      const result = await ticketAPI(scope).list(page.value, filter.value, undefined, business.value ? { business: business.value } : undefined)
      if (request !== id) return false
      data.value = result
      if (!scope && !business.value && filter.value === 'all') store.update(result)
      error.value = ''
      return true
    } catch (e) {
      if (id === request) error.value = (e as Error).message
      return false
    } finally {
      if (id === request) loading.value = false
    }
  }

  if (!scope) {
    usePageState({
      status: queryChoice(filter, ticketFilters),
      business: queryChoice(business, ['', ...ticketBusinesses]),
      page: queryPage(page),
    })
  }
  watch([enabled, page, filter, business], () => {
    request++
    if (!scope || !enabled()) data.value = undefined
    error.value = ''
    if (enabled()) void refresh()
  }, { immediate: true })
  useTicketPolling(() => enabled() && poll(), !!scope?.guest, refresh)
  onScopeDispose(() => { request++ })
  return { data, page, filter, business, loading, error, refresh }
}
