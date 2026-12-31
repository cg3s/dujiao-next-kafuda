import { createApp, nextTick, type App } from 'vue'
import { createPinia } from 'pinia'
import { afterEach, expect, it, vi } from 'vitest'
import { useSiteBrandStore } from '@/stores/siteBrand'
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
// Skip unrelated panels and their API requests.
let mountedTab = 'basic'
vi.mock('@/components/ui/tabs', async (original) => {
  const { defineComponent, h } = await import('vue')
  return {
    ...await original<typeof import('@/components/ui/tabs')>(),
    TabsContent: defineComponent({
      props: { value: String },
      setup: (props, { slots }) => () => h('section', props.value === mountedTab || props.value === 'legal' ? slots.default?.() : []),
    }),
  }
})

let app: App
const host = document.createElement('div')
const flush = () => new Promise<void>(resolve => setTimeout(resolve, 0))
const mountSettings = async (contact: Record<string, string>, logoSettings = {}, invoiceConfig?: Record<string, unknown>, template?: Record<string, unknown>, registration: Record<string, unknown> | null = null) => {
  mountedTab = template ? 'template' : 'basic'
  const brand = { site_logo: '/uploads/logo.png', site_icon: '/uploads/favicon.png', ...logoSettings }
  api.getSettings.mockImplementation(({ key }) => {
    const data = key === 'site_config' ? { brand, contact, invoice_config: invoiceConfig, ...template }
      : key === 'registration_config' ? registration : null
    return { data: { data } }
  })
  api.getMedia.mockResolvedValue({ data: { data: { items: [{ id: 1, name: 'group.png', path: '/uploads/group.png' }] } } })
  document.body.append(host)
  app = createApp(Settings).use(createPinia())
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

it.each([
  { registration: null, enabled: false },
  { registration: { registration_enabled: false, email_verification_enabled: false }, enabled: false },
  { registration: { registration_enabled: false, auto_claim_guest_orders_enabled: true }, enabled: true },
])('loads and toggles guest order claims independently of signup settings ($registration)', async ({ registration, enabled }) => {
  await mountSettings({}, {}, undefined, undefined, registration)
  const toggle = host.querySelector<HTMLButtonElement>('#auto-claim-guest-orders-enabled')!
  expect(toggle.getAttribute('aria-checked')).toBe(String(enabled))
  toggle.click()
  await nextTick()
  expect(toggle.getAttribute('aria-checked')).toBe(String(!enabled))
  await click('admin.settings.actions.save')
  expect(api.updateSettings).toHaveBeenCalledWith({
    key: 'registration_config',
    value: expect.objectContaining({ ...registration, auto_claim_guest_orders_enabled: !enabled }),
  })
  expect(sitePayload()).not.toHaveProperty('auto_claim_guest_orders_enabled')
})

it('saves Aurora product and activity settings separately from Spotlight and retains both tutorial formats', async () => {
  const trust = [{ icon: 'shield', label: { 'zh-CN': '服务保障' } }]
  const tags = [{ 'en-US': 'Instant' }]
  await mountSettings({}, {}, undefined, {
    storefront_template: 'aurora',
    aurora_config: {
      default_product_slug: 'plus', activities_position: 'top', show_all_products_entry: false,
      hero: { trust_badges: trust }, bento_spotlight: { tags },
      pricing_matrix: { tabs: [{ key: 'gpt', category_slug: 'chatgpt', regions: ['US', 'PH'] }] },
      product_tutorial_links: [{ product_slug: 'plus', tutorial_slug: 'guide', banner_subtitle: { 'zh-CN': '如何开通' } }],
      product_tag_styles: [{ tag: '直充', style: 'feature_ring', icon: 'zap' }],
    },
    spotlight_config: {
      default_product_slug: 'pro', activities_position: 'bottom',
      product_tutorial_links: [{ product_slug: 'pro', tutorial_slug: 'guide', title: { 'en-US': 'Steps' } }],
    },
  })
  await click('admin.settings.aurora.catalogTab')
  expect(host.querySelectorAll('#sp-default-slug')).toHaveLength(1)
  expect(host.querySelector<HTMLInputElement>('#sp-default-slug')?.value).toBe('pro')
  const slug = host.querySelector<HTMLInputElement>('#aurora-default-slug')!
  expect(slug.value).toBe('plus')
  slug.value = ' new-plus '
  slug.dispatchEvent(new Event('input', { bubbles: true }))
  const position = host.querySelector<HTMLSelectElement>('#aurora-activities-position')!
  position.value = 'menu'
  position.dispatchEvent(new Event('change', { bubbles: true }))
  await click('admin.settings.aurora.visualTab')
  await click('admin.settings.actions.save')
  expect(sitePayload()).toMatchObject({
    aurora_config: {
      default_product_slug: 'new-plus', activities_position: 'menu', show_all_products_entry: false,
      hero: { trust_badges: trust }, bento_spotlight: { tags },
      pricing_matrix: { tabs: [{ key: 'gpt', category_slug: 'chatgpt', regions: ['US', 'PH'] }] },
      product_tutorial_links: [{ product_slug: 'plus', tutorial_slug: 'guide', banner_subtitle: { 'zh-CN': '如何开通' } }],
      product_tag_styles: [{ tag: '直充', style: 'feature_ring', icon: 'zap' }],
    },
    spotlight_config: {
      default_product_slug: 'pro', activities_position: 'bottom', show_all_products_entry: true,
      product_tutorial_links: [{ product_slug: 'pro', tutorial_slug: 'guide', title: { 'en-US': 'Steps' } }],
      product_tag_styles: [],
    },
  })
})

it('previews storefront presets in both modes, saves custom colors and restores the template palette', async () => {
  const theme = { primary: '#225588', secondary: '#443355', preset: 'custom' }
  await mountSettings({}, {}, undefined, {
    storefront_template: 'aurora', default_theme: 'system', aurora_config: { theme }, storefront_theme_color: ' #047857 ',
  })
  const panel = host.querySelector('section[aria-labelledby="storefront-theme-title"]')!
  const hex = panel.querySelector<HTMLInputElement>('#storefront-theme-color')!
  const picker = panel.querySelector<HTMLInputElement>('input[type="color"]')!
  const selected = () => panel.querySelector('[aria-pressed="true"]')?.textContent?.trim()
  expect(selected()).toBe('admin.settings.template.color.emerald')
  expect(panel.querySelectorAll('[aria-pressed]')).toHaveLength(8)
  await click('admin.settings.template.color.blue')
  expect(hex.value).toBe('#2563EB')
  expect(picker.value).toBe('#2563eb')
  expect(panel.textContent?.match(/admin.settings.template.color.buy/g)).toHaveLength(2)
  await click('admin.settings.actions.save')
  expect(sitePayload()).toMatchObject({
    storefront_template: 'aurora', default_theme: 'system', aurora_config: { theme }, storefront_theme_color: '#2563EB',
  })
  api.updateSettings.mockClear()
  picker.value = '#a1c2e3'
  picker.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  expect(selected()).toBeUndefined()
  expect(hex.value).toBe('#A1C2E3')
  hex.value = ' #b2c3d4 '
  hex.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  await click('admin.settings.actions.save')
  expect(sitePayload().storefront_theme_color).toBe('#B2C3D4')
  expect(hex.value).toBe('#B2C3D4')
  api.updateSettings.mockClear()
  await click('admin.settings.template.color.reset')
  expect(hex.value).toBe('')
  await click('admin.settings.actions.save')
  expect(sitePayload()).toMatchObject({ storefront_theme_color: '', aurora_config: { theme } })
})

it('falls back for malformed stored colors and blocks invalid input before writing any settings', async () => {
  await mountSettings({}, {}, undefined, { storefront_theme_color: 'url(ignored)' })
  const input = host.querySelector<HTMLInputElement>('#storefront-theme-color')!
  expect(input.value).toBe('')
  for (const color of ['#123', 'aabbcc', '#zzzzzz', '#11223344', 'var(--other)']) {
    input.value = color
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    await click('admin.settings.actions.save')
    expect(input.getAttribute('aria-invalid')).toBe('true')
    expect(notifyError).toHaveBeenCalledWith('admin.settings.template.color.invalid')
    expect(api.updateSettings).not.toHaveBeenCalled()
  }
})

it('previews a single logo on both backgrounds and saves its display settings independently of the favicon', async () => {
  await mountSettings({}, { logo_adapt_dark: true, show_site_name: false, site_name: 'Example' })
  const light = host.querySelector('#site-logo-light')!
  const dark = host.querySelector('#site-logo-dark')!
  expect(light.querySelector('img')?.getAttribute('src')).toBe('/uploads/logo.png')
  expect(dark.querySelector('img')?.getAttribute('src')).toBe('/uploads/logo.png')
  expect(light.querySelector('.site-logo-adaptive')).toBeNull()
  expect(dark.querySelector('.site-logo-adaptive')).toBeTruthy()
  expect(dark.textContent).not.toContain('Example')
  await click('admin.settings.actions.save')
  expect(useSiteBrandStore().adaptLogoDark).toBe(true)
  expect(useSiteBrandStore().showSiteName).toBe(false)
  api.updateSettings.mockClear()
  host.querySelector<HTMLButtonElement>('#site-logo-adapt-dark')!.click()
  host.querySelector<HTMLButtonElement>('#site-show-name')!.click()
  await nextTick()
  expect(dark.textContent).toContain('Example')
  expect(dark.querySelector('.site-logo-adaptive')).toBeNull()
  await click('admin.settings.actions.save')
  expect(sitePayload().brand).toMatchObject({
    site_logo: '/uploads/logo.png', site_icon: '/uploads/favicon.png', logo_adapt_dark: false, show_site_name: true,
  })
})

it('only shares saved branding and SEO titles with the admin interface', async () => {
  await mountSettings({})
  const site = useSiteBrandStore()
  site.brand = { site_name: 'Original', site_description: { 'zh-CN': '旧介绍' } }
  const edit = async (field: string, value: string) => {
    const input = host.querySelector<HTMLInputElement>(`input[placeholder="admin.settings.${field}Placeholder"]`)!
    input.value = value
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
  }
  await edit('brand.siteName', 'New name')
  await edit('brand.siteDescription', '新介绍')
  await edit('seo.siteTitle', '网站新标题')
  expect(site.name).toBe('Original')
  expect(site.title).toBe('Original')
  api.updateSettings.mockImplementation(async ({ key }) => {
    if (key === 'site_config') throw new Error('save failed')
  })
  await click('admin.settings.actions.save')
  api.updateSettings.mockReset()
  expect(site.name).toBe('Original')
  expect(site.description).toBe('旧介绍')
  expect(site.title).toBe('Original')

  await click('admin.settings.actions.save')
  expect(site.name).toBe('New name')
  expect(site.logo).toBe('/uploads/logo.png')
  expect(site.description).toBe('新介绍')
  expect(site.title).toBe('网站新标题')
  await edit('brand.siteDescription', '未保存')
  await edit('seo.siteTitle', '未保存')
  expect(site.description).toBe('新介绍')
  expect(site.title).toBe('网站新标题')
})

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

it('keeps the invoice menu toggle independent from the electronic invoice service', async () => {
  await mountSettings({}, {}, { enabled: true, surcharge_rate_percent: 6, special_surcharge_rate_percent: 8, min_amount: 100 })
  const service = host.querySelector<HTMLButtonElement>('#invoice-enabled')!
  const menu = host.querySelector<HTMLButtonElement>('#invoice-menu-entry')!
  expect(service.getAttribute('aria-checked')).toBe('true')
  expect(menu.getAttribute('aria-checked')).toBe('true')
  menu.click()
  await nextTick()
  await click('admin.settings.actions.save')
  expect(sitePayload().invoice_config).toMatchObject({
    enabled: true, show_menu_entry: false, premium_rate_percent: 0, premium_max_amount: 0, surcharge_rate_percent: 6, special_surcharge_rate_percent: 8, min_amount: 100,
  })
  api.updateSettings.mockClear()
  service.click()
  menu.click()
  await nextTick()
  await click('admin.settings.actions.save')
  expect(sitePayload().invoice_config).toMatchObject({ enabled: false, show_menu_entry: true })
})

it('applies the invoice premium before each tax rate in the live example and saves it separately', async () => {
  await mountSettings({}, {}, { enabled: true, premium_rate_percent: 2.5, surcharge_rate_percent: 6, special_surcharge_rate_percent: 13 })
  const premium = host.querySelector<HTMLInputElement>('#invoice-premium-rate')!
  expect(premium.value).toBe('2.5')
  premium.value = '10'
  premium.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  expect(host.textContent).toContain('117.03 CNY')
  expect(host.textContent).toContain('+7.03')
  expect(host.textContent).toContain('126.44 CNY')
  expect(host.textContent).toContain('+16.44')
  await click('admin.settings.actions.save')
  expect(sitePayload().invoice_config).toMatchObject({
    premium_rate_percent: 10, surcharge_rate_percent: 6, special_surcharge_rate_percent: 13,
  })
})

it('caps the per-order premium before both invoice taxes and accepts zero for no limit', async () => {
  await mountSettings({}, {}, {
    enabled: true, premium_rate_percent: 10, premium_max_amount: 3.5, surcharge_rate_percent: 6, special_surcharge_rate_percent: 13,
  })
  const cap = host.querySelector<HTMLInputElement>('#invoice-premium-max-amount')!
  expect(cap.value).toBe('3.5')
  expect(host.textContent).toContain('+3.50')
  expect(host.textContent).toContain('110.11 CNY')
  expect(host.textContent).toContain('118.97 CNY')
  cap.value = '0'
  cap.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  expect(host.textContent).toContain('117.03 CNY')
  expect(host.textContent).toContain('126.44 CNY')
  cap.value = '1.23'
  cap.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  expect(host.textContent).toContain('107.70 CNY')
  expect(host.textContent).toContain('116.36 CNY')
  await click('admin.settings.actions.save')
  expect(sitePayload().invoice_config).toMatchObject({ premium_rate_percent: 10, premium_max_amount: 1.23 })
})

it('loads and saves cookie_consent_config independently with version and script category', async () => {
  await mountSettings({}, {}, undefined)
  const toggle = host.querySelector<HTMLButtonElement>('#cookie-consent-enabled')!
  const versionInput = host.querySelector<HTMLInputElement>('#cookie-consent-version')!
  expect(toggle.getAttribute('aria-checked')).toBe('true')
  expect(versionInput.value).toBe('1')

  toggle.click()
  versionInput.value = '2'
  versionInput.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  await click('admin.settings.actions.save')

  expect(sitePayload().cookie_consent_config).toMatchObject({
    enabled: false,
    version: 2,
    default_scripts: 'analytics',
  })
})
