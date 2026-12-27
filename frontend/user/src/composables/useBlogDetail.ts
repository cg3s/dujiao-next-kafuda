import { ref, shallowRef, watch, computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '../stores/app'
import { postAPI } from '../api'
import { ApiRequestError } from '../api/client'
import { blogLocale, blogText, type BlogPost } from '../utils/blog'
import { useLocalized } from './useProduct'
import { usePageSeo } from './usePageSeo'

/** 文章与公告共用详情路由，切换 slug 时无需重新挂载页面。 */
export function useBlogDetail() {
  const route = useRoute()
  const { t } = useI18n()
  const appStore = useAppStore()
  const { formatPrice, getLocalizedText } = useLocalized()

  const loading = ref(true)
  const post = shallowRef<BlogPost | null>(null)
  const failed = ref(false)
  const relatedProducts = computed(() => post.value?.related_products || [])
  const language = computed(() => post.value ? blogLocale(post.value, appStore.locale) : appStore.locale)

  const formatDate = (dateString?: string) => {
    if (!dateString) return ''
    const date = new Date(dateString)
    return date.toLocaleDateString(appStore.locale, {
      year: 'numeric',
      month: 'long',
      day: 'numeric',
    })
  }

  usePageSeo({
    title: () => blogText(post.value?.title, language.value),
    description: () => blogText(post.value?.summary, language.value),
    image: () => post.value?.thumbnail || '',
    canonicalPath: () => route.path,
    type: () => 'article',
  })

  const backLink = computed(() => {
    if (!post.value) return '/blog'
    return post.value.type === 'notice' ? '/notice' : '/blog'
  })

  const backText = computed(() => {
    if (!post.value) return t('blogDetail.backToBlog')
    return post.value.type === 'notice' ? t('blogDetail.backToNotice') : t('blogDetail.backToBlog')
  })

  let requestId = 0
  const loadPost = async () => {
    const id = ++requestId
    const slug = String(route.params.slug || '')
    loading.value = true
    failed.value = false
    post.value = null
    try {
      const response = await postAPI.detail(slug)
      if (id === requestId) post.value = response.data.data || null
    } catch (error) {
      if (id === requestId) failed.value = !(error instanceof ApiRequestError && error.status === 404)
    } finally {
      if (id === requestId) loading.value = false
    }
  }

  watch(() => route.name === 'blog-detail' && route.params.slug, (slug, _, onCleanup) => {
    if (slug) void loadPost()
    onCleanup(() => { requestId++ })
  }, { immediate: true })

  return {
    loading,
    failed,
    loadPost,
    post,
    relatedProducts,
    getLocalizedText,
    formatDate,
    formatPrice,
    backLink,
    backText,
  }
}
