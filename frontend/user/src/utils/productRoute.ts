export interface RoutableProduct {
  slug?: string
  route_path?: string | null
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

export function isProductSmsRoute(product?: RoutableProduct | null): boolean {
  const path = getProductRoutePath(product)
  if (!path) return false
  const base = path.split(/[?#]/)[0]?.toLowerCase() || ''
  return base === '/sms' || base.startsWith('/sms/')
}

/**
 * 过滤不可用功能入口：绑定到 /sms 的商品在接码总开关关闭时自动隐藏。
 */
export function isProductEntryVisible(
  product?: RoutableProduct | null,
  smsVerifyEnabled = false,
): boolean {
  if (isProductSmsRoute(product)) {
    return Boolean(smsVerifyEnabled)
  }
  return true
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
