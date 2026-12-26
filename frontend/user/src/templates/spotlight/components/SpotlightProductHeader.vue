<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { refAutoReset } from '@vueuse/core'
import { Check, ChevronDown, Info, Link2, Tag, Zap } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import type { SpotlightProductTag } from '../utils/spotlightProductTags'
import ProductReviews from '../../../components/review/ProductReviews.vue'

const props = defineProps<{
  productId: number
  title: string
  compact?: boolean
  subtitle?: string
  fulfillmentLabel?: string
  stockLabel?: string
  soldOut: boolean
  tags: SpotlightProductTag[]
  copyAffiliateLink?: () => Promise<boolean>
  affiliateRate: number | null
}>()

const { t } = useI18n()
const noteId = useId()
const expanded = ref('')
const activeTag = computed(() => props.tags.find((tag) => tag.name === expanded.value && tag.description))
const showAffiliate = computed(() => Boolean(props.copyAffiliateLink) && (props.affiliateRate ?? 0) > 0)
const shareLabel = computed(() => {
  const action = t('productDetail.copyAffiliateLink')
  const rate = t('productDetail.affiliateRateHint', { rate: props.affiliateRate })
  return `${action} · ${rate}`
})
const copied = refAutoReset(false, 2000)
const copying = ref(false)

watch([() => props.affiliateRate, () => props.copyAffiliateLink], () => { copied.value = false })

async function copyLink() {
  if (!props.copyAffiliateLink || copying.value) return
  copying.value = true
  try {
    copied.value = await props.copyAffiliateLink()
  } finally {
    copying.value = false
  }
}
</script>

<template>
  <div @keydown.esc="expanded = ''">
    <div v-if="tags.length" class="product-flags mb-2.5 flex flex-wrap items-center gap-1.5 sm:mb-3 sm:gap-2">
      <component
        :is="tag.description ? 'button' : 'span'"
        v-for="tag in tags"
        :key="tag.name"
        :type="tag.description ? 'button' : undefined"
        class="product-tag"
        :class="tag.style"
        :aria-expanded="tag.description ? expanded === tag.name : undefined"
        :aria-controls="tag.description ? noteId : undefined"
        @click="tag.description && (expanded = expanded === tag.name ? '' : tag.name)"
      >
        <Tag v-if="tag.style === 'restriction'" class="tag-icon" aria-hidden="true" :stroke-width="2.5" />
        <Zap v-else-if="tag.style === 'benefit'" class="tag-icon" fill="currentColor" aria-hidden="true" />
        {{ tag.label }}
        <ChevronDown v-if="tag.description" class="chevron" aria-hidden="true" :stroke-width="3" />
      </component>
      <button
        v-if="showAffiliate"
        type="button"
        class="affiliate ml-auto"
        :class="{ copied }"
        :aria-label="copied ? t('spotlight.productHeader.copied') : shareLabel"
        :aria-busy="copying"
        @click="copyLink"
      >
        <template v-if="copied">
          <Check aria-hidden="true" :stroke-width="3" />
          {{ t('spotlight.productHeader.copied') }}
        </template>
        <template v-else>
          <Link2 aria-hidden="true" />
          <span class="commission">{{ t('spotlight.productHeader.commission') }}</span>
          <span class="commission-short">{{ t('spotlight.productHeader.commissionShort') }}</span>
          <span class="tabular-nums">{{ affiliateRate }}%</span>
          <span class="copy-hint" aria-hidden="true">{{ t('spotlight.productHeader.copyHint') }}</span>
        </template>
      </button>
      <span class="sr-only" role="status">{{ copied ? t('spotlight.productHeader.copied') : '' }}</span>
    </div>

    <div class="product-flags flex flex-wrap items-center gap-x-3 gap-y-1.5">
      <h1 :title="title" class="min-w-0 text-[26px] font-semibold leading-[1.12] tracking-[-0.035em] text-foreground sm:text-[32px]" :class="compact ? 'max-lg:sr-only [overflow-wrap:anywhere]' : 'truncate'">
        {{ title }}
      </h1>
      <span v-if="fulfillmentLabel" class="mt-0.5 inline-flex items-center gap-1.5 rounded-full bg-[var(--sp-bg-subtle)] px-2 py-1 text-xs font-medium leading-tight text-[var(--sp-ink-2)]">
        <span class="size-1.5 rounded-full bg-[var(--sp-emerald)]" />
        {{ fulfillmentLabel }}
      </span>
      <span
        v-if="stockLabel"
        class="inline-flex items-center rounded-full px-2.5 py-0.5 text-[11px] font-medium"
        :class="soldOut ? 'bg-destructive/10 text-destructive' : 'bg-amber-500/12 text-amber-700 dark:text-amber-300'"
      >
        {{ stockLabel }}
      </span>
      <slot name="header-right" />
      <button
        v-if="!tags.length && showAffiliate && !$slots['header-right']"
        type="button"
        class="affiliate ml-auto"
        :class="{ copied }"
        :aria-label="copied ? t('spotlight.productHeader.copied') : shareLabel"
        :aria-busy="copying"
        @click="copyLink"
      >
        <template v-if="copied">
          <Check aria-hidden="true" :stroke-width="3" />
          {{ t('spotlight.productHeader.copied') }}
        </template>
        <template v-else>
          <Link2 aria-hidden="true" />
          <span class="commission">{{ t('spotlight.productHeader.commission') }}</span>
          <span class="commission-short">{{ t('spotlight.productHeader.commissionShort') }}</span>
          <span class="tabular-nums">{{ affiliateRate }}%</span>
          <span class="copy-hint" aria-hidden="true">{{ t('spotlight.productHeader.copyHint') }}</span>
        </template>
      </button>
      <span v-if="!tags.length" class="sr-only" role="status">{{ copied ? t('spotlight.productHeader.copied') : '' }}</span>
    </div>
    <ProductReviews :product-id="productId" :title="title" />
    <p v-if="subtitle" :title="subtitle" class="mt-1.5 text-[13px] leading-relaxed text-[var(--sp-ink-2)]" :class="{ 'max-lg:hidden': compact }">
      {{ subtitle }}
    </p>
    <div v-show="activeTag" :id="noteId" class="tag-note mt-3 flex items-start gap-2 rounded-xl border p-2.5 text-[13px] leading-5 [overflow-wrap:anywhere]" :class="activeTag?.style">
      <Info class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      {{ activeTag?.description }}
    </div>
  </div>
