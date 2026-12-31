<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  CheckCircle2,
  Crown,
  Flame,
  Headphones,
  Lock,
  ShieldCheck,
  Sparkles,
  Tag,
  Timer,
  Zap,
} from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { adminUrl } from '@/utils/adminBase'

type SupportedLanguage = 'zh-CN' | 'zh-TW' | 'en-US'
type LocalizedField = Record<SupportedLanguage, string>
type ProductTagStyleName =
  | 'neutral'
  | 'restriction'
  | 'benefit'
  | 'feature_solid'
  | 'feature_ring'
  | 'feature_outline'
  | 'pill_soft'
  | 'pill_solid'
type ProductTagIconName =
  | ''
  | 'zap'
  | 'timer'
  | 'shield_check'
  | 'tag'
  | 'check_circle'
  | 'sparkles'
  | 'flame'
  | 'crown'
  | 'headphones'
  | 'lock'
  | 'none'

const supportedLanguages: SupportedLanguage[] = ['zh-CN', 'zh-TW', 'en-US']
const tagStyleValues: ProductTagStyleName[] = [
  'neutral',
  'restriction',
  'benefit',
  'feature_solid',
  'feature_ring',
  'feature_outline',
  'pill_soft',
  'pill_solid',
]
const tagIconValues: ProductTagIconName[] = [
  '',
  'zap',
  'timer',
  'shield_check',
  'tag',
  'check_circle',
  'sparkles',
  'flame',
  'crown',
  'headphones',
  'lock',
  'none',
]
const hexColorPattern = /^#[0-9a-fA-F]{6}$/
const colorSwatches = ['#10b981', '#059669', '#3b82f6', '#6366f1', '#f59e0b', '#ef4444', '#1d1d1f'] as const

const normalizeHex = (raw: unknown): string => {
  const val = typeof raw === 'string' ? raw.trim() : ''
  return hexColorPattern.test(val) ? val.toLowerCase() : ''
}

const parseTagStyle = (raw: unknown): ProductTagStyleName => {
  const val = typeof raw === 'string' ? raw.trim() : ''
  return (tagStyleValues as string[]).includes(val) ? (val as ProductTagStyleName) : 'neutral'
}

const parseTagIcon = (raw: unknown): ProductTagIconName => {
  const val = typeof raw === 'string' ? raw.trim() : ''
  return (tagIconValues as string[]).includes(val) ? (val as ProductTagIconName) : ''
}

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

interface ProductTagStyle {
  tag: string
  product_slug: string
  style: ProductTagStyleName
  icon: ProductTagIconName
  icon_color: string
  text_color: string
  description: LocalizedField
}

const tagIconMap = {
  zap: Zap,
  timer: Timer,
  shield_check: ShieldCheck,
  tag: Tag,
  check_circle: CheckCircle2,
  sparkles: Sparkles,
  flame: Flame,
  crown: Crown,
  headphones: Headphones,
  lock: Lock,
} as const

const previewIconComponent = (item: ProductTagStyle) => {
  if (item.icon === 'none') return null
  if (item.icon && item.icon in tagIconMap) {
    return tagIconMap[item.icon as keyof typeof tagIconMap]
  }
  if (item.style === 'restriction') return Tag
  if (item.style === 'benefit' || item.style === 'feature_solid' || item.style === 'feature_ring' || item.style === 'feature_outline') {
    return Zap
  }
  return null
}

const defaultAccentForStyle = (style: ProductTagStyleName) => {
  if (style === 'restriction') return '#dc2626'
  if (style === 'neutral') return '#64748b'
  return '#10b981'
}

const previewAccent = (item: ProductTagStyle) => item.icon_color || defaultAccentForStyle(item.style)

const isFeatureStyle = (style: ProductTagStyleName) =>
  style === 'feature_solid' || style === 'feature_ring' || style === 'feature_outline'

interface TutorialLinkItem {
  product_slug: string
  category_slug: string
  tutorial_slug: string
  title: LocalizedField
  duration: string
}

const props = defineProps<{
  modelValue: Record<string, unknown>
  currentLang: SupportedLanguage
  catalogOnly?: boolean
}>()

const { t } = useI18n()
// Both editors are mounted together so unsaved values survive a template switch.
const prefix = computed(() => props.catalogOnly ? 'aurora' : 'sp')

