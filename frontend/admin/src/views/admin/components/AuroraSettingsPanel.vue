<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { notifyError, notifySuccess } from '@/utils/notify'
import SpotlightSettingsPanel from './SpotlightSettingsPanel.vue'

type SupportedLanguage = 'zh-CN' | 'zh-TW' | 'en-US'
type LocalizedField = Record<SupportedLanguage, string>

const supportedLanguages: SupportedLanguage[] = ['zh-CN', 'zh-TW', 'en-US']

const createLocalized = (raw?: unknown): LocalizedField => {
  const out: LocalizedField = { 'zh-CN': '', 'zh-TW': '', 'en-US': '' }
  if (raw && typeof raw === 'object') {
    const rec = raw as Record<string, unknown>
    supportedLanguages.forEach((lang) => {
      out[lang] = typeof rec[lang] === 'string' ? rec[lang] : ''
    })
  }
  return out
}

interface MatrixTabForm {
  key: string
  label: LocalizedField
  category_slug: string
  regions_text: string
  collapsible_credit_group: boolean
}

interface SpotlightTierForm {
  label: LocalizedField
  price: string
}

interface ProductTutorialLinkForm {
  category_slug: string
  product_slug: string
  tutorial_slug: string
  banner_title: LocalizedField
  banner_subtitle: LocalizedField
  duration: string
}

interface TutorialChapterForm {
  title: LocalizedField
  start_seconds: number
  duration_label: string
}

interface TutorialStepForm {
  title: LocalizedField
  body: LocalizedField
  timestamp_seconds: number
  copy_value: string
}

interface TutorialFAQForm {
  q: LocalizedField
  a: LocalizedField
}

interface TutorialItemForm {
  slug: string
  title: LocalizedField
  summary: LocalizedField
  video_url: string
  poster_url: string
  is_published: boolean
  sort_order: number
  chapters: TutorialChapterForm[]
  steps: TutorialStepForm[]
  faqs: TutorialFAQForm[]
}

const props = defineProps<{
  modelValue: Record<string, unknown>
  currentLang: SupportedLanguage
}>()

const { t } = useI18n()

const activeSection = ref<'visual' | 'catalog' | 'tutorials'>('visual')
const catalogPanel = ref<InstanceType<typeof SpotlightSettingsPanel>>()
const tutorialsLoaded = ref(false)

const themePresets = [
  { key: 'indigo', primary: '#4f46e5', secondary: '#7c3aed' },
  { key: 'emerald', primary: '#10a37f', secondary: '#059669' },
  { key: 'ocean', primary: '#0284c7', secondary: '#2563eb' },
  { key: 'amber', primary: '#ea580c', secondary: '#d97706' },
  { key: 'rose', primary: '#e11d48', secondary: '#db2777' },
  { key: 'slate', primary: '#18181b', secondary: '#3f3f46' },
] as const

const HEX_COLOR_RE = /^#[0-9a-f]{6}$/i

const normalizeHex = (raw: unknown, fallback: string): string => {
  const val = String(raw || '').trim().toLowerCase()
  return HEX_COLOR_RE.test(val) ? val : fallback
}

const state = reactive({
  theme: {
    preset: 'indigo',
    primary: '#4f46e5',
    secondary: '#7c3aed',
  },
  hero: {
    badge: createLocalized(),
    title: createLocalized(),
    highlight: createLocalized(),
    subtitle: createLocalized(),
    trust_badges: [] as unknown[],
    hot_category_slugs_text: '',
  },
  pricing_matrix: {
    enabled: true,
    title: createLocalized(),
    footer_note: createLocalized(),
    tabs: [] as MatrixTabForm[],
  },
  bento_spotlight: {
    enabled: false,
    badge: createLocalized(),
    title: createLocalized(),
    subtitle: createLocalized(),
    href: '',
    external: false,
    tiers: [] as SpotlightTierForm[],
    tags: [] as unknown[],
  },
  welcome_modal: {
    enabled: false,
    version: 'v1',
    title: createLocalized(),
    content_markdown: createLocalized(),
    cta_label: createLocalized(),
    cta_href: '',
  },
  floating_support: {
    enabled: true,
    label: createLocalized(),
    qr_image_url: '',
    account_label: createLocalized(),
    account_value: '',
    action_label: createLocalized(),
    action_url: '',
  },
  edge_promo_tab: {
    enabled: false,
    label: createLocalized(),
    href: '',
  },
  footer_cta: {
    enabled: true,
    title: createLocalized(),
    subtitle: createLocalized(),
    primary_label: createLocalized(),
    primary_href: '/products',
    secondary_label: createLocalized(),
    secondary_href: '/notice',
  },
  product_tutorial_links: [] as ProductTutorialLinkForm[],
})

const splitCSV = (raw: string): string[] =>
  raw
    .split(/[\s,，]+/)
    .map((item) => item.trim())
    .filter(Boolean)

