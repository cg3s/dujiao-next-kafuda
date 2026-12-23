import { computed, inject, onMounted, onScopeDispose, provide, ref, watch, type InjectionKey, type Ref } from 'vue'
import type { LotteryEntry, lotteryAPI } from '../api/lottery'

interface EntryContext {
  orderNo: Ref<string>
  chances: Readonly<Ref<number | null>>
  orderChances: Readonly<Ref<number>>
  endsAt: Readonly<Ref<string | null>>
  resolved: Readonly<Ref<boolean>>
  refresh: () => Promise<void>
}

const entryKey: InjectionKey<EntryContext> = Symbol('lottery-entry')
export const useLotteryEntry = () => inject(entryKey, null)

// One lookup supplies the header, mobile menu and the current order. No prize
// records or user-specific counters survive a change of account or layout.
export function provideLotteryEntryContext(token: () => string, getEntry: typeof lotteryAPI.getEntry, enabled: () => boolean = () => true): EntryContext {
  const orderNo = ref('')
  const entry = ref<LotteryEntry | null>(null)
  const resolved = ref(false)
  let request = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  let disposed = false

  const refresh = async () => {
    if (disposed) return
    const current = ++request
    const session = token()
    clearTimeout(timer)
    if (!enabled()) {
      entry.value = null
      resolved.value = true
      return
    }
    let next: LotteryEntry | null = null
    try {
      next = await getEntry(session, orderNo.value)
    } catch {
      // This optional invitation must not block shopping or show stale offers.
    }
    if (current !== request || disposed) return
    const expires = next?.ends_at ? Date.parse(next.ends_at) : Infinity
    const lifetime = expires - Date.now()
    entry.value = next?.show_entry === true && lifetime > 0 ? next : null
    resolved.value = true
    const delay = entry.value ? Math.min(lifetime, 60_000) : 60_000
    timer = setTimeout(() => {
      if (Date.now() >= expires) entry.value = null
      if (!document.hidden) void refresh()
    }, delay)
  }

  const onVisible = () => {
    if (!document.hidden) void refresh()
  }
  watch([token, enabled], () => {
    entry.value = null
    resolved.value = false
    void refresh()
  }, { flush: 'sync' })
  watch(orderNo, () => {
    if (entry.value) entry.value = { ...entry.value, order_chances: 0 }
    if (token()) void refresh()
  }, { flush: 'sync' })
  onMounted(() => {
    if (!request) void refresh()
    document.addEventListener('visibilitychange', onVisible)
  })
  onScopeDispose(() => {
    disposed = true
    clearTimeout(timer)
    document.removeEventListener('visibilitychange', onVisible)
  })

  const orderChances = computed(() => token() && orderNo.value && entry.value
    ? Math.min(entry.value.order_chances, entry.value.remaining_chances) : 0)
  const chances = computed(() => entry.value ? (token() ? entry.value.remaining_chances : 0) : null)
  const endsAt = computed(() => entry.value?.ends_at ?? null)
  const context: EntryContext = { orderNo, chances, orderChances, endsAt, resolved, refresh }
  provide(entryKey, context)
  return context
}

export function provideLotteryEntry(token: () => string, getEntry: typeof lotteryAPI.getEntry, enabled: () => boolean = () => true) {
  return provideLotteryEntryContext(token, getEntry, enabled).chances
}
