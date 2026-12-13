import { computed, ref, watch } from 'vue'
import { getSpotlightOffers, type OfferProduct } from './spotlightPromotions.ts'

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
