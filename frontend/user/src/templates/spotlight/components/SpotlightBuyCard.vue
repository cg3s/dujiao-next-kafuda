<template>
  <div class="sp-card w-full p-6 sm:p-8" :style="cardAccentStyle">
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

    <div v-else-if="product" class="space-y-5">
      <!-- Title & Concise Subtitle -->
      <div>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap items-center gap-1.5">
            <span
              v-if="fulfillmentLabel"
              class="inline-flex items-center gap-1.5 rounded-full bg-secondary px-2.5 py-0.5 text-[11px] font-medium text-muted-foreground"
            >
              <span class="h-1.5 w-1.5 rounded-full bg-[var(--sp-emerald)]" />
              <span>{{ fulfillmentLabel }}</span>
            </span>
            <span
              v-if="showStockPill"
              class="inline-flex items-center rounded-full px-2.5 py-0.5 text-[11px] font-medium"
              :class="stockStatus === 'out_of_stock'
                ? 'bg-destructive/10 text-destructive'
                : 'bg-amber-500/12 text-amber-700 dark:text-amber-300'"
            >
              {{ stockLabel }}
            </span>
          </div>

          <button
            v-if="canShareAffiliateLink"
            type="button"
            class="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
            :title="affiliateRateHint || t('productDetail.copyAffiliateLink')"
            @click="emit('copyAffiliate')"
          >
            <Share2 class="h-3 w-3" />
            <span>{{ affiliateRateHint || t('productDetail.copyAffiliateLink') }}</span>
          </button>
        </div>

        <h1 class="mt-2 text-[30px] font-semibold leading-[1.12] tracking-[-0.035em] text-foreground sm:text-[34px]">
          {{ title }}
        </h1>
        <p v-if="subtitle" class="mt-1.5 text-[14.5px] leading-relaxed text-muted-foreground">
          {{ subtitle }}
        </p>
      </div>

      <!-- Direct / Hosted Recharge Grouped SKU Picker -->
      <HostedRechargeSkuPicker
        v-if="isHostedRecharge || isDirect"
        :plans="directSkuSpecs"
        :active-plan="activeSkuSpec"
        :regions="hostedRegionOptions"
        :channels="hostedChannelOptions"
        @select-plan="emit('selectPlan', $event)"
        @select-sku="emit('selectSku', $event)"
      />

      <!-- Standard SKU Selector: Select Dropdown (>4 SKUs) OR Stacked Radio Cards (1-4 SKUs) -->
      <div v-else-if="activeSkus.length > 0" class="space-y-2">
        <label
          v-if="activeSkus.length > 1"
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

        <!-- Stacked Radio Cards (1-4 SKUs) -->
        <div v-else class="space-y-2" role="radiogroup" :aria-label="t('spotlight.card.selectPlan')">
          <button
            v-for="sku in activeSkus"
            :key="sku.id"
            type="button"
            role="radio"
            :aria-checked="normalizeSkuId(sku.id) === selectedSkuId"
            :disabled="!isSkuPurchasable(sku)"
            class="flex w-full items-center justify-between gap-3 rounded-[15px] border px-4 py-3.5 text-left transition-all disabled:cursor-not-allowed disabled:opacity-50"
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
                <div class="mt-0.5 text-[11px] text-muted-foreground">
                  {{ isSkuPurchasable(sku) ? skuStockText(sku) : t('products.stockStatus.outOfStock') }}
                </div>
              </div>
            </div>

            <div class="shrink-0 font-mono text-[15px] font-semibold tabular-nums text-foreground">
              {{ formatPrice(sku.price_amount, siteCurrency) }}
            </div>
          </button>
        </div>
      </div>

      <!-- Quantity Stepper (non-direct products) -->
      <div
        v-if="!isDirect && !isHostedRecharge && activeSkus.length > 0"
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

      <!-- Wholesale & Promotion Compact Hints -->
      <div v-if="wholesaleHints.length || promotionHints.length" class="flex flex-wrap gap-1.5">
        <span
          v-for="(hint, idx) in wholesaleHints"
          :key="`ws-${idx}`"
          class="rounded-full bg-secondary px-2.5 py-1 text-[11px] font-medium text-muted-foreground"
        >
          {{ hint }}
        </span>
        <span
          v-for="(hint, idx) in promotionHints"
          :key="`pm-${idx}`"
          class="rounded-full bg-emerald-500/10 px-2.5 py-1 text-[11px] font-medium text-emerald-700 dark:text-emerald-300"
        >
          {{ hint }}
        </span>
      </div>

      <!-- Validation / Stock Warning -->
      <div
        v-if="purchaseWarning"
        class="rounded-[12px] border border-destructive/25 bg-destructive/8 px-3.5 py-2.5 text-xs font-medium text-destructive"
      >
        {{ purchaseWarning }}
      </div>

      <!-- Total Price Summary & Primary Action -->
      <div class="space-y-4 border-t border-border/80 pt-4">
        <div class="flex items-end justify-between gap-3">
          <div>
            <div class="flex items-center gap-2">
              <span class="text-xs font-medium text-muted-foreground">{{ t('spotlight.card.totalLabel') }}</span>
              <span
                v-if="resolvedPrice.label"
                class="rounded-full bg-[var(--sp-card-accent-soft)] px-2 py-0.5 text-[10.5px] font-semibold text-[var(--sp-card-accent)]"
              >
                {{ resolvedPrice.label }}
              </span>
            </div>
            <div class="mt-0.5 text-[11px] text-muted-foreground">
              {{ t('spotlight.card.totalHint') }}
            </div>
          </div>

          <div class="text-right font-mono tabular-nums">
            <div v-if="totalOriginalDisplay" class="text-xs text-muted-foreground line-through">
              {{ totalOriginalDisplay }}
            </div>
            <div class="text-[26px] font-semibold leading-none tracking-[-0.03em] text-foreground">
              {{ totalDisplay }}
            </div>
          </div>
        </div>

        <!-- Primary Monochrome CTA -->
        <button
          v-if="requiresLogin"
          type="button"
          class="sp-btn-primary inline-flex h-12 w-full items-center justify-center gap-1.5 text-[15px] font-semibold"
          @click="emit('goLogin')"
        >
          <span>{{ t('productDetail.loginToBuy') }}</span>
          <ArrowRight class="h-4 w-4" />
        </button>

        <button
          v-else
          type="button"
          :disabled="!canPurchase"
          class="sp-btn-primary inline-flex h-12 w-full items-center justify-center gap-1.5 text-[15px] font-semibold"
          @click="emit('buyNow')"
        >
          <span>{{ canPurchase ? t('spotlight.card.buyNow') : (cannotPurchaseReason || t('products.stockStatus.outOfStock')) }}</span>
          <ArrowRight v-if="canPurchase" class="h-4 w-4" />
        </button>

        <!-- Secondary Minimal Row: Add to Cart + Product Notes -->
        <div class="flex flex-wrap items-center justify-between gap-2 pt-0.5 text-xs">
          <button
            v-if="!isDirect && !isHostedRecharge && !requiresLogin"
            type="button"
            :disabled="!canPurchase"
            class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1.5 font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground disabled:cursor-not-allowed disabled:opacity-40"
            @click="emit('addToCart')"
          >
            <ShoppingBag class="h-3.5 w-3.5" />
            <span>{{ t('productDetail.addToCart') }}</span>
          </button>
          <span v-else />

          <div class="flex items-center gap-3">
            <button
              v-if="hasDetails"
              type="button"
              class="inline-flex items-center gap-1 font-medium text-muted-foreground transition-colors hover:text-foreground"
              @click="emit('openDetails')"
            >
              <FileText class="h-3.5 w-3.5" />
              <span>{{ t('spotlight.card.viewDetails') }}</span>
            </button>
            <RouterLink
              v-if="detailRoute"
              :to="detailRoute"
              class="inline-flex items-center gap-0.5 font-medium text-[var(--sp-card-accent)] transition-opacity hover:opacity-80"
            >
              <span>{{ t('spotlight.card.fullPageLink') }}</span>
              <ArrowUpRight class="h-3.5 w-3.5" />
            </RouterLink>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowRight,
  ArrowUpRight,
  Check,
  ChevronDown,
  FileText,
  Minus,
  Plus,
  Share2,
  ShoppingBag,
} from 'lucide-vue-next'
import HostedRechargeSkuPicker from '../../../components/HostedRechargeSkuPicker.vue'
import type { DirectSkuSpecOption, HostedSkuChoice } from '../../../utils/directPurchase'
import { normalizeSkuId } from '../../../utils/sku'
import { useTheme } from '../../../utils/theme'
import type { SpotlightAccentTheme } from '../utils/spotlightShowcase'

