<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { FolderPen, Pencil, Search, Tags, Trash2, X } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import type { AdminPostCard, AdminPostTag } from '@/api/types'
import { useAdminAuthStore } from '@/stores/auth'
import { getImageUrl } from '@/utils/image'
import { getLocalizedText } from '@/utils/format'
import { confirmAction } from '@/utils/confirm'
import { postListParams, postLocales, postLocaleKeys } from '@/utils/postTaxonomy'
import type { PostCategoryOption } from '@/utils/postCategory'
import IdCell from '@/components/IdCell.vue'
import TableSkeleton from '@/components/TableSkeleton.vue'
import ListPagination from '@/components/ListPagination.vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Dialog, DialogDescription, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import PostTaxonomyDialog from './PostTaxonomyDialog.vue'
import PostTagPicker from './PostTagPicker.vue'

const props = defineProps<{
  tags: AdminPostTag[]
  tagsReady: boolean
  categories: PostCategoryOption[]
  categoriesReady: boolean
}>()
const emit = defineEmits<{ edit: [id: number, lang?: string]; refresh: [] }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAdminAuthStore()
const blog = computed(() => route.params.type === 'blog')
const canEdit = computed(() => auth.hasPermission('PUT:/admin/posts/:id') && auth.hasPermission('GET:/admin/posts/:id')
  && (!blog.value || auth.hasPermission('GET:/admin/posts/:id/products')))
const canOrganize = computed(() => blog.value && props.tagsReady && props.categoriesReady && auth.hasPermission('PATCH:/admin/posts/batch-taxonomy'))
const columns = computed(() => (blog.value ? 9 : 6) + Number(canOrganize.value))
const params = computed(() => postListParams(route.query, blog.value))
const posts = ref<AdminPostCard[]>([])
const total = ref(0)
const pages = ref(0)
const loading = ref(false)
const failed = ref(false)
const search = ref('')
const picked = ref(new Set<number>())
const selected = computed(() => posts.value.filter(post => picked.value.has(post.id)))
const allPicked = computed(() => posts.value.length > 0 && selected.value.length === posts.value.length)
const batch = ref<{ rows: AdminPostCard[]; single: boolean }>()
const tagDialog = ref(false)
const chosen = ref<number[]>([])
const tagById = computed(() => new Map(props.tags.map(tag => [tag.id, tag])))
const tagBySlug = computed(() => new Map(props.tags.map(tag => [tag.slug, tag])))
const slugs = computed(() => params.value.tags?.split(',').filter(Boolean) || [])
const categoryName = (id?: number | null) => getLocalizedText(props.categories.find(item => item.category.id === id)?.category.name)
  || (id ? '#' + id : t('admin.posts.form.noCategory'))

const dateTime = new Intl.DateTimeFormat('sv-SE', {
  timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
})
function formatTime(value?: string) {
  return value && Number.isFinite(Date.parse(value)) ? dateTime.format(new Date(value)) : '—'
}

function languageStatus(post: AdminPostCard, lang: typeof postLocales[number]) {
  const status = t(post.locales?.[lang] ? 'admin.taxonomy.complete' : 'admin.taxonomy.missingContent')
  const summary = post.summary_locales?.[lang] ? '' : ' · ' + t('admin.taxonomy.missingSummary')
  return t('admin.common.lang.' + postLocaleKeys[lang]) + ' · ' + status + summary
}

function update(changes: Record<string, string | undefined>, replace = false) {
  const query = { ...route.query, post_id: undefined, q: search.value.trim() || undefined, page: undefined, ...changes }
  return replace ? router.replace({ query }) : router.push({ query })
}
function filter(key: string, value: unknown) {
  void update({ [key]: value === 'all' ? undefined : String(value) })
}
function setTags(values: string[]) {
  tagDialog.value = false
  void update({ tags: values.join(',') || undefined, untagged: undefined })
}
function pickTags() {
  chosen.value = props.tags.filter(tag => slugs.value.includes(tag.slug)).map(tag => tag.id)
  tagDialog.value = true
}
function applyTags() {
  setTags(props.tags.filter(tag => chosen.value.includes(tag.id)).map(tag => tag.slug))
}
function selectAll() {
  picked.value = allPicked.value ? new Set() : new Set(posts.value.map(post => post.id))
}
function toggle(id: number) {
  if (picked.value.has(id)) picked.value.delete(id)
  else picked.value.add(id)
}