const hydrateFromModel = (raw: Record<string, unknown> | null | undefined) => {
  const cfg = (raw && typeof raw === 'object' ? raw : {}) as Record<string, any>

  const themeCfg = cfg.theme || {}
  const presetKey = String(themeCfg.preset || 'indigo').trim().toLowerCase() || 'indigo'
  const matchedPreset = themePresets.find((p) => p.key === presetKey)
  state.theme.preset = matchedPreset ? matchedPreset.key : (presetKey === 'custom' ? 'custom' : 'indigo')
  state.theme.primary = normalizeHex(themeCfg.primary, matchedPreset?.primary || '#4f46e5')
  state.theme.secondary = normalizeHex(themeCfg.secondary, matchedPreset?.secondary || '#7c3aed')

  const hero = cfg.hero || {}
  state.hero.badge = createLocalized(hero.badge)
  state.hero.title = createLocalized(hero.title)
  state.hero.highlight = createLocalized(hero.highlight)
  state.hero.subtitle = createLocalized(hero.subtitle)
  state.hero.trust_badges = Array.isArray(hero.trust_badges) ? hero.trust_badges : []
  state.hero.hot_category_slugs_text = Array.isArray(hero.hot_category_slugs)
    ? hero.hot_category_slugs.map((v: unknown) => String(v || '').trim()).filter(Boolean).join(', ')
    : ''

  const matrix = cfg.pricing_matrix || {}
  state.pricing_matrix.enabled = matrix.enabled !== false
  state.pricing_matrix.title = createLocalized(matrix.title)
  state.pricing_matrix.footer_note = createLocalized(matrix.footer_note)
  state.pricing_matrix.tabs = Array.isArray(matrix.tabs)
    ? matrix.tabs.map((tab: any) => ({
        key: String(tab?.key || ''),
        label: createLocalized(tab?.label),
        category_slug: String(tab?.category_slug || ''),
        regions_text: Array.isArray(tab?.regions) ? tab.regions.join(', ') : '',
        collapsible_credit_group: tab?.collapsible_credit_group !== false,
      }))
    : []

  const spot = cfg.bento_spotlight || {}
  state.bento_spotlight.enabled = spot.enabled === true
  state.bento_spotlight.badge = createLocalized(spot.badge)
  state.bento_spotlight.title = createLocalized(spot.title)
  state.bento_spotlight.subtitle = createLocalized(spot.subtitle)
  state.bento_spotlight.href = String(spot.href || '')
  state.bento_spotlight.external = spot.external === true
  state.bento_spotlight.tags = Array.isArray(spot.tags) ? spot.tags : []
  state.bento_spotlight.tiers = Array.isArray(spot.tiers)
    ? spot.tiers.map((tier: any) => ({
        label: createLocalized(tier?.label),
        price: String(tier?.price || ''),
      }))
    : []

  const modal = cfg.welcome_modal || {}
  state.welcome_modal.enabled = modal.enabled === true
  state.welcome_modal.version = String(modal.version || 'v1')
  state.welcome_modal.title = createLocalized(modal.title)
  state.welcome_modal.content_markdown = createLocalized(modal.content_markdown)
  state.welcome_modal.cta_label = createLocalized(modal.cta_label)
  state.welcome_modal.cta_href = String(modal.cta_href || '')

  const sup = cfg.floating_support || {}
  state.floating_support.enabled = sup.enabled !== false
  state.floating_support.label = createLocalized(sup.label)
  state.floating_support.qr_image_url = String(sup.qr_image_url || '')
  state.floating_support.account_label = createLocalized(sup.account_label)
  state.floating_support.account_value = String(sup.account_value || '')
  state.floating_support.action_label = createLocalized(sup.action_label)
  state.floating_support.action_url = String(sup.action_url || '')

  const edge = cfg.edge_promo_tab || {}
  state.edge_promo_tab.enabled = edge.enabled === true
  state.edge_promo_tab.label = createLocalized(edge.label)
  state.edge_promo_tab.href = String(edge.href || '')

  const cta = cfg.footer_cta || {}
  state.footer_cta.enabled = cta.enabled !== false
  state.footer_cta.title = createLocalized(cta.title)
  state.footer_cta.subtitle = createLocalized(cta.subtitle)
  state.footer_cta.primary_label = createLocalized(cta.primary_label)
  state.footer_cta.primary_href = String(cta.primary_href || '/products')
  state.footer_cta.secondary_label = createLocalized(cta.secondary_label)
  state.footer_cta.secondary_href = String(cta.secondary_href || '/notice')

  state.product_tutorial_links = Array.isArray(cfg.product_tutorial_links)
    ? cfg.product_tutorial_links.map((item: any) => ({
        category_slug: String(item?.category_slug || ''),
        product_slug: String(item?.product_slug || ''),
        tutorial_slug: String(item?.tutorial_slug || ''),
        banner_title: createLocalized(item?.banner_title),
        banner_subtitle: createLocalized(item?.banner_subtitle),
        duration: String(item?.duration || ''),
      }))
    : []
}

const selectThemePreset = (preset: (typeof themePresets)[number]) => {
  state.theme.preset = preset.key
  state.theme.primary = preset.primary
  state.theme.secondary = preset.secondary
}

const handleCustomColorInput = (field: 'primary' | 'secondary', value: string) => {
  state.theme[field] = value.trim().toLowerCase()
  const matched = themePresets.find(
    (p) => p.primary === state.theme.primary && p.secondary === state.theme.secondary,
  )
  state.theme.preset = matched ? matched.key : 'custom'
}

const resetThemeColor = () => {
  selectThemePreset(themePresets[0])
}

const previewPrimaryColor = computed(() => normalizeHex(state.theme.primary, '#4f46e5'))
const previewSecondaryColor = computed(() => normalizeHex(state.theme.secondary, '#7c3aed'))

