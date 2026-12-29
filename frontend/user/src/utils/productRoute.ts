import { isSmsRoutePath, resolveSmsLink } from './smsRoute.ts'

export interface RoutableProduct {
  slug?: string
  route_path?: string | null
}

export const productQueryId = (value: unknown) =>
  typeof value === 'string' && /^[1-9]\d{0,14}$/.test(value) ? Number(value) : 0

export function productQueryQuantity(value: unknown, minimum: number, limit: number | null) {
  const count = productQueryId(value)
  return count >= minimum && count <= Math.min(limit ?? Infinity, 999_999_999) ? count : minimum
}

export function productSelectionQuery(skuId: number, quantity: number, minimum: number, business: boolean) {
  return {
    sku: skuId > 0 ? String(skuId) : undefined,
    qty: quantity > minimum ? String(quantity) : undefined,
    quote: business ? 'business' : undefined,
  }
}

/**
 * 校验并归一化商品绑定的站内直达路径（仅允许单斜杠开头的相对路径，如 /sms、/vcards）。
 */
export function normalizeProductRoutePath(raw?: unknown): string {
  const value = String(raw || '').trim()
  if (!value || !value.startsWith('/') || value.startsWith('//')) return ''
  if (/[\s\\]/.test(value)) return ''
  const splitIdx = value.search(/[?#]/)
  const pathPart = (splitIdx >= 0 ? value.slice(0, splitIdx) : value).replace(/\/+$/, '')
  const suffix = splitIdx >= 0 ? value.slice(splitIdx) : ''
  if (!pathPart || pathPart.includes('..') || pathPart.includes('//')) return ''
  const lower = pathPart.toLowerCase()
  if (
    lower === '/api' || lower.startsWith('/api/') ||
    lower === '/uploads' || lower.startsWith('/uploads/') ||
    lower === '/health' || lower.startsWith('/health/')
  ) {
    return ''
  }
  return `${pathPart}${suffix}`
}

export function getProductRoutePath(product?: RoutableProduct | null): string {
  return normalizeProductRoutePath(product?.route_path)
}

export function isProductSmsRoute(product?: RoutableProduct | null, smsPath?: string): boolean {
  const path = getProductRoutePath(product)
  return isSmsRoutePath(path, smsPath) || path.toLowerCase().startsWith('/sms/')
}

/**
 * 过滤不可用功能入口，接码总开关同时作用于内部路径和当前访问路径。
 */
export function isProductEntryVisible(
  product?: RoutableProduct | null,
  smsVerifyEnabled = false,
  smsPath?: string,
): boolean {
  return smsVerifyEnabled || !isProductSmsRoute(product, smsPath)
}

// 只替换用于展示和跳转的路径，保留缓存中的 /sms 绑定，方便配置变化后重新计算。
export function resolveProductEntries<T extends RoutableProduct>(
  products: readonly T[], smsEnabled: boolean, smsPath: string,
): T[] {
  const entries: T[] = []
  for (const product of products) {
    if (!isProductEntryVisible(product, smsEnabled, smsPath)) continue
    const path = getProductRoutePath(product)
    const target = path && resolveSmsLink(path, smsPath)
    entries.push(target === path ? product : { ...product, route_path: target })
  }
  return entries
}

/**
 * 返回卡片点击的站内跳转目标：有合法 route_path 时直达该功能页，否则进入商品详情页。
 */
export function resolveProductNavigationTarget(product?: RoutableProduct | null): string {
  const routePath = getProductRoutePath(product)
  if (routePath) return routePath
  const slug = String(product?.slug || '').trim()
  return slug ? `/products/${encodeURIComponent(slug)}` : '/products'
}

export function isProductRoutePathActive(
  routePath: string,
  currentPath: string,
): boolean {
  const normalized = normalizeProductRoutePath(routePath)
  if (!normalized) return false
  const targetBase = (normalized.split(/[?#]/)[0] || '').toLowerCase()
  const currentBase = String(currentPath || '').replace(/\/+$/, '').toLowerCase()
  return Boolean(targetBase) && (currentBase === targetBase || currentBase.startsWith(`${targetBase}/`))
}
