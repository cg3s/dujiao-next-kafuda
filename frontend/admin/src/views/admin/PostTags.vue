<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, GitMerge, Pencil, Plus, Search, Trash2 } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import type { AdminPostTag, PostTagInput, PostTagMergePreview } from '@/api/types'
import { useAdminAuthStore } from '@/stores/auth'
import { filterPostTags, normalizeTagText, postLocaleKeys, postLocales } from '@/utils/postTaxonomy'
import { getLocalizedText } from '@/utils/format'
import { confirmAction } from '@/utils/confirm'
import { notifySuccess } from '@/utils/notify'
import PostNav from '@/components/admin/PostNav.vue'
import TableSkeleton from '@/components/TableSkeleton.vue'
import ListPagination from '@/components/ListPagination.vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogDescription, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'

const { t } = useI18n()
const auth = useAdminAuthStore()
const loading = ref(false)
const failed = ref(false)
const busy = ref(false)
const search = ref('')
const page = ref(1)
const size = ref(20)
const tags = ref<AdminPostTag[]>([])
const filtered = computed(() => filterPostTags(tags.value, search.value))
const pages = computed(() => Math.ceil(filtered.value.length / size.value))
const rows = computed(() => filtered.value.slice((page.value - 1) * size.value, page.value * size.value))
watch(search, () => { page.value = 1 })
watch(pages, count => { page.value = Math.max(1, Math.min(page.value, count)) })

async function refresh() {
  loading.value = true
  failed.value = false
  try {
    tags.value = (await adminAPI.getPostTags({ all: true })).data.data || []
  } catch {
    failed.value = true
    tags.value = []
  } finally {
    loading.value = false
  }
}
useAdminQuery({ page: queryValue(page, 'page'), page_size: queryValue(size, [10, 20, 50, 100]) })

onMounted(refresh)

const editing = ref(false)
const selected = ref<AdminPostTag>()
const form = reactive<PostTagInput>({ name: {}, slug: '', is_active: true, sort_order: 0 })
const invalid = ref(false)
function openEditor(tag?: AdminPostTag) {
  selected.value = tag
  form.name = { 'zh-CN': '', 'zh-TW': '', 'en-US': '', ...tag?.name }
  form.slug = tag?.slug ?? ''
  form.is_active = tag?.is_active ?? true
  form.sort_order = tag?.sort_order ?? 0
  invalid.value = false
  editing.value = true
}

const merging = ref(false)
const targetId = ref('')
const preview = ref<PostTagMergePreview>()
const targets = computed(() => tags.value.filter(tag => tag.is_active && tag.id !== selected.value?.id))
const target = computed(() => targets.value.find(tag => tag.id === Number(targetId.value)))
watch(targetId, () => { preview.value = undefined })
function openMerge(tag: AdminPostTag) {
  selected.value = tag
  targetId.value = ''
  preview.value = undefined
  merging.value = true
}

async function mutate(operation: () => Promise<unknown>) {
  if (busy.value) return
  busy.value = true
  try {
    await operation()
    editing.value = false
    merging.value = false
    notifySuccess(t('admin.common.operationSuccess'))
    await refresh()
  } catch {
    // API errors are reported by the shared client. A failed merge needs a fresh preview.
    preview.value = undefined
  } finally {
    busy.value = false
  }
}

function save() {
  const id = selected.value?.id
  const slug = form.slug.trim()
  const name = Object.fromEntries(postLocales.map(lang => [lang, (form.name[lang] || '').trim()]))
  invalid.value = !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(slug) || slug.length > 80
    || postLocales.some(lang => !name[lang] || name[lang].length > 80)
    || tags.value.some(tag => tag.id !== id && (tag.slug === slug || tag.aliases?.includes(slug)
      || postLocales.some(lang => normalizeTagText(tag.name[lang] || '') === normalizeTagText(name[lang] || ''))))
  if (invalid.value) return
  const input = { name, slug, sort_order: Number(form.sort_order), is_active: form.is_active }
  void mutate(async () => {
    if (id) await adminAPI.updatePostTag(id, input)
    else await adminAPI.createPostTag(input)
    search.value = ''
  })
}

async function remove(tag: AdminPostTag) {
  if (tag.post_count || !await confirmAction({
    description: t('admin.postTags.confirmDelete', { name: getLocalizedText(tag.name) }),
    confirmText: t('admin.common.delete'), variant: 'destructive',
  })) return
  await mutate(() => adminAPI.deletePostTag(tag.id))
}

