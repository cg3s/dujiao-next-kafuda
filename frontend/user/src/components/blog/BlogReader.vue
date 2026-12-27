<template>
  <div class="blog-page" :data-blog-ready="ready ? articlePath : undefined">
    <div class="reader">
      <a class="backlink" :href="backHref" @click="back">
        <ArrowLeft :size="17" aria-hidden="true" />{{ t('blog.back') }}
      </a>
      <div class="read-grid" :class="{ solo: !headings.length && !related.length }">
        <article>
          <header>
            <BlogMeta :post="post" />
            <h1 :lang="language">{{ blogText(post.title, language) }}</h1>
            <div v-if="post.tags?.length" class="flex flex-wrap gap-2">
              <RouterLink
                v-for="tag in post.tags" :key="tag.id" :to="{ name: 'blog', query: { tags: tag.slug } }"
                class="blog-pill"
              ># {{ blogText(tag.name, locale) }}</RouterLink>
            </div>
          </header>
          <div class="body">
            <img
              v-if="post.thumbnail" class="mt-6 max-h-96 w-full rounded-xl object-cover"
              :src="getImageUrl(post.thumbnail)" :alt="blogText(post.title, language)"
            />
            <div ref="prose" class="prose theme-prose max-w-none dark:prose-invert" :lang="language" v-html="html" />
            <section v-if="post.related_products?.length" class="mt-10 border-t pt-8">
              <h2>{{ t('blog.relatedProducts') }}</h2>
              <div class="mt-4 grid grid-cols-1 gap-2 sm:grid-cols-2">
                <RouterLink
                  v-for="product in post.related_products" :key="product.id"
                  :to="{ name: 'product-detail', params: { slug: product.slug } }"
                  class="flex items-center gap-3 rounded-xl bg-secondary/60 p-3 transition-colors hover:bg-secondary"
                >
                  <img v-if="product.image" :src="getImageUrl(product.image)" loading="lazy" alt="" class="size-14 shrink-0 rounded-lg object-cover" />
                  <div class="min-w-0 flex-1">
                    <div class="truncate text-[15px] font-semibold">{{ getLocalizedText(product.title) }}</div>
                    <div class="mt-0.5 text-sm font-bold tabular-nums">{{ formatPrice(product.price_amount) }}</div>
                  </div>
                  <ChevronRight :size="16" aria-hidden="true" />
                </RouterLink>
              </div>
            </section>
            <footer class="mt-10 border-t pt-6">
              <a class="backlink" :href="backHref" @click="back">
                <ArrowLeft :size="17" aria-hidden="true" />{{ t('blog.back') }}
              </a>
            </footer>
          </div>
        </article>
        <aside v-if="headings.length || related.length">
          <div class="blog-sidebar">
            <details v-if="headings.length" :open="desktop" class="contents-panel">
              <summary>{{ t('blog.contents') }}</summary>
              <nav :aria-label="t('blog.contents')">
                <RouterLink
                  v-for="heading in headings" :key="heading.id" replace
                  :to="{ path: route.path, query: route.query, hash: '#' + heading.id }"
                  :class="{ nested: heading.nested }" :aria-current="route.hash === '#' + heading.id ? 'location' : undefined"
                >{{ heading.text }}</RouterLink>
              </nav>
            </details>
            <section v-if="related.length" class="related">
              <h3>{{ t('blog.related') }}</h3>
              <RouterLink
                v-for="other in related" :key="other.id" :replace="!!listPath"
                :to="{ name: 'blog-detail', params: { slug: other.slug } }"
              >{{ blogText(other.title, blogLocale(other, locale)) }}</RouterLink>
            </section>
          </div>
        </aside>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, inject, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter, useRoute } from 'vue-router'
import { useMediaQuery } from '@vueuse/core'
import { ArrowLeft, ChevronRight } from 'lucide-vue-next'
import { useLocalized } from '../../composables/useProduct'
import { ACTIVE_BLOG_PATH, blogLocale, blogText, type BlogPost } from '../../utils/blog'
import { processHtmlForDisplay } from '../../utils/content'
import { getImageUrl } from '../../utils/image'
import BlogMeta from './BlogMeta.vue'
import './blog.css'

const props = defineProps<{ post: BlogPost }>()
const { t, locale } = useI18n()
const { getLocalizedText, formatPrice } = useLocalized()
const route = useRoute()
const articlePath = route.path
const activeBlogPath = inject(ACTIVE_BLOG_PATH, null)
if (activeBlogPath) {
  activeBlogPath.value = articlePath
  onBeforeUnmount(() => {
    if (activeBlogPath.value === articlePath) activeBlogPath.value = ''
  })
}
const router = useRouter()
const desktop = useMediaQuery('(min-width: 821px)')
const language = computed(() => blogLocale(props.post, locale.value))
const html = computed(() => processHtmlForDisplay(blogText(props.post.content, language.value)))
const related = computed(() => (props.post.related_posts || []).slice(0, 3))
const prose = ref<HTMLElement>()
const headings = ref<{ id: string; text: string; nested: boolean }[]>([])
const ready = ref(false)

