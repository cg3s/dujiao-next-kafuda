<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { Plus } from 'lucide-vue-next'
import { useAdminAuthStore } from '@/stores/auth'
import { adminAPI } from '@/api/admin'
import type { AdminPost, AdminPostTag, AdminProduct, LocalizedText } from '@/api/types'
import PostList from '@/components/admin/PostList.vue'
import PostNav from '@/components/admin/PostNav.vue'
import PostTagPicker from '@/components/admin/PostTagPicker.vue'
import { postCategoryOptions, type PostCategoryOption } from '@/utils/postCategory'
import MediaPicker from '@/components/admin/MediaPicker.vue'
import RichEditor from '@/components/RichEditor.vue'
import { getImageUrl } from '@/utils/image'
import { getLocalizedText } from '@/utils/format'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { Dialog, DialogDescription, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { notifyError } from '@/utils/notify'
import { confirmAction } from '@/utils/confirm'
import { useFormValidation, rules } from '@/composables/useFormValidation'
import { useFormDraft } from '@/composables/useFormDraft'

interface RelatedProductRef {
  id: number
  slug: string
  title: LocalizedText
  image?: string
}

const { t } = useI18n()
const route = useRoute()
const auth = useAdminAuthStore()
const list = ref<InstanceType<typeof PostList>>()
const showModal = ref(false)
const isEditing = ref(false)
const currentTab = computed(() => route.params.type === 'notice' ? 'notice' : 'blog')
const currentLang = ref('zh-CN')
const submitting = ref(false)

const languages = computed(() => [
  { code: 'zh-CN', name: t('admin.common.lang.zhCN') },
  { code: 'zh-TW', name: t('admin.common.lang.zhTW') },
  { code: 'en-US', name: t('admin.common.lang.enUS') },
])

const categories = ref<PostCategoryOption[]>([])
const tags = ref<AdminPostTag[]>([])
const tagsReady = ref(false)
const categoriesReady = ref(false)
const taxonomyFailed = ref(false)
const canReadTags = computed(() => auth.hasPermission('GET:/admin/post-tags'))
const canReadCategories = computed(() => auth.hasPermission('GET:/admin/post-categories'))
let taxonomyRevision = 0

async function fetchTaxonomy() {
  const request = ++taxonomyRevision
  taxonomyFailed.value = false
  const results = await Promise.allSettled([
    canReadCategories.value && adminAPI.getPostCategories().then(res => {
      if (request !== taxonomyRevision) return
      categories.value = postCategoryOptions(res.data?.data || [])
      categoriesReady.value = true
    }),
    canReadTags.value && adminAPI.getPostTags({ all: true }).then(res => {
      if (request !== taxonomyRevision) return
      tags.value = res.data?.data || []
      tagsReady.value = true
    }),
  ])
  if (request === taxonomyRevision) taxonomyFailed.value = results.some(result => result.status === 'rejected')
}

function refresh() {
  list.value?.refresh()
  void fetchTaxonomy()
}

const form = reactive({
  id: 0,
  title: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' } as Record<string, string>,
  slug: '',
  summary: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' } as Record<string, string>,
  content: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' } as Record<string, string>,
  type: 'blog',
  thumbnail: '',
  is_published: true,
  category_id: null as number | null,
  product_ids: [] as number[],
  tag_ids: [] as number[],
  updated_at: undefined as string | undefined,
})

let editRevision = 0
const relatedProducts = ref<RelatedProductRef[]>([])
const postDraftKey = (postId: number) => (postId > 0 ? `post-${postId}` : 'post-new')

const postDraft = useFormDraft({
  key: () => (showModal.value ? postDraftKey(isEditing.value ? form.id : 0) : ''),
  snapshot: () => ({
    title: { ...form.title },
    slug: form.slug,
    summary: { ...form.summary },
    content: { ...form.content },
    type: form.type,
    thumbnail: form.thumbnail,
    is_published: form.is_published,
    category_id: form.category_id,
    tag_ids: [...form.tag_ids],
    related: [...relatedProducts.value],
  }),
  apply: ({ related, ...draft }) => {
    if (!Array.isArray(related)) return
    const product_ids = related.map(product => product.id)
    relatedProducts.value = related
    Object.assign(form, draft, { product_ids })
  },
  hasContent: (draft) =>
    Object.values(draft.title || {}).some((value) => String(value || '').trim() !== '') ||
    String(draft.slug || '').trim() !== '' ||
    Object.values(draft.content || {}).some((value) => String(value || '').trim() !== ''),
})

const offerDraftRestore = () => postDraft.open(() =>
  confirmAction({
    description: t('draft.found'),
    confirmText: t('draft.restore'),
    cancelText: t('draft.discard'),
  }))

const productSearch = ref('')
const productSearchResults = ref<RelatedProductRef[]>([])
const productSearchLoading = ref(false)
let productSearchTimer: ReturnType<typeof setTimeout> | null = null

const resetRelatedProductsState = () => {
  relatedProducts.value = []
  productSearch.value = ''
  productSearchResults.value = []
  productSearchLoading.value = false
}

const runProductSearch = async () => {
  const keyword = productSearch.value.trim()
  if (!keyword) {
    productSearchResults.value = []
    productSearchLoading.value = false
    return
  }
  productSearchLoading.value = true
  try {
    const res = await adminAPI.getProducts({ search: keyword, page: 1, page_size: 20 })
    const list = (res.data.data || []) as AdminProduct[]
    productSearchResults.value = list.map((p) => ({
      id: p.id,
      slug: p.slug,
      title: p.title,
      image: p.images?.[0],
    }))
  } catch {
    productSearchResults.value = []
  } finally {
    productSearchLoading.value = false
  }
}

watch(productSearch, () => {
  if (productSearchTimer) clearTimeout(productSearchTimer)
  productSearchTimer = setTimeout(runProductSearch, 300)
})

const addRelatedProduct = (product: RelatedProductRef) => {
  if (form.product_ids.includes(product.id)) return
  relatedProducts.value.push(product)
  form.product_ids.push(product.id)
}

const removeRelatedProduct = (id: number) => {
  relatedProducts.value = relatedProducts.value.filter((p) => p.id !== id)
  form.product_ids = form.product_ids.filter((pid) => pid !== id)
}

const { errors, validate, clearErrors } = useFormValidation({
  slug: [rules.required(t('admin.taxonomy.required'))],
  type: [rules.required(t('admin.taxonomy.required'))],
  title: [rules.required(t('admin.taxonomy.required'))],
})

const getCurrentLangName = () => {
  return languages.value.find((item) => item.code === currentLang.value)?.name || t('admin.common.lang.zhCN')
}

const openCreateModal = () => {
  editRevision++
  postDraft.pause()
  isEditing.value = false
  currentLang.value = 'zh-CN'
  clearErrors()
  resetRelatedProductsState()
  Object.assign(form, {
    id: 0,
    title: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    slug: '',
    summary: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    content: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    type: currentTab.value,
    thumbnail: '',
    is_published: true,
    category_id: null,
    product_ids: [],
    tag_ids: [],
    updated_at: undefined,
  })
  showModal.value = true
  void offerDraftRestore()
}

const openEditModal = async (post: AdminPost, lang = 'zh-CN') => {
  const request = ++editRevision
  // 关联商品属于文章原始数据，必须在建立草稿基线前读完。
  let related: RelatedProductRef[] = []
  if (post.type === 'blog') {
    try {
      const res = await adminAPI.getPostRelatedProducts(post.id)
      if (request !== editRevision) return
      related = (res.data.data || []) as RelatedProductRef[]
    } catch (err) {
      if (request === editRevision) notifyError(t('admin.posts.errors.operationFailed', { message: (err as Error).message || '' }))
      return
    }
  }
  postDraft.pause()
  isEditing.value = true
  currentLang.value = lang
  clearErrors()
  resetRelatedProductsState()
  relatedProducts.value = related
  Object.assign(form, {
    id: post.id,
    title: { ...post.title },
    slug: post.slug,
    summary: { ...post.summary },
    content: { ...post.content },
    type: post.type,
    thumbnail: post.thumbnail,
    is_published: post.is_published,
    category_id: post.category_id ?? null,
    product_ids: related.map(product => product.id),
    tag_ids: [...(post.tag_ids || [])],
    updated_at: post.updated_at,
  })
  showModal.value = true
  void offerDraftRestore()
}

const closeModal = () => {
  editRevision++
  postDraft.pause()
  showModal.value = false
  clearErrors()
}

const handleSubmit = async () => {
  if (!validate({ slug: form.slug, type: form.type, title: form.title['zh-CN'] } as Record<string, unknown>)) return
  const request = editRevision
  submitting.value = true
  try {
    const { product_ids, tag_ids, ...rest } = form
    const payload: Partial<AdminPost> & { product_ids?: number[] } = { ...rest }
    payload.category_id = form.type === 'blog' ? form.category_id : null
    payload.product_ids = form.type === 'blog' ? [...product_ids] : []
    if (form.type === 'blog' && tagsReady.value) payload.tag_ids = [...tag_ids]
    if (isEditing.value) {
      await adminAPI.updatePost(form.id, payload)
    } else {
      await adminAPI.createPost(payload)
    }
    if (request === editRevision) {
      postDraft.clear(postDraftKey(form.id))
      closeModal()
    }
    refresh()
  } catch (err) {
    notifyError(t('admin.posts.errors.operationFailed', { message: (err as Error).message || '' }))
  } finally {
    submitting.value = false
  }
}

const openEditById = async (rawId: unknown, lang = 'zh-CN') => {
  if (!auth.hasPermission('GET:/admin/posts/:id') || !auth.hasPermission('PUT:/admin/posts/:id')) return
  const request = ++editRevision
  const id = Number(rawId)
  if (!Number.isFinite(id) || id <= 0) return
  try {
    const res = await adminAPI.getPost(id)
    if (request === editRevision) void openEditModal(res.data.data, lang)
  } catch (err) {
    if (request === editRevision) notifyError(t('admin.posts.errors.operationFailed', { message: (err as Error).message || '' }))
  }
}

onMounted(() => {
  void fetchTaxonomy()
  if (route.query.post_id) {
    openEditById(route.query.post_id)
  }
})

watch(
  () => route.query.post_id,
  (value) => {
    void openEditById(value)
  }
)
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <h1 class="text-2xl font-semibold">{{ t('admin.posts.title') }}</h1>
      <Button v-if="auth.hasPermission('POST:/admin/posts')" size="sm" class="w-full gap-2 sm:w-auto" @click="openCreateModal">
        <Plus />{{ t('admin.posts.create') }}
      </Button>
    </div>

    <PostNav />
    <div v-if="currentTab === 'blog' && taxonomyFailed"
      class="flex items-center gap-2 text-sm text-muted-foreground">
      {{ t('admin.taxonomy.loadFailed') }}
      <Button variant="outline" size="sm" @click="fetchTaxonomy">{{ t('admin.common.refresh') }}</Button>
    </div>
    <PostList ref="list" :tags="tags" :categories="categories" :tags-ready="tagsReady" :categories-ready="categoriesReady"
      @edit="openEditById" @refresh="refresh" />

    <Dialog v-model:open="showModal" @update:open="(value) => { if (!value) closeModal() }">
      <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-5xl p-4 sm:p-6" @interact-outside="(e) => e.preventDefault()">
        <DialogHeader>
          <DialogTitle>{{ isEditing ? t('admin.posts.modal.editTitle') : t('admin.posts.modal.createTitle') }}</DialogTitle>
          <DialogDescription>{{ isEditing ? t('admin.posts.modal.editDescription') : t('admin.posts.modal.createDescription') }}</DialogDescription>
        </DialogHeader>
        <form class="space-y-6" @submit.prevent="handleSubmit">
          <div class="border-b border-border">
            <div class="flex gap-4 overflow-x-auto pb-1">
              <button
                v-for="lang in languages"
                :key="lang.code"
                type="button"
                class="shrink-0 border-b-2 px-4 py-2 text-sm font-medium transition-colors"
                :class="currentLang === lang.code ? 'border-primary text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'"
                @click="currentLang = lang.code"
              >
                {{ lang.name }}
              </button>
            </div>
          </div>

          <div class="grid grid-cols-1 gap-4 md:grid-cols-2 md:gap-6">
            <div class="col-span-1 md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
                {{ t('admin.posts.form.title', { lang: getCurrentLangName() }) }}
              </label>
              <Input v-model="form.title[currentLang]" />
              <p v-if="errors.title" class="text-xs text-destructive mt-1">{{ errors.title }}</p>
            </div>

            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.posts.form.slug') }}</label>
              <Input v-model="form.slug" :placeholder="t('admin.posts.form.slugPlaceholder')" />
              <p v-if="errors.slug" class="text-xs text-destructive mt-1">{{ errors.slug }}</p>
            </div>

            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.posts.form.type') }}</label>
              <Select v-model="form.type">
                <SelectTrigger class="h-9 w-full">
                  <SelectValue :placeholder="t('admin.posts.form.typeBlog')" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="blog">{{ t('admin.posts.form.typeBlog') }}</SelectItem>
                  <SelectItem value="notice">{{ t('admin.posts.form.typeNotice') }}</SelectItem>
                </SelectContent>
              </Select>
              <p v-if="errors.type" class="text-xs text-destructive mt-1">{{ errors.type }}</p>
            </div>

            <div v-if="form.type === 'blog' && categoriesReady">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.posts.form.category') }}</label>
              <Select :model-value="form.category_id != null ? String(form.category_id) : '__none__'" @update:model-value="(v) => { form.category_id = v === '__none__' ? null : Number(v) || null }">
                <SelectTrigger class="h-9 w-full">
                  <SelectValue :placeholder="t('admin.posts.form.categoryPlaceholder')" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="__none__">{{ t('admin.posts.form.noCategory') }}</SelectItem>
                  <SelectItem v-for="item in categories" :key="item.category.id" :value="String(item.category.id)" :disabled="!item.selectable"
                    :class="item.depth > 0 ? 'pl-6' : ''">{{ getLocalizedText(item.category.name) }}</SelectItem>
                </SelectContent>
              </Select>
            </div>

            <div class="col-span-1 md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
                {{ t('admin.posts.form.summary', { lang: getCurrentLangName() }) }}
              </label>
              <Textarea v-model="form.summary[currentLang]" rows="2" :placeholder="t('admin.posts.form.summaryPlaceholder')" />
            </div>

            <div v-if="form.type === 'blog' && tagsReady" class="col-span-1 md:col-span-2">
              <p class="mb-1.5 text-xs font-medium text-muted-foreground">{{ t('admin.taxonomy.tags') }}</p>
              <PostTagPicker v-model="form.tag_ids" :tags="tags" />
            </div>

            <div class="col-span-1 md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.posts.form.thumbnail') }}</label>
              <MediaPicker v-model="form.thumbnail" scene="post" />
            </div>

            <div class="col-span-1 md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
                {{ t('admin.posts.form.content', { lang: getCurrentLangName() }) }}
              </label>
              <RichEditor :model-value="form.content[currentLang] || ''" @update:model-value="(v: string) => form.content[currentLang] = v" :placeholder="t('admin.posts.form.contentPlaceholder')" />
            </div>

            <div v-if="form.type === 'blog'" class="col-span-1 md:col-span-2 border-t border-border pt-4">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
                {{ t('admin.posts.form.relatedProducts') }}
              </label>
              <p class="mb-3 text-xs text-muted-foreground">
                {{ t('admin.posts.form.relatedProductsHint') }}
              </p>

              <div v-if="relatedProducts.length" class="mb-3 space-y-2">
                <div
                  v-for="p in relatedProducts"
                  :key="p.id"
                  class="flex items-center gap-3 rounded-md border border-border bg-muted/30 px-3 py-2"
                >
                  <div
                    v-if="p.image"
                    class="h-10 w-10 shrink-0 overflow-hidden rounded border border-border bg-muted/40"
                  >
                    <img :src="getImageUrl(p.image)" class="h-full w-full object-cover" />
                  </div>
                  <div class="min-w-0 flex-1">
                    <div class="truncate text-sm font-medium text-foreground">{{ getLocalizedText(p.title) }}</div>
                    <div class="truncate font-mono text-xs text-muted-foreground">/{{ p.slug }}</div>
                  </div>
                  <Button type="button" size="sm" variant="outline" @click="removeRelatedProduct(p.id)">
                    {{ t('admin.posts.form.relatedProductsRemove') }}
                  </Button>
                </div>
              </div>
              <p v-else class="mb-3 text-sm text-muted-foreground">
                {{ t('admin.posts.form.relatedProductsEmpty') }}
              </p>

              <Input v-model="productSearch" :placeholder="t('admin.posts.form.relatedProductsSearch')" />
              <div v-if="productSearch.trim()" class="mt-2 max-h-60 overflow-y-auto rounded-md border border-border">
                <div v-if="productSearchLoading" class="px-3 py-3 text-center text-xs text-muted-foreground">
                  ...
                </div>
                <div
                  v-else-if="!productSearchResults.length"
                  class="px-3 py-3 text-center text-sm text-muted-foreground"
                >
                  {{ t('admin.posts.form.relatedProductsNoResults') }}
                </div>
                <div
                  v-for="p in productSearchResults"
                  :key="p.id"
                  class="flex items-center gap-3 border-b border-border px-3 py-2 last:border-b-0 hover:bg-muted/40"
                >
                  <div
                    v-if="p.image"
                    class="h-10 w-10 shrink-0 overflow-hidden rounded border border-border bg-muted/40"
                  >
                    <img :src="getImageUrl(p.image)" class="h-full w-full object-cover" />
                  </div>
                  <div class="min-w-0 flex-1">
                    <div class="truncate text-sm font-medium text-foreground">{{ getLocalizedText(p.title) }}</div>
                    <div class="truncate font-mono text-xs text-muted-foreground">/{{ p.slug }}</div>
                  </div>
                  <Button
                    v-if="!form.product_ids.includes(p.id)"
                    type="button"
                    size="sm"
                    variant="outline"
                    @click="addRelatedProduct(p)"
                  >
                    {{ t('admin.posts.form.relatedProductsAdd') }}
                  </Button>
                  <span v-else class="text-xs text-muted-foreground">✓</span>
                </div>
              </div>
            </div>

            <div class="col-span-1 flex items-center gap-2 border-t border-border pt-4 md:col-span-2">
              <Switch v-model="form.is_published" />
              <span class="text-sm text-muted-foreground">{{ t('admin.posts.form.publishNow') }}</span>
            </div>
          </div>

          <div class="flex flex-col-reverse gap-3 border-t border-border pt-6 sm:flex-row sm:justify-end">
            <Button type="button" variant="outline" class="w-full sm:w-auto" @click="closeModal">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" class="w-full sm:w-auto" :disabled="submitting">
              {{ t(isEditing ? 'admin.posts.actions.saveChanges' : form.is_published ? 'admin.posts.actions.publishNow' : 'admin.taxonomy.saveDraft') }}
            </Button>
          </div>
        </form>
      </DialogScrollContent>
    </Dialog>
  </div>
</template>
