import { isSmsRoutePath } from '../../../utils/smsRoute.ts'

interface MenuContext {
  desktop: boolean
  hasOffers: boolean
  hasHomeActivities?: boolean
  activityMenu?: boolean
  lotteryChances?: number | null
  cartCount: number
  hasCartableProducts: boolean
  showAll: boolean
  hasProductNav: boolean
}

export function spotlightMenuEntries(ctx: MenuContext) {
  const chances = ctx.lotteryChances ?? 0
  const mobileLottery = !ctx.desktop && ctx.lotteryChances != null
  const menuLottery = mobileLottery && !ctx.activityMenu
  return {
    desktop: ctx.desktop,
    headerCart: ctx.desktop && ctx.cartCount > 0,
    headerOffers: ctx.desktop && ctx.hasOffers,
    headerLottery: ctx.desktop && !ctx.hasHomeActivities && !ctx.activityMenu && ctx.lotteryChances != null,
    menuLottery,
    menuDraws: mobileLottery && Number.isSafeInteger(chances) && chances > 0 ? chances : 0,
    lotteryBadge: chances > 99 ? '99+' : chances > 0 ? String(chances) : '',
    menuCart: !ctx.desktop && (ctx.cartCount > 0 || ctx.hasCartableProducts),
    menuOffers: !ctx.desktop && ctx.hasOffers,
    menuProducts: !ctx.desktop && ctx.showAll && !ctx.hasProductNav,
  }
}

// Custom campaign links with parameters still have their own destination.
const builtInPaths = new Set([
  '/invoice', '/cart', '/products', '/promotions', '/lottery', '/guest/orders', '/me/orders',
  '/auth/login', '/auth/register', '/me', '/me/tickets', '/me/points', '/promotions/points',
])

export function isExtraMenuLink(path: string, smsPath?: string) {
  const base = path.replace(/\/+$/, '')
  return !builtInPaths.has(base) && (/[?#]/.test(path) || !isSmsRoutePath(base, smsPath))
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
