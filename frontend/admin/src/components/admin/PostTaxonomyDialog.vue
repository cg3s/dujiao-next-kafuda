<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AdminPostCard, AdminPostTag } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogDescription, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import PostTagPicker from './PostTagPicker.vue'
import { getLocalizedText } from '@/utils/format'
import { notifySuccess } from '@/utils/notify'
import { taxonomyUpdate, type TagAction } from '@/utils/postTaxonomy'
import type { PostCategoryOption } from '@/utils/postCategory'

const props = defineProps<{
  rows: AdminPostCard[]
  categories: PostCategoryOption[]
  tags: AdminPostTag[]
  single: boolean
}>()
const emit = defineEmits<{ close: []; refresh: [] }>()
const { t } = useI18n()
const first = props.rows[0]!
const category = ref('keep')
const action = ref<TagAction>(props.single ? 'set' : 'add')
const chosen = ref<number[]>(props.single ? [...(first.tag_ids || [])] : [])
const preview = ref(false)
const saving = ref(false)
const conflict = ref(false)
const payload = computed(() => taxonomyUpdate(props.rows, category.value, action.value, chosen.value))
const unchanged = computed(() => category.value === 'keep' && !payload.value.add_tag_ids.length && !payload.value.remove_tag_ids.length)
const label = (id?: number | null) => getLocalizedText(props.categories.find(item => item.category.id === id)?.category.name)
  || t('admin.posts.form.noCategory')
const tagNames = (ids: number[]) => ids.map(id => getLocalizedText(props.tags.find(tag => tag.id === id)?.name) || id).join(', ')
const currentCategory = computed(() => props.single ? label(first.category_id) : t('admin.taxonomy.keep'))

async function submit() {
  if (saving.value || unchanged.value || conflict.value) return
  if (!preview.value) {
    preview.value = true
    return
  }
  saving.value = true
  try {
    await adminAPI.updatePostTaxonomy(payload.value)
    notifySuccess(t('admin.common.operationSuccess'))
    emit('refresh')
  } catch (error) {
    conflict.value = (error as { statusCode?: number }).statusCode === 409
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Dialog :open="true" @update:open="value => { if (!value && !saving) emit('close') }">
    <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-xl" @interact-outside.prevent>
      <DialogHeader>
        <DialogTitle>{{ t(single ? 'admin.taxonomy.adjust' : 'admin.taxonomy.batch') }}</DialogTitle>
        <DialogDescription class="break-words">
          {{ single ? getLocalizedText(first.title) : t('admin.taxonomy.selected', { count: rows.length }) }}
          · {{ t('admin.taxonomy.preserve') }}
        </DialogDescription>
      </DialogHeader>
      <template v-if="!preview">
        <div class="space-y-2">
          <p class="text-sm font-medium">{{ t('admin.posts.form.category') }}</p>
          <Select v-model="category">
            <SelectTrigger class="w-full" :aria-label="t('admin.posts.form.category')"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="keep">{{ currentCategory }}</SelectItem>
              <SelectItem v-if="!single || first.category_id" value="none">{{ t('admin.posts.form.noCategory') }}</SelectItem>
              <SelectItem v-for="item in categories.filter(c => !single || c.category.id !== first.category_id)"
                :key="item.category.id" :value="String(item.category.id)" :disabled="!item.selectable" :class="{ 'pl-6': item.depth > 0 }">
                {{ getLocalizedText(item.category.name) }}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div class="flex items-center justify-between">
          <p class="text-sm font-medium">{{ t('admin.taxonomy.tags') }}</p>
          <Select v-if="!single" v-model="action" @update:model-value="chosen = []">
            <SelectTrigger class="w-auto gap-2" :aria-label="t('admin.taxonomy.tags')"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="add">{{ t('admin.taxonomy.add') }}</SelectItem>
              <SelectItem value="remove">{{ t('admin.taxonomy.remove') }}</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <PostTagPicker v-model="chosen" :tags="tags" :mode="action === 'remove' ? 'remove' : 'assign'" />
      </template>
      <div v-else class="space-y-3 break-words rounded-lg border bg-muted/30 p-4 text-sm">
        <p class="font-medium">{{ t('admin.taxonomy.review', { count: rows.length }) }}</p>
        <p>{{ t('admin.posts.form.category') }} · {{ category === 'keep' ? currentCategory : label(payload.category_id) }}</p>
        <p v-if="payload.add_tag_ids.length">{{ t('admin.taxonomy.add') }} · {{ tagNames(payload.add_tag_ids) }}</p>
        <p v-if="payload.remove_tag_ids.length">{{ t('admin.taxonomy.remove') }} · {{ tagNames(payload.remove_tag_ids) }}</p>
        <p v-if="conflict" role="alert" class="text-destructive">{{ t('admin.taxonomy.conflict') }}</p>
      </div>
      <div class="flex justify-end gap-2">
        <Button variant="outline" :disabled="saving" @click="preview && !conflict ? preview = false : emit('close')">
          {{ preview && !conflict ? t('admin.common.edit') : t('admin.common.cancel') }}
        </Button>
        <Button v-if="conflict" @click="emit('refresh')">{{ t('admin.common.refresh') }}</Button>
        <Button v-else :disabled="saving || unchanged" @click="submit">
          {{ preview ? t('admin.common.confirm') : t('admin.taxonomy.preview') }}
        </Button>
      </div>
    </DialogScrollContent>
  </Dialog>
</template>