let requestId = 0
let debounce: ReturnType<typeof setTimeout> | undefined
async function refresh() {
  const request = ++requestId
  picked.value.clear()
  batch.value = undefined
  loading.value = true
  failed.value = false
  posts.value = []
  try {
    const res = await adminAPI.getPosts(params.value)
    if (request !== requestId) return
    total.value = res.data.pagination?.total ?? 0
    pages.value = res.data.pagination?.total_page ?? 0
    if (params.value.page > Math.max(1, pages.value)) {
      void update({ page: String(Math.max(1, pages.value)) }, true)
      return
    }
    posts.value = res.data.data || []
  } catch {
    if (request === requestId) failed.value = true
  } finally {
    if (request === requestId) loading.value = false
  }
}
defineExpose({ refresh })
watch(() => route.fullPath, () => {
  clearTimeout(debounce)
  search.value = params.value.search || ''
  tagDialog.value = false
  void refresh()
}, { immediate: true })
watch(search, value => {
  clearTimeout(debounce)
  if (value.trim() === (params.value.search || '')) return
  picked.value.clear()
  debounce = setTimeout(() => { void update({}, true) }, 300)
})
onBeforeUnmount(() => {
  clearTimeout(debounce)
  requestId++
})

async function remove(post: AdminPostCard) {
  if (!await confirmAction({
    description: t('admin.posts.confirmDelete', { name: getLocalizedText(post.title) }),
    confirmText: t('admin.common.delete'), variant: 'destructive',
  })) return
  try {
    await adminAPI.deletePost(post.id)
    emit('refresh')
  } catch {
    // Keep the current list and filters when the API rejects a deletion.
  }
}
</script>

