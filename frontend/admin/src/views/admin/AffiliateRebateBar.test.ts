import { createApp, nextTick, type App } from 'vue'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import AffiliateRebateBar from './AffiliateRebateBar.vue'

const api = vi.hoisted(() => ({ getAffiliateRebateBar: vi.fn(), updateAffiliateRebateBar: vi.fn() }))
const auth = vi.hoisted(() => ({ hasPermission: vi.fn(() => true) }))
const notice = vi.hoisted(() => ({ notifySuccess: vi.fn(), notifyError: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => auth }))
vi.mock('@/utils/notify', () => notice)

const emptyText = { title: '', earned: '', anonymous: '', invite: '', share: '', how: '', guide: '', description: '', go: '' }
const defaults = {
  pages: { home_enabled: true, routes: {} },
  enabled: false, position: 'middle', style: 'strip', effect: 'up', interval_ms: 4500,
  color: 'green', radius: 16, show_avatar: true, show_time: true, show_more: true, max_items: 10,
  spotlight: {
    mode: 'stage', rotate: true, interval_ms: 10000, page_size: 3,
    invite_enabled: true, invite_image: '', invite_path: '/me/affiliate',
    copy: { 'zh-CN': emptyText, 'zh-TW': emptyText, 'en-US': emptyText },
  },
}
const host = document.createElement('div')
let app: App
const mount = async () => {
  document.body.append(host)
  app = createApp(AffiliateRebateBar).use(createPinia()).use(i18n)
  app.mount(host)
  await nextTick()
  await nextTick()
}
const button = (text: string) => [...host.querySelectorAll('button')].find(el => el.textContent?.trim() === text)
const click = async (text: string) => {
  button(text)!.click()
  await nextTick()
  await nextTick()
}
const change = async (selector: string, value: string) => {
  const field = host.querySelector<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>(selector)!
  field.value = value
  field.dispatchEvent(new Event(field.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
  await nextTick()
  await nextTick()
}

beforeEach(() => {
  vi.clearAllMocks()
  auth.hasPermission.mockReturnValue(true)
  api.getAffiliateRebateBar.mockResolvedValue({ data: { data: defaults } })
  api.updateAffiliateRebateBar.mockImplementation(async data => ({ data: { data } }))
})
afterEach(() => {
  app.unmount()
  host.remove()
  i18n.global.locale.value = 'zh-CN'
  vi.useRealTimers()
})

it('previews changes locally, saves all options and restores defaults only on explicit save', async () => {
  await mount()
  expect(host.querySelector('.feed')).toBeNull()
  host.querySelector<HTMLButtonElement>('[role=switch]')!.click()
  await click('独立返利栏')
  await click('首页顶部')
  await click('返利列表')
  host.querySelector<HTMLButtonElement>('[aria-label=宝石蓝]')!.click()
  const timer = host.querySelector<HTMLInputElement>('[type=range]')!
  timer.value = '8000'
  timer.dispatchEvent(new Event('input'))
  host.querySelector<HTMLButtonElement>('[role=checkbox]')!.click()
  await nextTick()
  const feed = host.querySelector('[data-position=above][data-style=list][data-color=blue]')!
  expect(feed.querySelectorAll('.entry')).toHaveLength(3)
  expect(feed.querySelector('.entry svg')).toBeNull()
  await click('查看全部')
  expect(feed.querySelectorAll('.entry')).toHaveLength(10)
  await change('#rebate-max-items', '6')
  expect(feed.querySelectorAll('.entry')).toHaveLength(6)
  host.querySelector<HTMLButtonElement>('[data-max-items-preset="10"]')!.click()
  await nextTick()
  expect(feed.querySelectorAll('.entry')).toHaveLength(10)
  await click('手机')
  expect(host.querySelector('.screen.phone')).not.toBeNull()
  expect(api.updateAffiliateRebateBar).not.toHaveBeenCalled()
  await click('保存设置')
  expect(api.updateAffiliateRebateBar).toHaveBeenCalledWith({
    ...defaults, enabled: true, position: 'above', style: 'list', color: 'blue', interval_ms: 8000, show_avatar: false,
    spotlight: { ...defaults.spotlight, mode: 'inline' },
  })
  expect(button('保存设置')!.disabled).toBe(true)
  await click('恢复默认')
  expect(api.updateAffiliateRebateBar).toHaveBeenCalledTimes(1)
  await click('保存设置')
  expect(api.updateAffiliateRebateBar).toHaveBeenLastCalledWith(defaults)
})

it('keeps the activity card exclusive to home and copies its settings to other pages as summaries', async () => {
  api.getAffiliateRebateBar.mockResolvedValue({ data: { data: { ...defaults, enabled: true } } })
  await mount()
  await click('首页活动卡片')
  expect(host.querySelectorAll('button[data-mode]')).toHaveLength(4)
  expect(host.querySelectorAll('button[data-mode][aria-pressed=true]')).toHaveLength(1)
  expect(host.querySelector('.summary, .side-link, .feed')).toBeNull()
  expect(host.querySelector('.activity-card')?.textContent).toContain('邀请返利')
  await change('[type=range]', '7500')
  await click('动态文案')
  expect(host.querySelector<HTMLInputElement>('#rebate-text-title')?.placeholder).toBe('邀请返利')
  await change('#rebate-text-title', '我的返利')
  await change('#rebate-text-earned', '已获得')
  await click('邀请卡')
  await change('#rebate-invite-path', '/me/affiliate?from=activity')
  await change('#rebate-route', 'products')
  host.querySelector<HTMLButtonElement>('#rebate-add')!.click()
  await nextTick()
  expect(button('首页活动卡片')).toBeUndefined()
  expect(button('单条摘要')?.getAttribute('aria-pressed')).toBe('true')
  expect(host.querySelector('.summary')?.textContent).toContain('已获得')
  await click('保存设置')
  const copied = { interval_ms: 7500, invite_path: '/me/affiliate?from=activity', copy: { 'zh-CN': { title: '我的返利', earned: '已获得' } } }
  expect(api.updateAffiliateRebateBar.mock.calls[0]![0]).toMatchObject({
    spotlight: { ...copied, mode: 'activity' },
    pages: { routes: { products: { spotlight: { ...copied, mode: 'stage' } } } },
  })
  host.querySelector<HTMLButtonElement>('[data-route=home]')!.click()
  await nextTick()
  expect(host.querySelector('.activity-card')?.textContent).toContain('我的返利')
  expect(button('首页活动卡片')?.getAttribute('aria-pressed')).toBe('true')
  await click('独立返利栏')
  expect(host.querySelector('.activity-card')).toBeNull()
  expect(host.querySelector('.feed')).not.toBeNull()
})

it('edits pages independently, validates hidden drafts and saves removals', async () => {
  api.getAffiliateRebateBar.mockResolvedValue({ data: { data: { ...defaults, enabled: true, pages: undefined } } })
  await mount()
  const press = async (selector: string) => {
    host.querySelector<HTMLButtonElement>(selector)!.click()
    await nextTick()
  }
  await press('#rebate-page-enabled')
  await change('#rebate-route', 'product-detail')
  await press('#rebate-add')
  await click('侧边吸附')
  await click('邀请卡')
  await change('#rebate-invite-path', '//external.example')
  await change('#rebate-route', 'personal-center-orders')
  await press('#rebate-add')
  await click('独立返利栏')
  await click('页面底部')
  await click('返利列表')
  expect(host.querySelector('.feed[data-position=below][data-style=list]')).not.toBeNull()
  await click('保存设置')
  expect(api.updateAffiliateRebateBar).not.toHaveBeenCalled()
  expect(host.querySelector('[data-route=product-detail]')?.getAttribute('aria-pressed')).toBe('true')
  await change('#rebate-invite-path', '/me/affiliate?from=product')
  await click('保存设置')
  expect(api.updateAffiliateRebateBar.mock.calls[0]![0]).toMatchObject({
    enabled: true, position: 'middle', spotlight: { mode: 'stage', invite_path: '/me/affiliate' },
    pages: { home_enabled: false, routes: {
      'product-detail': { enabled: true, spotlight: { mode: 'side', invite_path: '/me/affiliate?from=product' } },
      'personal-center-orders': { position: 'below', style: 'list', spotlight: { mode: 'inline', invite_path: '/me/affiliate' } },
    } },
  })
  await press('#rebate-remove')
  await click('保存设置')
  expect(Object.keys(api.updateAffiliateRebateBar.mock.calls[1]![0].pages.routes)).toEqual(['personal-center-orders'])
})

it('previews localized drafts and saves the invitation and rotation only through rebate settings', async () => {
  api.getAffiliateRebateBar.mockResolvedValue({ data: { data: { ...defaults, enabled: true } } })
  await mount()
  expect(host.querySelector('.summary')).not.toBeNull()
  await change('[type=range]', '7500')
  await change('#rebate-page-size', '2')
  await click('动态文案')
  await change('#rebate-text-title', '最新返利')
  expect(host.querySelector('.dock h3')?.textContent).toBe('最新返利')
  expect(host.querySelectorAll('.dock .entry')).toHaveLength(2)
  await change('#rebate-language', 'en-US')
  await change('#rebate-text-title', 'Latest rewards')
  await click('邀请卡')
  await change('#rebate-text-description', 'Share your link.')
  expect(host.querySelector('.dock')?.textContent).toContain('Share your link.')
  await change('#rebate-language', 'zh-CN')
  await change('#rebate-text-description', '分享链接参与')
  await change('#rebate-invite-path', '/me/affiliate?from=home')
  expect(api.updateAffiliateRebateBar).not.toHaveBeenCalled()
  expect(defaults.spotlight.copy['zh-CN'].title).toBe('')
  await click('保存设置')
  expect(api.updateAffiliateRebateBar).toHaveBeenCalledTimes(1)
  expect(api.updateAffiliateRebateBar.mock.calls[0]![0]).toMatchObject({
    interval_ms: 4500,
    spotlight: {
      mode: 'stage', page_size: 2, interval_ms: 7500, invite_path: '/me/affiliate?from=home',
      copy: {
        'zh-CN': { title: '最新返利', description: '分享链接参与' },
        'en-US': { title: 'Latest rewards', description: 'Share your link.' },
        'zh-TW': emptyText,
      },
    },
  })
  expect(notice.notifySuccess).toHaveBeenCalled()
  expect(button('保存设置')!.disabled).toBe(true)
})

it('rejects unsafe invitation links and can hide the invitation independently', async () => {
  await mount()
  await click('侧边吸附')
  await click('邀请卡')
  for (const path of ['//example.invalid', 'https://example.invalid', '/%2fexample.invalid', '/me/../admin', '/%5csite']) {
    await change('#rebate-invite-path', path)
    await click('保存设置')
    expect(host.querySelector('#rebate-invite-path')?.getAttribute('aria-invalid')).toBe('true')
  }
  expect(api.updateAffiliateRebateBar).not.toHaveBeenCalled()
  await change('#rebate-invite-path', '/me/affiliate')
  host.querySelector<HTMLButtonElement>('#rebate-invite-enabled')!.click()
  await nextTick()
  await click('保存设置')
  expect(api.updateAffiliateRebateBar.mock.calls[0]![0].spotlight).toMatchObject({ mode: 'side', invite_enabled: false })
})

it('retains read-only previews without exposing write controls and localizes every setting', async () => {
  auth.hasPermission.mockReturnValue(false)
  api.getAffiliateRebateBar.mockResolvedValue({ data: { data: {
    ...defaults, enabled: true, effect: 'none', show_more: false, spotlight: { ...defaults.spotlight, mode: 'inline' },
  } } })
  await mount()
  expect(auth.hasPermission).toHaveBeenCalledWith('PUT:/admin/settings/affiliate/rebate-bar')
  expect(host.querySelector('fieldset')!.disabled).toBe(true)
  expect(button('保存设置')).toBeUndefined()
  expect(host.querySelector('.feed button')).toBeNull()
  expect(host.querySelectorAll('[type=range]')).toHaveLength(1)
  const keys = Object.entries(i18n.global.getLocaleMessage('zh-CN').admin.rebateBar)
    .flatMap(([key, value]) => typeof value === 'string' ? [key] : Object.keys(value).map(child => key + '.' + child))
  for (const locale of ['zh-CN', 'zh-TW', 'en-US'] as const) {
    i18n.global.locale.value = locale
    await nextTick()
    for (const key of keys) expect(i18n.global.te('admin.rebateBar.' + key, locale)).toBe(true)
    expect(host.textContent).not.toContain('admin.rebateBar.')
  }
})

it('does not overwrite settings on failed reads and keeps local edits on save failure', async () => {
  api.getAffiliateRebateBar.mockRejectedValueOnce(new Error())
  await mount()
  expect(host.querySelector('fieldset')).toBeNull()
  expect(button('保存设置')).toBeUndefined()
  await click('刷新')
  await click('独立返利栏')
  await click('商品卡下方')
  api.updateAffiliateRebateBar.mockRejectedValueOnce(new Error())
  await click('保存设置')
  expect(notice.notifyError).toHaveBeenCalled()
  expect(notice.notifySuccess).not.toHaveBeenCalled()
  expect(button('商品卡下方')!.getAttribute('aria-pressed')).toBe('true')
  expect(button('保存设置')!.disabled).toBe(false)
})
