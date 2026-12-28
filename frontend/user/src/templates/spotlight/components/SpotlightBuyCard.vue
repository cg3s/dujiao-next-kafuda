<template>
  <div class="sp-card flex min-w-0 w-full flex-col p-5 sm:p-8" :style="cardAccentStyle">
    <!-- Loading Skeleton -->
    <div v-if="loading" class="space-y-5 animate-pulse" aria-hidden="true">
      <div class="space-y-2.5">
        <div class="h-9 w-2/3 rounded-xl bg-secondary" />
        <div class="h-4 w-4/5 rounded-lg bg-secondary/80" />
      </div>
      <div class="space-y-2.5 pt-2">
        <div class="h-14 w-full rounded-2xl bg-secondary/75" />
        <div class="h-14 w-full rounded-2xl bg-secondary/60" />
      </div>
      <div class="h-12 w-full rounded-xl bg-secondary" />
    </div>

    <div v-else-if="product" class="flex flex-1 flex-col" :class="isDirect ? 'gap-2 lg:gap-4' : 'gap-3.5 sm:gap-4'">
      <SpotlightProductHeader
        :key="product.slug"
        :product-id="product.id"
        :tags="tags"
        :title="title"
        :compact="isDirect"
        :subtitle="isDirect ? [t('spotlight.stage.recharge'), periodLabel].filter(Boolean).join(' · ') : undefined"
        :stock-label="visibility.showStockPill ? stockLabel : undefined"
        :sold-out="stockStatus === 'out_of_stock'"
        :copy-affiliate-link="copyAffiliateLink"
        :affiliate-rate="affiliateRate"
      >
        <template v-if="useHeaderPillSwitcher" #header-right>
          <div
            role="tablist"
            :aria-label="t('hostedRecharge.planTitle')"
            class="ml-auto inline-flex items-center gap-1 rounded-full border border-border bg-card p-1 shadow-xs"
          >
            <button
              v-for="group in directPlanGroups"
              :key="group.key"
              type="button"
              role="tab"
              :aria-selected="group.key === activeDirectPlanGroupKey"
              class="inline-flex items-center gap-1 rounded-full px-3 py-1 text-xs font-bold transition-all"
              :class="group.key === activeDirectPlanGroupKey
                ? (group.key === 'credits' ? 'bg-emerald-600 text-white' : 'bg-foreground text-background')
                : (group.key === 'credits' ? 'text-emerald-700 hover:bg-emerald-500/10 dark:text-emerald-300' : 'text-foreground/75 hover:text-foreground')"
              @click="switchDirectPlanGroup(group.key)"
            >
              <span
                v-if="group.key === 'credits'"
                class="size-1.5 rounded-full motion-safe:animate-pulse"
                :class="group.key === activeDirectPlanGroupKey ? 'bg-white' : 'bg-emerald-500'"
                aria-hidden="true"
              />
              <span>{{ t(`hostedRecharge.groupShort.${group.key}`) }}</span>
            </button>
          </div>
        </template>
      </SpotlightProductHeader>

      <!-- Direct / Hosted Recharge Grouped SKU Picker (single region/channel collapses inline) -->
      <HostedRechargeSkuPicker
        v-if="isHostedRecharge || isDirect"
        :compact-storefront="true"
        :plans="directSkuSpecs"
        :active-plan="activeSkuSpec"
        :regions="hostedRegionOptions"
        :channels="hostedChannelOptions"
        :compact-single-option="true"
        :tabbed-groups="true"
        :group-tab-style="planGroupTabStyle"
        :hide-group-tabs="useHeaderPillSwitcher"
        :plan-prices="hostedPlanMinPrices"
        :self-check="product.self_check_config"
        :product-key="product.slug || product.id"
        @select-plan="emit('selectPlan', $event)"
        @select-sku="emit('selectSku', $event)"
      >
        <template #before-bottom-actions>
          <GroupOfferHint v-if="canPurchase && effectiveQty === 1" :product-id="product.id" :sku-id="selectedSkuId"
            :variant-label="groupVariantLabel" />
          <SpotlightPromotionCard v-if="promotion" :promotion="promotion" />
        </template>
      </HostedRechargeSkuPicker>

      <!-- Standard SKU Selector (ONLY rendered when there are 2+ SKUs; single-SKU omits "Default SKU" clutter) -->
      <div v-else-if="visibility.showStandardSkuSelector" class="space-y-2">
        <label
          :for="selectControlId"
          class="block text-xs font-medium text-muted-foreground"
        >
          {{ t('spotlight.card.selectPlan') }}
        </label>

        <!-- Dropdown mode for 5+ SKUs -->
        <div v-if="activeSkus.length > 4" class="relative">
          <select
            :id="selectControlId"
            :value="selectedSkuId"
            class="h-12 w-full appearance-none rounded-[13px] border border-border bg-background pl-4 pr-10 text-sm font-medium text-foreground outline-none transition-colors focus:border-[var(--sp-card-accent)] focus:ring-2 focus:ring-[var(--sp-card-accent-soft)]"
            @change="onSelectDropdownChange"
          >
            <option
              v-for="sku in activeSkus"
              :key="sku.id"
              :value="normalizeSkuId(sku.id)"
              :disabled="!isSkuPurchasable(sku)"
            >
              {{ skuDisplayText(sku) }} · {{ formatPrice(sku.price_amount, siteCurrency) }}{{ !isSkuPurchasable(sku) ? ` (${t('products.stockStatus.outOfStock')})` : '' }}
            </option>
          </select>
          <ChevronDown class="pointer-events-none absolute right-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
        </div>

        <!-- Stacked Radio Cards (2-4 SKUs) -->
        <div v-else class="space-y-2" role="radiogroup" :aria-label="t('spotlight.card.selectPlan')">
          <button
            v-for="sku in activeSkus"
            :key="sku.id"
            type="button"
            role="radio"
            :aria-checked="normalizeSkuId(sku.id) === selectedSkuId"
            :disabled="!isSkuPurchasable(sku)"
            class="flex w-full items-center justify-between gap-3 rounded-[15px] border px-4 py-2.5 text-left sm:py-3 transition-all disabled:cursor-not-allowed disabled:opacity-50"
            :class="normalizeSkuId(sku.id) === selectedSkuId
              ? 'border-[var(--sp-card-accent)] bg-[var(--sp-card-accent-soft)]'
              : 'border-border bg-background/50 hover:border-hairline-strong'"
            @click="emit('selectSku', normalizeSkuId(sku.id))"
          >
            <div class="flex min-w-0 items-center gap-3">
              <span
                class="grid h-4.5 w-4.5 shrink-0 place-items-center rounded-full border transition-colors"
                :class="normalizeSkuId(sku.id) === selectedSkuId
                  ? 'border-[var(--sp-card-accent)] bg-[var(--sp-card-accent)] text-[color:var(--storefront-accent-ink,white)]'
                  : 'border-hairline-strong bg-card'"
              >
                <Check v-if="normalizeSkuId(sku.id) === selectedSkuId" class="h-3 w-3" :stroke-width="3" />
              </span>
              <div class="min-w-0">
                <div class="truncate text-[14px] font-semibold text-foreground">
                  {{ skuDisplayText(sku) }}
                </div>
                <div v-if="!isSkuPurchasable(sku)" class="mt-0.5 text-[11px] text-destructive">
                  {{ t('products.stockStatus.outOfStock') }}
                </div>
              </div>
            </div>

            <div class="shrink-0 font-mono text-[15px] font-semibold tabular-nums text-foreground">
              {{ formatPrice(sku.price_amount, siteCurrency) }}
            </div>
          </button>
        </div>
      </div>

      <!-- Quantity Stepper (ONLY rendered when user can actually vary quantity) -->
      <div
        v-if="visibility.showQuantityStepper"
        class="flex items-center justify-between gap-4 pt-0.5"
      >
        <div class="min-w-0">
          <div class="text-[13px] font-medium text-foreground">{{ t('productDetail.quantity') }}</div>
          <div v-if="quantityHintText" class="mt-0.5 text-[11px] text-muted-foreground">
            {{ quantityHintText }}
          </div>
        </div>

        <div class="inline-flex items-center rounded-[12px] border border-border bg-background/60 p-0.5">
          <button
            type="button"
            class="grid h-8 w-8 place-items-center rounded-[9px] text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground disabled:cursor-not-allowed disabled:opacity-35"
            :disabled="quantity <= quantityEffectiveMin"
            :aria-label="t('spotlight.card.decreaseQty')"
            @click="emit('update:quantity', Math.max(quantityEffectiveMin, quantity - 1))"
          >
            <Minus class="h-3.5 w-3.5" />
          </button>
          <input
            type="text"
            inputmode="numeric"
            :value="quantity"
            class="h-8 w-11 bg-transparent text-center font-mono text-sm font-semibold tabular-nums text-foreground outline-none"
            :aria-label="t('productDetail.quantity')"
            @change="emit('quantityInput', $event)"
          />
          <button
            type="button"
            class="grid h-8 w-8 place-items-center rounded-[9px] text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground disabled:cursor-not-allowed disabled:opacity-35"
            :disabled="quantityEffectiveLimit !== null && quantity >= quantityEffectiveLimit"
            :aria-label="t('spotlight.card.increaseQty')"
            @click="emit('update:quantity', quantityEffectiveLimit !== null ? Math.min(quantityEffectiveLimit, quantity + 1) : quantity + 1)"
          >
            <Plus class="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      <div v-if="wholesaleHints.length" class="flex flex-wrap gap-1.5">
        <span
          v-for="(hint, idx) in wholesaleHints"
          :key="`ws-${idx}`"
          class="rounded-full bg-secondary px-2.5 py-1 text-[11px] font-medium text-muted-foreground"
        >
          {{ hint }}
        </span>
      </div>

      <div
        class="mt-auto space-y-2"
        :class="isDirect || hasBottomSelfCheck ? '' : 'border-t border-border/60 pt-5 sm:pt-7'"
      >
        <SpotlightPromotionCard v-if="promotion && !hasBottomSelfCheck" :promotion="promotion" />

        <GroupOfferHint v-if="!hasBottomSelfCheck && canPurchase && effectiveQty === 1" :product-id="product.id" :sku-id="selectedSkuId"
          :variant-label="groupVariantLabel" />

        <!-- Validation / Stock Warning -->
        <div
          v-if="purchaseWarning"
          class="rounded-[12px] border border-destructive/25 bg-destructive/8 px-3.5 py-2.5 text-xs font-medium text-destructive"
        >
          {{ purchaseWarning }}
        </div>

        <ProductQuote
          v-if="showQuote"
          v-model="businessQuote"
          :base="quoteBaseTotal"
          :rate="quoteRate"
          :currency="siteCurrency"
          :total-display="totalDisplay"
          :original-display="originalDisplay"
          :price-label="priceLabel"
        />

        <div :class="[
          isDirect && 'hidden lg:block',
          showQuote ? 'pt-1' : isDirect ? 'border-t border-border pt-4' : 'rounded-[18px] border border-border/80 bg-secondary/40 p-3.5',
        ]">
          <div class="flex flex-col gap-3">
            <div v-if="!showQuote" class="flex min-w-0 flex-wrap items-center justify-between gap-2 px-0.5">
              <div v-if="isDirect && selectionLabel" class="min-w-0 flex-1 space-y-1 [overflow-wrap:anywhere]">
                <div class="text-sm font-semibold text-foreground">{{ selectionLabel }}</div>
                <div v-if="totalDisplay" class="text-xs text-muted-foreground">{{ t('payment.payableAmountLabel') }}</div>
              </div>
              <div v-else class="flex shrink-0 items-center gap-1.5">
                <span class="text-xs font-medium text-muted-foreground">{{ t('spotlight.card.totalLabel') }}</span>
                <span
                  v-if="priceLabel"
                  class="rounded-full bg-[var(--sp-card-accent-soft)] px-2 py-0.5 text-[10px] font-semibold text-[var(--sp-card-accent)]"
                >
                  {{ priceLabel }}
                </span>
              </div>
              <div class="flex flex-wrap items-baseline justify-end gap-x-2 gap-y-1 tabular-nums" :class="{ 'font-mono': !isDirect }" aria-live="polite">
                <span class="text-right text-[18px] font-bold leading-none tracking-[-0.03em] text-foreground sm:text-[24px]">
                  {{ totalDisplay }}
                </span>
                <span v-if="originalDisplay" class="text-xs text-muted-foreground line-through" :aria-label="t('products.originalPriceAria', { price: originalDisplay })">
                  {{ originalDisplay }}
                </span>
              </div>
            </div>

            <div class="flex w-full min-w-0 items-stretch" :class="isDirect ? 'gap-2.5' : 'overflow-hidden rounded-xl'">
              <button
                v-if="showAddToCart"
                type="button"
                :disabled="!canPurchase"
                :title="t('productDetail.addToCart')"
                :aria-label="t('productDetail.addToCart')"
                class="grid h-11 shrink-0 place-items-center"
                :class="isDirect ? 'w-14 rounded-xl border border-border bg-card hover:bg-secondary' : 'sp-btn-primary w-[76px] !rounded-l-xl !rounded-r-none border-r border-white/15 active:!scale-100 dark:border-black/15 sm:w-[88px]'"
                @click="emit('addToCart')"
              >
                <ShoppingBag v-if="isDirect" class="size-5" aria-hidden="true" />
                <svg v-else class="h-5 w-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M2.5 4h2.6l2.1 10.2a1.8 1.8 0 0 0 1.8 1.4h8.6a1.8 1.8 0 0 0 1.75-1.38L21 7.5H6.2" />
                  <circle cx="9.5" cy="19.5" r="1.4" fill="currentColor" stroke="none" />
                  <circle cx="17.2" cy="19.5" r="1.4" fill="currentColor" stroke="none" />
                  <path d="M13.5 9.8v3.4M11.8 11.5h3.4" />
                </svg>
              </button>

              <button
                v-if="requiresLogin"
                type="button"
                ref="ctaSentinelRef"
                class="sp-btn-primary inline-flex h-11 min-w-0 flex-1 items-center justify-center gap-1.5 px-4 text-sm font-semibold"
                @click="emit('goLogin')"
              >
                <span>{{ t('productDetail.loginToBuy') }}</span>
                <ArrowRight class="h-4 w-4" />
              </button>

              <button
                v-else
                type="button"
                :disabled="!canPurchase"
                ref="ctaSentinelRef"
                class="sp-btn-primary inline-flex h-11 min-w-0 flex-1 items-center justify-center gap-1.5 px-4 text-sm font-semibold"
                :class="showAddToCart && !isDirect ? '!rounded-l-none !rounded-r-xl active:!scale-100' : '!rounded-xl'"
                @click="emit('buyNow')"
              >
                <span class="truncate">{{ canPurchase ? t('spotlight.card.buyNow') : (cannotPurchaseReason || t('products.stockStatus.outOfStock')) }}</span>
                <ArrowRight v-if="canPurchase" class="h-4 w-4 shrink-0" />
              </button>
            </div>
          </div>
        </div>

        <!-- Card Bottom Footer: Product Summary (description) on left + Details & Guide Trigger on right -->
        <div
          v-if="footerNoteText || hasDetails"
          class="flex flex-wrap items-center justify-between gap-2 px-1 pt-0.5 text-xs"
        >
          <span v-if="footerNoteText" :title="footerNoteText" class="min-w-0 truncate text-muted-foreground">{{ footerNoteText }}</span>
          <span v-else />

          <button
            v-if="hasDetails"
            type="button"
            :aria-expanded="detailsExpandable ? Boolean(detailsExpanded) : undefined"
            class="inline-flex shrink-0 items-center gap-1 font-semibold text-[var(--sp-card-accent)] transition-opacity hover:opacity-80"
            @click="emit('openDetails')"
          >
            <FileText class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ hasTutorial || hasGuides ? t('spotlight.card.viewDetailsAndGuide') : t('spotlight.card.viewDetails') }}</span>
            <ChevronDown
              v-if="detailsExpandable"
              class="h-3.5 w-3.5 transition-transform duration-200"
              :class="detailsExpanded ? 'rotate-180' : ''"
              aria-hidden="true"
            />
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowRight,
  Check,
  ChevronDown,
  FileText,
  Minus,
  Plus,
  ShoppingBag,
} from 'lucide-vue-next'
import HostedRechargeSkuPicker from '../../../components/HostedRechargeSkuPicker.vue'
import ProductQuote from '../../../components/ProductQuote.vue'
import SpotlightProductHeader from './SpotlightProductHeader.vue'
import SpotlightPromotionCard from './SpotlightPromotionCard.vue'
import type { SpotlightPromotion } from '../utils/spotlightPromotions'
import type { SpotlightProductTag } from '../utils/spotlightProductTags'
import { isDirectCreditPlanOption, isHostedChannel2Sku, type DirectSkuSpecOption, type HostedSkuChoice } from '../../../utils/directPurchase'
import { buildPlanMinPriceMap } from '../../../utils/hostedPlanComparison'
import { orderPlanLabel, orderRechargeRegion } from '../../../utils/orderPresentation'
import GroupOfferHint from '@/components/groupBuy/GroupOfferHint.vue'
import { normalizeSkuId } from '../../../utils/sku'
import { useTheme } from '../../../utils/theme'
import {
  resolveSpotlightBuyCardVisibility,
  type SpotlightAccentTheme,
} from '../utils/spotlightShowcase'

