import { createApp, h, nextTick, reactive, type App } from 'vue'
import { createPinia } from 'pinia'
import { afterEach, expect, it, vi } from 'vitest'
import type { AffiliateRebateBarSetting, AffiliateRebateCopy } from '@/api/admin'
import i18n from '@/i18n'
import Preview from './AffiliateRebateBarPreview.vue'

const host = document.createElement('div')
let app: App
function mount() {
  const text: AffiliateRebateCopy = {
    title: '', earned: '', anonymous: '', invite: '', share: '', how: '', guide: '', description: '', go: '',
  }
  const settings = reactive<AffiliateRebateBarSetting>({
    enabled: true, position: 'middle', style: 'strip', effect: 'up', interval_ms: 4500,
    color: 'green', radius: 16, show_avatar: true, show_time: true, show_more: true, max_items: 16,
    spotlight: {
      mode: 'stage', rotate: true, interval_ms: 3000, page_size: 3, invite_enabled: true,
      invite_image: '', invite_path: '/me/affiliate',
      copy: { 'zh-CN': { ...text }, 'zh-TW': { ...text }, 'en-US': { ...text, title: 'Recent rewards' } },
    },
  })
  const state = reactive({
    language: 'zh-CN' as 'zh-CN' | 'zh-TW' | 'en-US',
    section: 'display' as 'display' | 'copy' | 'invite',
  })
  app = createApp({ render: () => h(Preview, { settings, ...state }) }).use(createPinia()).use(i18n)
  app.mount(host)
  return { state, settings, spotlight: settings.spotlight }
}

async function click(selector: string) {
  host.querySelector<HTMLButtonElement>(selector)!.click()
  await nextTick()
}

afterEach(() => {
  app.unmount()
  vi.useRealTimers()
})

it('rotates the stage summary on its own interval and pauses for hover and history', async () => {
  vi.useFakeTimers()
  const { spotlight, settings } = mount()
  const trigger = host.querySelector<HTMLButtonElement>('.summary')!
  expect(trigger.textContent).toContain('XJNZ')
  trigger.dispatchEvent(new MouseEvent('mouseenter'))
  await nextTick()
  await vi.advanceTimersByTimeAsync(3500)
  expect(trigger.textContent).toContain('XJNZ')
  trigger.dispatchEvent(new MouseEvent('mouseleave'))
  await nextTick()
  await vi.advanceTimersByTimeAsync(3000)
  expect(trigger.textContent).toContain('UV72')
  await click('.summary')
  expect(host.querySelectorAll('.dock-body .entry')).toHaveLength(3)
  await click('.dock footer button:last-child')
  await vi.advanceTimersByTimeAsync(9000)
  expect(host.querySelector('.dock-body')?.textContent).toContain('R6V4')
  expect(trigger.textContent).toContain('UV72')
  spotlight.page_size = 12
  settings.show_more = settings.show_time = settings.show_avatar = false
  await nextTick()
  expect(host.querySelectorAll('.dock-body .entry')).toHaveLength(12)
  expect(host.querySelector('time, .face, .dock footer button')).toBeNull()
})

it('previews one rotating referral activity without timestamps or avatars and pauses on focus and details', async () => {
  vi.useFakeTimers()
  const { spotlight, state } = mount()
  spotlight.mode = 'activity'
  await nextTick()
  const card = host.querySelector<HTMLButtonElement>('.activity-card')!
  expect(card.textContent).toContain('邀请返利')
  expect(card.textContent).toContain('SHPX')
  expect(card.textContent).toContain('获得返利')
  expect(card.textContent).toContain('6.29')
  expect(card.querySelector('time, .face')).toBeNull()
  expect(host.querySelector('.summary, .side-link, .feed')).toBeNull()
  card.dispatchEvent(new FocusEvent('focus'))
  await vi.advanceTimersByTimeAsync(3500)
  expect(card.textContent).toContain('SHPX')
  card.dispatchEvent(new FocusEvent('blur'))
  await nextTick()
  await vi.advanceTimersByTimeAsync(3000)
  expect(card.textContent).toContain('UV72')
  await click('.activity-card')
  expect(host.querySelector('.dock-body')?.textContent).toContain('SHPX')
  expect(host.querySelector('.dock-body time')).not.toBeNull()
  await vi.advanceTimersByTimeAsync(7500)
  expect(card.textContent).toContain('UV72')
  await click('.activity-card')
  spotlight.rotate = false
  spotlight.invite_enabled = false
  await nextTick()
  expect(card.textContent).toContain('全站返利动态')
  await vi.advanceTimersByTimeAsync(4500)
  expect(card.textContent).toContain('SHPX')
  state.language = 'en-US'
  await nextTick()
  expect(card.textContent).toContain('Recent rewards')
})

