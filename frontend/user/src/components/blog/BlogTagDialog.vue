<template>
  <dialog ref="dialog" aria-labelledby="blog-tags-title" @click.self="close" @cancel.prevent="close">
    <header class="flex items-center justify-between">
      <h2 id="blog-tags-title">{{ t('blog.allTags') }}</h2>
      <button class="close" :aria-label="t('common.close')" @click="close"><X :size="18" /></button>
    </header>
    <section>
      <label class="blog-find">
        <Search :size="17" aria-hidden="true" />
        <input v-model="query" autofocus type="search" :placeholder="t('blog.tagQuery')" :aria-label="t('blog.tagQuery')" />
      </label>
      <p class="mt-4 text-[13px] text-[var(--blog-muted)]">{{ t('blog.tagHint') }}</p>
      <div v-if="selected.length" class="mt-3 flex max-h-24 flex-wrap gap-2 overflow-auto">
        <button
          v-for="slug in selected" :key="slug" class="blog-pill" aria-pressed="true"
          @click="select(slug)"
        ># {{ blogText(tagMap.get(slug)?.name, locale) || slug }} <X :size="12" /></button>
      </div>
      <div class="choices" :aria-busy="pending">
        <button
          v-for="tag in choices" :key="tag.id" class="choice"
          :aria-pressed="selected.includes(tag.slug)"
          :disabled="!selected.includes(tag.slug) && selected.length >= 100"
          @click="select(tag.slug)"
        >
          <Check v-if="selected.includes(tag.slug)" :size="15" aria-hidden="true" />
          <span v-else aria-hidden="true">#</span>
          {{ blogText(tag.name, locale) }}
          <span class="ml-auto text-xs tabular-nums text-[var(--blog-muted)]">{{ pending || failed ? '…' : tag.count }}</span>
        </button>
        <p v-if="!choices.length" class="col-span-full">{{ t('blog.noTags') }}</p>
      </div>
    </section>
    <footer class="flex items-center justify-between">
      <button class="text-[var(--blog-accent)]" @click="selected = []; query = ''">{{ t('blog.clearTags') }}</button>
      <button class="blog-action" @click="apply">
        {{ pending || failed ? t('common.confirm') : t('blog.showResults', count) }}
      </button>
    </footer>
  </dialog>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Search, X } from 'lucide-vue-next'
import { useScrollLock } from '@vueuse/core'
import { postAPI } from '../../api'
import { blogParams, blogText, matchingTags, toggleTag, type BlogFilters, type BlogTag } from '../../utils/blog'

const props = defineProps<{ filters: BlogFilters; tags: BlogTag[]; activeTags: string[]; total: number }>()
const emit = defineEmits<{ close: []; apply: [tags: string[]] }>()
const { t, locale } = useI18n()
const dialog = ref<HTMLDialogElement>()
const query = ref('')
const selected = ref([...props.activeTags])
const tags = shallowRef(props.tags)
const count = ref(props.total)
const pending = ref(false)
const failed = ref(false)
const tagMap = computed(() => new Map(tags.value.map(tag => [tag.slug, tag])))
const choices = computed(() => matchingTags(tags.value, query.value))
const locked = useScrollLock(document.body)

onMounted(() => {
  dialog.value?.showModal()
  locked.value = true
})

function close() {
  locked.value = false
  dialog.value?.close()
  emit('close')
}

function apply() {
  emit('apply', selected.value)
  close()
}

function select(slug: string) {
  selected.value = toggleTag(selected.value, slug)
}

// 弹层内的选择只刷新预览篇数，确认后才改动列表条件。
watch(selected, (values, _, onCleanup) => {
  pending.value = true
  failed.value = false
  let active = true
  const timer = window.setTimeout(async () => {
    try {
      const params = blogParams({ ...props.filters, tags: values, page: 1 })
      const { data } = await postAPI.list({ ...params, page_size: 1 })
      if (!active) return
      tags.value = data.facets.tags
      count.value = data.pagination.total
    } catch {
      if (active) failed.value = true
    } finally {
      if (active) pending.value = false
    }
  }, 180)
  onCleanup(() => { active = false; window.clearTimeout(timer) })
})
</script>

<style scoped>
dialog {
  width: min(590px, 94vw);
  max-height: 90dvh;
  overflow: auto;
  margin: auto;
  border: 1px solid var(--blog-edge);
  border-radius: 18px;
  color: var(--blog-ink);
  background: var(--blog-surface);
  box-shadow: 0 18px 85px #15352a32;
  overscroll-behavior: contain;
}
dialog::backdrop { background: #0d1c2861; backdrop-filter: blur(3px); }
header, section, footer { padding: 22px 25px; }
section, footer { border-top: 1px solid var(--blog-edge); }
h2 { font-size: 19px; font-weight: 700; }
.close { height: 32px; width: 32px; border-radius: 7px; }
.choices {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 7px;
  max-height: 44dvh;
  margin-top: 16px;
  padding: 4px 3px;
  overflow: auto;
}
.choice {
  border: 1px solid var(--blog-edge);
  border-radius: 8px;
  gap: 8px;
  padding: 10px 12px;
  justify-content: flex-start;
  min-height: 40px;
  text-align: left;
  overflow-wrap: anywhere;
}
.choice:hover, .close:hover { background: var(--blog-soft); }
.choice[aria-pressed="true"] { background: var(--blog-mint); border-color: #83c3ad; color: var(--blog-accent); }
footer { position: sticky; bottom: 0; background: var(--blog-surface); font-weight: 550; font-size: 13px; }
@media (max-width: 600px) {
  header, section, footer { padding: 15px; }
  .choices { gap: 5px; }
  .choice { padding: 8px; font-size: 12px; }
}
@media (max-width: 349px) {
  .choices { grid-template-columns: 1fr; }
}
</style>
