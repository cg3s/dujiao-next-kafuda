import { createApp, nextTick } from 'vue'
import { createPinia } from 'pinia'
import { afterEach, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import { useSiteBrandStore } from '@/stores/siteBrand'
import AdminLayout from './AdminLayout.vue'

const { getPublicConfig, getUpdateCapability, checkSystemUpdate } = vi.hoisted(() => ({
  getPublicConfig: vi.fn(), getUpdateCapability: vi.fn(), checkSystemUpdate: vi.fn(),
}))
vi.mock('@/api/admin', () => ({ adminAPI: { getPublicConfig, getUpdateCapability, checkSystemUpdate } }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission: () => false }) }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/', query: {} }),
  RouterLink: { render: () => null },
  RouterView: { render: () => null },
}))

const host = document.createElement('div')
const mountLayout = () => {
  localStorage.setItem('admin_sidebar_collapsed', 'false')
  document.body.append(host)
  const app = createApp(AdminLayout).use(createPinia()).use(i18n)
  app.mount(host)
  return app
}
afterEach(() => {
  host.remove()
  localStorage.clear()
  i18n.global.locale.value = 'zh-CN'
  vi.clearAllMocks()
})

const releases = 'https://github.com/cg3s/dujiao-next-kafuda/releases'

it('shows the running version while checking and after a release API rate limit', async () => {
  getPublicConfig.mockResolvedValueOnce({ data: { data: { app_version: 'v0.3.24' } } })
  let resolveCapability!: (value: unknown) => void
  let rejectCheck!: (reason: unknown) => void
  getUpdateCapability.mockReturnValueOnce(new Promise(resolve => { resolveCapability = resolve }))
  checkSystemUpdate.mockReturnValueOnce(new Promise((_, reject) => { rejectCheck = reject }))
  const app = mountLayout()
  try {
    await nextTick()
    host.querySelector<HTMLButtonElement>('button[title="检测更新"]')!.click()
    await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')?.textContent).toContain('检测中'))
    const dialog = document.querySelector('[role="dialog"]')!
    expect(dialog.textContent).toContain('当前版本')
    expect(dialog.textContent).toContain('v0.3.24')
    resolveCapability({ data: { data: {
      current_version: 'v0.3.25', source: releases, capability: { can_update: true }, state: { status: 'idle' },
    } } })
    rejectCheck({ response: { status: 429 } })
    await vi.waitFor(() => expect(dialog.textContent).toContain('GitHub 请求次数已超限'))
    expect(dialog.textContent).toContain('v0.3.25')
    expect(dialog.textContent).not.toContain('最新版本')
    expect(dialog.textContent).not.toContain('一键升级')
    expect(dialog.querySelector('a')?.href).toBe(releases)
    expect(getPublicConfig).toHaveBeenCalledTimes(1)
  } finally {
    app.unmount()
  }
})

it('keeps the running and latest versions distinct and links to the specific release', async () => {
  getPublicConfig.mockResolvedValueOnce({ data: { data: { app_version: 'v0.3.24' } } })
  getUpdateCapability.mockResolvedValueOnce({ data: { data: {
    current_version: 'v0.3.25', source: releases, capability: { can_update: true }, state: { status: 'idle' },
  } } })
  const release = releases + '/tag/v0.3.26'
  checkSystemUpdate.mockResolvedValueOnce({ data: { data: {
    current_version: 'v0.3.25', latest_version: 'v0.3.26', has_update: true, release_url: release,
  } } })
  const app = mountLayout()
  try {
    await nextTick()
    host.querySelector<HTMLButtonElement>('button[title="检测更新"]')!.click()
    await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')?.textContent).toContain('一键升级'))
    const dialog = document.querySelector('[role="dialog"]')!
    expect([...dialog.querySelectorAll('dd')].map(el => el.textContent)).toEqual(['v0.3.25', 'v0.3.26'])
    expect(dialog.querySelector('a')?.href).toBe(release)
  } finally {
    app.unmount()
  }
})

