<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useLocalized } from '@/composables/useProduct'
import { getImageUrl } from '@/utils/image'
import SpotlightStage from '../../spotlight/components/SpotlightStage.vue'
import SpotlightProductHeader from '../../spotlight/components/SpotlightProductHeader.vue'
import { buildSpotlightStagePagination, type SpotlightSkuSlide, type SpotlightAccentTheme } from '../../spotlight/utils/spotlightShowcase'
import { resolveSpotlightTags } from '../../spotlight/utils/spotlightProductTags'
import { readAuroraConfig } from '../utils/auroraConfig'
import { parseProductHighlights } from '../utils/productHighlights'

const props = defineProps<{
  product: any
  slides: SpotlightSkuSlide[]
  index: number
  region: string
  price: string
  quote: string
  direct: boolean
  images: string[]
  stock: string
  fulfillment: string
  affiliateRate: number | null
  copyLink?: () => Promise<boolean>
}>()
const image = defineModel<string>('image', { required: true })
const emit = defineEmits<{ slide: [index: number] }>()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const app = useAppStore()
const title = computed(() => getLocalizedText(props.product.title))
const description = computed(() => getLocalizedText(props.product.description))
const highlights = computed(() => parseProductHighlights(description.value, 6))
const slide = computed(() => props.slides[props.index])
const heading = computed(() => {
  const spec = slide.value?.specTitle
  if (!props.direct || !spec) return title.value
  if (slide.value?.group === 'credits') return t('hostedRecharge.credits')
  return spec.toLowerCase().includes(title.value.toLowerCase()) ? spec : [title.value, spec].join(' ')
})
const tags = computed(() => resolveSpotlightTags(
  props.product.tags, props.product.slug, readAuroraConfig(app.config).product_tag_styles, getLocalizedText,
  { newOnly: t('spotlight.productHeader.newOnly'), instant: t('spotlight.productHeader.instant') }, description.value,
))
const accent: SpotlightAccentTheme = {
  id: 'aurora', accent: 'var(--au-brand)', accentDark: 'var(--au-brand)', accentSoft: 'var(--au-brand-soft)',
  accentSoftDark: 'var(--au-brand-soft)', halo: 'radial-gradient(ellipse, var(--au-brand-glow), transparent 68%)',
  cardGradient: 'radial-gradient(ellipse 96% 114% at 0% -5%, #101944 25%, #212b69 67%, #4952ba 80%, #6edcfa 86%, #878bfa 92%, transparent 100%), linear-gradient(118deg, #262161, var(--au-btn-from) 45%, #a38afb 76%, var(--au-btn-to))',
  cardSheen: 'linear-gradient(122deg, transparent 32%, #ffffff08 48%, #ffffff2a 63%, transparent 75%)',
  cardRim: '#ffffff38', cardInk: '#fff', cardMuted: '#f3f4ff', cardBadgeBg: '#10143e66', cardSurfaceHex: '#151f50',
}
const step = (n: number) => emit('slide', (props.index + n + props.slides.length) % props.slides.length)
</script>

<template>
  <section class="au-product-stage min-w-0" @keydown.left.prevent="step(-1)" @keydown.right.prevent="step(1)">
    <div class="min-w-0">
      <p v-if="direct" class="mb-3 hidden items-center gap-2 text-xs font-semibold text-primary lg:flex">
        <span class="size-2 rounded-full bg-emerald-500 ring-4 ring-emerald-500/10" />{{ t('spotlight.stage.recharge') }}
      </p>
      <SpotlightProductHeader :key="product.id" :product-id="product.id" :tags="[]" :title="heading"
        :subtitle="highlights.summary" :fulfillment-label="direct ? undefined : fulfillment"
        :stock-label="product.stock_status !== 'in_stock' ? stock : undefined"
        :sold-out="product.stock_status === 'out_of_stock'" :affiliate-rate="affiliateRate" :copy-affiliate-link="copyLink" />
    </div>
    <SpotlightStage
      :stage-key="product.slug + ':' + (slide?.key || product.id)" :product-title="title" :brand-name="title"
      :spec-title="slide?.specTitle || title" :sublabel="slide?.sublabel" :period="slide?.period"
      :credit="slide?.group === 'credits'" :region-label="region" :price-label="price" :quote-label="quote"
      :logo-src="image || getImageUrl(product.category?.icon || '')" :accent="accent"
      :total-slides="slides.length" :pagination="buildSpotlightStagePagination(slides, index, title)"
      :tags="tags" :show-fulfillment-steps="direct" :footer-config="product.stage_footer_config"
      :mobile-card-transition="product.mobile_card_transition"
      @select-dot="emit('slide', $event)" @prev="step(-1)" @next="step(1)" />
    <div class="au-stage-links flex flex-wrap items-center gap-x-4 text-xs font-semibold text-primary">
      <slot />
    </div>
    <div v-if="images.length > 1" class="col-span-full flex gap-2 overflow-x-auto py-1">
      <button v-for="(src, i) in images" :key="src" type="button" class="size-11 shrink-0 rounded-xl border bg-card p-1.5"
        :aria-label="t('spotlight.stage.switchImage', { n: i + 1 })" :aria-pressed="image === src"
        :class="image === src ? 'border-primary' : 'border-border'" @click="image = src">
        <img v-adaptive-icon :src="src" alt="" class="size-full object-contain" />
      </button>
    </div>
  </section>
</template>

<style scoped>
.au-product-stage :deep(h1) { font-size: clamp(1.875rem,3.5vw,2.75rem); font-weight: 800; white-space: normal; overflow-wrap: anywhere; }
.au-product-stage :deep(.sp-pass-card)::before {
  content: ''; position: absolute; inset: 0; pointer-events: none;
  background: repeating-radial-gradient(ellipse 100% 110% at 0% -8%, transparent 0 2px, #fff5 2.4px, transparent 3px);
  mask-image: radial-gradient(ellipse 100% 110% at 0% -8%, transparent 65%, black 94%, transparent 112%);
}
@media (max-width: 1023px) {
  .au-product-stage:has(.is-mobile-compressed) { display: grid; grid-template-columns: minmax(0, 1fr) 110px; column-gap: 8px; align-items: center; }
  .au-product-stage:has(.is-mobile-compressed) :deep(.sp-stage-visual) { grid-area: 1/2/3/3; }
  .au-product-stage:has(.is-mobile-compressed) :deep(.product-flags + p) { display: none; }
  .au-product-stage :deep(h1) { font-size: clamp(1.25rem, 5.8vw, 1.625rem); }
  .au-stage-links { gap: 0 10px; }
}
</style>
