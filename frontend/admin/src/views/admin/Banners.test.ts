import { createApp, nextTick } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n'

const api = vi.hoisted(() => ({
  getBanners: vi.fn(),
  getBanner: vi.fn(),
  createBanner: vi.fn(),
  updateBanner: vi.fn(),
  deleteBanner: vi.fn(),
}))

const notify = vi.hoisted(() => ({
  notifySuccess: vi.fn(),
  notifyError: vi.fn(),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: api,
}))

vi.mock('@/utils/notify', () => notify)

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: {} }),
}))

import Banners from './Banners.vue'

const flush = async () => {
  await Promise.resolve()
  await nextTick()
  await Promise.resolve()
  await nextTick()
}

describe('Banners admin dynamic inline controls & i18n', () => {
  let host: HTMLDivElement
  let unmount: (() => void) | null = null

  beforeEach(() => {
    vi.clearAllMocks()
    i18n.global.locale.value = 'zh-CN'
    host = document.createElement('div')
    document.body.appendChild(host)
  })

  afterEach(() => {
    unmount?.()
    unmount = null
    host.remove()
  })

  it('compiles all admin.banners i18n keys cleanly across zh-CN, zh-TW, and en-US', () => {
    const walkKeys = (obj: Record<string, unknown>, prefix: string): string[] => {
      const keys: string[] = []
      for (const [k, v] of Object.entries(obj)) {
        const next = `${prefix}.${k}`
        if (typeof v === 'string') {
          keys.push(next)
        } else if (v && typeof v === 'object' && !Array.isArray(v)) {
          keys.push(...walkKeys(v as Record<string, unknown>, next))
        }
      }
      return keys
    }
    const params = { name: 'Promo', lang: '简体中文', message: 'err', seconds: 5 }
    for (const locale of ['zh-CN', 'zh-TW', 'en-US'] as const) {
      i18n.global.locale.value = locale
      const msg = i18n.global.getLocaleMessage(locale) as any
      const keys = walkKeys(msg.admin.banners, 'admin.banners')
      expect(keys.length).toBeGreaterThan(30)
      for (const key of keys) {
        const rendered = i18n.global.t(key, params)
        expect(rendered).toBeTruthy()
        expect(rendered).not.toBe(key)
      }
    }
  })

  it('toggles sticky and active switches inline and persists dynamic banner fields immediately', async () => {
    const row = {
      id: 7,
      name: 'Enterprise Promo',
      position: 'home_hero',
      display_style: 'pill',
      display_scope: 'all_pages',
      is_sticky: false,
      auto_play_seconds: 8,
      title: { 'zh-CN': '企业认证 95 折', 'zh-TW': '', 'en-US': '' },
      subtitle: { 'zh-CN': '每月赠券', 'zh-TW': '', 'en-US': '' },
      image: '/uploads/banner.jpg',
      mobile_image: '',
      link_type: 'internal',
      link_value: '/me',
      open_in_new_tab: false,
      is_active: true,
      sort_order: 10,
      created_at: '2026-12-16T00:00:00Z',
      updated_at: '2026-12-16T00:00:00Z',
    }
    api.getBanners.mockResolvedValue({
      data: {
        data: [row],
        pagination: { page: 1, page_size: 10, total: 1, total_page: 1 },
      },
    })
    api.updateBanner.mockImplementation(async (_id: number, payload: Record<string, unknown>) => ({
      data: { data: { ...row, ...payload } },
    }))

    const app = createApp(Banners)
    app.use(i18n)
    app.mount(host)
    unmount = () => app.unmount()
    await flush()

    const stickySwitch = host.querySelector('[data-testid="banner-sticky-7"]') as HTMLButtonElement | null
    expect(stickySwitch).not.toBeNull()
    stickySwitch!.click()
    await flush()

    expect(api.updateBanner).toHaveBeenCalledTimes(1)
    expect(api.updateBanner.mock.calls[0]?.[0]).toBe(7)
    expect(api.updateBanner.mock.calls[0]?.[1]).toMatchObject({
      position: 'home_hero',
      display_style: 'pill',
      display_scope: 'all_pages',
      is_sticky: true,
      auto_play_seconds: 8,
      is_active: true,
    })
    expect(notify.notifySuccess).toHaveBeenCalledTimes(1)
  })
})
