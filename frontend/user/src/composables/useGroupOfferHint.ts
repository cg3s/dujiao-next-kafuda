import { computed, shallowRef, watch } from 'vue'
import { groupBuyAPI, type Offers } from '@/api/groupBuy'
import { useAppStore } from '@/stores/app'
import { publicSeat, type Group, type Offer } from '@/utils/groupBuy'
import { useGroupTime } from './useGroupTime'

export function useGroupOfferHint(props: {
  productId?: number
  skuId?: number
  findOnly?: boolean
  checkout?: boolean
}) {
  const app = useAppStore()
  const { now } = useGroupTime()
  const catalog = shallowRef<Offers>()
  const rawPublicGroups = shallowRef<Group[]>([])
  const rawPublicTotal = shallowRef(0)
  const showPlaza = computed(() => catalog.value?.public_enabled || !!catalog.value?.items?.length)

  // One product may have different campaigns for different plans, regions or channels.
  // Keep all its offers while browsing. Checkout only needs the SKU already in the order.
  watch([() => props.productId, () => props.checkout ? props.skuId : undefined,
    () => props.findOnly, () => app.isResellerTenant], ([productId, skuId, findOnly, reseller], _, cleanup) => {
    catalog.value = undefined
    if (reseller || (!findOnly && !productId) || (props.checkout && !skuId)) return
    let current = true
    const timer = setTimeout(async () => {
      try {
        const data = await groupBuyAPI.offers(productId, skuId)
        if (current && data.enabled) catalog.value = data
      } catch { /* Optional promotions must not block purchasing. */ }
    }, 180)
    cleanup(() => { current = false; clearTimeout(timer) })
  }, { immediate: true })

  const productOffers = computed(() => (catalog.value?.items || []).filter(row => row.product_id === props.productId))
  // Keep the same array between deadlines so pricing and localized labels aren't rebuilt every second.
  const offers = computed(() => {
    const rows = productOffers.value
    const active = (row: Offer) => !row.ends_at || Date.parse(row.ends_at) > now.value
    return rows.every(active) ? rows : rows.filter(active)
  })
  const matchingOffers = computed(() => offers.value.filter(row => row.sku_ids.includes(Number(props.skuId))))
  const offer = computed(() => matchingOffers.value[0])

  // Check actual open public group invitations for the selected SKU so product
  // pages distinguish joinable public teams from leader-only campaigns.
  watch([catalog, () => props.productId, () => props.skuId, () => props.checkout, () => props.findOnly],
    ([data, productId, skuId, checkout, findOnly], _, cleanup) => {
      rawPublicGroups.value = []
      rawPublicTotal.value = 0
      if (!data?.public_enabled || !productId || !skuId || checkout || findOnly) return
      let current = true
      const timer = setTimeout(async () => {
        try {
          const result = await groupBuyAPI.find({ product_id: productId, sku_id: skuId, page: 1, page_size: 20 })
          if (!current) return
          const matched = (result.items || []).filter(
            row => row?.offer?.product_id === productId && row.offer.sku_ids.includes(skuId),
          )
          rawPublicGroups.value = matched
          rawPublicTotal.value = matched.length ? Math.max(matched.length, Number(result.total) || 0) : 0
        } catch { /* Optional promotions must not block purchasing. */ }
      }, 180)
      cleanup(() => { current = false; clearTimeout(timer) })
    })

  const publicGroups = computed(() => rawPublicGroups.value.filter(row => publicSeat(row, now.value)))
  const publicTotal = computed(() => {
    if (!publicGroups.value.length) return 0
    if (publicGroups.value.length < rawPublicGroups.value.length) return publicGroups.value.length
    return Math.max(publicGroups.value.length, rawPublicTotal.value)
  })
  const joinOnly = computed(() => (!offer.value ? publicGroups.value[0]?.offer : undefined))
  return { showPlaza, offers, matchingOffers, offer, joinOnly, publicGroups, publicTotal }
}
