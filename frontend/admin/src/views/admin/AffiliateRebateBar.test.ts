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

const defaults = {
  enabled: false, position: 'middle', style: 'strip', effect: 'up', interval_ms: 4500,
  color: 'green', radius: 16, show_avatar: true, show_time: true, show_more: true,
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
  await click('横幅上方')
  await click('返利列表')
  host.querySelector<HTMLButtonElement>('[aria-label=宝石蓝]')!.click()
  const timer = host.querySelector<HTMLInputElement>('[type=range]')!
  timer.value = '8000'
  timer.dispatchEvent(new Event('input'))
  host.querySelector<HTMLButtonElement>('[role=checkbox]')!.click()
  await nextTick()
  const feed = host.querySelector('[data-position=above][data-style=list][data-color=blue]')!
  expect(feed.querySelectorAll('.entry')).toHaveLength(3)
  expect(feed.querySelector('.face')).toBeNull()
  await click('查看全部')
  expect(feed.querySelectorAll('.entry')).toHaveLength(6)
  await click('手机')
  expect(host.querySelector('.screen.phone')).not.toBeNull()
  expect(api.updateAffiliateRebateBar).not.toHaveBeenCalled()
  await click('保存设置')
  expect(api.updateAffiliateRebateBar).toHaveBeenCalledWith({
    ...defaults, enabled: true, position: 'above', style: 'list', color: 'blue', interval_ms: 8000, show_avatar: false,
  })
  expect(button('保存设置')!.disabled).toBe(true)
  await click('恢复默认')
  expect(api.updateAffiliateRebateBar).toHaveBeenCalledTimes(1)
  await click('保存设置')
  expect(api.updateAffiliateRebateBar).toHaveBeenLastCalledWith(defaults)
})

it('retains read-only previews without exposing write controls and localizes every setting', async () => {
  auth.hasPermission.mockReturnValue(false)
  api.getAffiliateRebateBar.mockResolvedValue({ data: { data: { ...defaults, enabled: true, effect: 'none', show_more: false } } })
  await mount()
  expect(auth.hasPermission).toHaveBeenCalledWith('PUT:/admin/settings/affiliate/rebate-bar')
  expect(host.querySelector('fieldset')!.disabled).toBe(true)
  expect(button('保存设置')).toBeUndefined()
  expect(host.querySelector('.feed button')).toBeNull()
  expect(host.querySelectorAll('[type=range]')).toHaveLength(1)
  const keys = Object.keys(i18n.global.getLocaleMessage('zh-CN').admin.rebateBar)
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
  await click('商品卡下方')
  api.updateAffiliateRebateBar.mockRejectedValueOnce(new Error())
  await click('保存设置')
  expect(notice.notifyError).toHaveBeenCalled()
  expect(notice.notifySuccess).not.toHaveBeenCalled()
  expect(button('商品卡下方')!.getAttribute('aria-pressed')).toBe('true')
  expect(button('保存设置')!.disabled).toBe(false)
})
