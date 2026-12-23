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
  const team = shallowRef<Group>()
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

  // Existing teams can accept members after the budget for starting new teams runs out.
  watch([catalog, offer, () => props.skuId], ([data, match, skuId], _, cleanup) => {
    team.value = undefined
    const productId = props.productId
    if (!data?.public_enabled || match || !productId || !skuId || props.checkout || props.findOnly) return
    let current = true
    const timer = setTimeout(async () => {
      try {
        const result = await groupBuyAPI.find({ product_id: productId, sku_id: skuId, page: 1, page_size: 1 })
        const row = result.items?.[0]
        if (current && row?.offer?.product_id === productId && row.offer.sku_ids.includes(skuId)) {
          team.value = row
        }
      } catch { /* Keep showing any offers for other variants. */ }
    }, 180)
    cleanup(() => { current = false; clearTimeout(timer) })
  })
  const joinOnly = computed(() => team.value && publicSeat(team.value, now.value) ? team.value.offer : undefined)
  return { showPlaza, offers, matchingOffers, offer, joinOnly }
}
