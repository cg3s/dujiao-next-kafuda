import { uploadedImagePath } from './image.ts'

export type RebateCopyKey = 'title' | 'earned' | 'anonymous' | 'invite' | 'share' | 'how' | 'guide' | 'description' | 'go'

interface SpotlightRebateSettings {
  mode: 'stage' | 'side' | 'inline' | 'activity'
  rotate: boolean
  interval_ms: number
  page_size: number
  invite_enabled: boolean
  invite_image: string
  invite_path: string
  copy: Record<string, Partial<Record<RebateCopyKey, string>>>
}

export interface RebateBarSettings {
  enabled: boolean
  position: 'above' | 'middle' | 'below'
  style: 'strip' | 'cards' | 'list'
  effect: 'up' | 'left' | 'fade' | 'none'
  interval_ms: number
  color: 'green' | 'blue' | 'purple' | 'gold'
  radius: number
  show_avatar: boolean
  show_time: boolean
  show_more: boolean
  max_items?: number
  spotlight?: Partial<SpotlightRebateSettings>
}

export interface RebateEntry {
  alias: string
  amount: string
  currency: string
  confirmed_at?: string
}

export interface RebatePage {
  settings: RebateBarSettings
  items: RebateEntry[]
  total: number
}

// Product details and catalogs can reuse Home.vue. Spotlight shares the exact
// Home showcase stage on both `/` and `/products/:slug`, so Spotlight's Home
// owns both routes while non-Spotlight layouts keep their shell ownership.
export function rebateRoute(name: unknown, configured: unknown, shell: boolean, spotlight = false) {
  if (typeof name !== 'string' || !name) return ''
  if (spotlight && name === 'product-detail') return shell ? '' : 'home'
  if (!shell) return name === 'home' ? name : ''
  if (name === 'home') return ''
  return Array.isArray(configured) && configured.includes(name) ? name : ''
}

export function spotlightRebateMode(settings?: RebateBarSettings, legacyDock?: boolean) {
  const mode = settings?.spotlight?.mode
  if (mode === 'stage' || mode === 'side' || mode === 'inline' || mode === 'activity') return mode
  return legacyDock === false ? 'inline' : 'stage'
}

// An activity card owns the feed instead of any of the three inline slots.
export function rebatePosition(settings: RebateBarSettings) {
  return settings.spotlight?.mode === 'activity' ? 'activity' : settings.position
}

export function rebateCopy(settings: RebateBarSettings, locale: string, key: RebateCopyKey) {
  const value = settings.spotlight?.copy?.[locale]?.[key]
  return typeof value === 'string' ? value.trim() : ''
}

// Match the server's path checks, including encoded separators and traversal.
function validInvitePath(path?: string): path is string {
  if (typeof path !== 'string' || !path.startsWith('/') || /\s/.test(path)) return false
  try {
    const decoded = decodeURIComponent(path)
    return !/\/\/|[\\%\p{Cc}]/u.test(decoded) && !decoded.split(/[/?#&=]/).some(part => part === '.' || part === '..')
  } catch {
    return false
  }
}

export function rebateInvitation(settings: RebateBarSettings) {
  const path = settings.spotlight?.invite_path
  return {
    path: validInvitePath(path) ? path : '/me/affiliate',
    image: uploadedImagePath(settings.spotlight?.invite_image),
  }
}

// Each configured view divides the server's cached 12-row batches exactly.
export const rebatePageSize = 12
export const rebateDockSize = (settings?: RebateBarSettings) => {
  const size = settings?.spotlight?.page_size
  return size && [1, 2, 3, 4, 6, 12].includes(size) ? size : 3
}

export const rebateDockBatch = (page: number, settings?: RebateBarSettings) =>
  Math.ceil(page * rebateDockSize(settings) / rebatePageSize)

export const rebateDockView = (feed: RebatePage & { page: number }, requested: number) => {
  const dockSize = rebateDockSize(feed.settings)
  const first = (feed.page - 1) * rebatePageSize / dockSize + 1
  const pages = feed.settings.show_more ? Math.max(1, Math.ceil(feed.total / dockSize)) : 1
  // At a batch boundary keep the current rows until the new request succeeds.
  const last = first + Math.ceil(feed.items.length / dockSize) - 1
  const page = Math.max(first, Math.min(requested, last, pages))
  const start = (page - first) * dockSize
  return { page, pages, items: feed.items.slice(start, start + dockSize) }
}

// Public data only. Never fall back to a buyer name, email or commission identifier.
export const normalizeRebatePage = (data?: RebatePage | null, options?: { spotlight?: boolean; shell?: boolean }): RebatePage | null => {
  if (data?.settings?.enabled !== true || !Array.isArray(data.items)) return null
  const { settings } = data
  const mode = spotlightRebateMode(settings)
  if (options?.shell && mode === 'activity') return null
  const items: RebateEntry[] = []
  for (const row of data.items) {
    if (typeof row?.alias !== 'string' || !/^[A-Z2-7]{4}$/.test(row.alias)) continue
    if (typeof row.currency !== 'string' || !/^[A-Z]{3}$/.test(row.currency)) continue
    if (typeof row.amount !== 'string' || !/^\d{1,18}(?:\.\d{1,2})?$/.test(row.amount) || Number(row.amount) <= 0) continue
    const entry: RebateEntry = { alias: row.alias, amount: row.amount, currency: row.currency }
    if (settings.show_time && row.confirmed_at && Number.isFinite(Date.parse(row.confirmed_at))) {
      entry.confirmed_at = row.confirmed_at
    }
    items.push(entry)
  }
  if (!items.length) {
    const inviteOnly = mode === 'activity' || (options?.spotlight && mode !== 'inline')
    if (!inviteOnly || settings.spotlight?.invite_enabled === false) return null
    return { settings, items, total: 0 }
  }
  return { settings, items, total: data.total }
}

export const rebateGroupSize = (style: RebateBarSettings['style'], width: number) => {
  if (style === 'cards') return width >= 840 ? 3 : width >= 540 ? 2 : 1
  if (style === 'list') return 3
  return width >= 860 ? 2 : 1
}

export const rebateGroup = (rows: RebateEntry[], start: number, size: number) =>
  Array.from({ length: Math.min(rows.length, size) }, (_, offset) => rows[(start + offset) % rows.length]!)

export const rebateRelativeTime = (date: string, now: number, locale: string, style: 'long' | 'narrow' = 'long') => {
  const minutes = Math.max(0, Math.floor((now - Date.parse(date)) / 60000))
  const formatter = new Intl.RelativeTimeFormat(locale, { numeric: 'auto', style })
  if (minutes >= 1440) return formatter.format(-Math.floor(minutes / 1440), 'day')
  if (minutes >= 60) return formatter.format(-Math.floor(minutes / 60), 'hour')
  return minutes ? formatter.format(-minutes, 'minute') : formatter.format(0, 'second')
}

export const rebateAmount = (entry: RebateEntry, locale: string) =>
  new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: entry.currency,
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(Number(entry.amount))