const buildAuroraPayload = (): Record<string, unknown> => ({
  ...catalogPanel.value?.buildCatalogPayload(),
  theme: {
    preset: state.theme.preset.trim().toLowerCase() || 'indigo',
    primary: normalizeHex(state.theme.primary, '#4f46e5'),
    secondary: normalizeHex(state.theme.secondary, '#7c3aed'),
  },
  hero: {
    badge: { ...state.hero.badge },
    title: { ...state.hero.title },
    highlight: { ...state.hero.highlight },
    subtitle: { ...state.hero.subtitle },
    trust_badges: state.hero.trust_badges,
    hot_category_slugs: splitCSV(state.hero.hot_category_slugs_text),
  },
  pricing_matrix: {
    enabled: state.pricing_matrix.enabled,
    title: { ...state.pricing_matrix.title },
    footer_note: { ...state.pricing_matrix.footer_note },
    tabs: state.pricing_matrix.tabs
      .filter((tab) => tab.key.trim() !== '')
      .map((tab) => ({
        key: tab.key.trim(),
        label: { ...tab.label },
        category_slug: tab.category_slug.trim(),
        regions: splitCSV(tab.regions_text),
        collapsible_credit_group: tab.collapsible_credit_group,
      })),
  },
  bento_spotlight: {
    enabled: state.bento_spotlight.enabled,
    badge: { ...state.bento_spotlight.badge },
    title: { ...state.bento_spotlight.title },
    subtitle: { ...state.bento_spotlight.subtitle },
    href: state.bento_spotlight.href.trim(),
    external: state.bento_spotlight.external,
    tags: state.bento_spotlight.tags,
    tiers: state.bento_spotlight.tiers.map((tier) => ({
      label: { ...tier.label },
      price: tier.price.trim(),
    })),
  },
  welcome_modal: {
    enabled: state.welcome_modal.enabled,
    version: state.welcome_modal.version.trim() || 'v1',
    title: { ...state.welcome_modal.title },
    content_markdown: { ...state.welcome_modal.content_markdown },
    cta_label: { ...state.welcome_modal.cta_label },
    cta_href: state.welcome_modal.cta_href.trim(),
  },
  floating_support: {
    enabled: state.floating_support.enabled,
    label: { ...state.floating_support.label },
    qr_image_url: state.floating_support.qr_image_url.trim(),
    account_label: { ...state.floating_support.account_label },
    account_value: state.floating_support.account_value.trim(),
    action_label: { ...state.floating_support.action_label },
    action_url: state.floating_support.action_url.trim(),
  },
  edge_promo_tab: {
    enabled: state.edge_promo_tab.enabled,
    label: { ...state.edge_promo_tab.label },
    href: state.edge_promo_tab.href.trim(),
  },
  footer_cta: {
    enabled: state.footer_cta.enabled,
    title: { ...state.footer_cta.title },
    subtitle: { ...state.footer_cta.subtitle },
    primary_label: { ...state.footer_cta.primary_label },
    primary_href: state.footer_cta.primary_href.trim(),
    secondary_label: { ...state.footer_cta.secondary_label },
    secondary_href: state.footer_cta.secondary_href.trim(),
  },
  product_tutorial_links: state.product_tutorial_links
    .filter((item) => item.tutorial_slug.trim() !== '')
    .map((item) => ({
      category_slug: item.category_slug.trim(),
      product_slug: item.product_slug.trim(),
      tutorial_slug: item.tutorial_slug.trim(),
      banner_title: { ...item.banner_title },
      banner_subtitle: { ...item.banner_subtitle },
      duration: item.duration.trim(),
    })),
})

watch(
  () => props.modelValue,
  (val) => {
    hydrateFromModel(val)
  },
  { immediate: true },
)

watch(activeSection, (section) => {
  if (section === 'tutorials' && !tutorialsLoaded.value) {
    void fetchTutorials()
  }
})

const addMatrixTab = () => {
  state.pricing_matrix.tabs.push({
    key: `tab-${state.pricing_matrix.tabs.length + 1}`,
    label: createLocalized(),
    category_slug: '',
    regions_text: 'US, JP, HK',
    collapsible_credit_group: true,
  })
}

const removeMatrixTab = (index: number) => {
  state.pricing_matrix.tabs.splice(index, 1)
}

const addSpotlightTier = () => {
  state.bento_spotlight.tiers.push({
    label: createLocalized(),
    price: '',
  })
}

const removeSpotlightTier = (index: number) => {
  state.bento_spotlight.tiers.splice(index, 1)
}

const addTutorialLink = () => {
  state.product_tutorial_links.push({
    category_slug: '',
    product_slug: '',
    tutorial_slug: '',
    banner_title: createLocalized(),
    banner_subtitle: createLocalized(),
    duration: '',
  })
}

const removeTutorialLink = (index: number) => {
  state.product_tutorial_links.splice(index, 1)
}

// --- Interactive Video Tutorials CRUD ---
const tutorials = ref<TutorialItemForm[]>([])
const tutorialsLoading = ref(false)
const tutorialsSaving = ref(false)
const selectedTutorialIndex = ref<number>(0)
const activeTutorial = computed(() => tutorials.value[selectedTutorialIndex.value] ?? null)

