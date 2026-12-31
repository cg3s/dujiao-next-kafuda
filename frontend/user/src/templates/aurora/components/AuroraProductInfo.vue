<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import DOMPurify from 'dompurify'
import { X } from 'lucide-vue-next'
import { usePageQuery } from '@/composables/usePageQuery'
import { useLocalized } from '@/composables/useProduct'
import { useAppStore } from '@/stores/app'
import SpotlightDetailDrawer, { type SpotlightDetailDrawerPosition } from '../../spotlight/components/SpotlightDetailDrawer.vue'
import SpotlightTutorialCard from '../../spotlight/components/SpotlightTutorialCard.vue'
import { matchSpotlightTutorial, parseSpotlightPanelParam, resolveSpotlightPanel, type SpotlightDetailPanelTab } from '../../spotlight/utils/spotlightShowcase'
import { readAuroraConfig } from '../utils/auroraConfig'

const props = defineProps<{
  product: any
  spec: string
  total: string
  quote: string
  canPurchase: boolean
  requiresLogin: boolean
  formatDate: (value: string) => string
}>()
defineEmits<{ buy: []; login: [] }>()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const app = useAppStore()
const route = useRoute()
const patchQuery = usePageQuery()
const config = computed(() => readAuroraConfig(app.config))
const content = computed(() => {
  const raw = getLocalizedText(props.product.content)
  return raw && DOMPurify.isSupported ? DOMPurify.sanitize(raw) : ''
})
const description = computed(() => getLocalizedText(props.product.description))
const posts = computed<any[]>(() => props.product.related_posts || [])
const tutorial = computed(() => {
  const link = matchSpotlightTutorial(props.product.slug, props.product.category?.slug, config.value.product_tutorial_links)
  return link ? {
    slug: link.tutorial_slug.trim(),
    title: getLocalizedText(link.banner_title) || t('aurora.detail.tutorialCta'),
    duration: String(link.duration || ''),
  } : null
})
const tabs = computed(() => {
  const items: SpotlightDetailPanelTab[] = []
  if (description.value || content.value) items.push('details')
  if (tutorial.value) items.push('tutorial')
  if (posts.value.length) items.push('guides')
  return items
})
const mode = computed(() => props.product.details_display_mode || config.value.details_display_mode)
const drawer = computed<SpotlightDetailDrawerPosition>(() =>
  ['bottom', 'center', 'left'].includes(mode.value) ? mode.value : 'right')
const requested = computed(() => parseSpotlightPanelParam(route.query.panel))
const active = computed(() => resolveSpotlightPanel(requested.value, tabs.value))
const section = ref<HTMLElement>()
function setPanel(panel: SpotlightDetailPanelTab | null) {
  patchQuery({ panel: panel || undefined, ...(route.name === 'home' ? { product: props.product.slug } : {}) })
}
function open() {
  if (mode.value === 'inline' && requested.value) section.value?.scrollIntoView({ block: 'start' })
  else setPanel(mode.value === 'expand' && requested.value ? null : active.value)
}
watch([requested, section], ([tab, el]) => {
  if (tab && el) el.scrollIntoView({ block: 'start' })
}, { flush: 'post' })
defineExpose({
  open,
  drawerOpen: computed(() => !!requested.value && !!active.value && mode.value !== 'inline' && mode.value !== 'expand'),
  available: computed(() => tabs.value.length > 0),
  hasGuides: computed(() => !!tutorial.value || posts.value.length > 0),
})
</script>

<template>
  <template v-if="active">
    <section v-if="mode === 'inline' || (mode === 'expand' && requested)" ref="section" class="au-card mt-5 scroll-mt-24 space-y-5 p-5 sm:p-8">
      <div v-if="mode === 'expand'" class="flex items-start justify-between gap-2">
        <div class="flex flex-wrap gap-2">
          <button v-for="tab in tabs" :key="tab" type="button" :aria-pressed="active === tab"
            class="min-h-10 rounded-full px-3 text-sm font-semibold" :class="tab === active ? 'bg-primary/10 text-primary' : ''"
            @click="setPanel(tab)">{{ t(tab === 'details' ? 'spotlight.drawer.tabDetails' : tab === 'tutorial' ? 'spotlight.drawer.tabTutorial' : 'spotlight.drawer.tabGuides') }}</button>
        </div>
        <button class="grid size-10 shrink-0 place-items-center" :aria-label="t('common.close')" @click="setPanel(null)"><X class="size-4" /></button>
      </div>
      <div v-if="(mode === 'inline' || active === 'details') && (content || description)">
        <h2 v-if="mode === 'inline'" class="mb-4 text-lg font-bold">{{ t('productDetail.details') }}</h2>
        <div v-if="content" class="prose prose-sm max-w-none dark:prose-invert" v-html="content" />
        <p v-else class="whitespace-pre-line text-sm leading-6">{{ description }}</p>
      </div>
      <SpotlightTutorialCard v-if="tutorial && (mode === 'inline' || active === 'tutorial')" :entry="tutorial" />
      <div v-if="posts.length && (mode === 'inline' || active === 'guides')" class="grid gap-3 sm:grid-cols-2">
        <RouterLink v-for="post in posts" :key="post.id" :to="`/blog/${post.slug}`" class="rounded-xl border border-border p-4 hover:border-primary">
          <span class="text-xs text-muted-foreground">{{ formatDate(post.published_at) }}</span>
          <h3 class="mt-1 font-semibold">{{ getLocalizedText(post.title) }}</h3>
          <p class="mt-1 text-xs text-muted-foreground">{{ getLocalizedText(post.summary) }}</p>
        </RouterLink>
      </div>
    </section>
    <SpotlightDetailDrawer v-else-if="mode !== 'expand'" :open="!!requested" :position="drawer" :active-tab="active"
      :product-title="getLocalizedText(product.title)" :spec-label="spec" :price-display="total" :quote-label="quote"
      :sanitized-content="content" :description="description" :has-notes="!!(description || content)"
      :tutorial-link="tutorial" :related-posts="posts" :requires-login="requiresLogin" :can-purchase="canPurchase"
      :get-localized-text="getLocalizedText" :format-date="formatDate"
      @close="setPanel(null)" @update:active-tab="setPanel" @buy-now="$emit('buy')" @go-login="$emit('login')" />
  </template>
</template>