const state = reactive({
  default_product_slug: '',
  header_max_products: 4,
  pinned_slugs_text: '',
  show_all_products_entry: true,
  hide_empty_categories: true,
  details_display_mode: 'drawer' as 'drawer' | 'inline',
  activities_position: 'top' as 'top' | 'bottom' | 'menu' | 'hidden',
  buy_card_promise: createLocalized(),
  product_tag_styles: [] as ProductTagStyle[],
  product_tutorial_links: [] as TutorialLinkItem[],
})

const hydrate = (raw: Record<string, unknown> | undefined) => {
  const cfg = raw || {}
  state.default_product_slug = typeof cfg.default_product_slug === 'string' ? cfg.default_product_slug : ''
  const maxP = Number(cfg.header_max_products)
  state.header_max_products = Number.isFinite(maxP) && maxP >= 1 && maxP <= 6 ? Math.floor(maxP) : 4
  state.pinned_slugs_text = Array.isArray(cfg.pinned_product_slugs)
    ? cfg.pinned_product_slugs.map((s) => String(s || '').trim()).filter(Boolean).join(', ')
    : ''
  state.show_all_products_entry = cfg.show_all_products_entry !== false
  state.hide_empty_categories = cfg.hide_empty_categories !== false
  state.details_display_mode = cfg.details_display_mode === 'inline' ? 'inline' : 'drawer'
  state.activities_position = cfg.activities_position === 'bottom' || cfg.activities_position === 'menu' || cfg.activities_position === 'hidden'
    ? cfg.activities_position
    : 'top'
  state.buy_card_promise = createLocalized(cfg.buy_card_promise)
  state.product_tag_styles = Array.isArray(cfg.product_tag_styles)
    ? cfg.product_tag_styles.map((item) => ({
        tag: typeof item?.tag === 'string' ? item.tag : '',
        product_slug: typeof item?.product_slug === 'string' ? item.product_slug : '',
        style: parseTagStyle(item?.style),
        icon: parseTagIcon(item?.icon),
        icon_color: normalizeHex(item?.icon_color),
        text_color: normalizeHex(item?.text_color),
        description: createLocalized(item?.description),
      }))
    : []
  state.product_tutorial_links = Array.isArray(cfg.product_tutorial_links)
    ? cfg.product_tutorial_links.map((item: any) => ({
        product_slug: typeof item?.product_slug === 'string' ? item.product_slug : '',
        category_slug: typeof item?.category_slug === 'string' ? item.category_slug : '',
        tutorial_slug: typeof item?.tutorial_slug === 'string' ? item.tutorial_slug : '',
        title: createLocalized(item?.title),
        duration: typeof item?.duration === 'string' ? item.duration : '',
      }))
    : []
}

watch(
  () => props.modelValue,
  (val) => hydrate(val),
  { immediate: true },
)

const addTagStyle = () => {
  state.product_tag_styles.push({
    tag: '',
    product_slug: '',
    style: 'feature_solid',
    icon: '',
    icon_color: '',
    text_color: '',
    description: createLocalized(),
  })
}

const applyFeatureTrustPresets = () => {
  const presets: Array<Omit<ProductTagStyle, 'description'>> = [
    { tag: '自动直充', product_slug: '', style: 'feature_solid', icon: 'zap', icon_color: '#10b981', text_color: '' },
    { tag: '秒级开通', product_slug: '', style: 'feature_ring', icon: 'timer', icon_color: '#10b981', text_color: '' },
    { tag: '失败全额退款', product_slug: '', style: 'feature_solid', icon: 'shield_check', icon_color: '#10b981', text_color: '' },
  ]
  for (const preset of presets) {
    if (state.product_tag_styles.length >= 30) break
    const exists = state.product_tag_styles.some(
      (item) => item.tag.trim() === preset.tag && item.product_slug.trim() === '',
    )
    if (!exists) {
      state.product_tag_styles.push({ ...preset, description: createLocalized() })
    }
  }
}

const addTutorialLink = () => {
  state.product_tutorial_links.push({
    product_slug: '',
    category_slug: '',
    tutorial_slug: '',
    title: createLocalized(),
    duration: '',
  })
}

const removeTutorialLink = (index: number) => {
  state.product_tutorial_links.splice(index, 1)
}

