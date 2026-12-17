import { createApp, nextTick } from 'vue'
import { createPinia } from 'pinia'
import { afterEach, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import { useSiteBrandStore } from '@/stores/siteBrand'
import AdminLayout from './AdminLayout.vue'

const getPublicConfig = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin', () => ({ adminAPI: { getPublicConfig } }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission: () => false }) }))
vi.mock('@/components/SystemUpdateDialog.vue', () => ({ default: { render: () => null } }))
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