it('shares localized branding between the expanded, collapsed and mobile menus', async () => {
  getPublicConfig.mockResolvedValue({ data: { data: { brand: {
    site_logo: '/uploads/brand.png', site_icon: '/uploads/favicon.png',
    site_name: ' Example ', site_description: { 'zh-CN': '网站介绍', 'zh-TW': '網站介紹', 'en-US': 'About the site' },
  }, app_version: 'v0.3.21' } } })
  const app = mountLayout()
  try {
    await nextTick()
    await nextTick()
    const sidebar = host.querySelector('aside')!
    const logo = () => sidebar.querySelector<HTMLImageElement>('[title="Example"] img')
    expect(logo()?.getAttribute('src')).toBe('/uploads/brand.png')
    expect(logo()?.alt).toBe('')
    expect(sidebar.querySelector('[title="Example"]')?.textContent).toBe('Example')
    expect(sidebar.textContent).toContain('网站介绍')
    i18n.global.locale.value = 'zh-TW'
    await nextTick()
    expect(sidebar.textContent).toContain('網站介紹')
    i18n.global.locale.value = 'en-US'
    await nextTick()
    expect(sidebar.textContent).toContain('About the site')
    expect(sidebar.lastElementChild?.tagName).toBe('NAV')
    expect(sidebar.textContent).not.toContain('v0.3.21')
    expect(sidebar.querySelector('a[href*="github.com/dujiao-next"]')).toBeNull()
    const sidebarToggle = sidebar.querySelector<HTMLButtonElement>('header button[title="Collapse sidebar"]')!
    expect(host.querySelectorAll('button[title="Collapse sidebar"]')).toHaveLength(1)
    sidebarToggle.click()
    await nextTick()
    expect(sidebarToggle.title).toBe('Expand sidebar')
    expect(logo()?.alt).toBe('Example')
    expect(sidebar.querySelector('[title="Example"]')?.textContent).toBe('')
    logo()!.dispatchEvent(new Event('error'))
    await nextTick()
    expect(logo()).toBeNull()
    expect(sidebar.querySelector('[title="Example"]')?.textContent).toBe('E')
    const site = useSiteBrandStore()
    site.brand = { ...site.brand, site_logo: 'https://cdn.example.test/new-logo.png' }
    await nextTick()
    expect(logo()?.src).toBe('https://cdn.example.test/new-logo.png')
    host.querySelector<HTMLButtonElement>('header button[aria-label="Navigation"]')!.click()
    await new Promise(resolve => setTimeout(resolve, 0))
    const mobile = document.querySelector('[role="dialog"]')!
    expect(mobile.querySelector<HTMLImageElement>('[title="Example"] img')?.src).toBe('https://cdn.example.test/new-logo.png')
    expect(mobile.textContent).toContain('Example')
    expect(mobile.textContent).toContain('About the site')
    expect(mobile.textContent).not.toContain('v0.3.21')
    expect(document.getElementById(mobile.getAttribute('aria-describedby')!)?.textContent).toContain('About the site')
    site.brand = { ...site.brand, site_logo: '' }
    await nextTick()
    expect(logo()).toBeNull()
    expect(sidebar.querySelector('[title="Example"]')?.textContent).toBe('E')
    expect(mobile.querySelector('[title="Example"] img')).toBeNull()
    expect(getPublicConfig).toHaveBeenCalledTimes(1)
  } finally {
    app.unmount()
  }
})

it('pins and unpins the header and remembers the choice across reloads', async () => {
  getPublicConfig.mockResolvedValue({ data: { data: {} } })
  const header = () => host.querySelector('header:has(+ main)')!
  const toggle = (label: string) => header().querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)!.click()
  let app = mountLayout()
  try {
    expect(header().classList.contains('sticky')).toBe(false)
    toggle('固定顶栏')
    await nextTick()
    expect(header().matches('.sticky.top-0')).toBe(true)
    app.unmount()
    app = mountLayout()
    expect(header().matches('.sticky.top-0')).toBe(true)
    toggle('取消固定顶栏')
    await nextTick()
    expect(header().classList.contains('sticky')).toBe(false)
    expect(localStorage.getItem('admin_header_pinned')).toBe('false')
  } finally {
    app.unmount()
  }
})

it('uses the configured site name in the top bar even with a logo-only sidebar', async () => {
  getPublicConfig.mockResolvedValueOnce({ data: { data: {
    brand: { site_name: ' PAY4GPT ', site_logo: '/uploads/logo.png', show_site_name: false },
    seo: { title: { 'zh-CN': 'SEO title' } },
  } } })
  const app = mountLayout()
  try {
    const header = host.querySelector('header:has(+ main)')!
    expect(header.textContent).toContain('管理后台')
    expect(header.textContent).not.toContain('Dujiao-Next')
    await nextTick()
    await nextTick()
    expect(header.textContent).toContain('PAY4GPT 管理后台')
    i18n.global.locale.value = 'zh-TW'
    await nextTick()
    expect(header.textContent).toContain('PAY4GPT 管理後台')
    i18n.global.locale.value = 'en-US'
    await nextTick()
    expect(header.textContent).toContain('PAY4GPT Admin')
    const site = useSiteBrandStore()
    site.brand = { site_name: 'New' }
    await nextTick()
    expect(header.textContent).toContain('New Admin')
    site.brand = { site_name: '  ' }
    await nextTick()
    expect(header.querySelector('[title="Admin"]')?.textContent).toBe('Admin')
  } finally {
    app.unmount()
  }
})

it('keeps a single logo when switching themes and restores the name if the logo fails', async () => {
  getPublicConfig.mockResolvedValue({ data: { data: { brand: {
    site_name: 'Example', site_logo: '/uploads/logo.png', logo_adapt_dark: true, show_site_name: false,
  } } } })
  const app = mountLayout()
  try {
    await nextTick()
    await nextTick()
    const title = host.querySelector('aside [title="Example"]')!
    const logo = title.querySelector<HTMLImageElement>('img.site-logo-adaptive')!
    expect(logo.alt).toBe('Example')
    expect(title.textContent).toBe('')
    host.querySelector<HTMLButtonElement>('header button:has(.lucide-moon)')!.click()
    await nextTick()
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(title.querySelector('img')).toBe(logo)
    expect(logo.getAttribute('src')).toBe('/uploads/logo.png')
    logo.dispatchEvent(new Event('error'))
    await nextTick()
    expect(title.textContent).toBe('Example')
  } finally {
    app.unmount()
    document.documentElement.classList.remove('dark')
  }
})

it('keeps newer saved settings if the initial public configuration arrives late', async () => {
  getPublicConfig.mockResolvedValue({ data: { data: { brand: { site_name: 'Old' } } } })
  const app = mountLayout()
  try {
    const sidebar = host.querySelector('aside')!
    expect(sidebar.textContent).toContain('Dujiao-Next Admin 控制台')
    const site = useSiteBrandStore()
    site.brand = { site_name: 'New', site_description: { 'en-US': 'Updated' } }
    await nextTick()
    expect(sidebar.textContent).toContain('New')
    expect(sidebar.textContent).toContain('Updated')
    site.brand = { site_name: 'New', site_description: {} }
    await nextTick()
    expect(sidebar.textContent).toContain('New 控制台')
  } finally {
    app.unmount()
  }
})
