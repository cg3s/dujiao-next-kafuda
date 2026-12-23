import { computed, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useDocumentVisibility } from '@vueuse/core'
import { affiliateAPI } from '../api'
import { useAppStore } from '../stores/app'
import { normalizeRebatePage, rebatePageSize, rebatePosition, rebateRoute, type RebatePage } from '../utils/rebateBar'
import { isAffiliateAvailableOnSite } from '../utils/tenantFeature'

export function useRebateBar(options?: { spotlight?: boolean; shell?: boolean }) {
  const route = useRoute()
  const app = useAppStore()
  const activeRoute = computed(() => {
    if (!app.config || !isAffiliateAvailableOnSite(app.isResellerTenant) || route.meta.resellerConsole) return ''
    return rebateRoute(route.name, app.config.rebate_bar_routes, !!options?.shell, !!options?.spotlight)
  })
  const visibility = useDocumentVisibility()
  const result = shallowRef<RebatePage | null>(null)
  const expanded = ref(false)
  const requested = ref(1)
  const page = ref(1)
  const loading = ref(false)

  watch(activeRoute, () => {
    result.value = null
    expanded.value = false
    loading.value = false
    page.value = requested.value = 1
  }, { flush: 'sync' })

  // All positions share one subscription. Invalidate in-flight requests when switching pages or routes.
  watch([activeRoute, visibility, requested], ([name, visible, target], _, onCleanup) => {
    if (!name || visible !== 'visible') return
    let cancelled = false
    let timer: ReturnType<typeof setTimeout>
    onCleanup(() => {
      cancelled = true
      clearTimeout(timer)
    })
    const refresh = async () => {
      loading.value = true
      try {
        const res = await affiliateAPI.rebateBar(target, rebatePageSize, name)
        if (cancelled || name !== activeRoute.value) return
        const data = normalizeRebatePage(res.data.data, options)
        if (!data?.settings.show_more || !data.items.length) expanded.value = false
        if (target > 1 && !expanded.value) {
          result.value = null
          requested.value = 1
          return
        }
        result.value = data
        page.value = target
      } catch {
        if (cancelled) return
        result.value = null
        expanded.value = false
        requested.value = 1
      } finally {
        if (!cancelled) {
          loading.value = false
          timer = setTimeout(refresh, 60000)
        }
      }
    }
    void refresh()
  }, { immediate: true })

  return computed(() => result.value && {
    ...result.value,
    position: rebatePosition(result.value.settings),
    page: page.value,
    pages: Math.ceil(result.value.total / rebatePageSize),
    loading: loading.value,
    expanded: expanded.value,
    toggle: () => {
      expanded.value = !expanded.value
      if (!expanded.value) requested.value = 1
    },
    changePage: (next: number) => { requested.value = next },
  })
}

export type RebateBarFeed = NonNullable<ReturnType<typeof useRebateBar>['value']>