const businessQuote = defineModel<boolean>('businessQuote', { required: true })
const props = defineProps<{
  quoteEnabled: boolean
  quoteBaseTotal: number
  quoteRate: number
  loading?: boolean
  product: any
  title: string
  periodLabel?: string
  selectionLabel?: string
  tags: SpotlightProductTag[]
  subtitle?: string
  fulfillmentLabel?: string
  stockLabel?: string
  stockStatus?: string
  siteCurrency: string
  formatPrice: (amount: any, currency?: string) => string
  accent: SpotlightAccentTheme
  isDirect: boolean
  isHostedRecharge: boolean
  activeSkus: any[]
  selectedSkuId: number
  directSkuSpecs: DirectSkuSpecOption[]
  activeSkuSpec: string
  hostedRegionOptions: HostedSkuChoice[]
  hostedChannelOptions: HostedSkuChoice[]
  isSkuPurchasable: (sku: any) => boolean
  skuDisplayText: (sku: any) => string
  getSkuComparablePriceCents: (sku: any) => number | null
  quantity: number
  quantityEffectiveMin: number
  quantityEffectiveLimit: number | null
  totalDisplay: string
  originalDisplay: string
  priceLabel?: string
  wholesaleHints?: string[]
  promotion?: SpotlightPromotion | null
  purchaseWarning?: string
  requiresLogin: boolean
  canPurchase: boolean
  cannotPurchaseReason?: string
  copyAffiliateLink?: () => Promise<boolean>
  affiliateRate: number | null
  promiseText?: string
  hasDetails?: boolean
  hasTutorial?: boolean
  hasGuides?: boolean
  detailsExpandable?: boolean
  detailsExpanded?: boolean
}>()

