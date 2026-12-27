import type { InjectionKey, Ref } from 'vue'
import type { LocationQuery } from 'vue-router'

// 博客与公告共用详情路由，仅在博客阅读器实际展示时标记对应路径。
export const ACTIVE_BLOG_PATH: InjectionKey<Ref<string>> = Symbol('active-blog-path')

type TextMap = Record<string, string>

export interface BlogTopic {
  id: number
  slug: string
  name: TextMap
}

export interface BlogCard {
  id: number
  slug: string
  title: TextMap
  summary?: TextMap
  published_at?: string
  thumbnail?: string
  category?: BlogTopic | null
  tags?: BlogTopic[]
  reading_minutes?: Record<string, number>
}

export interface BlogPost extends BlogCard {
  type: string
  content: TextMap
  related_posts?: BlogCard[]
  related_products?: { id: number; slug: string; title: TextMap; image?: string; price_amount: string }[]
}

export interface BlogTag extends BlogTopic {
  aliases?: string[]
  count: number
}

export interface BlogFacets {
  total: number
  categories: { id: number; count: number }[]
  tags: BlogTag[]
  invalid_tags?: string[]
  invalid_category?: string
}

export interface BlogFilters {
  category: string
  tags: string[]
  q: string
  page: number
  sort: 'newest' | 'oldest'
  compact: boolean
}

export function blogFilters(query: LocationQuery): BlogFilters {
  const first = (key: string) => {
    const raw = query[key]
    return ((Array.isArray(raw) ? raw[0] : raw) || '').trim()
  }
  const page = Number(first('page'))
  const tags = [query.tags].flat().flatMap(item => (item || '').split(',')).map(item => item.trim()).filter(Boolean)
  return {
    q: first('q').slice(0, 120),
    category: first('category'),
    tags: [...new Set(tags)],
    page: Number.isSafeInteger(page) && page > 0 ? page : 1,
    sort: ['old', 'oldest'].includes(first('sort')) ? 'oldest' : 'newest',
    compact: first('layout') === 'compact',
  }
}

export function blogQuery(filters: BlogFilters) {
  return {
    q: filters.q.trim() || undefined,
    category: filters.category || undefined,
    tags: filters.tags.join(',') || undefined,
    sort: filters.sort === 'oldest' ? 'oldest' : undefined,
    page: filters.page === 1 ? undefined : String(filters.page),
    layout: filters.compact ? 'compact' : undefined,
  }
}

export function blogParams(filters: BlogFilters) {
  return {
    type: 'blog', view: 'card', include: 'facets', page_size: 12,
    page: filters.page, sort: filters.sort, search: filters.q || undefined,
    category: filters.category || undefined, tags: filters.tags.join(',') || undefined,
  }
}

// 已合并的旧标识仍可分享。未知标识保留为可单独移除的筛选条件。
export function canonicalTags(slugs: string[], tags: BlogTag[]) {
  const aliases = new Map(tags.flatMap(tag => (tag.aliases || []).map(alias => [alias, tag.slug] as const)))
  return [...new Set(slugs.map(slug => aliases.get(slug) || slug))]
}

export function toggleTag(selected: string[], slug: string) {
  return selected.includes(slug) ? selected.filter(item => item !== slug) : [...selected, slug]
}

export function matchingTags(tags: BlogTag[], query: string) {
  const normalize = (text: string) => text.normalize('NFKC').trim().toLowerCase()
  const term = normalize(query).replace(/^#\s*/, '')
  return tags.filter(tag => [tag.slug, ...(tag.aliases || []), ...Object.values(tag.name)]
    .some(value => normalize(value).includes(term))).sort((a, b) => b.count - a.count)
}

export function blogPages(page: number, total: number) {
  return [...new Set([1, page - 1, page, page + 1, total].filter(n => n > 0 && n <= total))]
}

const beijingDate = new Intl.DateTimeFormat('sv-SE', {
  timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit',
})

export function blogDate(value?: string) {
  if (!value) return ''
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '' : beijingDate.format(date)
}

// 列表不下载正文，以服务端按语种计算的阅读时长识别缺译。
export function blogLocale(post: BlogCard, locale: string) {
  const languages = [locale, 'zh-CN', 'en-US', 'zh-TW']
  const titled = (lang: string) => !!post.title?.[lang]?.trim()
  return languages.find(lang => titled(lang) && (post.reading_minutes?.[lang] || 0) > 0)
    || languages.find(titled) || locale
}

export function blogText(data: TextMap | undefined, locale: string) {
  return data?.[locale]?.trim() || data?.['zh-CN']?.trim() || data?.['en-US']?.trim() || data?.['zh-TW']?.trim() || ''
}

export function blogTopicColor(slug: string) {
  const colors: Record<string, string> = {
    'subscription-decision': '#a25910', 'model-selection': '#6158b2',
    'coding-and-agents': '#25709e', 'usage-tips': '#007d60',
    'account-security': '#3867ab', 'corporate-procurement-and-management': '#626490',
    'comparisons-and-industry-trends': '#a84c63',
  }
  return colors[slug] || '#506379'
}
