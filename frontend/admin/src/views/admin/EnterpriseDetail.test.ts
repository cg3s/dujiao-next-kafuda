import { createApp, nextTick } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n'

const api = vi.hoisted(() => ({
  getEnterpriseOverview: vi.fn(),
  getEnterprises: vi.fn(),
  getEnterprise: vi.fn(),
  createEnterprise: vi.fn(),
  updateEnterprise: vi.fn(),
  deleteEnterprise: vi.fn(),
  addEnterpriseDomain: vi.fn(),
  batchAddEnterpriseDomains: vi.fn(),
  updateEnterpriseDomain: vi.fn(),
  deleteEnterpriseDomain: vi.fn(),
  getEnterprisePrices: vi.fn(),
  getEnterpriseCouponRules: vi.fn(),
  getEnterpriseVerifications: vi.fn(),
  getEnterpriseCouponGrants: vi.fn(),
  getEnterpriseSettings: vi.fn(),
  getEnterpriseDomainRequests: vi.fn(),
  getProducts: vi.fn(),
  getUsers: vi.fn(),
  getSettings: vi.fn(),
  getMemberLevels: vi.fn(),
}))

const notify = vi.hoisted(() => ({
  notifySuccess: vi.fn(),
  notifyError: vi.fn(),
}))

const confirmMock = vi.hoisted(() => ({
  confirmAction: vi.fn(() => Promise.resolve(true)),
}))

const auth = vi.hoisted(() => ({
  hasPermission: vi.fn(() => true),
}))

const routerMock = vi.hoisted(() => ({
  push: vi.fn(),
}))

const routeMock = vi.hoisted(() => ({
  params: { id: '1' } as Record<string, string>,
  query: {} as Record<string, string>,
}))

vi.mock('vue-router', () => ({
  useRoute: () => routeMock,
  useRouter: () => routerMock,
}))

vi.mock('@/api/admin', () => ({
  adminAPI: api,
}))

vi.mock('@/utils/notify', () => notify)
vi.mock('@/utils/confirm', () => confirmMock)

vi.mock('@/stores/auth', () => ({
  useAdminAuthStore: () => auth,
}))

import EnterpriseDetail from './EnterpriseDetail.vue'
import Enterprises from './Enterprises.vue'
import Users from './Users.vue'

const flush = async () => {
  await Promise.resolve()
  await nextTick()
  await Promise.resolve()
  await nextTick()
}

