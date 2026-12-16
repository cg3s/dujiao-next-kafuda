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

// Keep the server's cached 12-row first page. The dock presents three at a time.
export const rebatePageSize = 12
const dockSize = 3
const dockPagesPerBatch = rebatePageSize / dockSize

export const rebateDockBatch = (page: number) => Math.ceil(page / dockPagesPerBatch)

export const rebateDockView = (feed: RebatePage & { page: number }, requested: number) => {
  const first = (feed.page - 1) * dockPagesPerBatch + 1
  const pages = feed.settings.show_more ? Math.ceil(feed.total / dockSize) : 1
  // At a batch boundary keep the current rows until the new request succeeds.
  const last = first + Math.ceil(feed.items.length / dockSize) - 1
  const page = Math.max(first, Math.min(requested, last, pages))
  const start = (page - first) * dockSize
  return { page, pages, items: feed.items.slice(start, start + dockSize) }
}

// Public data only. Never fall back to a buyer name, email or commission identifier.
export const normalizeRebatePage = (data?: RebatePage | null): RebatePage | null => {
  if (data?.settings?.enabled !== true || !Array.isArray(data.items)) return null
  const { settings } = data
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
  return items.length ? { settings, items, total: data.total } : null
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