async function merge() {
  if (!selected.value || !target.value || busy.value) return
  const id = selected.value.id
  const target_id = target.value.id
  const token = preview.value?.token
  if (token) {
    await mutate(() => adminAPI.mergePostTag(id, { target_id, preview: false, token }))
    return
  }
  busy.value = true
  try {
    const res = await adminAPI.mergePostTag(id, { target_id, preview: true })
    preview.value = res.data.data
  } catch {
    preview.value = undefined
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-2xl font-semibold">{{ t('admin.navItems.postTags') }}</h1>
      <Button v-if="auth.hasPermission('POST:/admin/post-tags')" size="sm" :disabled="busy || failed || loading" @click="openEditor()">
        <Plus />{{ t('admin.postTags.create') }}
      </Button>
    </div>
    <PostNav />
    <div class="relative max-w-md">
      <Search class="pointer-events-none absolute left-3 top-2.5 size-4 text-muted-foreground" />
      <Input v-model="search" type="search" class="pl-9" :placeholder="t('admin.postTags.search')" :aria-label="t('admin.postTags.search')" />
    </div>
    <div class="overflow-hidden rounded-xl border bg-card">
      <div v-if="failed" class="p-5 text-center text-sm">
        {{ t('admin.taxonomy.loadFailed') }} <Button variant="outline" @click="refresh">{{ t('admin.common.refresh') }}</Button>
      </div>
      <Table v-else class="min-w-[900px]">
        <TableHeader class="bg-muted/40 text-xs">
          <TableRow>
            <TableHead v-for="lang in postLocales" :key="lang" class="pl-4">{{ t('admin.common.lang.' + postLocaleKeys[lang]) }}</TableHead>
            <TableHead>{{ t('admin.postTags.slug') }}</TableHead>
            <TableHead>{{ t('admin.taxonomy.posts') }}</TableHead>
            <TableHead>{{ t('admin.categories.table.sort') }}</TableHead>
            <TableHead>{{ t('admin.posts.table.status') }}</TableHead>
            <TableHead class="pr-4 text-right">{{ t('admin.common.actions') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-if="loading"><TableCell colspan="8"><TableSkeleton :columns="8" :rows="5" /></TableCell></TableRow>
          <TableRow v-else-if="!rows.length"><TableCell colspan="8" class="py-10 text-center text-muted-foreground">{{ t('admin.postTags.empty') }}</TableCell></TableRow>
          <TableRow v-for="tag in (loading ? [] : rows)" :key="tag.id">
            <TableCell v-for="lang in postLocales" :key="lang" class="max-w-52 break-words py-4 pl-4">{{ tag.name[lang] }}</TableCell>
            <TableCell class="max-w-48 break-all font-mono text-xs text-muted-foreground">
              {{ tag.slug }}
              <p v-if="tag.aliases?.length" class="mt-1">{{ t('admin.postTags.aliases') }} · {{ tag.aliases.join(', ') }}</p>
            </TableCell>
            <TableCell>
              <RouterLink v-if="auth.hasPermission('GET:/admin/posts')" :to="{ path: '/posts/blog', query: { tags: tag.slug } }"
                class="inline-flex items-center gap-1 rounded-md border px-2 py-1 text-primary hover:bg-muted">
                {{ tag.post_count }} <ChevronRight class="size-3" />
              </RouterLink>
              <span v-else>{{ tag.post_count }}</span>
            </TableCell>
            <TableCell class="text-muted-foreground">{{ tag.sort_order }}</TableCell>
            <TableCell>
              <Switch :model-value="tag.is_active" :aria-label="getLocalizedText(tag.name)" :disabled="busy || !auth.hasPermission('PATCH:/admin/post-tags/:id/status')"
                @update:model-value="value => mutate(() => adminAPI.patchPostTagStatus(tag.id, value))" />
            </TableCell>
            <TableCell>
              <div class="flex justify-end gap-1 pr-2">
                <Button v-if="auth.hasPermission('PUT:/admin/post-tags/:id')" size="icon-sm" variant="outline" :disabled="busy"
                  :title="t('admin.common.edit')" :aria-label="t('admin.common.edit')" @click="openEditor(tag)"><Pencil /></Button>
                <Button v-if="auth.hasPermission('POST:/admin/post-tags/:id/merge')" size="icon-sm" variant="outline" :disabled="busy || !tags.some(item => item.id !== tag.id && item.is_active)"
                  :title="t('admin.postTags.merge')" :aria-label="t('admin.postTags.merge')" @click="openMerge(tag)"><GitMerge /></Button>
                <span v-if="auth.hasPermission('DELETE:/admin/post-tags/:id')" :title="t(tag.post_count ? 'admin.postTags.inUse' : 'admin.common.delete')">
                  <Button size="icon-sm" variant="outline" class="text-destructive" :disabled="busy || !!tag.post_count"
                    :aria-label="t('admin.common.delete')" @click="remove(tag)"><Trash2 /></Button>
                </span>
              </div>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
      <ListPagination v-if="!failed" :page="page" :page-size="size" :total="filtered.length" :total-page="pages" :page-size-options="[10, 20, 50, 100]"
        @change-page="page = $event" @change-page-size="size = $event; page = 1" />
    </div>

    <Dialog :open="editing" @update:open="value => { if (!busy) editing = value }">
      <DialogScrollContent class="w-[calc(100vw-1rem)]" @interact-outside.prevent>
        <DialogHeader>
          <DialogTitle>{{ t(selected ? 'admin.postTags.edit' : 'admin.postTags.create') }}</DialogTitle>
          <DialogDescription>{{ t('admin.postTags.slugHint') }}</DialogDescription>
        </DialogHeader>
        <form class="space-y-4" @submit.prevent="save">
          <label class="block space-y-1.5 text-sm">
            <span>{{ t('admin.postTags.slug') }}</span>
            <Input v-model="form.slug" :readonly="!!selected" maxlength="80" required />
          </label>
          <label v-for="lang in postLocales" :key="lang" class="block space-y-1.5 text-sm">
            <span>{{ t('admin.common.lang.' + postLocaleKeys[lang]) }}</span>
            <Input v-model="form.name[lang]" maxlength="80" required />
          </label>
          <div class="flex items-center gap-5 text-sm">
            <label class="flex items-center gap-3">
              <span>{{ t('admin.categories.table.sort') }}</span><Input v-model="form.sort_order" type="number" class="w-24" step="1" />
            </label>
            <label class="flex items-center gap-2"><Switch v-model="form.is_active" />{{ t('admin.common.enabled') }}</label>
          </div>
          <p v-if="invalid" role="alert" class="text-sm text-destructive">{{ t('admin.postTags.invalid') }}</p>
          <div class="flex justify-end gap-2 border-t pt-4">
            <Button type="button" variant="outline" :disabled="busy" @click="editing = false">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" :disabled="busy">{{ t('admin.common.save') }}</Button>
          </div>
        </form>
      </DialogScrollContent>
    </Dialog>

    <Dialog :open="merging" @update:open="value => { if (!busy) merging = value }">
      <DialogScrollContent class="w-[calc(100vw-1rem)]" @interact-outside.prevent>
        <DialogHeader>
          <DialogTitle>{{ t('admin.postTags.merge') }}</DialogTitle>
          <DialogDescription>{{ t('admin.postTags.mergeHint', { name: getLocalizedText(selected?.name) }) }}</DialogDescription>
        </DialogHeader>
        <Select v-model="targetId" :disabled="busy">
          <SelectTrigger class="w-full"><SelectValue :placeholder="t('admin.postTags.chooseTarget')" /></SelectTrigger>
          <SelectContent>
            <SelectItem v-for="item in targets" :key="item.id" :value="String(item.id)">{{ getLocalizedText(item.name) }} · {{ item.slug }}</SelectItem>
          </SelectContent>
        </Select>
        <p v-if="preview" role="status" class="rounded-lg border bg-muted/40 p-4 text-sm">
          {{ t('admin.postTags.impact', { source: preview.source_count, target: preview.target_count, overlap: preview.overlap_count, total: preview.merged_count }) }}
        </p>
        <div class="flex flex-wrap justify-end gap-2">
          <Button variant="outline" :disabled="busy" @click="merging = false">{{ t('admin.common.cancel') }}</Button>
          <Button :disabled="busy || !target" :variant="preview ? 'destructive' : 'default'" class="h-auto max-w-full whitespace-normal break-words py-2" @click="merge">
            {{ preview ? t('admin.postTags.confirmMerge', { name: getLocalizedText(target?.name) }) : t('admin.taxonomy.preview') }}
          </Button>
        </div>
      </DialogScrollContent>
    </Dialog>
  </div>
</template>
