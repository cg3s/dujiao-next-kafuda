import { isSmsRoutePath } from '../../../utils/smsRoute.ts'

interface MenuContext {
  desktop: boolean
  blogEnabled: boolean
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
    headerBlog: ctx.desktop && ctx.blogEnabled,
    menuBlog: !ctx.desktop && ctx.blogEnabled,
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
  '/blog', '/invoice', '/cart', '/products', '/promotions', '/lottery', '/guest/orders', '/me/orders',
  '/auth/login', '/auth/register', '/me', '/me/tickets', '/me/points', '/promotions/points',
])

export function isExtraMenuLink(path: string, smsPath?: string) {
  const base = path.replace(/\/+$/, '')
  return !builtInPaths.has(base) && (/[?#]/.test(path) || !isSmsRoutePath(base, smsPath))
}

// Show the logged-in user's own nickname or email directly without masking.
export function spotlightMenuName(user?: { display_name?: string; nickname?: string; email?: string } | null) {
  return [user?.display_name, user?.nickname, user?.email]
    .map(v => String(v ?? '').trim())
    .find(Boolean) || ''
}

export function spotlightMenuEmail(user?: { display_name?: string; nickname?: string; email?: string } | null) {
  const primary = spotlightMenuName(user)
  const email = String(user?.email ?? '').trim()
  return email && email !== primary ? email : ''
}
