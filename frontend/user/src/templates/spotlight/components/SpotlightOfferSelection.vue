<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { ArrowRight } from 'lucide-vue-next'
import { useLocalized, useProductLabels } from '../../../composables/useProduct'
import { useUserAuthStore } from '../../../stores/userAuth'
import { useUserProfileStore } from '../../../stores/userProfile'
import { amountToCents, centsToAmount } from '../../../utils/money'
import { isSingleItemDirectType } from '../../../utils/directPurchase'
import { rechargeSelectionLabel } from '../../../utils/orderPresentation'
import { buildSkuDisplayText } from '../../../utils/sku'
import { offerProductRoute, type SpotlightOfferSelection } from '../utils/spotlightPromotions'

const props = defineProps<{ selection: SpotlightOfferSelection; fromCheckout: boolean }>()
defineEmits<{ returnToCheckout: [] }>()
const route = useRoute()
const { t, locale } = useI18n()
const { getLocalizedText, siteCurrency } = useLocalized()
const { resolveWholesalePriceAmount, resolveMemberPriceAmount } = useProductLabels()
const auth = useUserAuthStore()
const profile = useUserProfileStore()
const currency = computed(() => new Intl.NumberFormat(locale.value, { style: 'currency', currency: siteCurrency.value }))
const money = (cents: number) => currency.value.format(cents / 100)

watch(() => auth.user?.id, id => {
  if (!id) return
  void profile.loadMyProductPrices()
  void profile.loadEnterpriseStatus()
  if (auth.user?.member_level_id) void profile.loadMemberLevels()
}, { immediate: true })

const title = computed(() => {
  const { product, sku, quantity } = props.selection
  const item = { fulfillment_type: product.fulfillment_type || '', sku_snapshot: sku }
  const variant = isSingleItemDirectType(product.fulfillment_type)
    ? rechargeSelectionLabel(item, locale.value, t('hostedRecharge.oneMonth'))
    : buildSkuDisplayText({ specValues: sku.spec_values, locale: locale.value })
  const name = [getLocalizedText(product.title) || product.slug, variant].filter(Boolean).join(' · ')
  return quantity > 1 ? name + ' × ' + quantity : name
})

const quote = computed(() => {
  const { product, sku, original, promotional, quantity } = props.selection
  const wholesale = amountToCents(resolveWholesalePriceAmount(product, sku.price_amount, quantity, sku.id, sku.sku_code, quantity))
  const unit = Math.min(promotional, wholesale ?? promotional)
  const level = auth.user?.member_level_id
  const rate = profile.memberLevels.find(row => row.id === level)?.discount_rate
  const member = auth.isAuthenticated ? amountToCents(resolveMemberPriceAmount(
    product, sku.id, centsToAmount(unit), level, rate, profile.myProductPrices, profile.enterprisePricingContext,
  )) : null
  const total = (member ?? unit) * quantity
  // Exclusive prices can replace a promotion, so never attribute the full saving to it.
  const alternative = member !== null || unit < promotional
  const status = member !== null ? 'products.memberPriceTag'
    : alternative ? 'products.wholesaleTag' : total < original ? 'spotlight.promotions.applied' : ''
  return { total, alternative, status }
})
</script>

<template>
  <aside class="sp-card grid min-w-0 gap-2 p-3 text-[13px] sm:gap-4 sm:p-6 sm:text-sm">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-[15px] font-semibold sm:text-lg">{{ t('spotlight.promotions.selection') }}</h2>
      <span v-if="selection.missing || quote.status" class="rounded-full bg-secondary px-2 py-1 text-xs font-medium"
        :class="{ 'bg-[var(--sp-emerald-soft)] text-emerald-800 dark:text-emerald-300': !selection.missing }">
        {{ t(selection.missing ? 'spotlight.promotions.below' : quote.status) }}
      </span>
    </div>
    <div class="font-medium [overflow-wrap:anywhere]">{{ title }}</div>
    <div class="grid gap-1 tabular-nums sm:gap-3">
      <div class="flex flex-wrap justify-between gap-1">
        <span class="text-[var(--sp-ink-2)]">{{ t('spotlight.promotions.original') }}</span>
        <span>{{ money(selection.original) }}</span>
      </div>
      <div v-if="selection.missing" class="flex flex-wrap justify-between gap-1">
        <span>{{ t('spotlight.promotions.gap') }}</span>
        <span>{{ money(selection.missing) }}</span>
      </div>
      <div v-if="selection.original > quote.total" class="flex flex-wrap justify-between gap-1 text-emerald-800 dark:text-emerald-300">
        <span>{{ t(quote.alternative ? 'spotlight.promotions.additional' : 'spotlight.promotions.discount') }}</span>
        <span>−{{ money(selection.original - quote.total) }}</span>
      </div>
      <p v-else-if="!selection.missing" class="text-muted-foreground">{{ t('spotlight.promotions.noMatch') }}</p>
    </div>
    <div class="flex flex-wrap items-center justify-between gap-2 border-t border-dashed border-border pt-2.5 sm:pt-4">
      <b>{{ t('spotlight.promotions.estimate') }}</b>
      <strong class="text-xl font-bold tabular-nums sm:text-2xl">{{ money(quote.total) }}</strong>
    </div>
    <button v-if="fromCheckout" type="button" class="sp-btn-primary inline-flex min-h-11 items-center justify-center gap-1.5 font-semibold"
      @click="$emit('returnToCheckout')">
      {{ t('spotlight.promotions.backToCheckout') }} <ArrowRight class="size-4" />
    </button>
    <RouterLink v-else :to="offerProductRoute(selection.product.slug, route.query)"
      class="sp-btn-primary inline-flex min-h-11 items-center justify-center gap-1.5 font-semibold">
      {{ t('spotlight.promotions.backToShop') }} <ArrowRight class="size-4" />
    </RouterLink>
  </aside>
</template>