const fetchTutorials = async () => {
  tutorialsLoading.value = true
  tutorialsLoaded.value = true
  try {
    const res = await adminAPI.getSettings({ key: 'storefront_tutorials' })
    const rawItems = (res.data?.data as Record<string, unknown> | undefined)?.items
    if (Array.isArray(rawItems)) {
      tutorials.value = rawItems.map((item: any) => ({
        slug: String(item?.slug || ''),
        title: createLocalized(item?.title),
        summary: createLocalized(item?.summary),
        video_url: String(item?.video_url || ''),
        poster_url: String(item?.poster_url || ''),
        is_published: item?.is_published === true,
        sort_order: Number(item?.sort_order || 0),
        chapters: Array.isArray(item?.chapters)
          ? item.chapters.map((ch: any) => ({
              title: createLocalized(ch?.title),
              start_seconds: Number(ch?.start_seconds || 0),
              duration_label: String(ch?.duration_label || ''),
            }))
          : [],
        steps: Array.isArray(item?.steps)
          ? item.steps.map((st: any) => ({
              title: createLocalized(st?.title),
              body: createLocalized(st?.body),
              timestamp_seconds: Number(st?.timestamp_seconds || 0),
              copy_value: String(st?.copy_value || ''),
            }))
          : [],
        faqs: Array.isArray(item?.faqs)
          ? item.faqs.map((faq: any) => ({
              q: createLocalized(faq?.q),
              a: createLocalized(faq?.a),
            }))
          : [],
      }))
    } else {
      tutorials.value = []
    }
    if (selectedTutorialIndex.value >= tutorials.value.length) {
      selectedTutorialIndex.value = Math.max(0, tutorials.value.length - 1)
    }
  } catch {
    // non-fatal on initial mount
  } finally {
    tutorialsLoading.value = false
  }
}

const addTutorial = () => {
  tutorials.value.push({
    slug: `guide-${tutorials.value.length + 1}`,
    title: createLocalized(),
    summary: createLocalized(),
    video_url: '',
    poster_url: '',
    is_published: true,
    sort_order: tutorials.value.length,
    chapters: [],
    steps: [],
    faqs: [],
  })
  selectedTutorialIndex.value = tutorials.value.length - 1
}

const removeTutorial = (index: number) => {
  tutorials.value.splice(index, 1)
  if (selectedTutorialIndex.value >= tutorials.value.length) {
    selectedTutorialIndex.value = Math.max(0, tutorials.value.length - 1)
  }
}

const saveTutorials = async () => {
  tutorialsSaving.value = true
  try {
    await adminAPI.updateSettings({
      key: 'storefront_tutorials',
      value: {
        items: tutorials.value.map((item, idx) => ({
          slug: item.slug.trim().toLowerCase(),
          title: { ...item.title },
          summary: { ...item.summary },
          video_url: item.video_url.trim(),
          poster_url: item.poster_url.trim(),
          is_published: item.is_published,
          sort_order: Number(item.sort_order ?? idx) || 0,
          chapters: item.chapters.map((ch) => ({
            title: { ...ch.title },
            start_seconds: Math.max(0, Math.floor(Number(ch.start_seconds) || 0)),
            duration_label: ch.duration_label.trim(),
          })),
          steps: item.steps.map((st) => ({
            title: { ...st.title },
            body: { ...st.body },
            timestamp_seconds: Math.max(0, Math.floor(Number(st.timestamp_seconds) || 0)),
            copy_value: st.copy_value.trim(),
          })),
          faqs: item.faqs.map((faq) => ({
            q: { ...faq.q },
            a: { ...faq.a },
          })),
        })),
      },
    })
    notifySuccess(t('admin.settings.aurora.tutorialsSaved'))
  } catch (err: any) {
    notifyError(err?.message || t('admin.settings.alerts.saveFailed'))
  } finally {
    tutorialsSaving.value = false
  }
}

defineExpose({
  buildAuroraPayload,
  saveTutorials,
})
useAdminQuery({ section: queryValue(activeSection, ['visual', 'catalog', 'tutorials']) })
</script>

