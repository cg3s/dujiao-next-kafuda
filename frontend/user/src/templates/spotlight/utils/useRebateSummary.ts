import { computed, ref, shallowRef, watch } from 'vue'
import type { RebateEntry, RebatePage } from '../../../utils/rebateBar'

type FeedPage = RebatePage & { page: number }

export function useRebateSummary(feed: () => FeedPage | null, paused: () => boolean) {
  const recent = shallowRef<RebateEntry[]>([])
  const index = ref(0)
  const entry = computed(() => recent.value[index.value])
  const rotating = computed(() => recent.value.length > 1 && feed()?.settings.effect !== 'none' && !paused())

  // Ignore history pages. A refresh of the same batch should not restart the rotation.
  watch(feed, (page) => {
    if (page && page.page !== 1) return
    const items = page?.items ?? []
    if (items[0]?.alias !== recent.value[0]?.alias || index.value >= items.length || page?.settings.effect === 'none') {
      index.value = 0
    }
    recent.value = items
  }, { immediate: true })

  watch(rotating, (active, _, onCleanup) => {
    if (!active) return
    const timer = setInterval(() => {
      index.value = (index.value + 1) % recent.value.length
    }, 10_000)
    onCleanup(() => clearInterval(timer))
  }, { immediate: true })

  return { entry, index, rotating }
}
