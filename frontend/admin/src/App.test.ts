import { createApp, nextTick } from 'vue'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { expect, it, vi } from 'vitest'
import App from './App.vue'
import i18n from './i18n'
import AdminLayout from './layouts/AdminLayout.vue'
import Login from './views/Login.vue'
import { useSiteBrandStore } from './stores/siteBrand'

const getPublicConfig = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin', () => ({ adminAPI: { getPublicConfig } }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission: () => false }) }))
vi.mock('@/components/SystemUpdateDialog.vue', () => ({ default: { render: () => null } }))

it('updates the HTML title on login, navigation, locale changes and settings saves', async () => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/login', component: Login }, { path: '/', component: AdminLayout }],
  })
  const brand = { site_name: 'Example' }
  const title = { 'zh-CN': ' 中文标题 ', 'zh-TW': '繁體標題', 'en-US': 'Website title' }
  getPublicConfig.mockResolvedValueOnce({ data: { data: { brand, seo: { title: { 'en-US': 'Login title' } } } } })
    .mockResolvedValueOnce({ data: { data: { brand, seo: { title } } } })
  localStorage.setItem('admin_locale', 'en-US')
  localStorage.setItem('admin_sidebar_collapsed', 'false')
  document.title = 'Admin'
  await router.push('/login')
  const app = createApp(App).use(createPinia()).use(i18n).use(router)
  const host = document.createElement('div')
  app.mount(host)
  try {
    await nextTick()
    await nextTick()
    expect(document.head.querySelector('title')?.textContent).toBe('Login title-Admin')
    await router.push('/')
    await nextTick()
    await nextTick()
    expect(document.title).toBe('Website title-Admin')
    expect(host.querySelector('aside')?.textContent).toContain('Example')
    i18n.global.locale.value = 'zh-TW'
    await nextTick()
    expect(document.title).toBe('繁體標題-Admin')
    i18n.global.locale.value = 'zh-CN'
    await nextTick()
    expect(document.title).toBe('中文标题-Admin')
    const site = useSiteBrandStore()
    site.applyConfig({ brand, seo: { title: { 'zh-CN': 'New & Updated' } } })
    await nextTick()
    expect(document.title).toBe('New & Updated-Admin')
    site.applyConfig({ brand, seo: { title: { 'zh-CN': '  ' } } })
    await nextTick()
    expect(document.title).toBe('Example-Admin')
    site.applyConfig({})
    await nextTick()
    expect(document.title).toBe('Admin')
    expect(getPublicConfig).toHaveBeenCalledTimes(2)
  } finally {
    app.unmount()
    localStorage.clear()
    i18n.global.locale.value = 'zh-CN'
    document.title = ''
  }
})
