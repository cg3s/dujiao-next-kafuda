<template>
  <div class="blog-page" :data-blog-ready="!loading && route.name === 'blog' ? route.fullPath : undefined">
    <section class="hero">
      <div class="frame banner">
        <div class="copy">
          <div class="line">
            <h1>{{ t('nav.blog') }}</h1>
            <p>{{ t('blog.subtitle') }}</p>
          </div>
          <div class="blog-find main-search" role="search">
            <Search :size="21" aria-hidden="true" />
            <input
              ref="searchBox" v-model="input" type="text" maxlength="120" autocomplete="off"
              :placeholder="t('blog.searchPlaceholder')" :aria-label="t('blog.searchPlaceholder')"
              aria-keyshortcuts="/" @compositionstart="search.cancel()" @keydown.enter="submitSearch"
            />
            <button v-if="keyword" :aria-label="t('blog.searchClear')" @click="clearSearch"><X :size="17" /></button>
            <kbd aria-hidden="true">/</kbd>
          </div>
          <div v-if="facets.tags.length" class="hot">
            <span v-if="popular.length" class="label">{{ t('blog.popular') }}</span>
            <button
              v-for="(tag, i) in popular" :key="tag.id" :class="{ optional: i > 3 }"
              :aria-pressed="activeTags.includes(tag.slug)" @click="selectTag(tag.slug)"
            ><span class="hash">#</span>{{ blogText(tag.name, locale) }}</button>
            <button class="more" @click="openPicker">{{ t('blog.allTags') }}<ChevronRight :size="14" /></button>
          </div>
        </div>
        <img class="art" :src="art" alt="" width="440" height="218" />
      </div>
    </section>

    <div ref="feed" class="frame columns">
      <aside>
        <div class="blog-sidebar">
          <h2 class="side-title">{{ t('blog.categories') }}</h2>
          <nav ref="rail" class="categories" :aria-label="t('blog.categories')">
            <button class="category" :aria-pressed="!filters.category" @click="navigate({ category: '' })">
              <Grid2x2 :size="18" aria-hidden="true" />{{ t('blog.all') }} <b>{{ facets.total }}</b>
            </button>
            <button
              v-for="topic in topics" :key="topic.id" class="category" :class="{ child: topic.parent_id }"
              :aria-pressed="filters.category === topic.slug" @click="navigate({ category: topic.slug })"
            >
              <component :is="icons[topic.slug] || BookOpen" :size="18" aria-hidden="true" />
              {{ blogText(topic.name, locale) || topic.slug }} <b>{{ topic.count }}</b>
            </button>
          </nav>
          <div v-if="facets.tags.length" class="aside-extra">
            <button class="gap-2 font-medium" @click="openPicker">
              <Tag :size="17" aria-hidden="true" />{{ t('blog.browseTags') }}<ChevronRight :size="14" />
            </button>
            <div class="mt-3 flex flex-wrap gap-2">
              <button
                v-for="tag in suggested" :key="tag.id" class="blog-pill"
                :aria-pressed="activeTags.includes(tag.slug)" @click="selectTag(tag.slug)"
              ># {{ blogText(tag.name, locale) }}</button>
            </div>
          </div>
        </div>
      </aside>
      <section class="min-w-0" :aria-busy="loading">
        <header class="section-title">
          <div class="name">
            <h2>{{ filters.q || activeTags.length ? t('blog.results') : categoryLabel }}</h2>
            <span class="count" aria-live="polite">{{ loading ? t('common.loading') : failed ? '' : t('blog.count', total) }}</span>
          </div>
          <div class="flex shrink-0 items-center gap-1 sm:gap-2.5">
            <label class="sort">
              <ArrowDownWideNarrow :size="16" aria-hidden="true" />
              <select v-model="order" :aria-label="t('blog.sort')">
                <option value="newest">{{ t('blog.newest') }}</option>
                <option value="oldest">{{ t('blog.oldest') }}</option>
              </select>
            </label>
            <div class="layout-switch">
              <button
                v-for="mode in modes" :key="mode.label" :title="t(mode.label)" :aria-label="t(mode.label)"
                :aria-pressed="filters.compact === mode.compact"
                @click="navigate({ compact: mode.compact, page: filters.page }, true)"
              ><component :is="mode.icon" :size="18" aria-hidden="true" /></button>
            </div>
          </div>
        </header>
        <div v-if="hasFilters" class="filters">
          <button v-if="filters.category" class="blog-pill" @click="navigate({ category: '' })">
            {{ categoryLabel }} <X :size="13" />
          </button>
          <button v-for="slug in activeTags" :key="slug" class="blog-pill" @click="selectTag(slug)">
            # {{ blogText(tagMap.get(slug)?.name, locale) || slug }} <X :size="13" />
          </button>
          <button v-if="filters.q" class="blog-pill" @click="navigate({ q: '' })">
            “{{ filters.q }}” <X :size="13" />
          </button>
          <button class="text-[13px] font-medium" @click="reset">{{ t('blog.clear') }}</button>
        </div>

        <div v-if="loading" class="space-y-5 py-6" aria-hidden="true">
          <div v-for="i in 5" :key="i" class="theme-skeleton rounded-xl" :class="filters.compact ? 'h-16' : 'h-36'" />
        </div>
        <div v-else-if="failed" class="empty" role="alert">
          <CircleAlert :size="31" aria-hidden="true" />
          <h3>{{ t('blog.loadError') }}</h3>
          <button class="blog-action" @click="load">{{ t('errorBoundary.retry') }}</button>
        </div>
        <div v-else-if="!posts.length" class="empty">
          <Search :size="31" aria-hidden="true" />
          <h3>{{ hasFilters ? t('blog.noResults') : t('blog.empty') }}</h3>
          <template v-if="hasFilters">
            <p>{{ invalid ? t('blog.invalid') : t('blog.suggestion') }}</p>
            <button class="blog-action" @click="reset">{{ t('blog.showAll') }}</button>
          </template>
        </div>

        <template v-else>
          <article v-for="post in posts" :key="post.id" class="entry" :class="{ compact: filters.compact }">
            <div class="min-w-0 flex-1">
              <BlogMeta :post="post" :query="route.query" />
              <RouterLink class="block" :to="{ name: 'blog-detail', params: { slug: post.slug } }">
                <h3 class="title">{{ blogText(post.title, blogLocale(post, locale)) }}</h3>
                <p v-if="!filters.compact && post.summary" class="summary">{{ blogText(post.summary, blogLocale(post, locale)) }}</p>
              </RouterLink>
              <div v-if="!filters.compact && post.tags?.length" class="mt-3 flex flex-wrap gap-1.5">
                <button
                  v-for="tag in post.tags.slice(0, 3)" :key="tag.id" class="blog-pill"
                  :aria-pressed="activeTags.includes(tag.slug)" @click="selectTag(tag.slug)"
                ># {{ blogText(tag.name, locale) }}</button>
              </div>
            </div>
            <RouterLink
              :to="{ name: 'blog-detail', params: { slug: post.slug } }"
              :aria-label="t('blog.readMore')" tabindex="-1" class="shrink-0"
            >
              <img v-if="!filters.compact && post.thumbnail" class="thumbnail" :src="getImageUrl(post.thumbnail)" alt="" loading="lazy" />
              <span v-else class="forward"><ArrowRight :size="17" aria-hidden="true" /></span>
            </RouterLink>
          </article>
          <nav v-if="totalPages > 1" class="pages" :aria-label="t('pagination.label')">
            <button :disabled="filters.page === 1" :aria-label="t('pagination.previous')" @click="changePage(filters.page - 1)">
              <ChevronLeft :size="16" aria-hidden="true" />
            </button>
            <template v-for="(page, i) in pages" :key="page">
              <span v-if="i && page > (pages[i-1] || 0) + 1">…</span>
              <button :aria-current="page === filters.page ? 'page' : undefined" @click="changePage(page)">{{ page }}</button>
            </template>
            <button :disabled="filters.page === totalPages" :aria-label="t('pagination.next')" @click="changePage(filters.page + 1)">
              <ChevronRight :size="16" aria-hidden="true" />
            </button>
          </nav>
        </template>
      </section>
    </div>
    <BlogTagDialog
      v-if="picker && !loading && !failed" :filters="filters" :tags="facets.tags" :active-tags="activeTags" :total="total"
      @apply="tags => navigate({ tags })" @close="picker = false"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useEventListener } from '@vueuse/core'
