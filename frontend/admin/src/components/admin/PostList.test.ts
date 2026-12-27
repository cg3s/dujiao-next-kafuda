import { createApp, nextTick } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { AdminPostCard, AdminPostTag } from '@/api/types'
import i18n from '@/i18n'
import { filterPostTags, postListParams, postLocales, taxonomyUpdate } from '@/utils/postTaxonomy'
import { postCategoryOptions } from '@/utils/postCategory'
import PostList from './PostList.vue'

const api = vi.hoisted(() => ({ getPosts: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission: () => true }) }))

const post: AdminPostCard = {
  id: 73, type: 'blog', slug: 'sample', title: { 'zh-CN': '示例' }, summary: {}, tag_ids: [2, 4],
  locales: { 'zh-CN': true, 'zh-TW': false, 'en-US': false }, summary_locales: { 'zh-CN': true },
  thumbnail: '', is_published: true, published_at: '2025-04-23T18:00:00Z',
  created_at: '2026-09-01T07:08:09Z', updated_at: '2026-09-01T07:08:09.123456789Z',
}
const tag: AdminPostTag = {
  id: 2, slug: 'tag-two', name: { 'zh-CN': '编程', 'zh-TW': '程式設計', 'en-US': 'Programming' },
  sort_order: 0, post_count: 1, is_active: true, aliases: ['old-name'], updated_at: post.updated_at,
}

let cleanup: (() => void) | undefined
afterEach(() => {
  cleanup?.()
  cleanup = undefined
  vi.clearAllMocks()
})

describe('blog administration', () => {
  it('passes all server-side filters, including zero, and keeps notice requests independent', () => {
    const query = { q: '  问题  ', category_id: '0', tags: 'claude,code', missing_locale: 'en-US', status: 'draft', page: '2' }
    expect(postListParams(query, true)).toEqual({
      page: 2, page_size: 10, type: 'blog', view: 'card', search: '问题', category_id: 0,
      tags: 'claude,code', missing_locale: 'en-US', status: 'draft',
    })
    expect(postListParams(query, false)).toEqual({ page: 2, page_size: 10, type: 'notice' })
    expect(postListParams({ untagged: 'true', page_size: '1000' }, true)).toMatchObject({ untagged: true, page_size: 10 })
  })

  it('only transmits selected IDs, unchanged version strings and requested taxonomy changes', () => {
    const rows = [post, { ...post, id: 74 }]
    expect(taxonomyUpdate(rows, 'keep', 'add', [6, 6])).toEqual({
      posts: rows.map(({ id, updated_at }) => ({ id, updated_at })),
      add_tag_ids: [6], remove_tag_ids: [],
    })
    expect(taxonomyUpdate(rows, 'none', 'remove', [4])).toMatchObject({ category_id: null, remove_tag_ids: [4] })
    expect(taxonomyUpdate([post], '5', 'set', [4, 6])).toMatchObject({ category_id: 5, add_tag_ids: [6], remove_tag_ids: [2] })
    expect(() => taxonomyUpdate(rows, 'keep', 'set', [])).toThrow()
  })

  it('supports multilingual tag names, aliases and eligible category leaves', () => {
    for (const term of ['编程', '設計', 'PROG', 'old-name', 'tag-two']) {
      expect(filterPostTags([tag], term)).toEqual([tag])
    }
    const category = { id: 1, parent_id: null, is_active: true, name: {} }
    expect(postCategoryOptions([category, { ...category, id: 2, parent_id: 1 }, { ...category, id: 3, is_active: false }])
      .map(item => item.selectable)).toEqual([false, true, false])
    for (const locale of postLocales) {
      for (const key of ['taxonomy', 'postTags']) {
        const group = i18n.global.getLocaleMessage('zh-CN').admin[key as 'taxonomy' | 'postTags']
        for (const field of Object.keys(group)) expect(i18n.global.te('admin.' + key + '.' + field, locale)).toBe(true)
      }
    }
  })

  it('keeps publication and creation separate, opens the indicated locale and clears page selection on filtering', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/posts/:type', component: PostList }],
    })
    await router.push('/posts/blog?category_id=7')
    const host = document.createElement('div')
    document.body.appendChild(host)
    const edit = vi.fn()
    const result = { data: { data: [post], pagination: { total: 1, total_page: 1 } } }
    api.getPosts.mockResolvedValue(result)
    const app = createApp(PostList, { tags: [tag], tagsReady: true, categories: [], categoriesReady: true, onEdit: edit })
    app.use(router).use(i18n)
    app.mount(host)
    cleanup = () => { app.unmount(); host.remove() }
    await nextTick()
    await nextTick()
    expect(api.getPosts).toHaveBeenCalledWith(expect.objectContaining({ category_id: 7, view: 'card' }))
    expect([...host.querySelectorAll('time')].map(el => el.textContent)).toEqual(['2025-04-24 02:00', '2026-09-01 15:08'])
    const missing = [...host.querySelectorAll('tbody button')].find(el => el.textContent?.includes('!'))
    expect(missing).toBeDefined()
    ;(missing as HTMLButtonElement).click()
    expect(edit).toHaveBeenCalledWith(post.id, 'zh-TW')
    const all = host.querySelector<HTMLButtonElement>('thead [role=checkbox]')!
    all.click()
    await nextTick()
    expect(all.getAttribute('aria-checked')).toBe('true')
    await router.push('/posts/blog?tags=tag-two')
    await nextTick()
    expect(api.getPosts).toHaveBeenLastCalledWith(expect.objectContaining({ tags: 'tag-two' }))
    expect(all.getAttribute('aria-checked')).toBe('false')
  })
})
