import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { postAPI } from '../api'
import { blogFilters, blogParams, blogQuery, canonicalTags, toggleTag, type BlogCard, type BlogFacets, type BlogFilters } from '../utils/blog'
import { buildCategoryGroups, type PublicCategory } from '../utils/category'
import { debounceAsync } from '../utils/debounce'
import { usePageSeo } from './usePageSeo'

export function useBlogList() {
  const { t } = useI18n()
  const router = useRouter()
  const route = useRoute()
  const filters = computed(() => blogFilters(route.query))
  const keyword = ref(filters.value.q)
  const loading = ref(true)
  const failed = ref(false)
  const posts = shallowRef<BlogCard[]>([])
  const categories = shallowRef<(PublicCategory & { post_count?: number })[] | null>(null)
  const facets = shallowRef<BlogFacets>({ categories: [], tags: [], total: 0 })
  const total = ref(0)
  const totalPages = ref(0)
  const activeTags = computed(() => canonicalTags(filters.value.tags, facets.value.tags))
  const hasFilters = computed(() => !!(filters.value.q || filters.value.category || activeTags.value.length))
  const invalid = computed(() => !!(facets.value.invalid_tags?.length || facets.value.invalid_category))
  const topics = computed(() => {
    const counts = new Map(facets.value.categories.map(item => [item.id, item.count]))
    return buildCategoryGroups((categories.value || []).filter(item => item.post_count !== 0))
      .flatMap(group => [group, ...group.children])
      .map(topic => ({
        ...topic, name: topic.name as Record<string, string>, slug: topic.slug || '', count: counts.get(topic.id) || 0,
      }))
  })

  usePageSeo({
    title: () => t('nav.blog'),
    description: () => t('blog.subtitle'),
    canonicalPath: () => '/blog',
    noindex: () => hasFilters.value,
  })

  function navigate(changes: Partial<BlogFilters>, replace = false) {
    search.cancel()
    const next = { ...filters.value, q: keyword.value.trim(), tags: activeTags.value, page: 1, ...changes }
    if (next.q !== filters.value.q) next.page = 1
    const target = { name: 'blog', query: { ...route.query, ...blogQuery(next) } }
    return replace ? router.replace(target) : router.push(target)
  }

  const search = debounceAsync(() => navigate({}, true), 300)

  function setKeyword(value: string) {
    keyword.value = value
    if (value.trim() !== filters.value.q) void search()
    else search.cancel()
  }

  function selectTag(slug: string) {
    return navigate({ tags: toggleTag(activeTags.value, slug) })
  }

  function reset() {
    return navigate({ ...blogFilters({}), compact: filters.value.compact })
  }

  let requestId = 0
  async function load() {
    const id = ++requestId
    const current = filters.value
    loading.value = true
    failed.value = false
    try {
      const [result, tree] = await Promise.all([
        postAPI.list(blogParams(current)),
        categories.value || postAPI.categories().then(response => response.data.data || []),
      ])
      if (id !== requestId || route.name !== 'blog') return
      categories.value = tree
      const { data, facets: counts, pagination } = result.data
      total.value = pagination.total
      totalPages.value = pagination.total_page
      if (!counts) throw new Error('Missing blog facets')
      facets.value = counts
      const lastPage = Math.max(1, totalPages.value)
      if (current.page > lastPage) {
        await navigate({ page: lastPage }, true)
        return
      }
      posts.value = data || []
    } catch {
      if (id === requestId) failed.value = true
    } finally {
      if (id === requestId) loading.value = false
    }
  }

  // 由 URL 驱动请求，后退、前进及外链均走相同入口。切换显示密度不重取数据。
  watch(() => JSON.stringify(filters.value), () => {
    search.cancel()
    keyword.value = filters.value.q
  })
  watch(() => route.name === 'blog' ? JSON.stringify(blogParams(filters.value)) : '', key => {
    if (key) void load()
  }, { immediate: true })

  onUnmounted(() => {
    requestId++
    search.cancel()
  })

  return {
    filters, keyword, setKeyword, search, loading, failed, posts, facets, total, totalPages,
    topics, activeTags, hasFilters, invalid, navigate, selectTag, reset, load,
  }
}