const emit = defineEmits<{
  selectSku: [id: number]
  selectPlan: [plan: string]
  'update:quantity': [qty: number]
  quantityInput: [event: Event]
  buyNow: []
  addToCart: []
  goLogin: []
  openDetails: []
}>()

const { t, locale } = useI18n()
const showQuote = computed(() => props.quoteEnabled && !!props.totalDisplay)
const { theme } = useTheme()
const ctaSentinelRef = ref<HTMLElement | null>(null)

defineExpose({ ctaSentinelRef })

const selectControlId = computed(() => `sp-sku-select-${props.product?.id ?? 'default'}`)
const footerNoteText = computed(() => String(props.subtitle || '').trim() || String(props.promiseText || '').trim())

function groupVariantLabel(id: number) {
  const sku = props.activeSkus.find(row => normalizeSkuId(row.id) === id)
  if (!sku || sku.is_sold_out || sku.stock_status === 'out_of_stock' || !props.isSkuPurchasable(sku)) return
  if (!props.isDirect && !props.isHostedRecharge) return props.skuDisplayText(sku)
  const item = { fulfillment_type: props.product.fulfillment_type, sku_snapshot: sku }
  const plan = orderPlanLabel(item, locale.value, t('hostedRecharge.oneMonth')) || props.skuDisplayText(sku)
  const channel = props.isHostedRecharge && isHostedChannel2Sku(sku) ? t('hostedRecharge.deliveryTags.channel2') : ''
  return [plan, orderRechargeRegion(item, locale.value), channel].filter(Boolean).join(' · ')
}

