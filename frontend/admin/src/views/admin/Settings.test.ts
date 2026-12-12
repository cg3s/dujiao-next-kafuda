import { createApp, nextTick, type App } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import Settings from './Settings.vue'

const api = vi.hoisted(() => {
  const empty = async () => ({ data: { data: null } })
  return {
    getSettings: vi.fn(), updateSettings: vi.fn(),
    getSMTPSettings: empty, getCaptchaSettings: empty, getTelegramAuthSettings: empty,
    getGoogleAuthSettings: empty, getOrderEmailTemplateSettings: empty, getInvoiceLookupSettings: empty,
    getMedia: vi.fn(),
  }
})
const notifyError = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin', () => ({ adminAPI: api }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn(), notifyError }))
vi.mock('@/utils/favicon', () => ({ applySiteIcon: vi.fn() }))
vi.mock('@/components/RichEditor.vue', () => ({ default: { render: () => null } }))
vi.mock('vue-i18n', async (original) => ({
  ...await original<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))
vi.mock('vue-router', async (original) => ({
  ...await original<typeof import('vue-router')>(),
  RouterLink: { render: () => null },
}))
// Only mount the basic settings tab, without fetching unrelated panels.
vi.mock('@/components/ui/tabs', async (original) => {
  const { defineComponent, h } = await import('vue')
  return {
    ...await original<typeof import('@/components/ui/tabs')>(),
    TabsContent: defineComponent({
      props: { value: String },
      setup: (props, { slots }) => () => h('section', props.value === 'basic' ? slots.default?.() : []),
    }),
  }
})

let app: App
const host = document.createElement('div')
const flush = () => new Promise<void>(resolve => setTimeout(resolve, 0))
const mountSettings = async (contact: Record<string, string>) => {
  const brand = { site_logo: '/uploads/logo.png', site_icon: '/uploads/favicon.png' }
  api.getSettings.mockImplementation(({ key }) => ({ data: { data: key === 'site_config' ? { brand, contact } : null } }))
  api.getMedia.mockResolvedValue({ data: { data: { items: [{ id: 1, name: 'group.png', path: '/uploads/group.png' }] } } })
  document.body.append(host)
  app = createApp(Settings)
  app.mount(host)
  await flush()
}
afterEach(() => {
  app.unmount()
  host.remove()
  vi.clearAllMocks()
})

const click = async (key: string) => {
  const button = [...document.querySelectorAll('button')].find(el => el.textContent?.trim() === key)
  expect(button).toBeDefined()
  button!.click()
  await flush()
}
const wechat = () => host.querySelector<HTMLInputElement>('#site-wechat')!
const preview = () => host.querySelector('#site-wechat-group-qr img')?.getAttribute('src')
const fillWechat = async (value: string) => {
  wechat().value = value
  wechat().dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
}
const sitePayload = () => api.updateSettings.mock.calls.find(([payload]) => payload.key === 'site_config')?.[0].value

it('loads, replaces and clears WeChat contacts independently of site branding and other contacts', async () => {
  const links = { telegram: 'https://t.me/example', whatsapp: 'https://wa.me/123' }
  const qr = 'https://cdn.example.test/old.png'
  await mountSettings({ ...links, wechat: 'existing', wechat_group_qr: qr })
  expect(wechat().value).toBe('existing')
  expect(preview()).toBe(qr)
  await fillWechat(' new-id ')
  await click('admin.settings.contact.wechatGroupQRSelect')
  document.querySelector<HTMLImageElement>('img[alt="group.png"]')!.click()
  await nextTick()
  await click('admin.mediaPicker.confirm')
  expect(preview()).toBe('/uploads/group.png')
  await click('admin.settings.actions.save')
  expect(sitePayload().contact).toEqual({ ...links, wechat: 'new-id', wechat_group_qr: '/uploads/group.png' })

  api.updateSettings.mockClear()
  await click('admin.settings.contact.wechatGroupQRClear')
  expect(preview()).toBeUndefined()
  await fillWechat('')
  await click('admin.settings.actions.save')
  expect(sitePayload().contact).toEqual({ ...links, wechat: '', wechat_group_qr: '' })
  expect(sitePayload().brand).toMatchObject({ site_logo: '/uploads/logo.png', site_icon: '/uploads/favicon.png' })
})

it('starts empty for older settings and validates WeChat IDs before writing any settings', async () => {
  await mountSettings({})
  expect(wechat().value).toBe('')
  expect(preview()).toBeUndefined()
  for (const value of ['id invalid', 'id\u0001', 'x'.repeat(65)]) {
    await fillWechat(value)
    await click('admin.settings.actions.save')
    expect(wechat().getAttribute('aria-invalid')).toBe('true')
    expect(notifyError).toHaveBeenCalledWith('admin.settings.contact.wechatInvalid')
    expect(api.updateSettings).not.toHaveBeenCalled()
  }
  await fillWechat('x'.repeat(64))
  await click('admin.settings.actions.save')
  expect(sitePayload().contact.wechat).toBe('x'.repeat(64))
})