it('simulates an empty activity card with a local invite destination or no entry at all', async () => {
  const { spotlight, settings } = mount()
  spotlight.mode = 'activity'
  spotlight.invite_path = '/me/affiliate?from=activity'
  spotlight.copy['zh-CN'].share = '分享邀请链接'
  await nextTick()
  const empty = [...host.querySelectorAll('button')].find(button => button.textContent?.trim() === '模拟无记录')!
  empty.click()
  await nextTick()
  expect(host.querySelector('.activity-card')?.textContent).toContain('分享邀请链接')
  expect(host.querySelector('.activity-card')?.textContent).not.toContain('SHPX')
  await click('.activity-card')
  expect(host.querySelector('.activity-slot code')?.textContent).toBe(spotlight.invite_path)
  expect(host.querySelector('.dock, a')).toBeNull()
  spotlight.invite_enabled = false
  await nextTick()
  expect(host.querySelector('.activity-card, .activity-slot code')).toBeNull()
  expect(host.querySelector('.activity-slot')?.textContent).toContain('首页将隐藏此卡片')
  settings.enabled = false
  await nextTick()
  expect(host.querySelector('.activity-slot')).toBeNull()
})

it('previews the selected locale and invitation changes without navigating or exposing real data', async () => {
  const { state, settings, spotlight } = mount()
  state.language = 'en-US'
  state.section = 'copy'
  await nextTick()
  expect(host.querySelector('.dock h3')?.textContent).toBe('Recent rewards')
  state.section = 'invite'
  await nextTick()
  expect(host.querySelector('.guide')).not.toBeNull()
  spotlight.copy['en-US'].how = 'Learn how'
  await nextTick()
  expect(host.querySelector('.invite-link')?.textContent).toContain('Learn how')
  spotlight.copy['en-US'].description = 'Share your own referral link.'
  spotlight.invite_image = '/uploads/icons/gift.webp'
  await nextTick()
  expect(host.querySelector('.guide p')?.textContent).toBe('Share your own referral link.')
  expect(host.querySelector('.guide img')?.getAttribute('src')).toContain('/uploads/icons/gift.webp')
  for (const path of ['/uploads/icons/gift.svg', '/uploads/../gift.png', 'https://example.invalid/gift.png', '/UPLOADS/icons/gift.png']) {
    spotlight.invite_image = path
    await nextTick()
    expect(host.querySelector('.guide img')).toBeNull()
  }
  await click('.go')
  expect(host.querySelector('.guide code')?.textContent).toBe('/me/affiliate')
  expect(host.querySelector('a')).toBeNull()
  spotlight.invite_enabled = false
  state.section = 'copy'
  await nextTick()
  expect(host.querySelector('.invitation')).toBeNull()
  settings.enabled = false
  await nextTick()
  expect(host.querySelector('.summary, .side-link, .dock, .feed')).toBeNull()
})

it('moves the side trigger to the mobile header and keeps inline copy separate from invitations', async () => {
  const { spotlight, settings } = mount()
  spotlight.mode = 'side'
  await nextTick()
  expect(host.querySelector('.stage .side-link')).not.toBeNull()
  expect(host.querySelector('.entry')).toBeNull()
  await click('.side-link')
  await click('[aria-label="手机"]')
  expect(host.querySelector('.screen.phone header .side-link')).not.toBeNull()
  expect(host.querySelector('.dock')).not.toBeNull()
  spotlight.mode = 'inline'
  spotlight.copy['zh-CN'].title = '返利公屏'
  spotlight.copy['zh-CN'].earned = '已获得'
  await nextTick()
  expect(host.querySelector('.feed')?.textContent).toContain('返利公屏')
  expect(host.querySelector('.feed')?.textContent).toContain('已获得')
  expect(host.querySelector('.side-link, .dock, .invite-link')).toBeNull()
  await click('.feed [aria-expanded=false]')
  expect(host.querySelectorAll('.feed .entry')).toHaveLength(12)
  await click('.feed footer button:last-child')
  expect(host.querySelectorAll('.feed .entry')).toHaveLength(4)
  settings.max_items = 10
  await nextTick()
  expect(host.querySelectorAll('.feed .entry')).toHaveLength(10)
})