const buildCatalogPayload = (): Record<string, unknown> => {
  const pinned = state.pinned_slugs_text
    .split(/[,，\s]+/)
    .map((s) => s.trim())
    .filter(Boolean)

  const maxP = Number(state.header_max_products || 4)
  const clampedMax = Number.isFinite(maxP) ? Math.min(6, Math.max(1, Math.floor(maxP))) : 4

  const payload: Record<string, unknown> = {
    default_product_slug: state.default_product_slug.trim(),
    header_max_products: clampedMax,
    pinned_product_slugs: pinned,
    show_all_products_entry: state.show_all_products_entry,
    hide_empty_categories: state.hide_empty_categories,
    // Retain the prior choice for stores that have not saved the new rebate settings yet.
    rebate_dock: props.modelValue.rebate_dock !== false,
    details_display_mode: state.details_display_mode === 'inline' ? 'inline' : 'drawer',
    activities_position: state.activities_position === 'bottom' || state.activities_position === 'menu' || state.activities_position === 'hidden'
      ? state.activities_position
      : 'top',
    product_tag_styles: state.product_tag_styles
      .filter((item) => item.tag.trim())
      .map((item) => {
        const entry: Record<string, unknown> = {
          tag: item.tag.trim(),
          product_slug: item.product_slug.trim(),
          style: item.style,
          description: { ...item.description },
        }
        if (item.icon) entry.icon = item.icon
        const iconColor = normalizeHex(item.icon_color)
        if (iconColor) entry.icon_color = iconColor
        const textColor = normalizeHex(item.text_color)
        if (textColor) entry.text_color = textColor
        return entry
      }),
  }

  const anyPromiseText = supportedLanguages.some((lang) => state.buy_card_promise[lang].trim() !== '')
  if (anyPromiseText) {
    payload.buy_card_promise = { ...state.buy_card_promise }
  }

  return payload
}

const buildSpotlightPayload = (): Record<string, unknown> => ({
  ...buildCatalogPayload(),
  product_tutorial_links: state.product_tutorial_links
    .map((item) => ({
      product_slug: item.product_slug.trim(),
      category_slug: item.category_slug.trim(),
      tutorial_slug: item.tutorial_slug.trim(),
      title: { ...item.title },
      duration: item.duration.trim(),
    }))
    .filter((item) => item.tutorial_slug && (item.product_slug || item.category_slug)),
})

defineExpose({ buildSpotlightPayload, buildCatalogPayload })
</script>

