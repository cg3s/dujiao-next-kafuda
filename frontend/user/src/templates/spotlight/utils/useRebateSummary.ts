import { computed, ref, shallowRef, watch } from 'vue'
import type { RebateEntry, RebatePage } from '../../../utils/rebateBar'

type FeedPage = RebatePage & { page: number }

export function useRebateSummary(feed: () => FeedPage | null, paused: () => boolean) {
  const recent = shallowRef<RebateEntry[]>([])
  const index = ref(0)
  const entry = computed(() => recent.value[index.value])
  const enabled = computed(() => feed()?.settings.spotlight?.rotate ?? (feed()?.settings.effect !== 'none'))
  const interval = computed(() => {
    const ms = feed()?.settings.spotlight?.interval_ms
    return ms && ms >= 3000 && ms <= 30000 && ms % 500 === 0 ? ms : 10000
  })
  const rotating = computed(() => recent.value.length > 1 && enabled.value && !paused())

  // Ignore history pages. A refresh of the same batch should not restart the rotation.
  watch(feed, (page) => {
    if (page && page.page !== 1) return
    const items = page?.items ?? []
    if (items[0]?.alias !== recent.value[0]?.alias || index.value >= items.length || !enabled.value) {
      index.value = 0
    }
    recent.value = items
  }, { immediate: true })

  watch([rotating, interval], ([active, delay], _, onCleanup) => {
    if (!active) return
    const timer = setInterval(() => {
      index.value = (index.value + 1) % recent.value.length
    }, delay)
    onCleanup(() => clearInterval(timer))
  }, { immediate: true })

  return { entry, index, rotating }
}
