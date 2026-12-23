<script setup lang="ts">
import { reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { adminUrl } from '@/utils/adminBase'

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

interface ProductTagStyle {
  tag: string
  product_slug: string
  style: 'neutral' | 'restriction' | 'benefit'
  description: LocalizedField
}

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
}>()

const { t } = useI18n()

const state = reactive({
  default_product_slug: '',
  header_max_products: 4,
  pinned_slugs_text: '',
  show_all_products_entry: true,
  hide_empty_categories: true,
  details_display_mode: 'drawer' as 'drawer' | 'inline',
  activities_position: 'top' as 'top' | 'bottom' | 'hidden',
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
  state.activities_position = cfg.activities_position === 'bottom' || cfg.activities_position === 'hidden'
    ? cfg.activities_position
    : 'top'
  state.buy_card_promise = createLocalized(cfg.buy_card_promise)
  state.product_tag_styles = Array.isArray(cfg.product_tag_styles)
    ? cfg.product_tag_styles.map((item) => ({
        tag: typeof item?.tag === 'string' ? item.tag : '',
        product_slug: typeof item?.product_slug === 'string' ? item.product_slug : '',
        style: item?.style === 'restriction' || item?.style === 'benefit' ? item.style : 'neutral',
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
  state.product_tag_styles.push({ tag: '', product_slug: '', style: 'neutral', description: createLocalized() })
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

const buildSpotlightPayload = (): Record<string, unknown> => {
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
    activities_position: state.activities_position === 'bottom' || state.activities_position === 'hidden'
      ? state.activities_position
      : 'top',
    product_tag_styles: state.product_tag_styles
      .filter((item) => item.tag.trim())
      .map((item) => ({
        tag: item.tag.trim(),
        product_slug: item.product_slug.trim(),
        style: item.style,
        description: { ...item.description },
      })),
    product_tutorial_links: state.product_tutorial_links
      .map((item) => ({
        product_slug: item.product_slug.trim(),
        category_slug: item.category_slug.trim(),
        tutorial_slug: item.tutorial_slug.trim(),
        title: { ...item.title },
        duration: item.duration.trim(),
      }))
      .filter((item) => item.tutorial_slug && (item.product_slug || item.category_slug)),
  }

  const anyPromiseText = supportedLanguages.some((lang) => state.buy_card_promise[lang].trim() !== '')
  if (anyPromiseText) {
    payload.buy_card_promise = { ...state.buy_card_promise }
  }

  return payload
}

defineExpose({ buildSpotlightPayload })
</script>

<template>
  <div class="rounded-xl border border-border bg-card">
    <div class="border-b border-border bg-muted/40 px-6 py-4">
      <h2 class="text-lg font-semibold">{{ t('admin.settings.spotlight.title') }}</h2>
      <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.settings.spotlight.subtitle') }}</p>
    </div>

    <div class="space-y-6 px-6 py-6">
      <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
        <div class="space-y-2">
          <Label for="sp-default-slug">{{ t('admin.settings.spotlight.defaultProductSlug') }}</Label>
          <Input
            id="sp-default-slug"
            v-model="state.default_product_slug"
            :placeholder="t('admin.settings.spotlight.defaultProductSlugPlaceholder')"
          />
          <p class="text-xs text-muted-foreground">{{ t('admin.settings.spotlight.defaultProductSlugHint') }}</p>
        </div>

        <div class="space-y-2">
          <Label for="sp-header-max">{{ t('admin.settings.spotlight.headerMaxProducts') }}</Label>
          <Input
            id="sp-header-max"
            v-model.number="state.header_max_products"
            type="number"
            min="1"
            max="6"
          />
          <p class="text-xs text-muted-foreground">{{ t('admin.settings.spotlight.headerMaxProductsHint') }}</p>
        </div>

        <div class="space-y-2 md:col-span-2">
          <Label for="sp-pinned-slugs">{{ t('admin.settings.spotlight.pinnedSlugs') }}</Label>
          <Input
            id="sp-pinned-slugs"
            v-model="state.pinned_slugs_text"
            :placeholder="t('admin.settings.spotlight.pinnedSlugsPlaceholder')"
          />
          <p class="text-xs text-muted-foreground">{{ t('admin.settings.spotlight.pinnedSlugsHint') }}</p>
        </div>

        <div class="space-y-2 md:col-span-2">
          <Label for="sp-promise">{{ t('admin.settings.spotlight.buyCardPromise') }}</Label>
          <Input
            id="sp-promise"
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
            <Label for="sp-show-all" class="text-sm font-medium">{{ t('admin.settings.spotlight.showAllEntry') }}</Label>
            <p class="mt-0.5 text-xs text-muted-foreground">{{ t('admin.settings.spotlight.showAllEntryHint') }}</p>
          </div>
          <Switch id="sp-show-all" v-model="state.show_all_products_entry" />
        </div>

        <div class="flex items-center justify-between gap-3 rounded-lg border border-border p-3.5">
          <div>
            <Label for="sp-hide-empty" class="text-sm font-medium">{{ t('admin.settings.spotlight.hideEmptyCategories') }}</Label>
            <p class="mt-0.5 text-xs text-muted-foreground">{{ t('admin.settings.spotlight.hideEmptyCategoriesHint') }}</p>
          </div>
          <Switch id="sp-hide-empty" v-model="state.hide_empty_categories" />
        </div>

        <div class="space-y-2 rounded-lg border border-border p-3.5">
          <Label for="sp-details-mode" class="text-sm font-medium">{{ t('admin.settings.spotlight.detailsDisplayMode') }}</Label>
          <select
            id="sp-details-mode"
            v-model="state.details_display_mode"
            class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs outline-none focus-visible:border-ring"
          >
            <option value="drawer">{{ t('admin.settings.spotlight.detailsModeDrawer') }}</option>
            <option value="inline">{{ t('admin.settings.spotlight.detailsModeInline') }}</option>
          </select>
        </div>

        <div class="space-y-2 rounded-lg border border-border p-3.5">
          <Label for="sp-activities-position" class="text-sm font-medium">{{ t('admin.settings.spotlight.activitiesPosition') }}</Label>
          <select
            id="sp-activities-position"
            v-model="state.activities_position"
            class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs outline-none focus-visible:border-ring"
          >
            <option value="top">{{ t('admin.settings.spotlight.activitiesPositionTop') }}</option>
            <option value="bottom">{{ t('admin.settings.spotlight.activitiesPositionBottom') }}</option>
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
          <Button type="button" variant="outline" size="sm" :disabled="state.product_tag_styles.length >= 30" @click="addTagStyle">
            {{ t('admin.settings.spotlight.addTagStyle') }}
          </Button>
        </div>
        <div
          v-for="(item, idx) in state.product_tag_styles"
          :key="`sp-tag-${idx}`"
          class="grid gap-3 rounded-lg border border-border p-4 sm:grid-cols-2 xl:grid-cols-5"
        >
          <div class="space-y-1">
            <Label :for="`sp-tag-name-${idx}`" class="text-xs">{{ t('admin.settings.spotlight.tagName') }}</Label>
            <Input :id="`sp-tag-name-${idx}`" v-model="item.tag" maxlength="64" />
          </div>
          <div class="space-y-1">
            <Label :for="`sp-tag-product-${idx}`" class="text-xs">{{ t('admin.settings.spotlight.productSlug') }}</Label>
            <Input :id="`sp-tag-product-${idx}`" v-model="item.product_slug" maxlength="120" />
          </div>
          <div class="space-y-1">
            <Label :for="`sp-tag-style-${idx}`" class="text-xs">{{ t('admin.settings.spotlight.tagStyle') }}</Label>
            <select
              :id="`sp-tag-style-${idx}`"
              v-model="item.style"
              class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs focus-visible:border-ring"
            >
              <option value="neutral">{{ t('admin.settings.spotlight.tagNeutral') }}</option>
              <option value="restriction">{{ t('admin.settings.spotlight.tagRestriction') }}</option>
              <option value="benefit">{{ t('admin.settings.spotlight.tagBenefit') }}</option>
            </select>
          </div>
          <div class="flex items-end gap-2 xl:col-span-2">
            <div class="flex-1 space-y-1">
              <Label :for="`sp-tag-description-${idx}`" class="text-xs">{{ t('admin.settings.spotlight.tagDescription') }}</Label>
              <Input :id="`sp-tag-description-${idx}`" v-model="item.description[currentLang]" maxlength="160" />
            </div>
            <Button
              type="button" variant="ghost" size="sm" class="text-destructive"
              :aria-label="t('admin.settings.spotlight.removeTagStyle')" @click="state.product_tag_styles.splice(idx, 1)"
            >×</Button>
          </div>
        </div>
      </div>

      <!-- Tutorial Links -->
      <div class="space-y-3 border-t border-border pt-5">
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