const visibility = computed(() =>
  resolveSpotlightBuyCardVisibility({
    isDirect: props.isDirect,
    isHostedRecharge: props.isHostedRecharge,
    activeSkuCount: props.activeSkus.length,
    quantityMin: props.quantityEffectiveMin,
    quantityLimit: props.quantityEffectiveLimit,
    stockStatus: props.stockStatus,
  }),
)

const cardAccentStyle = computed(() => {
  const isDark = theme.value === 'dark'
  const accent = `var(--storefront-accent, ${isDark ? props.accent.accentDark : props.accent.accent})`
  const accentSoft = `var(--storefront-soft, ${isDark ? props.accent.accentSoftDark : props.accent.accentSoft})`
  return {
    '--sp-card-accent': accent,
    '--sp-card-accent-soft': accentSoft,
    '--ui-accent': accent,
    '--ui-accent-soft': accentSoft,
  }
})

const quantityHintText = computed(() => {
  const parts: string[] = []
  if (props.quantityEffectiveMin > 1) {
    parts.push(t('spotlight.card.quantityHint', { min: props.quantityEffectiveMin }))
  }
  if (props.quantityEffectiveLimit !== null) {
    parts.push(t('spotlight.card.maxHint', { max: props.quantityEffectiveLimit }))
  }
  return parts.join(' · ')
})

