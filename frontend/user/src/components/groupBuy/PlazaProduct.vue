<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { ArrowRight, Package } from 'lucide-vue-next'
import { useProductDetail } from '@/composables/useProductDetail'
import { useAppStore } from '@/stores/app'
import { useUserAuthStore } from '@/stores/userAuth'
import { isHostedChannel2Sku } from '@/utils/directPurchase'
import { maxReward, type Offer } from '@/utils/groupBuy'
import { plazaPath } from '@/utils/groupBuyLink'
import { isMemberView } from '@/utils/memberView'
import { centsToAmount } from '@/utils/money'
import { orderPlanLabel } from '@/utils/orderPresentation'

const props = defineProps<{ offer: Offer; detail?: boolean; fetchDetail: (slug: string) => Promise<any> }>()
const { t } = useI18n()
const app = useAppStore()
const auth = useUserAuthStore()
const router = useRouter()
const campaign = computed(() => ({ path: plazaPath, query: { campaign: props.offer.campaign_id } }))
const {
  loading, product, currentImage, getLocalizedText, activeSkus, skuDisplayText, skuButtonLabel,
  isDirect, isHostedRecharge, isSkuPurchasable, getSkuComparablePriceCents, formatPrice,
  selectSkuById, selectedSkuId, canPurchase, quantity, quantityEffectiveMin, purchaseWarning, buyNow,
} = useProductDetail({
  slug: () => props.offer.product_slug, fetchDetail: props.fetchDetail, manageSeo: false, manageAffiliate: false,
})

function skuLabel(sku: any) {
  if (!isDirect.value) return skuDisplayText(sku)
  const plan = orderPlanLabel({ fulfillment_type: product.value.fulfillment_type, sku_snapshot: sku },
    app.locale, t('hostedRecharge.oneMonth')) || skuDisplayText(sku)
  const channel = isHostedRecharge.value && isHostedChannel2Sku(sku) ? t('hostedRecharge.deliveryTags.channel2') : ''
  return [plan, skuButtonLabel(sku), channel].filter(Boolean).join(' · ')
}

const choices = computed(() => {
  const rows: { id: number; label: string; cents: number; price: string }[] = []
  if (loading.value || product.value?.id !== props.offer.product_id || quantityEffectiveMin.value !== 1
    || product.value.is_sold_out || product.value.stock_status === 'out_of_stock') return rows
  const allowed = new Set(props.offer.sku_ids)
  for (const sku of activeSkus.value) {
    if (!allowed.has(sku.id) || sku.is_sold_out || sku.stock_status === 'out_of_stock' || !isSkuPurchasable(sku)) continue
    const cents = getSkuComparablePriceCents(sku)
    if (cents === null || cents < 0) continue
    rows.push({ id: sku.id, label: skuLabel(sku), cents, price: formatPrice(centsToAmount(cents)) })
  }
  return rows.sort((a, b) => a.cents - b.cents)
})

// Re-evaluate the cheapest eligible SKU as member prices load, until the shopper makes a choice.
const requestedSku = useRoute().query.sku
const picked = ref<number | undefined>(props.detail && typeof requestedSku === 'string' ? Number(requestedSku) : undefined)
watch(() => props.offer.campaign_id, () => { picked.value = undefined })
const selected = computed(() => choices.value.find(row => row.id === picked.value) || choices.value[0])
watch(selected, row => {
  if (row) selectSkuById(row.id)
})
const ready = computed(() => !!selected.value && selected.value.id === selectedSkuId.value
  && quantity.value === 1 && canPurchase.value && !isMemberView() && !app.isResellerTenant)

function purchase() {
  if (!props.detail || !ready.value) return
  if (!auth.isAuthenticated) {
    // Restore a manual selection after login only if it is still in the campaign's available choices.
    const target = router.resolve({
      path: plazaPath,
      query: { ...campaign.value.query, sku: picked.value === selected.value?.id ? picked.value : undefined },
    })
    void router.push({ path: '/auth/login', query: { redirect: target.fullPath } })
    return
  }
  buyNow()
}
</script>

<template>
  <article class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-3 rounded-3xl border bg-card p-4 sm:grid-cols-[auto_minmax(0,1fr)_auto] sm:gap-5 sm:p-5">
    <div class="grid size-14 place-items-center overflow-hidden rounded-2xl bg-secondary sm:size-16">
      <img v-if="currentImage" :src="currentImage" alt="" loading="lazy" class="size-full object-cover" @error="currentImage = ''" />
      <Package v-else class="size-6 text-muted-foreground" aria-hidden="true" />
    </div>
    <div class="min-w-0 space-y-2">
      <h3 class="break-words text-base font-bold sm:text-lg">
        {{ detail ? getLocalizedText(product?.title) || offer.product_slug : getLocalizedText(offer.names) || offer.name }}
      </h3>
      <div v-if="loading" role="status" class="h-5 w-3/4 rounded-full bg-secondary motion-safe:animate-pulse">
        <span class="sr-only">{{ t('common.loading') }}</span>
      </div>
      <select v-else-if="detail && choices.length > 1" :value="selected?.id" :aria-label="t('groupBuy.plan')"
        class="min-h-11 max-w-full rounded-xl border bg-card px-3 text-sm"
        @change="picked = Number(($event.target as HTMLSelectElement).value)">
        <option v-for="row in choices" :key="row.id" :value="row.id">{{ row.label }} · {{ row.price }}</option>
      </select>
      <p v-else class="break-words text-sm text-muted-foreground">{{ selected?.label || t('groupBuy.notForSale') }}</p>
      <div v-if="!detail" class="flex flex-wrap gap-1.5 text-xs font-medium">
        <span class="rounded-full bg-indigo-500/10 px-2.5 py-1 text-indigo-700 dark:text-indigo-300">
          {{ t('groupBuy.maxLeader', { amount: maxReward(offer, 'leader') }) }}
        </span>
        <span class="rounded-full bg-emerald-500/10 px-2.5 py-1 text-emerald-700 dark:text-emerald-300">
          {{ t('groupBuy.maxMember', { amount: maxReward(offer, 'member') }) }}
        </span>
      </div>
      <p v-if="purchaseWarning" role="alert" class="text-sm text-destructive">{{ purchaseWarning }}</p>
    </div>
    <div class="col-span-2 flex flex-wrap items-center justify-between gap-3 sm:col-span-1 sm:flex-col sm:items-end lg:flex-row lg:items-center lg:gap-5">
      <strong v-if="selected" class="text-lg font-bold tabular-nums" aria-live="polite">{{ selected.price }}</strong>
      <button v-if="detail" type="button" :disabled="!ready" @click="purchase"
        class="inline-flex min-h-11 items-center justify-center rounded-full bg-indigo-600 px-5 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-50">
        {{ t(auth.isAuthenticated ? 'groupBuy.buyFirst' : 'groupBuy.loginBuy') }}
      </button>
      <RouterLink v-else :to="campaign"
        class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full bg-indigo-600 px-5 text-sm font-semibold text-white hover:bg-indigo-700">
        {{ t('groupBuy.details') }}<ArrowRight class="size-4" aria-hidden="true" />
      </RouterLink>
    </div>
  </article>
</template>