const previous = router.options.history.state.back
const listPath = typeof previous === 'string' && /^\/blog(?:[?#]|$)/.test(previous) ? previous : ''
const backHref = router.resolve(listPath || '/blog').href
function back(event: MouseEvent) {
  if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  if (listPath) router.back()
  else void router.push({ name: 'blog' })
}

// 只操作已清洗、已渲染的节点。保留作者设置的锚点，自动生成的 ID 避开全文已有 ID。
watch([prose, html], () => {
  const node = prose.value
  if (!node) return
  const ids = new Set(Array.from(node.querySelectorAll('[id]'), el => el.id))
  const seen = new Set<string>()
  const sections = Array.from(node.querySelectorAll('h2,h3'))
  const nested = sections.some(el => el.tagName === 'H2')
  headings.value = sections.flatMap((section, index) => {
    const text = section.textContent?.trim()
    if (!text) return []
    if (!section.id || seen.has(section.id)) {
      let id = 'blog-section-' + (index + 1)
      while (ids.has(id)) id += '-'
      ids.add(id)
      section.id = id
    }
    seen.add(section.id)
    return [{ id: section.id, text, nested: nested && section.tagName === 'H3' }]
  })
  ready.value = true
}, { flush: 'post' })
</script>

<style scoped>
.reader { max-width: 1084px; margin: auto; width: 92%; padding: 32px 0 80px; }
.backlink { display: inline-flex; align-items: center; gap: 7px; color: var(--blog-accent); font-weight: 600; }
.backlink:hover { text-decoration: underline; }
.read-grid { display: grid; grid-template-columns: minmax(0, 740px) minmax(190px, 1fr); gap: 65px; margin-top: 32px; }
.solo { grid-template-columns: minmax(0, 740px); justify-content: center; }
article, aside, .body { min-width: 0; }
h1 { font-size: 32px; line-height: 1.5; margin: 14px 0; overflow-wrap: anywhere; }
.prose {
  font-size: 16.5px;
  line-height: 2;
  color: color-mix(in srgb, var(--blog-ink) 62%, var(--blog-sub));
  overflow-wrap: anywhere;
  margin-top: 24px;
}
.prose :deep(p) { margin: 18px 0; }
.prose :deep(h2) { margin-top: 32px; font-size: 1.38em; }
.prose :deep(h3) { font-size: 1.15em; }
.prose :deep([id]) { scroll-margin-top: var(--blog-offset); }
.prose :deep(a) { color: var(--blog-accent); text-underline-offset: 3px; }
.prose :deep(img) { max-width: 100%; height: auto; }
.prose :deep(table), .prose :deep(pre) { display: block; max-width: 100%; overflow-x: auto; overscroll-behavior-x: contain; }
.prose :deep(pre), .prose :deep(pre code) { white-space: pre; overflow-wrap: normal; word-break: normal; }
.prose :deep(th), .prose :deep(td) { min-width: 95px; padding: 10px 12px; word-break: normal; }
.blog-sidebar { border-left: 1px solid var(--blog-edge); padding-left: 24px; padding-right: 6px; }
.blog-sidebar a { display: block; margin-top: 13px; color: var(--blog-sub); line-height: 1.7; overflow-wrap: anywhere; }
.blog-sidebar a:is(:hover, [aria-current]) { color: var(--blog-accent); }
.nested { margin-left: 16px; font-size: 13px; }
summary { cursor: pointer; font-size: 17px; font-weight: 700; }
.contents-panel + .related { margin-top: 30px; }
@media (min-width: 821px) {
  .contents-panel[open]:has(+ .related) nav { max-height: 45dvh; overflow: auto; scrollbar-width: thin; }
}
@media (max-width: 1050px) {
  .read-grid { gap: 28px; }
}
@media (max-width: 820px) {
  .reader { padding: 20px 0 45px; }
  .read-grid { display: flex; flex-direction: column; gap: 0; margin-top: 20px; }
  article, aside, .blog-sidebar { display: contents; }
  header { order: 1; }
  .contents-panel { order: 2; padding: 12px 16px; background: var(--blog-soft); border-radius: 10px; margin-top: 18px; }
  .body { order: 3; }
  .related { order: 4; margin-top: 30px; }
  h1 { font-size: 26px; }
}
@media (max-width: 600px) {
  h1 { font-size: 23px; }
  .prose { font-size: 15.5px; }
}
</style>