<template>
  <div :class="catalogOnly ? '' : 'rounded-xl border border-border bg-card'">
    <div v-if="!catalogOnly" class="border-b border-border bg-muted/40 px-6 py-4">
      <h2 class="text-lg font-semibold">{{ t('admin.settings.spotlight.title') }}</h2>
      <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.settings.spotlight.subtitle') }}</p>
    </div>

    <div class="space-y-6 px-6 py-6">
      <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
        <div class="space-y-2">
          <Label :for="`${prefix}-default-slug`">{{ t('admin.settings.spotlight.defaultProductSlug') }}</Label>
          <Input
            :id="`${prefix}-default-slug`"
            v-model="state.default_product_slug"
            :placeholder="t('admin.settings.spotlight.defaultProductSlugPlaceholder')"
          />
          <p class="text-xs text-muted-foreground">{{ t('admin.settings.spotlight.defaultProductSlugHint') }}</p>
        </div>

        <div class="space-y-2">
          <Label :for="`${prefix}-header-max`">{{ t('admin.settings.spotlight.headerMaxProducts') }}</Label>
          <Input
            :id="`${prefix}-header-max`"
            v-model.number="state.header_max_products"
            type="number"
            min="1"
            max="6"
          />
          <p class="text-xs text-muted-foreground">{{ t('admin.settings.spotlight.headerMaxProductsHint') }}</p>
        </div>

        <div class="space-y-2 md:col-span-2">
          <Label :for="`${prefix}-pinned-slugs`">{{ t('admin.settings.spotlight.pinnedSlugs') }}</Label>
          <Input
            :id="`${prefix}-pinned-slugs`"
            v-model="state.pinned_slugs_text"
            :placeholder="t('admin.settings.spotlight.pinnedSlugsPlaceholder')"
          />
          <p class="text-xs text-muted-foreground">{{ t('admin.settings.spotlight.pinnedSlugsHint') }}</p>
        </div>

        <div class="space-y-2 md:col-span-2">
          <Label :for="`${prefix}-promise`">{{ t('admin.settings.spotlight.buyCardPromise') }}</Label>
          <Input
            :id="`${prefix}-promise`"
            v-model="state.buy_card_promise[currentLang]"
            :placeholder="t('admin.settings.spotlight.buyCardPromisePlaceholder')"
            maxlength="160"
          />
          <p class="text-xs text-muted-foreground">{{ t('admin.settings.spotlight.buyCardPromiseHint') }}</p>
        </div>
      </div>

      <!-- Toggles & Details Display Mode -->
      <div class="grid grid-cols-1 gap-4 border-t border-border pt-5 md:grid-cols-2">
        <div class="flex items-center justify-between gap-3 rounded-lg border border-border p-3.5">
          <div>
            <Label :for="`${prefix}-show-all`" class="text-sm font-medium">{{ t('admin.settings.spotlight.showAllEntry') }}</Label>
            <p class="mt-0.5 text-xs text-muted-foreground">{{ t('admin.settings.spotlight.showAllEntryHint') }}</p>
          </div>
          <Switch :id="`${prefix}-show-all`" v-model="state.show_all_products_entry" />
        </div>

        <div class="flex items-center justify-between gap-3 rounded-lg border border-border p-3.5">
          <div>
            <Label :for="`${prefix}-hide-empty`" class="text-sm font-medium">{{ t('admin.settings.spotlight.hideEmptyCategories') }}</Label>
            <p class="mt-0.5 text-xs text-muted-foreground">{{ t('admin.settings.spotlight.hideEmptyCategoriesHint') }}</p>
          </div>
          <Switch :id="`${prefix}-hide-empty`" v-model="state.hide_empty_categories" />
        </div>

        <div class="space-y-2 rounded-lg border border-border p-3.5">
          <Label :for="`${prefix}-details-mode`" class="text-sm font-medium">{{ t('admin.settings.spotlight.detailsDisplayMode') }}</Label>
          <select
            :id="`${prefix}-details-mode`"
            v-model="state.details_display_mode"
            class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs outline-none focus-visible:border-ring"
          >
            <option value="drawer">{{ t('admin.settings.spotlight.detailsModeDrawer') }}</option>
            <option value="inline">{{ t('admin.settings.spotlight.detailsModeInline') }}</option>
          </select>
        </div>

        <div class="space-y-2 rounded-lg border border-border p-3.5">
          <Label :for="`${prefix}-activities-position`" class="text-sm font-medium">{{ t('admin.settings.spotlight.activitiesPosition') }}</Label>
          <select
            :id="`${prefix}-activities-position`"
            v-model="state.activities_position"
            class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs outline-none focus-visible:border-ring"
          >
            <option value="top">{{ t('admin.settings.spotlight.activitiesPositionTop') }}</option>
            <option value="bottom">{{ t('admin.settings.spotlight.activitiesPositionBottom') }}</option>
            <option value="menu">{{ t('admin.settings.spotlight.activitiesPositionMenu') }}</option>
            <option value="hidden">{{ t('admin.settings.spotlight.activitiesPositionHidden') }}</option>
          </select>
        </div>

        <div class="flex items-center justify-between gap-3 rounded-lg border border-border p-3.5 md:col-span-2">
          <p class="text-xs leading-relaxed text-muted-foreground">{{ t('admin.settings.spotlight.rebateDockHint') }}</p>
          <a :href="adminUrl('/affiliates/rebate-bar')" target="_blank" rel="noopener noreferrer"
            class="shrink-0 text-sm font-medium text-primary hover:underline">{{ t('admin.navItems.affiliateRebateBar') }}</a>
        </div>
      </div>

      <div class="space-y-3 border-t border-border pt-5">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="min-w-0 flex-1 basis-60">
            <h3 class="text-sm font-semibold">{{ t('admin.settings.spotlight.tagStyles') }}</h3>
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.settings.spotlight.tagStylesHint') }}</p>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              data-apply-feature-presets
              :disabled="state.product_tag_styles.length >= 30"
              @click="applyFeatureTrustPresets"
            >
              {{ t('admin.settings.spotlight.applyFeaturePreset') }}
            </Button>
            <Button type="button" variant="outline" size="sm" :disabled="state.product_tag_styles.length >= 30" @click="addTagStyle">
              {{ t('admin.settings.spotlight.addTagStyle') }}
            </Button>
          </div>
        </div>
        <div
          v-for="(item, idx) in state.product_tag_styles"
          :key="`sp-tag-${idx}`"
          class="space-y-3 rounded-lg border border-border bg-muted/15 p-4"
        >
          <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
            <div class="space-y-1">
              <Label :for="`${prefix}-tag-name-${idx}`" class="text-xs">{{ t('admin.settings.spotlight.tagName') }}</Label>
              <Input :id="`${prefix}-tag-name-${idx}`" v-model="item.tag" maxlength="64" />
            </div>
            <div class="space-y-1">
              <Label :for="`${prefix}-tag-product-${idx}`" class="text-xs">{{ t('admin.settings.spotlight.productSlug') }}</Label>
              <Input :id="`${prefix}-tag-product-${idx}`" v-model="item.product_slug" maxlength="120" />
            </div>
            <div class="space-y-1">
              <Label :for="`${prefix}-tag-style-${idx}`" class="text-xs">{{ t('admin.settings.spotlight.tagStyle') }}</Label>
              <select
                :id="`${prefix}-tag-style-${idx}`"
                v-model="item.style"
                class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs focus-visible:border-ring"
              >
                <option value="feature_solid">{{ t('admin.settings.spotlight.tagFeatureSolid') }}</option>
                <option value="feature_ring">{{ t('admin.settings.spotlight.tagFeatureRing') }}</option>
                <option value="feature_outline">{{ t('admin.settings.spotlight.tagFeatureOutline') }}</option>
                <option value="benefit">{{ t('admin.settings.spotlight.tagBenefit') }}</option>
                <option value="restriction">{{ t('admin.settings.spotlight.tagRestriction') }}</option>
                <option value="neutral">{{ t('admin.settings.spotlight.tagNeutral') }}</option>
                <option value="pill_soft">{{ t('admin.settings.spotlight.tagPillSoft') }}</option>
                <option value="pill_solid">{{ t('admin.settings.spotlight.tagPillSolid') }}</option>
              </select>
            </div>
            <div class="space-y-1">
              <Label :for="`${prefix}-tag-icon-${idx}`" class="text-xs">{{ t('admin.settings.spotlight.tagIcon') }}</Label>
              <select
                :id="`${prefix}-tag-icon-${idx}`"
                v-model="item.icon"
                class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs focus-visible:border-ring"
              >
                <option value="">{{ t('admin.settings.spotlight.tagIconAuto') }}</option>
                <option value="zap">{{ t('admin.settings.spotlight.tagIconZap') }}</option>
                <option value="timer">{{ t('admin.settings.spotlight.tagIconTimer') }}</option>
                <option value="shield_check">{{ t('admin.settings.spotlight.tagIconShieldCheck') }}</option>
                <option value="tag">{{ t('admin.settings.spotlight.tagIconTag') }}</option>
                <option value="check_circle">{{ t('admin.settings.spotlight.tagIconCheckCircle') }}</option>
                <option value="sparkles">{{ t('admin.settings.spotlight.tagIconSparkles') }}</option>
                <option value="flame">{{ t('admin.settings.spotlight.tagIconFlame') }}</option>
                <option value="crown">{{ t('admin.settings.spotlight.tagIconCrown') }}</option>
                <option value="headphones">{{ t('admin.settings.spotlight.tagIconHeadphones') }}</option>
                <option value="lock">{{ t('admin.settings.spotlight.tagIconLock') }}</option>
                <option value="none">{{ t('admin.settings.spotlight.tagIconNone') }}</option>
              </select>
            </div>
            <div class="flex items-end gap-2">
              <div class="flex-1 space-y-1">
                <Label :for="`${prefix}-tag-description-${idx}`" class="text-xs">{{ t('admin.settings.spotlight.tagDescription') }}</Label>
                <Input :id="`${prefix}-tag-description-${idx}`" v-model="item.description[currentLang]" maxlength="160" />
              </div>
              <Button
                type="button" variant="ghost" size="sm" class="text-destructive"
                :aria-label="t('admin.settings.spotlight.removeTagStyle')" @click="state.product_tag_styles.splice(idx, 1)"
              >×</Button>
            </div>
          </div>

          <div class="grid gap-3 border-t border-border/60 pt-3 sm:grid-cols-2 xl:grid-cols-3">
            <!-- Icon / Accent Color -->
            <div class="space-y-1.5">
              <div class="flex items-center justify-between gap-2">
                <Label :for="`${prefix}-tag-icon-color-${idx}`" class="text-xs">{{ t('admin.settings.spotlight.tagIconColor') }}</Label>
                <button
                  v-if="item.icon_color"
                  type="button"
                  class="text-[11px] text-muted-foreground hover:text-foreground"
                  @click="item.icon_color = ''"
                >
                  {{ t('admin.settings.spotlight.tagColorReset') }}
                </button>
              </div>
              <div class="flex items-center gap-2">
                <input
                  type="color"
                  :value="item.icon_color || defaultAccentForStyle(item.style)"
                  class="h-8 w-9 shrink-0 cursor-pointer rounded border border-input bg-background p-0.5"
                  @input="item.icon_color = ($event.target as HTMLInputElement).value"
                />
                <Input
                  :id="`${prefix}-tag-icon-color-${idx}`"
                  v-model="item.icon_color"
                  maxlength="7"
                  class="h-8 font-mono text-xs"
                  :placeholder="t('admin.settings.spotlight.tagColorDefault')"
                />
              </div>
              <div class="flex flex-wrap items-center gap-1.5">
                <button
                  v-for="swatch in colorSwatches"
                  :key="`ic-${idx}-${swatch}`"
                  type="button"
                  class="size-4 rounded-full border border-black/15 transition-transform hover:scale-110"
                  :style="{ backgroundColor: swatch }"
                  :aria-label="swatch"
                  @click="item.icon_color = swatch"
                />
              </div>
            </div>

            <!-- Separate Text Color -->
            <div class="space-y-1.5">
              <div class="flex items-center justify-between gap-2">
                <Label :for="`${prefix}-tag-text-color-${idx}`" class="text-xs">{{ t('admin.settings.spotlight.tagTextColor') }}</Label>
                <button
                  v-if="item.text_color"
                  type="button"
                  class="text-[11px] text-muted-foreground hover:text-foreground"
                  @click="item.text_color = ''"
                >
                  {{ t('admin.settings.spotlight.tagColorReset') }}
                </button>
              </div>
              <div class="flex items-center gap-2">
                <input
                  type="color"
                  :value="item.text_color || '#1d1d1f'"
                  class="h-8 w-9 shrink-0 cursor-pointer rounded border border-input bg-background p-0.5"
                  @input="item.text_color = ($event.target as HTMLInputElement).value"
                />
                <Input
                  :id="`${prefix}-tag-text-color-${idx}`"
                  v-model="item.text_color"
                  maxlength="7"
                  class="h-8 font-mono text-xs"
                  :placeholder="t('admin.settings.spotlight.tagColorDefault')"
                />
              </div>
              <div class="flex flex-wrap items-center gap-1.5">
                <button
                  v-for="swatch in colorSwatches"
                  :key="`tc-${idx}-${swatch}`"
                  type="button"
                  class="size-4 rounded-full border border-black/15 transition-transform hover:scale-110"
                  :style="{ backgroundColor: swatch }"
                  :aria-label="swatch"
                  @click="item.text_color = swatch"
                />
              </div>
            </div>

            <!-- Live Mini Preview -->
            <div class="flex flex-col justify-between gap-1.5 sm:col-span-2 xl:col-span-1">
              <span class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.spotlight.tagPreview') }}</span>
              <div class="flex min-h-10 items-center justify-center rounded-lg border border-dashed border-border bg-background px-3 py-1.5">
                <span
                  v-if="isFeatureStyle(item.style)"
                  class="inline-flex items-center gap-1.5 text-xs font-semibold"
                  :style="item.text_color ? { color: item.text_color } : undefined"
                >
                  <span
                    v-if="previewIconComponent(item) && item.style === 'feature_solid'"
                    class="grid size-5 shrink-0 place-items-center rounded-full text-white"
                    :style="{ backgroundColor: previewAccent(item) }"
                  >
                    <component :is="previewIconComponent(item)" class="size-3" />
                  </span>
                  <span
                    v-else-if="previewIconComponent(item) && item.style === 'feature_ring'"
                    class="grid size-5 shrink-0 place-items-center rounded-full border"
                    :style="{
                      color: previewAccent(item),
                      borderColor: `${previewAccent(item)}55`,
                      backgroundColor: `${previewAccent(item)}1a`,
                    }"
                  >
                    <component :is="previewIconComponent(item)" class="size-3" />
                  </span>
                  <component
                    :is="previewIconComponent(item)"
                    v-else-if="previewIconComponent(item)"
                    class="size-3.5 shrink-0"
                    :style="{ color: previewAccent(item) }"
                  />
                  <span>{{ item.tag || t('admin.settings.spotlight.tagName') }}</span>
                </span>
                <span
                  v-else-if="item.style === 'pill_solid'"
                  class="inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-semibold"
                  :style="{
                    backgroundColor: previewAccent(item),
                    color: item.text_color || '#ffffff',
                  }"
                >
                  <component :is="previewIconComponent(item)" v-if="previewIconComponent(item)" class="size-3 shrink-0" />
                  <span>{{ item.tag || t('admin.settings.spotlight.tagName') }}</span>
                </span>
                <span
                  v-else
                  class="inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-xs font-semibold"
                  :style="{
                    color: item.text_color || (item.style === 'neutral' ? undefined : previewAccent(item)),
                    borderColor: item.style === 'neutral' && !item.icon_color ? undefined : `${previewAccent(item)}44`,
                    backgroundColor: item.style === 'neutral' && !item.icon_color ? undefined : `${previewAccent(item)}14`,
                  }"
                >
                  <component
                    :is="previewIconComponent(item)"
                    v-if="previewIconComponent(item)"
                    class="size-3 shrink-0"
                    :style="item.icon_color ? { color: item.icon_color } : undefined"
                  />
                  <span>{{ item.tag || t('admin.settings.spotlight.tagName') }}</span>
                </span>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Tutorial Links -->
      <div v-if="!catalogOnly" class="space-y-3 border-t border-border pt-5">
        <div class="flex items-center justify-between gap-3">
          <div>
            <h3 class="text-sm font-semibold">{{ t('admin.settings.spotlight.tutorialLinksTitle') }}</h3>
            <p class="mt-0.5 text-xs text-muted-foreground">{{ t('admin.settings.spotlight.tutorialLinksHint') }}</p>
          </div>
          <Button type="button" variant="outline" size="sm" :disabled="state.product_tutorial_links.length >= 30" @click="addTutorialLink">
            {{ t('admin.settings.spotlight.addTutorialLink') }}
          </Button>
        </div>

        <div
          v-for="(item, idx) in state.product_tutorial_links"
          :key="`sp-tut-${idx}`"
          class="grid grid-cols-1 gap-3 rounded-lg border border-border p-4 md:grid-cols-5"
        >
          <div class="space-y-1">
            <Label class="text-xs">{{ t('admin.settings.spotlight.productSlug') }}</Label>
            <Input v-model="item.product_slug" maxlength="120" />
          </div>
          <div class="space-y-1">
            <Label class="text-xs">{{ t('admin.settings.spotlight.categorySlug') }}</Label>
            <Input v-model="item.category_slug" maxlength="120" />
          </div>
          <div class="space-y-1">
            <Label class="text-xs">{{ t('admin.settings.spotlight.tutorialSlug') }}</Label>
            <Input v-model="item.tutorial_slug" maxlength="80" />
          </div>
          <div class="space-y-1">
            <Label class="text-xs">{{ t('admin.settings.spotlight.tutorialTitle') }}</Label>
            <Input v-model="item.title[currentLang]" maxlength="160" :placeholder="t('admin.settings.spotlight.tutorialTitlePlaceholder')" />
          </div>
          <div class="flex items-end gap-2">
            <div class="flex-1 space-y-1">
              <Label class="text-xs">{{ t('admin.settings.spotlight.tutorialDuration') }}</Label>
              <Input v-model="item.duration" maxlength="24" />
            </div>
            <Button type="button" variant="ghost" size="sm" class="text-destructive" @click="removeTutorialLink(idx)">
              ×
            </Button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