const effectiveQty = computed(() => (props.isDirect || props.isHostedRecharge ? 1 : Math.max(1, props.quantity)))

const showAddToCart = computed(() => !props.requiresLogin)

const hasBottomSelfCheck = computed(() =>
  (props.isHostedRecharge || props.isDirect) &&
  props.directSkuSpecs.length > 0 &&
  (props.product?.self_check_config?.enabled ?? true) &&
  props.product?.self_check_config?.entry_position === 'bottom_actions',
)

const planGroupTabStyle = computed(() => {
  const raw = String(props.product?.plan_group_tab_style || '').trim().toLowerCase()
  if (raw === 'cards' || raw === 'segmented' || raw === 'underline' || raw === 'header_pill') {
    return raw
  }
  return 'cards'
})

const directPlanGroups = computed(() => {
  const subscriptions: DirectSkuSpecOption[] = []
  const credits: DirectSkuSpecOption[] = []
  for (const plan of props.directSkuSpecs) {
    const isCredit = isDirectCreditPlanOption(plan)
    if (isCredit) credits.push(plan)
    else subscriptions.push(plan)
  }
  return [
    { key: 'subscriptions', plans: subscriptions },
    { key: 'credits', plans: credits },
  ].filter(group => group.plans.length > 0)
})

const activeDirectPlanGroupKey = computed(() => {
  const found = directPlanGroups.value.find(group => group.plans.some(plan => plan.value === props.activeSkuSpec))
  return found?.key ?? directPlanGroups.value[0]?.key ?? 'subscriptions'
})

const useHeaderPillSwitcher = computed(() =>
  (props.isHostedRecharge || props.isDirect) &&
  planGroupTabStyle.value === 'header_pill' &&
  directPlanGroups.value.length > 1,
)

function switchDirectPlanGroup(groupKey: string) {
  const target = directPlanGroups.value.find(group => group.key === groupKey)
  if (!target?.plans.length) return
  if (target.plans.some(plan => plan.value === props.activeSkuSpec)) return
  emit('selectPlan', target.plans[0]!.value)
}

const wholesaleHints = computed(() => props.wholesaleHints || [])

const hostedPlanMinPrices = computed(() => {
  if (!props.isDirect && !props.isHostedRecharge) return {}
  return buildPlanMinPriceMap(props.activeSkus, {
    isHostedRecharge: props.isHostedRecharge,
    getSpecName: (sku) => props.skuDisplayText(sku),
    getPriceCents: props.getSkuComparablePriceCents,
    formatPrice: (amount) => props.formatPrice(amount, props.siteCurrency),
  })
})

const onSelectDropdownChange = (event: Event) => {
  const value = Number((event.target as HTMLSelectElement).value || 0)
  if (value > 0) emit('selectSku', value)
}
</script>
