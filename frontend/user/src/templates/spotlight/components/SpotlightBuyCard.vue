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

    <div v-else-if="product" class="flex flex-1 flex-col gap-3.5 sm:gap-4">
      <SpotlightProductHeader
        :key="product.slug"
        :product-id="product.id"
        :tags="tags"
        :title="title"
        :subtitle="subtitle"
        :fulfillment-label="fulfillmentLabel"
        :stock-label="visibility.showStockPill ? stockLabel : undefined"
        :sold-out="stockStatus === 'out_of_stock'"
        :copy-affiliate-link="copyAffiliateLink"
        :affiliate-rate="affiliateRate"
      />

      <!-- Direct / Hosted Recharge Grouped SKU Picker (single region/channel collapses inline) -->
      <HostedRechargeSkuPicker
        v-if="isHostedRecharge || isDirect"
        class="flex-1"
        :plans="directSkuSpecs"
        :active-plan="activeSkuSpec"
        :regions="hostedRegionOptions"
        :channels="hostedChannelOptions"
        :compact-single-option="true"
        :tabbed-groups="true"
        :self-check="product.self_check_config"
        :product-key="product.slug || product.id"
        @select-plan="emit('selectPlan', $event)"
        @select-sku="emit('selectSku', $event)"
      />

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
                  ? 'border-[var(--sp-card-accent)] bg-[var(--sp-card-accent)] text-white'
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
        :class="hasBottomSelfCheck ? '' : 'border-t border-border/60 pt-5 sm:pt-7'"
      >
        <RouterLink
          v-if="promotion"
          :to="promotion.to"
          class="group flex items-center gap-3 rounded-[15px] border border-emerald-600/15 bg-[var(--sp-emerald-soft)] px-3 py-2.5 text-emerald-800 transition-colors hover:border-emerald-500/50 dark:text-emerald-300"
        >
          <TicketPercent class="size-5 shrink-0 -rotate-12" />
          <div class="min-w-0 flex-1 border-l border-dashed border-current/25 pl-3">
            <div class="truncate text-[13px] font-semibold">{{ promotion.name }}</div>
            <div class="mt-0.5 text-xs leading-relaxed">{{ promotion.hint }}</div>
          </div>
          <span class="flex shrink-0 items-center gap-0.5 text-xs font-medium">
            {{ promotion.count > 1 ? t('spotlight.promotions.more', { count: promotion.count }) : t('spotlight.promotions.details') }}
            <ChevronRight class="size-3.5 transition-transform group-hover:translate-x-0.5" />
          </span>
        </RouterLink>

        <GroupOfferHint v-if="canPurchase && effectiveQty === 1" :product-id="product.id" :sku-id="selectedSkuId"
          :variant-label="groupVariantLabel" />

        <!-- Validation / Stock Warning -->
        <div
          v-if="purchaseWarning"
          class="rounded-[12px] border border-destructive/25 bg-destructive/8 px-3.5 py-2.5 text-xs font-medium text-destructive"
        >
          {{ purchaseWarning }}
        </div>

        <!-- Vertical Checkout Dock: Total on top, Taobao-style joined Cart+ & Confirm bar below -->
        <div class="rounded-[18px] border border-border/80 bg-secondary/40 p-3.5">
          <div class="flex flex-col gap-3">
            <div class="flex min-w-0 items-baseline justify-between gap-2 px-0.5">
              <div class="flex items-center gap-1.5">
                <span class="text-xs font-medium text-muted-foreground">{{ t('spotlight.card.totalLabel') }}</span>
                <span
                  v-if="resolvedPrice.label"
                  class="rounded-full bg-[var(--sp-card-accent-soft)] px-2 py-0.5 text-[10px] font-semibold text-[var(--sp-card-accent)]"
                >
                  {{ resolvedPrice.label }}
                </span>
              </div>
              <div class="flex items-baseline gap-2 font-mono tabular-nums">
                <span class="text-[24px] font-bold leading-none tracking-[-0.03em] text-foreground">
                  {{ totalDisplay }}
                </span>
                <span v-if="totalOriginalDisplay" class="text-xs text-muted-foreground line-through">
                  {{ totalOriginalDisplay }}
                </span>
              </div>
            </div>

            <div class="flex w-full min-w-0 items-stretch overflow-hidden rounded-xl">
              <button
                v-if="showAddToCart"
                type="button"
                :disabled="!canPurchase"
                :title="t('productDetail.addToCart')"
                :aria-label="t('productDetail.addToCart')"
                class="grid h-11 w-[76px] shrink-0 place-items-center rounded-l-xl border border-r-0 border-border bg-card text-foreground transition-colors hover:bg-secondary disabled:cursor-not-allowed disabled:opacity-40 sm:w-[88px]"
                @click="emit('addToCart')"
              >
                <svg class="h-5 w-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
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
                :class="showAddToCart ? '!rounded-l-none !rounded-r-xl' : '!rounded-xl'"
                @click="emit('buyNow')"
              >
                <span class="truncate">{{ canPurchase ? t('spotlight.card.buyNow') : (cannotPurchaseReason || t('products.stockStatus.outOfStock')) }}</span>
                <ArrowRight v-if="canPurchase" class="h-4 w-4 shrink-0" />
              </button>
            </div>
          </div>
        </div>

        <!-- Card Bottom-Right Footer: Promise (left) + Details & Guide Trigger (bottom-right) -->
        <div
          v-if="promiseText || hasDetails"
          class="flex flex-wrap items-center justify-between gap-2 px-1 pt-0 text-[11.5px]"
        >
          <span v-if="promiseText" class="text-muted-foreground">{{ promiseText }}</span>
          <span v-else />

          <button
            v-if="hasDetails"
            type="button"
            :aria-expanded="detailsExpandable ? Boolean(detailsExpanded) : undefined"
            class="inline-flex items-center gap-1 font-semibold text-[var(--sp-card-accent)] transition-opacity hover:opacity-80"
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
import type { RouteLocationRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ArrowRight,
  Check,
  ChevronDown,
  ChevronRight,
  FileText,
  Minus,
  Plus,
  TicketPercent,
} from 'lucide-vue-next'
import HostedRechargeSkuPicker from '../../../components/HostedRechargeSkuPicker.vue'
import SpotlightProductHeader from './SpotlightProductHeader.vue'
import type { SpotlightProductTag } from '../utils/spotlightProductTags'
import { isHostedChannel2Sku, type DirectSkuSpecOption, type HostedSkuChoice } from '../../../utils/directPurchase'
import { orderPlanLabel, orderRechargeRegion } from '../../../utils/orderPresentation'
import GroupOfferHint from '@/components/groupBuy/GroupOfferHint.vue'
import { normalizeSkuId } from '../../../utils/sku'
import { useTheme } from '../../../utils/theme'
import {
  resolveSpotlightBuyCardVisibility,
  spotlightLineTotal,
  type SpotlightAccentTheme,
} from '../utils/spotlightShowcase'

