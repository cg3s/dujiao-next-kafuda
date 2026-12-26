import { computed, ref, watch } from 'vue'
import { getSpotlightOffers, type OfferProduct } from './spotlightPromotions.ts'

const HOUR = 3_600_000
const DAY = 24 * HOUR

// Only the featured card needs a clock. Recompute from the deadline after a background tab wakes up.
export function useSpotlightCountdown(endsAt: () => number | null) {
  const remaining = ref(0)
  watch(endsAt, (end, _, onCleanup) => {
    let timer: ReturnType<typeof setTimeout>
    const tick = () => {
      const ms = end == null ? 0 : Math.max(0, end - Date.now())
      remaining.value = ms
      if (!ms) return
      // Whole hours until the last day, then tick on each second of the countdown.
      const delay = ms > DAY ? Math.min(ms % HOUR + 1, ms - DAY) : (ms % 1000 || 1000)
      timer = setTimeout(tick, delay)
    }
    tick()
    onCleanup(() => clearTimeout(timer))
  }, { immediate: true })

  return computed(() => {
    const ms = remaining.value
    if (!ms) return null
    if (ms > DAY) return { days: Math.floor(ms / DAY), hours: Math.floor(ms / HOUR) % 24 }
    const seconds = Math.ceil(ms / 1000)
    const digits = [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
      .map(value => String(value).padStart(2, '0'))
    return { digits, lastHour: ms <= HOUR }
  })
}

// Invalidate at the next end time, without rebuilding the catalog every second.
export function useSpotlightOffers(products: () => OfferProduct[], onExpiry?: () => void) {
  const revision = ref(0)
  const offers = computed(() => {
    void revision.value
    return getSpotlightOffers(products(), Date.now())
  })
  watch(() => offers.value[0]?.endsAt, (endsAt, _, onCleanup) => {
    if (endsAt == null) return
    let timer: ReturnType<typeof setTimeout>
    const schedule = () => {
      const delay = endsAt - Date.now()
      if (delay < 0) {
        revision.value++
        onExpiry?.()
        return
      }
      timer = setTimeout(schedule, Math.min(delay + 1, 2_147_483_647))
    }
    schedule()
    onCleanup(() => clearTimeout(timer))
  }, { immediate: true })
  return offers
}
