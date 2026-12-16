import { amountToCents, centsToAmount } from '../../../utils/money.ts'
import { getProductRoutePath, isProductSmsRoute } from '../../../utils/productRoute.ts'
import { formatSpotlightCardPrice, spotlightStartingPrice } from './spotlightShowcase.ts'

export function spotlightMenuPrice(product: any, currency: string) {
  const { price, hasMultiple } = spotlightStartingPrice(product)
  const cents = amountToCents(price)
  if (cents === null || cents < 0 || (cents === 0 && getProductRoutePath(product))) {
    return { amount: '', starting: false }
  }
  return {
    amount: formatSpotlightCardPrice(centsToAmount(cents), currency),
    starting: hasMultiple || isProductSmsRoute(product),
  }
}

// Keep nicknames recognizable without putting an email or numeric login on the menu.
export function spotlightMenuName(user?: { display_name?: string; nickname?: string; email?: string } | null) {
  const name = [user?.display_name, user?.nickname, user?.email].map(v => String(v ?? '').trim()).find(Boolean) || ''
  const at = name.indexOf('@')
  if (at >= 0) return (at ? Array.from(name)[0] : '') + '•••' + name.slice(at)
  if (/^\+?[\d ().-]+$/.test(name)) {
    const digits = name.replace(/\D/g, '')
    if (digits.length >= 6) return digits.slice(0, 2) + '••••' + digits.slice(-3)
  }
  return name
}
