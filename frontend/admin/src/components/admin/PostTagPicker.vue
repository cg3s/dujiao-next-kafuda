<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Search, X } from 'lucide-vue-next'
import type { AdminPostTag } from '@/api/types'
import { Input } from '@/components/ui/input'
import { getLocalizedText } from '@/utils/format'
import { filterPostTags, maxPostTags } from '@/utils/postTaxonomy'

const props = defineProps<{
  tags: AdminPostTag[]
  mode?: 'filter' | 'assign' | 'remove'
  limit?: number
}>()
const ids = defineModel<number[]>({ required: true })
const { t } = useI18n()
const search = ref('')
const available = computed(() => filterPostTags(props.tags, search.value))
const byId = computed(() => new Map(props.tags.map(tag => [tag.id, tag])))
const full = computed(() => ids.value.length >= (props.limit ?? maxPostTags))

function toggle(id: number) {
  if (ids.value.includes(id)) ids.value = ids.value.filter(value => value !== id)
  else if (!full.value) ids.value = [...ids.value, id]
}
</script>

<template>
  <div class="space-y-2.5">
    <div class="relative">
      <Search class="pointer-events-none absolute left-3 top-2.5 size-4 text-muted-foreground" />
      <Input v-model="search" type="search" class="pl-9" :placeholder="t('admin.postTags.search')"
        :aria-label="t('admin.postTags.search')" @keydown.enter.prevent />
    </div>
    <div v-if="ids.length" class="flex flex-wrap gap-1.5">
      <button v-for="id in ids" :key="id" type="button" @click="toggle(id)"
        class="inline-flex max-w-full items-center gap-1 rounded-full bg-primary/10 px-2 py-1 text-xs text-primary hover:bg-primary/20">
        <span class="truncate"># {{ getLocalizedText(byId.get(id)?.name) || id }}</span><X class="size-3 shrink-0" />
      </button>
    </div>
    <p v-if="full" class="text-xs text-muted-foreground">{{ t('admin.postTags.limit', { count: limit ?? maxPostTags }) }}</p>
    <div class="grid max-h-48 grid-cols-1 gap-1.5 overflow-y-auto rounded-md border p-2 sm:grid-cols-2">
      <button v-for="tag in available" :key="tag.id" type="button" class="flex min-w-0 items-center gap-2 rounded-md px-2.5 py-2 text-left text-sm hover:bg-muted disabled:opacity-50"
        :class="ids.includes(tag.id) && 'bg-primary/10 text-primary'"
        :aria-pressed="ids.includes(tag.id)" :title="tag.slug"
        :disabled="!ids.includes(tag.id) && (full || (!tag.is_active && mode !== 'filter' && mode !== 'remove'))"
        @click="toggle(tag.id)">
        <Check v-if="ids.includes(tag.id)" class="size-4 shrink-0" />
        <span v-else class="w-4 text-muted-foreground">#</span>
        <span class="min-w-0 flex-1 break-words">{{ getLocalizedText(tag.name) }}</span>
        <span v-if="!tag.is_active" class="text-xs text-muted-foreground">{{ t('admin.common.disabled') }}</span>
        <span class="text-xs tabular-nums text-muted-foreground">{{ tag.post_count }}</span>
      </button>
      <p v-if="!available.length" class="col-span-full py-4 text-center text-sm text-muted-foreground">{{ t('admin.postTags.empty') }}</p>
    </div>
  </div>
</template>