const props = defineProps<{
  loading?: boolean
  product: any
  title: string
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
  skuStockText: (sku: any) => string
  quantity: number
  quantityEffectiveMin: number
  quantityEffectiveLimit: number | null
  resolvedPrice: { final: any; original?: any; label?: string }
  wholesaleHints?: string[]
  promotionHints?: string[]
  purchaseWarning?: string
  requiresLogin: boolean
  canPurchase: boolean
  cannotPurchaseReason?: string
  canShareAffiliateLink?: boolean
  affiliateRateHint?: string
  hasDetails?: boolean
  detailRoute?: string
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
  copyAffiliate: []
}>()

const { t } = useI18n()
const { theme } = useTheme()

const selectControlId = computed(() => `sp-sku-select-${props.product?.id ?? 'default'}`)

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

const showStockPill = computed(() => props.stockStatus === 'out_of_stock' || props.stockStatus === 'low_stock')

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

const totalDisplay = computed(() => {
  const unit = Number(props.resolvedPrice.final || 0)
  if (!Number.isFinite(unit)) return props.formatPrice(props.resolvedPrice.final, props.siteCurrency)
  return props.formatPrice((unit * effectiveQty.value).toFixed(2), props.siteCurrency)
})

const totalOriginalDisplay = computed(() => {
  if (!props.resolvedPrice.original) return ''
  const orig = Number(props.resolvedPrice.original)
  const final = Number(props.resolvedPrice.final || 0)
  if (!Number.isFinite(orig) || orig <= final) return ''
  return props.formatPrice((orig * effectiveQty.value).toFixed(2), props.siteCurrency)
})

const wholesaleHints = computed(() => props.wholesaleHints || [])
const promotionHints = computed(() => props.promotionHints || [])

const onSelectDropdownChange = (event: Event) => {
  const value = Number((event.target as HTMLSelectElement).value || 0)
  if (value > 0) emit('selectSku', value)
}
</script>
