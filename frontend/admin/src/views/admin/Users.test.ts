import { createPinia } from 'pinia'
import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import { useAdminAuthStore } from '@/stores/auth'
import Users from './Users.vue'

vi.mock('@/api/admin', () => ({
  adminAPI: {
    getSettings: async () => ({ data: { data: { currency: 'CNY' } } }),
    getMemberLevels: async () => ({ data: { data: [] } }),
    getUsers: async () => ({
      data: {
        data: [
          { id: 101, email: 'active@example.com', status: 'active' },
          { id: 102, email: 'disabled@example.com', status: 'disabled' },
        ],
      },
    }),
  },
}))

it('opens an isolated storefront tab only for active users and authorized admin sessions', async () => {
  const app = createApp(Users)
  const pinia = createPinia()
  app.use(pinia)
  app.use(i18n)
  app.component('router-link', { props: ['to'], template: '<a :href="to"><slot /></a>' })
  const auth = useAdminAuthStore(pinia)
  auth.token = `header.${btoa(JSON.stringify({ admin_id: 7 }))}.signature`
  auth.isSuper = false
  auth.permissions = ['GET:/admin/users', 'GET:/admin/users/:id']
  const host = document.createElement('div')
  const memberLinks = () => host.querySelectorAll('a[href^="/me/member-view/"]')
  app.mount(host)
  try {
    await Promise.resolve()
    await nextTick()
    expect(host.querySelector('a[href="/me/assist/101"]')).not.toBeNull()
    expect(memberLinks()).toHaveLength(0)

    auth.permissions.push('POST:/admin/users/:id/storefront-session')
    await nextTick()
    const links = memberLinks()
    expect(links).toHaveLength(1)
    expect(links[0]?.getAttribute('href')).toBe('/me/member-view/101')
    expect(links[0]?.getAttribute('target')).toBe('_blank')
    expect(links[0]?.getAttribute('rel')).toBe('noopener noreferrer')

    auth.token = 'api-key'
    await nextTick()
    expect(memberLinks()).toHaveLength(0)
  } finally {
    app.unmount()
  }
})