import {
  AlignJustify, ArrowDownWideNarrow, ArrowRight, BookOpen, BriefcaseBusiness, ChevronLeft, ChevronRight,
  CircleAlert, CodeXml, CreditCard, Grid2x2, Layers, Lightbulb, List, Search, ShieldCheck, Tag, TrendingUp, X,
} from 'lucide-vue-next'
import BlogMeta from '../components/blog/BlogMeta.vue'
import BlogTagDialog from '../components/blog/BlogTagDialog.vue'
import { useBlogList } from '../composables/useBlogList'
import { blogLocale, blogPages, blogText } from '../utils/blog'
import { getImageUrl } from '../utils/image'
import art from '../assets/blogLibrary.svg'
import '../components/blog/blog.css'

const route = useRoute()
const { t, locale } = useI18n()
const {
  filters, keyword, setKeyword, search, loading, failed, posts, facets, total, totalPages,
  topics, activeTags, hasFilters, invalid, navigate, selectTag, reset, load,
} = useBlogList()
const input = computed({ get: () => keyword.value, set: setKeyword })
const order = computed({ get: () => filters.value.sort, set: sort => { void navigate({ sort }) } })
const searchBox = ref<HTMLInputElement>()
const feed = ref<HTMLElement>()
const rail = ref<HTMLElement>()
const picker = ref(false)
const icons: Record<string, Component> = {
  'subscription-decision': CreditCard, 'model-selection': Layers, 'coding-and-agents': CodeXml,
  'usage-tips': Lightbulb, 'account-security': ShieldCheck, 'corporate-procurement-and-management': BriefcaseBusiness,
  'comparisons-and-industry-trends': TrendingUp,
}
const modes = [
  { compact: false, label: 'blog.summaries', icon: List },
  { compact: true, label: 'blog.compact', icon: AlignJustify },
]
const pages = computed(() => blogPages(filters.value.page, totalPages.value))
const categoryLabel = computed(() => {
  const slug = filters.value.category
  return slug ? blogText(topics.value.find(topic => topic.slug === slug)?.name, locale.value) || slug : t('blog.all')
})
const tagMap = computed(() => new Map(facets.value.tags.map(tag => [tag.slug, tag])))
function shortcuts(slugs: string[]) {
  return slugs.flatMap(slug => tagMap.value.get(slug) || [])
}
const popular = computed(() => shortcuts(['claude', 'chatgpt', 'gemini', 'codex', 'api']))
const suggested = computed(() => shortcuts(['claude-code', 'subscription', 'pricing', 'account', 'benchmark', 'agent']))