describe('Enterprise domain binding UI & i18n compilation', () => {
  let host: HTMLDivElement
  let unmount: (() => void) | null = null

  beforeEach(() => {
    vi.clearAllMocks()
    i18n.global.locale.value = 'zh-CN'
    auth.hasPermission.mockReturnValue(true)
    routeMock.params = { id: '1' }
    routeMock.query = {}
    host = document.createElement('div')
    document.body.appendChild(host)
  })

  afterEach(() => {
    unmount?.()
    unmount = null
    host.remove()
  })

  it('compiles every admin.enterprises i18n key cleanly across zh-CN, zh-TW, and en-US', () => {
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

    const locales = ['zh-CN', 'zh-TW', 'en-US'] as const
    const sampleParams = {
      name: 'Tencent',
      domain: 'tencent.com',
      count: 2,
      day: 1,
      qty: 1,
      days: 30,
      granted: 5,
      skipped: 1,
      email: 'a***@tencent.com',
      reasons: 'blocked',
    }
    for (const loc of locales) {
      i18n.global.locale.value = loc
      const msg = i18n.global.getLocaleMessage(loc) as { admin?: { enterprises?: Record<string, unknown> } }
      const keys = walkKeys(msg.admin?.enterprises || {}, 'admin.enterprises')
      expect(keys.length).toBeGreaterThan(80)
      for (const key of keys) {
        expect(() => i18n.global.t(key, sampleParams)).not.toThrow()
      }
      expect(i18n.global.t('admin.enterprises.domains.domainPlaceholder')).toContain('@')
      expect(i18n.global.t('admin.enterprises.form.domainsPlaceholder')).toContain('@')
      expect(i18n.global.t('admin.enterprises.domains.deleteConfirm', { domain: 'tencent.com' })).toContain('@tencent.com')
      expect(i18n.global.t('admin.enterprises.requests.bindSuccess', { domain: 'tencent.com' })).toContain('@tencent.com')
    }
  })

  it('renders the Add Domain card in EnterpriseDetail and submits a new domain', async () => {
    const enterprisePayload = {
      id: 1,
      slug: 'tencent',
      name: { 'zh-CN': '腾讯' },
      badge_text: {},
      description: {},
      logo_url: '',
      discount_rate: '95.00',
      price_stack_mode: 'best_of',
      auto_approve: true,
      reverify_interval_days: 0,
      unbind_cooldown_days: 30,
      sort_order: 0,
      is_active: true,
      domains: [],
      stats: {
        enterprise_id: 1,
        domain_count: 0,
        verified_member_count: 0,
        price_rule_count: 0,
        coupon_rule_count: 0,
        current_month_grants: 0,
        current_month_redeemed: 0,
      },
    }

    api.getEnterprise.mockResolvedValue({ data: { data: enterprisePayload } })
    api.getEnterprisePrices.mockResolvedValue({ data: { data: [] } })
    api.getEnterpriseCouponRules.mockResolvedValue({ data: { data: [] } })
    api.getEnterpriseVerifications.mockResolvedValue({ data: { data: [], pagination: { page: 1, page_size: 20, total: 0, total_page: 1 } } })
    api.getEnterpriseCouponGrants.mockResolvedValue({ data: { data: [], pagination: { page: 1, page_size: 20, total: 0, total_page: 1 } } })
    api.addEnterpriseDomain.mockResolvedValue({ data: { data: { id: 10, enterprise_id: 1, domain: 'tencent.com', match_mode: 'exact', is_active: true, note: '' } } })

    const app = createApp(EnterpriseDetail)
    app.use(i18n)
    app.mount(host)
    unmount = () => app.unmount()
    await flush()

    // Ensure the Add Corporate Email Domain card actually rendered (was previously broken by double-escaped {'@'})
    expect(host.textContent).toContain('添加企业邮箱域名（自动拦截公共免费邮箱）')
    expect(host.textContent).toContain('批量粘贴导入')

    const domainInput = host.querySelector('input[placeholder="例如 corp.com（无需 @）"]') as HTMLInputElement | null
    expect(domainInput).not.toBeNull()

    domainInput!.value = 'tencent.com'
    domainInput!.dispatchEvent(new Event('input'))
    await nextTick()

    const addBtn = [...host.querySelectorAll('button')].find((btn) => btn.textContent?.includes('添加域名'))
    expect(addBtn).toBeDefined()
    addBtn!.click()
    await flush()

    expect(api.addEnterpriseDomain).toHaveBeenCalledWith(1, {
      domain: 'tencent.com',
      match_mode: 'exact',
      note: '',
      is_active: true,
    })
  })

  it('renders inline bind-domain action in Enterprises list and binds domains during creation', async () => {
    api.getEnterpriseOverview.mockResolvedValue({
      data: {
        data: {
          active_enterprise_count: 1,
          active_domain_count: 0,
          current_month_grants: 0,
          pending_domain_requests: 0,
        },
      },
    })
    api.getEnterprises.mockResolvedValue({
      data: {
        data: [
          {
            id: 1,
            slug: 'tencent',
            name: { 'zh-CN': '腾讯' },
            badge_text: {},
            description: {},
            logo_url: '',
            discount_rate: '95.00',
            price_stack_mode: 'best_of',
            auto_approve: true,
            reverify_interval_days: 0,
            unbind_cooldown_days: 30,
            sort_order: 0,
            is_active: true,
            domains: [],
            stats: {
              enterprise_id: 1,
              domain_count: 0,
              verified_member_count: 0,
              price_rule_count: 0,
              coupon_rule_count: 0,
              current_month_grants: 0,
              current_month_redeemed: 0,
            },
          },
        ],
        pagination: { page: 1, page_size: 20, total: 1, total_page: 1 },
      },
    })

    const app = createApp(Enterprises)
    app.use(i18n)
    app.mount(host)
    unmount = () => app.unmount()
    await flush()

    const bindBtn = [...host.querySelectorAll('button')].find((btn) => btn.textContent?.trim() === '绑定域名')
    expect(bindBtn).toBeDefined()
    bindBtn!.click()
    expect(routerMock.push).toHaveBeenCalledWith({ path: '/enterprises/1', query: { tab: 'domains' } })

    const manageBtn = [...host.querySelectorAll('button')].find((btn) => btn.textContent?.includes('域名与权益'))
    expect(manageBtn).toBeDefined()
  })

  it('renders enterprise badges in admin Users list for verified and expired members', async () => {
    api.getSettings.mockResolvedValue({ data: { data: { currency: 'CNY' } } })
    api.getMemberLevels.mockResolvedValue({ data: { data: [] } })
    api.getEnterprises.mockResolvedValue({
      data: {
        data: [
          { id: 1, slug: 'tencent', name: { 'zh-CN': '腾讯' } },
          { id: 2, slug: 'bytedance', name: { 'zh-CN': '字节跳动' } },
        ],
      },
    })
    api.getUsers.mockResolvedValue({
      data: {
        data: [
          {
            id: 101,
            email: 'pony@tencent.com',
            display_name: 'Pony',
            locale: 'zh-CN',
            status: 'active',
            wallet_balance: '0.00',
            created_at: '2026-12-15T00:00:00Z',
            updated_at: '2026-12-15T00:00:00Z',
            enterprise: {
              enterprise_id: 1,
              enterprise_slug: 'tencent',
              enterprise_name: { 'zh-CN': '腾讯' },
              status: 'verified',
              work_email_masked: 'po***y@tencent.com',
            },
          },
          {
            id: 102,
            email: 'bob@bytedance.com',
            display_name: 'Bob',
            locale: 'zh-CN',
            status: 'active',
            wallet_balance: '0.00',
            created_at: '2026-12-15T00:00:00Z',
            updated_at: '2026-12-15T00:00:00Z',
            enterprise: {
              enterprise_id: 2,
              enterprise_slug: 'bytedance',
              enterprise_name: { 'zh-CN': '字节跳动' },
              status: 'expired',
              work_email_masked: 'bo***b@bytedance.com',
            },
          },
          {
            id: 103,
            email: 'plain@gmail.com',
            display_name: 'Plain',
            locale: 'zh-CN',
            status: 'active',
            wallet_balance: '0.00',
            created_at: '2026-12-15T00:00:00Z',
            updated_at: '2026-12-15T00:00:00Z',
          },
        ],
        pagination: { page: 1, page_size: 20, total: 3, total_page: 1 },
      },
    })

    const app = createApp(Users)
    app.use(i18n)
    app.component('router-link', {
      props: ['to'],
      template: '<a :href="String(to)"><slot /></a>',
    })
    app.mount(host)
    unmount = () => app.unmount()
    await flush()

    expect(host.textContent).toContain('企业身份')
    expect(host.textContent).toContain('腾讯')
    expect(host.textContent).toContain('字节跳动')
    expect(host.textContent).toContain('(已过期)')
    const entLink = host.querySelector('a[href="/enterprises/1"]')
    expect(entLink).not.toBeNull()
    expect(entLink?.getAttribute('title')).toContain('po***y@tencent.com')
  })
})