</template>

<style scoped>
.product-flags {
  container-type: inline-size;
}
.product-tag, .affiliate {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  max-width: 100%;
  padding: 3px 9px;
  min-height: 25px;
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1.25;
  overflow-wrap: anywhere;
}
.product-tag { border-radius: 999px; }
button::before { content: ''; position: absolute; inset: -3px 0; }
button:focus-visible { outline: 2px solid currentColor; outline-offset: 3px; }
button.product-tag { padding-right: 7px; cursor: pointer; }
button.product-tag:hover { filter: brightness(1.05); }
.tag-icon, .affiliate svg { width: 13px; height: 13px; flex: none; }
.chevron { width: 13px; height: 13px; flex: none; transition: transform 160ms ease; }
[aria-expanded="true"] .chevron { transform: rotate(180deg); }

.product-tag.restriction {
  background: rgba(220, 38, 38, 0.08);
  color: #b91c1c;
  border: 1px solid rgba(220, 38, 38, 0.22);
  box-shadow: none;
}
.tag-note.restriction { background: #fff5ec; color: #963807; border-color: #ffdfc5; }
.benefit { color: #047857; background: rgba(16, 185, 129, 0.1); border: 1px solid rgba(16, 185, 129, 0.24); }
.neutral {
  color: var(--sp-ink-2);
  background: var(--sp-bg-subtle);
  border: 1px solid var(--sp-line);
}
.affiliate {
  color: var(--sp-ink-2);
  padding-inline: 0;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: color 150ms ease;
}
.affiliate.copied { color: var(--sp-emerald); }
.commission-short { display: none; }
.copy-hint {
  position: absolute;
  z-index: 10;
  right: 0;
  bottom: calc(100% + 10px);
  border-radius: 8px;
  padding: 9px 12px;
  color: white;
  background: #252532;
  box-shadow: 0 5px 16px #0002;
  font-size: 12px;
  font-weight: 500;
  width: max-content;
  max-width: 100cqw;
  opacity: 0;
  pointer-events: none;
  transition: opacity 130ms;
}
.copy-hint::after {
  content: '';
  position: absolute;
  top: 100%;
  right: 24px;
  border: 5px solid transparent;
  border-top-color: #252532;
}
@media (hover: hover) {
  .affiliate:hover .copy-hint { opacity: 1; transition-delay: 250ms; }
  .affiliate:not(.copied):hover { color: var(--sp-ink); }
}
.affiliate:focus-visible .copy-hint { opacity: 1; }

.dark .product-tag.restriction {
  background: rgba(248, 113, 113, 0.14);
  color: #fca5a5;
  border-color: rgba(248, 113, 113, 0.28);
  box-shadow: none;
}
.dark .tag-note.restriction { background: #32251f; color: #ffc59e; border-color: #5e3924; }
.dark .benefit { color: #72e7b9; background: #13362e; border-color: #275446; }

@container (max-width: 338px) {
  .product-tag { padding: 4px 7px; font-size: 12px; }
  .product-tag, .affiliate { min-height: 28px; gap: 4px; }
  .affiliate svg { width: 14px; height: 14px; }
  button.product-tag { padding-right: 6px; }
}
@container (max-width: 290px) {
  .commission { display: none; }
  .commission-short { display: inline; }
  .tag-icon { width: 13px; height: 13px; }
  .product-tag { padding-inline: 6px; }
  .product-tag, .affiliate { gap: 3px; }
}
@container (max-width: 272px) {
  .restriction .tag-icon { display: none; }
  .product-tag, button.product-tag { padding-inline: 4px; font-size: 11.5px; }
  .affiliate svg { width: 12px; height: 12px; }
}
@media (prefers-reduced-motion: reduce) {
  .affiliate, .chevron, .copy-hint { transition: none; }
}
</style>
