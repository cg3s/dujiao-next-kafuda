import type { AdminPostCard, AdminPostTag, PostTaxonomyUpdate } from '@/api/types'

export const postLocales = ['zh-CN', 'zh-TW', 'en-US'] as const
export const postLocaleKeys = { 'zh-CN': 'zhCN', 'zh-TW': 'zhTW', 'en-US': 'enUS' }
export const maxPostTags = 100

export const normalizeTagText = (text: string) => text.normalize('NFKC').trim().toLowerCase()

export function filterPostTags(tags: AdminPostTag[], search: string) {
  const term = normalizeTagText(search)
  if (!term) return tags
  return tags.filter(tag =>
    [tag.slug, ...Object.values(tag.name), ...(tag.aliases || [])]
      .some(value => normalizeTagText(value).includes(term)))
}

export type TagAction = 'add' | 'remove' | 'set'

export function taxonomyUpdate(
  rows: AdminPostCard[],
  category: string,
  action: TagAction,
  selected: number[],
): PostTaxonomyUpdate {
  const tags = [...new Set(selected)]
  const original = rows[0]?.tag_ids || []
  const data: PostTaxonomyUpdate = {
    posts: rows.map(({ id, updated_at }) => ({ id, updated_at })),
    add_tag_ids: [],
    remove_tag_ids: [],
  }
  if (category !== 'keep') data.category_id = category === 'none' ? null : Number(category)
  if (action === 'set') {
    // A single row may be edited as a complete selection. Never replace a batch's existing tags.
    if (rows.length !== 1) throw new RangeError('Expected a single article')
    data.add_tag_ids = tags.filter(id => !original.includes(id))
    data.remove_tag_ids = original.filter(id => !tags.includes(id))
  } else if (action === 'add') {
    data.add_tag_ids = tags
  } else {
    data.remove_tag_ids = tags
  }
  return data
}

type PostListParams = {
  type: 'blog' | 'notice'
  page: number
  page_size: number
  view?: 'card'
  search?: string
  category_id?: number
  tags?: string
  untagged?: boolean
  status?: string
  missing_locale?: string
}

export function postListParams(query: Record<string, unknown>, blog: boolean): PostListParams {
  const size = Number(query.page_size)
  const page = Number(query.page)
  const base = {
    page: Number.isSafeInteger(page) && page > 0 ? page : 1,
    page_size: [10, 20, 50, 100].includes(size) ? size : 10,
  }
  if (!blog) return { ...base, type: 'notice' }
  const text = (value: unknown) => typeof value === 'string' ? value.trim() : ''
  return {
    ...base,
    type: 'blog',
    view: 'card',
    search: text(query.q) || undefined,
    category_id: /^\d+$/.test(text(query.category_id)) ? Number(query.category_id) : undefined,
    tags: text(query.tags) || undefined,
    untagged: query.untagged === 'true' || undefined,
    status: ['published', 'draft'].includes(text(query.status)) ? text(query.status) : undefined,
    missing_locale: ['any', ...postLocales].includes(text(query.missing_locale)) ? text(query.missing_locale) : undefined,
  }
}
