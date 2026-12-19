import { createApp, nextTick, type App } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { Review, ReviewSettings as Settings } from '@/api/reviews'
import i18n from '@/i18n'
import Reviews from './Reviews.vue'
import ReviewSettings from './ReviewSettings.vue'

const { api, hasPermission } = vi.hoisted(() => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn() },
  hasPermission: vi.fn((_key: string) => true),
}))
vi.mock('@/api/client', () => ({ api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn() }))
vi.mock('@/utils/adminBase', () => ({ adminUrl: (path: string) => '/shop-admin' + path }))

const settings: Settings = {
  enabled: true, guest_enabled: true, allow_edit: true, moderation: 'manual',
  review_days: 0, max_length: 200, low_rating: 3, reward_enabled: false, reward_chances: 1,
}
const row: Review = {
  id: 6, product_id: 19, product_title: 'Example', order_id: 73, order_no: 'EX-73',
  alias: 'H9Z1', sku_label: 'Plus', rating: 2, tags: ['slow'], status: 'pending',
  content: '<script>unsafe()</script>', reward_granted: true, version: 9, updated_at: '2026-01-01T00:00:00Z',
}
let app: App
const host = document.createElement('div')
const flush = async () => {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}
const button = (selector: string) => host.querySelector<HTMLButtonElement>(selector)!
async function click(selector: string) {
  button(selector).click()
  await flush()
}
async function fill(selector: string, value: string) {
  const input = host.querySelector<HTMLInputElement>(selector)!
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
}
async function mount(component: typeof Reviews | typeof ReviewSettings) {
  document.body.append(host)
  app = createApp(component).use(i18n)
  app.component('RouterLink', { template: '<a><slot /></a>' })
  app.mount(host)
  await flush()
}

beforeEach(() => {
  hasPermission.mockReturnValue(true)
  api.get.mockImplementation((url, options) => {
    if (url === '/admin/settings/reviews') return Promise.resolve({ data: { data: { ...settings } } })
    if (url === '/admin/review-stats') return Promise.resolve({ data: { data: { pending: 5, low: 2, low_rating: 2 } } })
    const { status, low } = options.params
    const review = low ? { ...row, status: 'rating', tags: [], content: '' }
      : status === 'published' ? { ...row, status, reply: 'Previous reply' } : row
    return Promise.resolve({ data: { data: [review], pagination: { total: 1 } } })
  })
})
afterEach(() => {
  app.unmount()
  host.remove()
  vi.resetAllMocks()
})

it('shows escaped buyer content, order links, draw rewards and low ratings with or without text', async () => {
  await mount(Reviews)
  expect(host.querySelector('article script')).toBeNull()
  expect(host.textContent).toContain(row.content)
  expect(host.textContent).toContain('等待较久')
  expect(host.textContent).toContain('已赠抽奖机会')
  expect(host.querySelector('article a')?.getAttribute('href')).toBe('/shop-admin/orders?order_id=73')
  expect(button('[data-queue="pending"]').textContent).toContain('5')
  await click('[data-queue="low"]')
  expect(host.textContent).toContain('包含 2 星')
  expect(host.querySelector('article')?.textContent).toContain('仅评分')
  expect(host.querySelector('article button')).toBeNull()
  await fill('[name="product_id"]', '19')
  await fill('[name="order_no"]', ' EX-73 ')
  await click('form [type="submit"]')
  expect(api.get).toHaveBeenLastCalledWith('/admin/reviews', {
    params: { page: 1, page_size: 20, status: undefined, low: true, order_no: 'EX-73', product_id: 19 },
  })
  await fill('[name="product_id"]', '-2')
  expect(button('form [type="submit"]').disabled).toBe(true)
})

it('uses the displayed version and requires a non-empty reason for returning even public reviews', async () => {
  await mount(Reviews)
  await click('[data-op="approve"]')
  expect(api.post).toHaveBeenCalledWith('/admin/reviews/6/moderate', { action: 'approve', reason: '', version: 9 })
  await click('[data-queue="published"]')
  await click('[data-op="return"]')
  const selector = 'article [type="submit"]'
  await fill('textarea', '   ')
  expect(button(selector).disabled).toBe(true)
  await fill('textarea', 'a'.repeat(201))
  expect(button(selector).disabled).toBe(true)
  await fill('textarea', ' Remove email ')
  await click(selector)
  expect(api.post).toHaveBeenLastCalledWith('/admin/reviews/6/moderate', { action: 'return', reason: 'Remove email', version: 9 })
})

it('keeps drafts on conflict and supports updating or explicitly clearing the public response', async () => {
  await mount(Reviews)
  await click('[data-queue="published"]')
  await click('[data-op="reply"]')
  expect(host.querySelector('textarea')?.value).toBe('Previous reply')
  await fill('textarea', 'New reply')
  api.post.mockRejectedValueOnce(new Error('conflict'))
  await click('article [type="submit"]')
  expect(api.post).toHaveBeenCalledWith('/admin/reviews/6/reply', { reply: 'New reply', version: 9 })
  expect(host.querySelector('textarea')?.value).toBe('New reply')
  await fill('textarea', '')
  expect(button('article [type="submit"]').textContent).toContain('删除回复')
  await click('article [type="submit"]')
  expect(api.post).toHaveBeenLastCalledWith('/admin/reviews/6/reply', { reply: '', version: 9 })
})

it('does not show order, settings or write controls without permission', async () => {
  hasPermission.mockImplementation(key => key === 'GET:/admin/reviews')
  await mount(Reviews)
  expect(api.get).toHaveBeenCalledTimes(1)
  expect(host.querySelector('a, article button')).toBeNull()
  await click('[data-queue="published"]')
  expect(host.querySelector('article button')).toBeNull()
})

it('keeps rewards off independently, validates the four numeric limits and saves the full settings', async () => {
  await mount(ReviewSettings)
  expect(button('[data-setting="enabled"]').getAttribute('aria-checked')).toBe('true')
  expect(button('[data-setting="reward_enabled"]').getAttribute('aria-checked')).toBe('false')
  await click('[data-mode="auto"]')
  await click('[data-setting="guest_enabled"]')
  for (const [field, bad, good] of [
    ['review_days', '366', '30'], ['max_length', '501', '500'],
    ['low_rating', '5', '2'], ['reward_chances', '0', '3'],
  ] as const) {
    await fill('[name="' + field + '"]', bad)
    expect(button('button[type="submit"]').disabled).toBe(true)
    expect(host.querySelector('[role="alert"]')).not.toBeNull()
    await fill('[name="' + field + '"]', good)
    expect(button('button[type="submit"]').disabled).toBe(false)
  }
  expect(api.put).not.toHaveBeenCalled()
  await click('[data-setting="reward_enabled"]')
  api.put.mockResolvedValueOnce({ data: {} })
  await click('button[type="submit"]')
  expect(api.put).toHaveBeenCalledWith('/admin/settings/reviews', {
    ...settings, moderation: 'auto', guest_enabled: false, review_days: 30,
    max_length: 500, low_rating: 2, reward_enabled: true, reward_chances: 3,
  })
  expect(button('button[type="submit"]').disabled).toBe(true)
})

it('renders read-only settings without a save action for administrators lacking write permission', async () => {
  hasPermission.mockImplementation(key => key === 'GET:/admin/settings/reviews')
  await mount(ReviewSettings)
  expect(host.querySelector('fieldset')?.disabled).toBe(true)
  expect(host.querySelector('button[type="submit"]')).toBeNull()
  expect(host.querySelector('a')).toBeNull()
})