const props = defineProps<{
  loading?: boolean
  product: any
  title: string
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
  quantity: number
  quantityEffectiveMin: number
  quantityEffectiveLimit: number | null
  totalDisplay: string
  resolvedPrice: { final: any; original?: any; label?: string }
  wholesaleHints?: string[]
  promotion?: { name: string; hint: string; count: number; to: RouteLocationRaw } | null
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
const { theme } = useTheme()
const ctaSentinelRef = ref<HTMLElement | null>(null)

defineExpose({ ctaSentinelRef })

const selectControlId = computed(() => `sp-sku-select-${props.product?.id ?? 'default'}`)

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
  const accent = isDark ? props.accent.accentDark : props.accent.accent
  const accentSoft = isDark ? props.accent.accentSoftDark : props.accent.accentSoft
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

const totalOriginalDisplay = computed(() => {
  if (!props.resolvedPrice.original) return ''
  const orig = Number(props.resolvedPrice.original)
  const final = Number(props.resolvedPrice.final || 0)
  if (!Number.isFinite(orig) || orig <= final) return ''
  return props.formatPrice(spotlightLineTotal(orig, effectiveQty.value), props.siteCurrency)
})

const showAddToCart = computed(() => !props.requiresLogin)

const hasBottomSelfCheck = computed(() =>
  (props.isHostedRecharge || props.isDirect) &&
  props.directSkuSpecs.length > 0 &&
  (props.product?.self_check_config?.enabled ?? true) &&
  props.product?.self_check_config?.entry_position === 'bottom_actions',
)

const wholesaleHints = computed(() => props.wholesaleHints || [])

const onSelectDropdownChange = (event: Event) => {
  const value = Number((event.target as HTMLSelectElement).value || 0)
  if (value > 0) emit('selectSku', value)
}
</script>