<template>
  <div class="space-y-4">
    <template v-if="blog">
      <div class="flex flex-wrap items-center gap-2">
        <div class="relative min-w-0 basis-full lg:min-w-64 lg:flex-1">
          <Search class="pointer-events-none absolute left-3 top-2.5 size-4 text-muted-foreground" />
          <Input v-model="search" type="search" class="pl-9" :placeholder="t('admin.taxonomy.search')" :aria-label="t('admin.taxonomy.search')" />
        </div>
        <Select :model-value="String(params.category_id ?? 'all')" @update:model-value="filter('category_id', $event)">
          <SelectTrigger class="w-auto max-w-56 flex-1 gap-2 sm:flex-none" :aria-label="t('admin.taxonomy.allCategories')"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="all">{{ t('admin.taxonomy.allCategories') }}</SelectItem>
            <SelectItem value="0">{{ t('admin.posts.form.noCategory') }}</SelectItem>
            <SelectItem v-for="item in categories" :key="item.category.id" :value="String(item.category.id)" :class="item.depth ? 'pl-6' : ''">
              {{ getLocalizedText(item.category.name) }}
            </SelectItem>
          </SelectContent>
        </Select>
        <Button v-if="tagsReady" variant="outline" @click="pickTags">
          <Tags />{{ t('admin.taxonomy.filterTags') }}<span v-if="slugs.length">{{ slugs.length }}</span>
        </Button>
        <Select :model-value="params.status ?? 'all'" @update:model-value="filter('status', $event)">
          <SelectTrigger class="w-auto gap-2" :aria-label="t('admin.posts.table.status')"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="all">{{ t('admin.taxonomy.allStatuses') }}</SelectItem>
            <SelectItem value="published">{{ t('admin.posts.status.published') }}</SelectItem>
            <SelectItem value="draft">{{ t('admin.posts.status.draft') }}</SelectItem>
          </SelectContent>
        </Select>
        <Select :model-value="params.missing_locale ?? 'all'" @update:model-value="filter('missing_locale', $event)">
          <SelectTrigger class="w-auto gap-2" :aria-label="t('admin.taxonomy.check')"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="all">{{ t('admin.taxonomy.check') }}</SelectItem>
            <SelectItem value="any">{{ t('admin.taxonomy.missing') }}</SelectItem>
            <SelectItem v-for="lang in postLocales" :key="lang" :value="lang">
              {{ t('admin.taxonomy.missingLang', { lang: t('admin.common.lang.' + postLocaleKeys[lang]) }) }}
            </SelectItem>
          </SelectContent>
        </Select>
        <label class="inline-flex items-center gap-2 px-2 text-sm">
          <Checkbox :model-value="!!params.untagged" @update:model-value="value => update({ untagged: value ? 'true' : undefined, tags: undefined })" />
          {{ t('admin.taxonomy.untagged') }}
        </label>
        <Button variant="ghost" @click="search = ''; router.push({ query: {} })">{{ t('admin.common.reset') }}</Button>
      </div>
      <div v-if="slugs.length" class="flex flex-wrap gap-2">
        <button v-for="slug in slugs" :key="slug" class="inline-flex items-center gap-1 rounded-full bg-primary/10 px-2.5 py-1 text-xs text-primary"
          @click="setTags(slugs.filter(item => item !== slug))"># {{ getLocalizedText(tagBySlug.get(slug)?.name) || slug }}<X class="size-3" /></button>
      </div>
      <div v-if="canOrganize" class="flex flex-wrap items-center justify-between gap-2">
        <span class="text-sm text-muted-foreground" aria-live="polite">{{ t('admin.taxonomy.selected', { count: selected.length }) }}</span>
        <Button size="sm" :disabled="!selected.length" @click="batch = { rows: selected, single: false }">
          <FolderPen />{{ t('admin.taxonomy.batch') }}
        </Button>
      </div>
    </template>

    <div class="overflow-hidden rounded-xl border bg-card">
      <div v-if="failed" class="p-5 text-center text-sm">
        {{ t('admin.taxonomy.loadFailed') }}
        <Button variant="outline" @click="refresh">{{ t('admin.common.refresh') }}</Button>
      </div>
      <Table v-else :class="blog ? 'min-w-[1100px]' : 'min-w-[760px]'">
        <TableHeader class="bg-muted/40 text-xs">
          <TableRow>
            <TableHead v-if="canOrganize" class="pl-4">
              <Checkbox :aria-label="t('admin.taxonomy.selectPage')" :disabled="!posts.length"
                :model-value="allPicked ? true : selected.length ? 'indeterminate' : false" @update:model-value="selectAll" />
            </TableHead>
            <TableHead class="pl-4">{{ t('admin.posts.table.id') }}</TableHead>
            <TableHead class="min-w-56">{{ t('admin.posts.table.title') }}</TableHead>
            <TableHead v-if="blog" class="min-w-24">{{ t('admin.posts.table.category') }}</TableHead>
            <TableHead v-if="blog" class="min-w-32">{{ t('admin.taxonomy.tags') }}</TableHead>
            <TableHead v-if="blog">{{ t('admin.taxonomy.coverage') }}</TableHead>
            <TableHead>{{ t('admin.posts.table.status') }}</TableHead>
            <TableHead>{{ t('admin.posts.table.publishedAt') }}</TableHead>
            <TableHead>{{ t('admin.taxonomy.createdAt') }}</TableHead>
            <TableHead class="pr-4 text-right">{{ t('admin.posts.table.action') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-if="loading"><TableCell :colspan="columns" class="p-0"><TableSkeleton :columns="columns" :rows="5" /></TableCell></TableRow>
          <TableRow v-else-if="!posts.length">
            <TableCell :colspan="columns" class="py-10 text-center text-muted-foreground">{{ t('admin.posts.empty') }}</TableCell>
          </TableRow>
          <TableRow v-for="post in posts" :key="post.id" :class="picked.has(post.id) && 'bg-primary/5'">
            <TableCell v-if="canOrganize" class="pl-4">
              <Checkbox :aria-label="t('admin.taxonomy.selectPost', { id: post.id })" :model-value="picked.has(post.id)" @update:model-value="toggle(post.id)" />
            </TableCell>
            <TableCell class="py-4 pl-4"><IdCell :value="post.id" /></TableCell>
            <TableCell class="max-w-96 py-4">
              <div class="flex items-center gap-3">
                <img v-if="post.thumbnail" :src="getImageUrl(post.thumbnail)" alt="" class="size-11 shrink-0 rounded-md border object-cover" />
                <div class="min-w-0">
                  <button class="break-words text-left font-medium enabled:hover:text-primary" :disabled="!canEdit" @click="emit('edit', post.id)">
                    {{ getLocalizedText(post.title) }}
                  </button>
                  <p class="mt-1 break-all font-mono text-xs text-muted-foreground">{{ post.slug }}</p>
                </div>
              </div>
            </TableCell>
            <TableCell v-if="blog">
              <button class="max-w-36 break-words text-left text-xs text-muted-foreground hover:text-primary"
                @click="filter('category_id', post.category_id || 0)">{{ categoryName(post.category_id) }}</button>
            </TableCell>
            <TableCell v-if="blog">
              <div v-if="post.tag_ids?.length" class="flex max-w-52 flex-wrap gap-1">
                <button v-for="id in post.tag_ids.slice(0, 2)" :key="id" :disabled="!tagById.has(id)"
                  class="max-w-full truncate rounded-md bg-muted px-1.5 py-1 text-xs hover:bg-primary/10 hover:text-primary"
                  @click="setTags([tagById.get(id)!.slug])"># {{ getLocalizedText(tagById.get(id)?.name) || id }}</button>
                <button v-if="post.tag_ids.length > 2" class="px-1 text-xs text-muted-foreground"
                  :title="post.tag_ids.map(id => getLocalizedText(tagById.get(id)?.name)).join(', ')"
                  :disabled="!canOrganize" @click="batch = { rows: [post], single: true }">+{{ post.tag_ids.length - 2 }}</button>
              </div>
              <span v-else class="text-xs text-muted-foreground">{{ t('admin.taxonomy.untagged') }}</span>
            </TableCell>
            <TableCell v-if="blog">
              <div class="inline-flex gap-1">
                <button v-for="lang in postLocales" :key="lang" :title="languageStatus(post, lang)" :aria-label="languageStatus(post, lang)"
                  class="relative rounded border px-1.5 py-1 text-xs enabled:hover:border-primary"
                  :class="post.locales?.[lang] ? 'border-emerald-500/20 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300' : 'border-amber-500/30 bg-amber-500/10 text-amber-800 dark:text-amber-300'"
                  :disabled="!canEdit" @click="emit('edit', post.id, lang)">
                  {{ post.locales?.[lang] ? '' : '!' }}{{ t('admin.taxonomy.' + postLocaleKeys[lang]) }}
                  <span v-if="!post.summary_locales?.[lang]" class="absolute -right-0.5 -top-0.5 size-1.5 rounded-full bg-amber-500" />
                </button>
              </div>
            </TableCell>
            <TableCell class="whitespace-nowrap">
              <span class="inline-flex rounded-full px-2 py-1 text-xs" :class="post.is_published ? 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300' : 'bg-muted text-muted-foreground'">
                {{ t(post.is_published ? 'admin.posts.status.published' : 'admin.posts.status.draft') }}
              </span>
            </TableCell>
            <TableCell v-for="date in ['published_at', 'created_at'] as const" :key="date" class="min-w-24 text-xs leading-5 tabular-nums text-muted-foreground">
              <time :datetime="post[date]">{{ formatTime(post[date]) }}</time>
            </TableCell>
            <TableCell class="pr-4">
              <div class="flex justify-end gap-1">
                <Button v-if="canOrganize" variant="outline" size="icon-sm" :title="t('admin.taxonomy.adjust')" :aria-label="t('admin.taxonomy.adjust')"
                  @click="batch = { rows: [post], single: true }"><FolderPen /></Button>
                <Button v-if="canEdit" variant="outline" size="icon-sm" :title="t('admin.common.edit')" :aria-label="t('admin.common.edit')"
                  @click="emit('edit', post.id)"><Pencil /></Button>
                <Button v-if="auth.hasPermission('DELETE:/admin/posts/:id')" variant="outline" size="icon-sm" class="text-destructive"
                  :title="t('admin.common.delete')" :aria-label="t('admin.common.delete')" @click="remove(post)"><Trash2 /></Button>
              </div>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
      <ListPagination v-if="!failed" :page="params.page" :total-page="pages" :total="total" :page-size="params.page_size"
        :page-size-options="[10, 20, 50, 100]" @change-page="update({ page: String($event) })" @change-page-size="update({ page_size: String($event) })" />
    </div>

    <Dialog v-model:open="tagDialog">
      <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-xl">
        <DialogHeader>
          <DialogTitle>{{ t('admin.taxonomy.filterTags') }}</DialogTitle>
          <DialogDescription>{{ t('admin.taxonomy.matchAll') }}</DialogDescription>
        </DialogHeader>
        <PostTagPicker v-model="chosen" :tags="tags" mode="filter" />
        <div class="flex justify-between gap-2">
          <Button variant="outline" @click="chosen = []">{{ t('admin.common.reset') }}</Button>
          <Button @click="applyTags">{{ t('admin.common.confirm') }} · {{ chosen.length }}</Button>
        </div>
      </DialogScrollContent>
    </Dialog>
    <PostTaxonomyDialog v-if="batch" :rows="batch.rows" :single="batch.single" :categories="categories" :tags="tags"
      @close="batch = undefined" @refresh="emit('refresh')" />
  </div>
</template>
