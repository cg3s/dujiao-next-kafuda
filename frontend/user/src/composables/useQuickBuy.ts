import { computed, shallowRef, watch, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getProductRoutePath, type RoutableProduct } from '../utils/productRoute'
import { usePageQuery } from './usePageQuery'

// Only open a product that is actually in the current catalogue. In particular,
// restoring a link must never run a card's navigation or purchase handler.
export function useQuickBuy(products: Ref<readonly RoutableProduct[]>) {
  const route = useRoute()
  const router = useRouter()
  const patchQuery = usePageQuery()
  const linkedProduct = computed(() => {
    const slug = route.query.quick
    if (typeof slug !== 'string' || !slug) return
    return products.value.find(product => product.slug === slug && !getProductRoutePath(product))
  })
  // Keep the previous product mounted during the drawer's leave transition.
  const quickBuyProduct = shallowRef<RoutableProduct>()
  watch(linkedProduct, product => {
    if (product) quickBuyProduct.value = product
  }, { immediate: true })
  const quickBuyVisible = computed({
    get: () => !!linkedProduct.value,
    set: (visible: boolean) => {
      if (!visible) patchQuery({ quick: undefined, sku: undefined, qty: undefined, quote: undefined })
    },
  })

  const openQuickBuy = (product: RoutableProduct, skuId?: number) => {
    const directRoute = getProductRoutePath(product)
    if (directRoute) {
      void router.push(directRoute)
      return
    }
    if (!product.slug) return
    patchQuery({ quick: product.slug, sku: skuId ? String(skuId) : undefined, qty: undefined, quote: undefined })
  }

  return { quickBuyProduct, quickBuyVisible, openQuickBuy }
}