function submitSearch(event: KeyboardEvent) {
  if (!event.isComposing) void navigate({}, true)
}

async function openPicker() {
  // 输入后立即打开弹层时，先提交防抖中的关键词，避免沿用旧篇数或被下一次导航关闭。
  if (keyword.value.trim() !== filters.value.q) await navigate({}, true)
  else if (failed.value) await load()
  if (route.name === 'blog' && !failed.value) picker.value = true
}

function clearSearch() {
  keyword.value = ''
  void navigate({ q: '' }, true)
  searchBox.value?.focus()
}

async function changePage(page: number) {
  if (page === filters.value.page) return
  await navigate({ page })
  feed.value?.scrollIntoView({ block: 'start' })
}

watch([() => JSON.stringify(filters.value), failed], () => { picker.value = false })
watch([() => filters.value.category, topics], () => {
  const node = rail.value?.querySelector<HTMLElement>('[aria-pressed="true"]')
  if (node && rail.value && rail.value.scrollWidth > rail.value.clientWidth) {
    rail.value.scrollLeft = Math.max(0, node.offsetLeft - 28)
  }
}, { flush: 'post' })

useEventListener(window, 'keydown', event => {
  if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey || event.isComposing || picker.value) return
  if ((event.target as HTMLElement)?.closest?.('input,select,textarea,[contenteditable]')) return
  event.preventDefault()
  searchBox.value?.focus()
})
</script>

<style scoped src="./blogList.css"></style>