<template>
  <div class="rounded-xl border border-border bg-card">
    <div class="flex flex-col gap-3 border-b border-border bg-muted/40 px-6 py-4 sm:flex-row sm:items-center sm:justify-between">
      <div>
        <h2 class="text-lg font-semibold">{{ t('admin.settings.aurora.title') }}</h2>
        <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.settings.aurora.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          size="sm"
          :variant="activeSection === 'visual' ? 'default' : 'outline'"
          @click="activeSection = 'visual'"
        >
          {{ t('admin.settings.aurora.visualTab') }}
        </Button>
        <Button
          type="button"
          size="sm"
          :variant="activeSection === 'catalog' ? 'default' : 'outline'"
          @click="activeSection = 'catalog'"
        >
          {{ t('admin.settings.aurora.catalogTab') }}
        </Button>
        <Button
          type="button"
          size="sm"
          :variant="activeSection === 'tutorials' ? 'default' : 'outline'"
          @click="activeSection = 'tutorials'"
        >
          {{ t('admin.settings.aurora.tutorialsTab') }} ({{ tutorials.length }})
        </Button>
      </div>
    </div>

    <SpotlightSettingsPanel
      v-show="activeSection === 'catalog'"
      ref="catalogPanel"
      catalog-only
      :model-value="modelValue"
      :current-lang="currentLang"
    />

    <!-- Visual & Conversion Config -->
    <div v-show="activeSection === 'visual'" class="space-y-6 p-6">
      <!-- Theme Color -->
      <div class="rounded-xl border border-border">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-4 py-3">
          <h3 class="text-sm font-semibold">{{ t('admin.settings.aurora.themeTitle') }}</h3>
          <Button type="button" size="sm" variant="outline" @click="resetThemeColor">
            {{ t('admin.settings.aurora.themeReset') }}
          </Button>
        </div>
        <div class="space-y-4 p-4">
          <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-6">
            <button
              v-for="preset in themePresets"
              :key="preset.key"
              type="button"
              class="flex items-center gap-2 rounded-xl border px-3 py-2 text-left text-xs font-medium transition-all"
              :class="state.theme.preset === preset.key
                ? 'border-primary bg-primary/10 text-foreground ring-1 ring-primary/30'
                : 'border-border bg-background text-muted-foreground hover:border-primary/40 hover:text-foreground'"
              @click="selectThemePreset(preset)"
            >
              <span
                class="h-4 w-4 shrink-0 rounded-full border border-white/25 shadow-xs"
                :style="{ background: `linear-gradient(135deg, ${preset.primary}, ${preset.secondary})` }"
              />
              <span class="truncate">{{ t(`admin.settings.aurora.themePresets.${preset.key}`) }}</span>
            </button>
          </div>

          <div class="grid grid-cols-1 gap-4 md:grid-cols-3">
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.themePrimary') }}</Label>
              <div class="flex items-center gap-2">
                <input
                  type="color"
                  :value="previewPrimaryColor"
                  class="h-9 w-11 shrink-0 cursor-pointer rounded-md border border-border bg-transparent p-0.5"
                  @input="handleCustomColorInput('primary', ($event.target as HTMLInputElement).value)"
                />
                <Input
                  :model-value="state.theme.primary"
                  placeholder="#4f46e5"
                  class="font-mono text-xs"
                  @update:model-value="handleCustomColorInput('primary', String($event))"
                />
              </div>
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.themeSecondary') }}</Label>
              <div class="flex items-center gap-2">
                <input
                  type="color"
                  :value="previewSecondaryColor"
                  class="h-9 w-11 shrink-0 cursor-pointer rounded-md border border-border bg-transparent p-0.5"
                  @input="handleCustomColorInput('secondary', ($event.target as HTMLInputElement).value)"
                />
                <Input
                  :model-value="state.theme.secondary"
                  placeholder="#7c3aed"
                  class="font-mono text-xs"
                  @update:model-value="handleCustomColorInput('secondary', String($event))"
                />
              </div>
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.themePreviewLabel') }}</Label>
              <div class="flex h-9 items-center gap-2 rounded-lg border border-border bg-muted/20 px-3">
                <span
                  class="inline-flex h-6 items-center rounded-full px-3 text-[11px] font-semibold text-white shadow-xs"
                  :style="{ background: `linear-gradient(135deg, ${previewPrimaryColor}, ${previewSecondaryColor})` }"
                >
                  {{ t('admin.settings.aurora.themePreviewBtn') }}
                </span>
                <span
                  class="rounded-full px-2 py-0.5 text-[10px] font-semibold"
                  :style="{ color: previewPrimaryColor, backgroundColor: `${previewPrimaryColor}1a` }"
                >
                  {{ t('admin.settings.aurora.themePreviewBadge') }}
                </span>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Hero -->
      <div class="rounded-xl border border-border">
        <div class="flex items-center justify-between border-b border-border bg-muted/30 px-4 py-3">
          <h3 class="text-sm font-semibold">{{ t('admin.settings.aurora.heroTitle') }}</h3>
          <span class="rounded bg-muted px-2 py-0.5 text-xs text-muted-foreground">{{ currentLang }}</span>
        </div>
        <div class="grid grid-cols-1 gap-4 p-4 md:grid-cols-2">
          <div class="space-y-2">
            <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.heroBadge') }}</Label>
            <Input v-model="state.hero.badge[currentLang]" />
          </div>
          <div class="space-y-2">
            <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.heroHotSlugs') }}</Label>
            <Input v-model="state.hero.hot_category_slugs_text" placeholder="chatgpt, claude, apple-gift" />
          </div>
          <div class="space-y-2">
            <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.heroMainTitle') }}</Label>
            <Input v-model="state.hero.title[currentLang]" />
          </div>
          <div class="space-y-2">
            <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.heroHighlight') }}</Label>
            <Input v-model="state.hero.highlight[currentLang]" />
          </div>
          <div class="space-y-2 md:col-span-2">
            <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.heroSubtitle') }}</Label>
            <Textarea v-model="state.hero.subtitle[currentLang]" rows="2" />
          </div>
        </div>
      </div>

      <!-- Pricing Matrix -->
      <div class="rounded-xl border border-border">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-4 py-3">
          <div class="flex items-center gap-3">
            <Switch id="aurora-matrix-enabled" v-model="state.pricing_matrix.enabled" />
            <Label for="aurora-matrix-enabled" class="text-sm font-semibold">{{ t('admin.settings.aurora.pricingMatrixTitle') }}</Label>
          </div>
          <Button type="button" size="sm" variant="outline" @click="addMatrixTab">
            {{ t('admin.settings.aurora.addMatrixTab') }}
          </Button>
        </div>
        <div class="space-y-4 p-4">
          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div class="space-y-2">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.matrixHeading') }} ({{ currentLang }})</Label>
              <Input v-model="state.pricing_matrix.title[currentLang]" />
            </div>
            <div class="space-y-2">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.matrixFooterNote') }} ({{ currentLang }})</Label>
              <Input
                v-model="state.pricing_matrix.footer_note[currentLang]"
                :placeholder="t('admin.settings.aurora.matrixFooterNotePlaceholder')"
              />
            </div>
          </div>
          <div v-if="state.pricing_matrix.tabs.length === 0" class="rounded-lg border border-dashed border-border px-3 py-4 text-xs text-muted-foreground">
            {{ t('admin.settings.aurora.matrixAutoFallbackHint') }}
          </div>
          <div
            v-for="(tab, idx) in state.pricing_matrix.tabs"
            :key="`matrix-tab-${idx}`"
            class="space-y-3 rounded-lg border border-border bg-muted/10 p-3"
          >
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold">#{{ idx + 1 }}</span>
              <Button type="button" size="sm" variant="destructive" @click="removeMatrixTab(idx)">
                {{ t('admin.common.delete') }}
              </Button>
            </div>
            <div class="grid grid-cols-1 gap-3 md:grid-cols-4">
              <div class="space-y-1">
                <Label class="text-xs text-muted-foreground">Key</Label>
                <Input v-model="tab.key" placeholder="ai" />
              </div>
              <div class="space-y-1">
                <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.tabLabel') }} ({{ currentLang }})</Label>
                <Input v-model="tab.label[currentLang]" />
              </div>
              <div class="space-y-1">
                <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.categorySlug') }}</Label>
                <Input v-model="tab.category_slug" placeholder="ai-tools" />
              </div>
              <div class="space-y-1">
                <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.regions') }}</Label>
                <Input v-model="tab.regions_text" placeholder="US, JP, HK" />
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Bento Spotlight -->
      <div class="rounded-xl border border-border">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-4 py-3">
          <div class="flex items-center gap-3">
            <Switch id="aurora-spotlight-enabled" v-model="state.bento_spotlight.enabled" />
            <Label for="aurora-spotlight-enabled" class="text-sm font-semibold">{{ t('admin.settings.aurora.bentoSpotlightTitle') }}</Label>
          </div>
          <Button type="button" size="sm" variant="outline" @click="addSpotlightTier">
            {{ t('admin.settings.aurora.addTier') }}
          </Button>
        </div>
        <div v-if="state.bento_spotlight.enabled" class="space-y-4 p-4">
          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.badge') }} ({{ currentLang }})</Label>
              <Input v-model="state.bento_spotlight.badge[currentLang]" />
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.href') }}</Label>
              <Input v-model="state.bento_spotlight.href" placeholder="/products" />
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.cardTitle') }} ({{ currentLang }})</Label>
              <Input v-model="state.bento_spotlight.title[currentLang]" />
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.cardSubtitle') }} ({{ currentLang }})</Label>
              <Input v-model="state.bento_spotlight.subtitle[currentLang]" />
            </div>
          </div>
          <div v-for="(tier, tIdx) in state.bento_spotlight.tiers" :key="`tier-${tIdx}`" class="flex items-center gap-3">
            <Input v-model="tier.label[currentLang]" class="flex-1" :placeholder="t('admin.settings.aurora.tierLabel')" />
            <Input v-model="tier.price" class="w-40" placeholder="¥158" />
            <Button type="button" size="sm" variant="destructive" @click="removeSpotlightTier(tIdx)">
              {{ t('admin.common.delete') }}
            </Button>
          </div>
        </div>
      </div>

      <!-- Welcome Modal & Floating Support & Edge Promo -->
      <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <!-- Welcome Modal -->
        <div class="rounded-xl border border-border">
          <div class="flex items-center gap-3 border-b border-border bg-muted/30 px-4 py-3">
            <Switch id="aurora-modal-enabled" v-model="state.welcome_modal.enabled" />
            <Label for="aurora-modal-enabled" class="text-sm font-semibold">{{ t('admin.settings.aurora.welcomeModalTitle') }}</Label>
          </div>
          <div class="space-y-3 p-4">
            <div class="grid grid-cols-2 gap-3">
              <div class="space-y-1">
                <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.version') }}</Label>
                <Input v-model="state.welcome_modal.version" placeholder="v1" />
              </div>
              <div class="space-y-1">
                <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.ctaHref') }}</Label>
                <Input v-model="state.welcome_modal.cta_href" placeholder="/products" />
              </div>
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.modalTitle') }} ({{ currentLang }})</Label>
              <Input v-model="state.welcome_modal.title[currentLang]" />
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.modalContent') }} ({{ currentLang }})</Label>
              <Textarea v-model="state.welcome_modal.content_markdown[currentLang]" rows="3" />
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.ctaLabel') }} ({{ currentLang }})</Label>
              <Input v-model="state.welcome_modal.cta_label[currentLang]" />
            </div>
          </div>
        </div>

        <!-- Floating Support -->
        <div class="rounded-xl border border-border">
          <div class="flex items-center gap-3 border-b border-border bg-muted/30 px-4 py-3">
            <Switch id="aurora-support-enabled" v-model="state.floating_support.enabled" />
            <Label for="aurora-support-enabled" class="text-sm font-semibold">{{ t('admin.settings.aurora.floatingSupportTitle') }}</Label>
          </div>
          <div class="space-y-3 p-4">
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.supportLabel') }} ({{ currentLang }})</Label>
              <Input v-model="state.floating_support.label[currentLang]" />
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.qrImageUrl') }}</Label>
              <Input v-model="state.floating_support.qr_image_url" placeholder="/uploads/... or https://..." />
            </div>
            <div class="grid grid-cols-2 gap-3">
              <div class="space-y-1">
                <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.accountLabel') }} ({{ currentLang }})</Label>
                <Input v-model="state.floating_support.account_label[currentLang]" />
              </div>
              <div class="space-y-1">
                <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.accountValue') }}</Label>
                <Input v-model="state.floating_support.account_value" />
              </div>
            </div>
            <div class="grid grid-cols-2 gap-3">
              <div class="space-y-1">
                <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.actionLabel') }} ({{ currentLang }})</Label>
                <Input v-model="state.floating_support.action_label[currentLang]" />
              </div>
              <div class="space-y-1">
                <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.actionUrl') }}</Label>
                <Input v-model="state.floating_support.action_url" placeholder="https://t.me/..." />
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Edge Promo & Footer CTA -->
      <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div class="rounded-xl border border-border">
          <div class="flex items-center gap-3 border-b border-border bg-muted/30 px-4 py-3">
            <Switch id="aurora-edge-enabled" v-model="state.edge_promo_tab.enabled" />
            <Label for="aurora-edge-enabled" class="text-sm font-semibold">{{ t('admin.settings.aurora.edgePromoTitle') }}</Label>
          </div>
          <div class="space-y-3 p-4">
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.edgePromoLabel') }} ({{ currentLang }})</Label>
              <Input v-model="state.edge_promo_tab.label[currentLang]" />
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.href') }}</Label>
              <Input v-model="state.edge_promo_tab.href" placeholder="/invoice" />
            </div>
          </div>
        </div>

        <div class="rounded-xl border border-border">
          <div class="flex items-center gap-3 border-b border-border bg-muted/30 px-4 py-3">
            <Switch id="aurora-footer-cta-enabled" v-model="state.footer_cta.enabled" />
            <Label for="aurora-footer-cta-enabled" class="text-sm font-semibold">{{ t('admin.settings.aurora.footerCtaTitle') }}</Label>
          </div>
          <div class="space-y-3 p-4">
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.cardTitle') }} ({{ currentLang }})</Label>
              <Input v-model="state.footer_cta.title[currentLang]" />
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.cardSubtitle') }} ({{ currentLang }})</Label>
              <Input v-model="state.footer_cta.subtitle[currentLang]" />
            </div>
            <div class="grid grid-cols-2 gap-3">
              <Input v-model="state.footer_cta.primary_label[currentLang]" :placeholder="t('admin.settings.aurora.primaryLabel')" />
              <Input v-model="state.footer_cta.primary_href" placeholder="/products" />
              <Input v-model="state.footer_cta.secondary_label[currentLang]" :placeholder="t('admin.settings.aurora.secondaryLabel')" />
              <Input v-model="state.footer_cta.secondary_href" placeholder="/notice" />
            </div>
          </div>
        </div>
      </div>

      <!-- Product Tutorial Links -->
      <div class="rounded-xl border border-border">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-4 py-3">
          <h3 class="text-sm font-semibold">{{ t('admin.settings.aurora.productTutorialLinksTitle') }}</h3>
          <Button type="button" size="sm" variant="outline" @click="addTutorialLink">
            {{ t('admin.settings.aurora.addTutorialLink') }}
          </Button>
        </div>
        <div class="space-y-3 p-4">
          <div v-if="state.product_tutorial_links.length === 0" class="rounded-lg border border-dashed border-border px-3 py-4 text-xs text-muted-foreground">
            {{ t('admin.settings.aurora.tutorialLinksEmpty') }}
          </div>
          <div
            v-for="(link, idx) in state.product_tutorial_links"
            :key="`tut-link-${idx}`"
            class="space-y-3 rounded-lg border border-border bg-muted/10 p-3"
          >
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold">#{{ idx + 1 }}</span>
              <Button type="button" size="sm" variant="destructive" @click="removeTutorialLink(idx)">
                {{ t('admin.common.delete') }}
              </Button>
            </div>
            <div class="grid grid-cols-1 gap-3 md:grid-cols-4">
              <Input v-model="link.product_slug" :placeholder="t('admin.settings.aurora.productSlug')" />
              <Input v-model="link.category_slug" :placeholder="t('admin.settings.aurora.categorySlug')" />
              <Input v-model="link.tutorial_slug" :placeholder="t('admin.settings.aurora.tutorialSlug')" />
              <Input v-model="link.duration" placeholder="03:20" />
            </div>
            <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
              <Input v-model="link.banner_title[currentLang]" :placeholder="t('admin.settings.aurora.bannerTitle')" />
              <Input v-model="link.banner_subtitle[currentLang]" :placeholder="t('admin.settings.aurora.bannerSubtitle')" />
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Interactive Video Tutorials CRUD -->
    <div v-show="activeSection === 'tutorials'" class="space-y-4 p-6">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.tutorialsHint') }}</p>
        <div class="flex items-center gap-2">
          <Button type="button" size="sm" variant="outline" @click="addTutorial">
            {{ t('admin.settings.aurora.addTutorial') }}
          </Button>
          <Button type="button" size="sm" :disabled="tutorialsSaving" @click="saveTutorials">
            {{ tutorialsSaving ? t('admin.settings.actions.saving') : t('admin.settings.aurora.saveTutorials') }}
          </Button>
        </div>
      </div>

      <div v-if="tutorialsLoading" class="py-8 text-center text-xs text-muted-foreground">
        {{ t('admin.common.loading') }}
      </div>
      <div v-else-if="tutorials.length === 0" class="rounded-lg border border-dashed border-border px-4 py-8 text-center text-xs text-muted-foreground">
        {{ t('admin.settings.aurora.tutorialsEmpty') }}
      </div>
      <div v-else class="grid grid-cols-1 gap-4 lg:grid-cols-4">
        <!-- Sidebar list -->
        <div class="space-y-2">
          <button
            v-for="(item, idx) in tutorials"
            :key="`tut-nav-${idx}`"
            type="button"
            class="flex w-full items-center justify-between rounded-lg border px-3 py-2 text-left text-xs transition-colors"
            :class="selectedTutorialIndex === idx ? 'border-primary bg-primary/5 font-semibold text-primary' : 'border-border hover:bg-muted/40'"
            @click="selectedTutorialIndex = idx"
          >
            <span class="truncate">{{ item.title[currentLang] || item.slug || `#${idx + 1}` }}</span>
            <span class="ml-2 shrink-0 rounded px-1.5 py-0.5 text-[10px]" :class="item.is_published ? 'bg-emerald-500/15 text-emerald-600' : 'bg-muted text-muted-foreground'">
              {{ item.is_published ? 'ON' : 'OFF' }}
            </span>
          </button>
        </div>

        <!-- Detail editor -->
        <div v-if="activeTutorial" class="space-y-4 rounded-xl border border-border p-4 lg:col-span-3">
          <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-3">
            <div class="flex items-center gap-3">
              <Switch
                :id="`tut-pub-${selectedTutorialIndex}`"
                v-model="activeTutorial.is_published"
              />
              <Label :for="`tut-pub-${selectedTutorialIndex}`" class="text-xs font-medium">
                {{ t('admin.settings.aurora.published') }}
              </Label>
            </div>
            <Button type="button" size="sm" variant="destructive" @click="removeTutorial(selectedTutorialIndex)">
              {{ t('admin.common.delete') }}
            </Button>
          </div>

          <div class="grid grid-cols-1 gap-3 md:grid-cols-3">
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">Slug (/tutorials/:slug)</Label>
              <Input v-model="activeTutorial.slug" placeholder="apple-id-redeem" />
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.videoUrl') }}</Label>
              <Input v-model="activeTutorial.video_url" placeholder="/uploads/demo.mp4 or https://..." />
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.posterUrl') }}</Label>
              <Input v-model="activeTutorial.poster_url" placeholder="/uploads/poster.jpg or https://..." />
            </div>
          </div>

          <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.cardTitle') }} ({{ currentLang }})</Label>
              <Input v-model="activeTutorial.title[currentLang]" />
            </div>
            <div class="space-y-1">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.aurora.cardSubtitle') }} ({{ currentLang }})</Label>
              <Input v-model="activeTutorial.summary[currentLang]" />
            </div>
          </div>

          <!-- Chapters -->
          <div class="space-y-2 rounded-lg border border-border bg-muted/10 p-3">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold">{{ t('admin.settings.aurora.chapters') }}</span>
              <Button
                type="button"
                size="sm"
                variant="outline"
                @click="activeTutorial.chapters.push({ title: createLocalized(), start_seconds: 0, duration_label: '' })"
              >
                + {{ t('admin.settings.aurora.addChapter') }}
              </Button>
            </div>
            <div
              v-for="(ch, cIdx) in activeTutorial.chapters"
              :key="`ch-${cIdx}`"
              class="grid grid-cols-1 gap-2 sm:grid-cols-12"
            >
              <Input v-model="ch.title[currentLang]" class="sm:col-span-6" :placeholder="t('admin.settings.aurora.chapterTitle')" />
              <Input v-model.number="ch.start_seconds" type="number" min="0" class="sm:col-span-2" placeholder="0" />
              <Input v-model="ch.duration_label" class="sm:col-span-2" placeholder="01:15" />
              <Button
                type="button"
                size="sm"
                variant="ghost"
                class="sm:col-span-2 text-destructive"
                @click="activeTutorial.chapters.splice(cIdx, 1)"
              >
                {{ t('admin.common.delete') }}
              </Button>
            </div>
          </div>

          <!-- Steps -->
          <div class="space-y-2 rounded-lg border border-border bg-muted/10 p-3">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold">{{ t('admin.settings.aurora.steps') }}</span>
              <Button
                type="button"
                size="sm"
                variant="outline"
                @click="activeTutorial.steps.push({ title: createLocalized(), body: createLocalized(), timestamp_seconds: 0, copy_value: '' })"
              >
                + {{ t('admin.settings.aurora.addStep') }}
              </Button>
            </div>
            <div
              v-for="(st, sIdx) in activeTutorial.steps"
              :key="`st-${sIdx}`"
              class="space-y-2 rounded border border-border bg-background p-2.5"
            >
              <div class="grid grid-cols-1 gap-2 sm:grid-cols-12">
                <Input v-model="st.title[currentLang]" class="sm:col-span-5" :placeholder="t('admin.settings.aurora.stepTitle')" />
                <Input v-model.number="st.timestamp_seconds" type="number" min="0" class="sm:col-span-2" placeholder="sec" />
                <Input v-model="st.copy_value" class="sm:col-span-3" :placeholder="t('admin.settings.aurora.copyValue')" />
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  class="sm:col-span-2 text-destructive"
                  @click="activeTutorial.steps.splice(sIdx, 1)"
                >
                  {{ t('admin.common.delete') }}
                </Button>
              </div>
              <Textarea v-model="st.body[currentLang]" rows="2" :placeholder="t('admin.settings.aurora.stepBody')" />
            </div>
          </div>

          <!-- FAQs -->
          <div class="space-y-2 rounded-lg border border-border bg-muted/10 p-3">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold">FAQ</span>
              <Button
                type="button"
                size="sm"
                variant="outline"
                @click="activeTutorial.faqs.push({ q: createLocalized(), a: createLocalized() })"
              >
                + {{ t('admin.settings.aurora.addFaq') }}
              </Button>
            </div>
            <div
              v-for="(faq, fIdx) in activeTutorial.faqs"
              :key="`faq-${fIdx}`"
              class="space-y-2 rounded border border-border bg-background p-2.5"
            >
              <div class="flex items-center gap-2">
                <Input v-model="faq.q[currentLang]" class="flex-1" :placeholder="t('admin.settings.aurora.faqQuestion')" />
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  class="text-destructive"
                  @click="activeTutorial.faqs.splice(fIdx, 1)"
                >
                  {{ t('admin.common.delete') }}
                </Button>
              </div>
              <Textarea v-model="faq.a[currentLang]" rows="2" :placeholder="t('admin.settings.aurora.faqAnswer')" />
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
