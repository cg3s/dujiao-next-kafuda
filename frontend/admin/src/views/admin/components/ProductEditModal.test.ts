import { createApp, h, nextTick, reactive, type App } from 'vue'
import { createPinia } from 'pinia'
import { useConfirmStore } from '@/stores/confirm'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import ProductEditModal from './ProductEditModal.vue'

const api = vi.hoisted(() => ({
  getProduct: vi.fn(),
  getPaymentChannels: vi.fn(),
  getKafudaCatalog: vi.fn(),
  syncKafudaCatalog: vi.fn(),
  getAvanfinityDirectCatalog: vi.fn(),
  syncAvanfinityDirectCatalog: vi.fn(),
  getQuefaCatalog: vi.fn(),
  syncQuefaCatalog: vi.fn(),
  createProduct: vi.fn(),
  updateProduct: vi.fn(),
}))
const orbit = vi.hoisted(() => ({ directCatalog: vi.fn() }))
vi.mock('@/api/orbitcard', () => ({ orbit }))
const notifyError = vi.hoisted(() => vi.fn())

vi.mock('@/api/admin', () => ({ adminAPI: api }))
vi.mock('@/utils/notify', () => ({ notifyError }))
vi.mock('@/components/RichEditor.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/admin/MediaPicker.vue', () => ({ default: { render: () => null } }))
vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  const { ref } = await import('vue')
  const t = (key: string, params: Record<string, unknown> = {}, options?: { locale: typeof i18n.global.locale.value }) =>
    options?.locale ? i18n.global.t(key, params, options) : [key, ...Object.values(params)].join(' ')
  return { ...actual, useI18n: () => ({ t, locale: ref('zh-CN') }) }
})
vi.mock('@/components/ui/dialog', async () => {
  const { defineComponent } = await import('vue')
  const passthrough = defineComponent({
    inheritAttrs: false,
    setup: (_, { slots }) => () => slots.default?.(),
  })
  return {
    Dialog: defineComponent({
      props: { open: Boolean },
      setup: (props, { slots }) => () => props.open ? slots.default?.() : null,
    }),
    DialogScrollContent: passthrough,
    DialogHeader: passthrough,
    DialogTitle: passthrough,
  }
})

const deferredProduct = () => {
  let resolve!: (value: ReturnType<typeof productResponse>) => void
  let reject!: (error: Error) => void
  const promise = new Promise<ReturnType<typeof productResponse>>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise
    reject = rejectPromise
  })
  return { promise, resolve, reject }
}

const productResponse = (id: number, country: string, plan = 'plus') => ({
  data: {
    data: {
      id,
      slug: `product-${id}`,
      title: { 'zh-CN': `product-${id}` },
      category_id: 1,
      fulfillment_type: 'kafuda_gpt_direct',
      skus: [{
        id,
        sku_code: `KGPT_${country}`,
        spec_values: { plan, country },
        price_amount: 10,
        cost_price_amount: 0,
        direct_cost_configured: true,
        is_active: true,
      }],
    },
  },
})

const catalogOptions: Array<{
  sku_code: string
  plan: string
  country: string
  label?: string
  available: boolean
  catalog_revision: number
  estimated_cost_cny?: number
}> = [
  { sku_code: 'KGPT_PH', plan: 'plus', country: 'PH', available: true, catalog_revision: 0 },
  { sku_code: 'KGPT_US', plan: 'plus', country: 'US', available: true, catalog_revision: 0 },
]
const catalogResponse = (options = catalogOptions) => ({ data: { data: { options } } })

let app: App | undefined
let host: HTMLDivElement

beforeEach(() => {
  vi.resetAllMocks()
  sessionStorage.clear()
  localStorage.setItem('admin_token', `test.${btoa(JSON.stringify({ admin_id: 7 }))}.test`)
  host = document.createElement('div')
  document.body.append(host)
  api.getPaymentChannels.mockResolvedValue({ data: { data: [] } })
  api.getKafudaCatalog.mockResolvedValue(catalogResponse())
  api.syncKafudaCatalog.mockResolvedValue(catalogResponse())
  api.updateProduct.mockResolvedValue({})
})

afterEach(() => {
  app?.unmount()
  app = undefined
  localStorage.removeItem('admin_token')
  sessionStorage.clear()
  host.remove()
})

const mountModal = () => {
  const context = reactive({ open: false, productId: null as number | null })
  app = createApp({
    render: () => h(ProductEditModal, {
      modelValue: context.open,
      productId: context.productId,
      categories: [{
        id: 1, parent_id: 0, slug: 'category', name: { 'zh-CN': 'category' },
        icon: '', sort_order: 0, is_active: true, created_at: '',
      }],
      siteCurrency: 'USD',
      supportedLocales: ['zh-CN'],
      'onUpdate:modelValue': (open: boolean) => { context.open = open },
    }),
  })
  app.use(createPinia())
  app.component('RouterLink', { render: () => null })
  app.mount(host)
  return context
}

const flushRequests = async () => {
  await new Promise<void>((resolve) => setTimeout(resolve, 0))
  await nextTick()
}

const submitUpdate = () => {
  const form = host.querySelector('form')
  expect(form).not.toBeNull()
  form!.dispatchEvent(new Event('submit', { cancelable: true }))
  expect(api.updateProduct).toHaveBeenCalledOnce()
  return JSON.parse(JSON.stringify(api.updateProduct.mock.calls[0]?.[1]))
}

describe('ProductEditModal product loading', () => {
  it('restores listing copy without accepting old SKU, price, activation or binding data', async () => {
    const product = productResponse(1, 'PH')
    Object.assign(product.data.data.skus[0]!, { direct_catalog_revision: 4 })
    api.getProduct.mockResolvedValue(product)
    api.getKafudaCatalog.mockResolvedValue(catalogResponse([
      { ...catalogOptions[0]!, catalog_revision: 4, estimated_cost_cny: 81 },
    ]))
    sessionStorage.setItem('admin-form-draft:7:product-1', JSON.stringify({
      title: { 'zh-CN': 'draft title' }, id: 999, is_active: false, kafudaPercent: 45,
      fulfillment_type: 'manual', price_amount: 2, cost_price_amount: 1, skus: [],
    }))
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()
    const dialog = useConfirmStore()
    expect(dialog.open).toBe(true)
    dialog.confirm()
    await flushRequests()

    const payload = submitUpdate()
    expect(api.updateProduct.mock.calls[0]?.[0]).toBe(1)
    expect(payload).toMatchObject({
      title: { 'zh-CN': 'draft title' }, fulfillment_type: 'kafuda_gpt_direct',
      kafuda_pricing: { percent: 0 }, price_amount: 81, cost_price_amount: 81,
      skus: [{ id: 1, sku_code: 'KGPT_PH', direct_catalog_revision: 4, cost_price_amount: 81 }],
    })
    expect(payload).not.toHaveProperty('is_active')
    await flushRequests()
    expect(sessionStorage.getItem('admin-form-draft:7:product-1')).toBeNull()
  })

  it('does not autosave a catalog update as a manual edit', async () => {
    api.getProduct.mockResolvedValue(productResponse(1, 'PH'))
    api.getKafudaCatalog.mockResolvedValue(catalogResponse([
      { ...catalogOptions[0]!, catalog_revision: 2, estimated_cost_cny: 92 },
    ]))
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()
    app!.unmount()
    app = undefined
    expect(sessionStorage.getItem('admin-form-draft:7:product-1')).toBeNull()
  })

  it('ignores a late response and omits unchanged Direct product and SKU activation', async () => {
    const first = deferredProduct()
    const second = deferredProduct()
    api.getProduct.mockImplementation((id) => id === 1 ? first.promise : second.promise)
    const context = mountModal()
    context.productId = 1
    context.open = true
    await nextTick()
    expect(api.getProduct.mock.calls).toEqual([[1]])
    expect(host.querySelector('form')).toBeNull()

    context.productId = 2
    await nextTick()
    expect(api.getProduct.mock.calls).toEqual([[1], [2]])
    second.resolve(productResponse(2, 'US'))
    await flushRequests()
    first.resolve(productResponse(1, 'PH'))
    await flushRequests()

    expect(api.getKafudaCatalog).toHaveBeenCalledTimes(1)
    expect(host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.slugPlaceholder"]')?.value).toBe('product-2')
    const payload = submitUpdate()
    expect(api.updateProduct.mock.calls[0]?.[0]).toBe(2)
    expect(payload).toMatchObject({ slug: 'product-2', fulfillment_type: 'kafuda_gpt_direct' })
    expect(payload).not.toHaveProperty('skus')
    expect(payload).not.toHaveProperty('is_active')
  })

  it('ignores a stale failure after closing and reopening the same product', async () => {
    const first = deferredProduct()
    const second = deferredProduct()
    api.getProduct.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)
    const context = mountModal()
    context.productId = 1
    context.open = true
    await nextTick()
    context.open = false
    await nextTick()
    context.open = true
    await nextTick()
    first.reject(new Error('stale failure'))
    await flushRequests()
    expect(context.open).toBe(true)
    expect(notifyError).not.toHaveBeenCalled()
    expect(host.querySelector('form')).toBeNull()

    second.resolve(productResponse(1, 'PH'))
    await flushRequests()
    expect(host.querySelector('form')).not.toBeNull()
  })
})

it('keeps the SMS product binding stable when switching feature presets', async () => {
  api.getProduct.mockResolvedValue({ data: { data: {
    id: 1, category_id: 1, slug: 'sms-product', title: { 'zh-CN': 'SMS' },
    fulfillment_type: 'manual', price_amount: 10, route_path: '/sms',
  } } })
  const context = mountModal()
  context.productId = 1
  context.open = true
  await flushRequests()
  const input = host.querySelector<HTMLInputElement>('[data-product-route-path-input]')!
  expect(input.value).toBe('/sms')
  host.querySelector<HTMLButtonElement>('[data-route-preset="/vcards"]')!.click()
  await nextTick()
  expect(input.value).toBe('/vcards')
  host.querySelector<HTMLButtonElement>('[data-route-preset="/sms"]')!.click()
  await nextTick()
  expect(submitUpdate().route_path).toBe('/sms')
})

describe('ProductEditModal delivery interface', () => {
  it.each([
    [undefined, 'deliveryUIStandard', 'gpt_standard'],
    ['gpt_standard', 'deliveryUIDefault', ''],
  ])('previews the selected module and updates the product (saved %s)', async (saved, choice, expected) => {
    const product = productResponse(1, 'PH')
    Object.assign(product.data.data, { delivery_ui_module: saved })
    api.getProduct.mockResolvedValue(product)
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()
    const trigger = host.querySelector<HTMLButtonElement>('#delivery-ui-module')!
    const enter = () => new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    trigger.dispatchEvent(enter())
    await flushRequests()
    const option = [...document.querySelectorAll('[role="option"]')].find(el => el.textContent?.includes(String(choice)))
    expect(option?.getAttribute('aria-selected')).not.toBe('true')
    option!.dispatchEvent(enter())
    await flushRequests()
    host.querySelector<HTMLButtonElement>('[aria-controls="delivery-preview"]')!.click()
    await nextTick()
    const preview = () => new URL(host.querySelector<HTMLIFrameElement>('#delivery-preview iframe')!.src)
    expect(preview().searchParams.get('delivery_ui_preview')).toBe('gpt_standard')
    expect(preview().searchParams.get('mode')).toBe('direct')
    expect(preview().searchParams.get('stage')).toBe('waiting_submit')
    host.querySelectorAll<HTMLButtonElement>('#delivery-preview button')[2]!.click()
    await nextTick()
    expect(preview().searchParams.get('stage')).toBe('succeeded')
    expect(api.updateProduct).not.toHaveBeenCalled()
    expect(submitUpdate()).toMatchObject({ fulfillment_type: 'kafuda_gpt_direct', delivery_ui_module: expected })
  })
})

describe('ProductEditModal electronic invoices', () => {
  it.each([undefined, false, true])('keeps the ChatGPT billing switch independent of invoices (saved %s)', async saved => {
    const product = productResponse(1, 'PH')
    Object.assign(product.data.data, { chatgpt_billing_enabled: saved, invoice_enabled: false })
    api.getProduct.mockResolvedValue(product)
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()
    const toggle = host.querySelector<HTMLButtonElement>('#chatgpt_billing_enabled')!
    expect(toggle.getAttribute('aria-checked')).toBe(String(saved ?? true))
    toggle.click()
    await nextTick()
    expect(submitUpdate()).toMatchObject({ chatgpt_billing_enabled: !(saved ?? true), invoice_enabled: false })
  })

  it('hydrates and submits per-product self-check settings for direct products', async () => {
    const product = productResponse(1, 'PH')
    Object.assign(product.data.data, {
      self_check_config: {
        enabled: true,
        position: 'right',
        trigger_mode: 'auto_once',
        entry_position: 'bottom_actions',
      },
    })
    api.getProduct.mockResolvedValue(product)
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()
    const toggle = host.querySelector<HTMLButtonElement>('#self_check_enabled')!
    expect(toggle.getAttribute('aria-checked')).toBe('true')
    expect(host.querySelector('#self_check_position')).not.toBeNull()
    expect(submitUpdate()).toMatchObject({
      self_check_config: {
        enabled: true,
        position: 'right',
        trigger_mode: 'auto_once',
        entry_position: 'bottom_actions',
      },
    })
    toggle.click()
    await nextTick()
    expect(host.querySelector('#self_check_position')).toBeNull()
    api.updateProduct.mockClear()
    expect(submitUpdate()).toMatchObject({
      self_check_config: {
        enabled: false,
        position: 'right',
        trigger_mode: 'auto_once',
        entry_position: 'bottom_actions',
      },
      details_display_mode: '',
    })
  })

  it('hydrates and submits per-product details display mode and plan group tab style', async () => {
    const product = productResponse(1, 'PH')
    Object.assign(product.data.data, {
      details_display_mode: 'expand',
      plan_group_tab_style: 'header_pill',
    })
    api.getProduct.mockResolvedValue(product)
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()
    expect(host.querySelector('#details_display_mode')).not.toBeNull()
    expect(host.querySelector('#plan_group_tab_style')).not.toBeNull()
    expect(submitUpdate()).toMatchObject({
      details_display_mode: 'expand',
      plan_group_tab_style: 'header_pill',
    })
  })

  const invoiceSwitch = () => host.querySelector<HTMLButtonElement>('#invoice_enabled')!

  it('defaults reissue off and validates independent order payment methods', async () => {
    const product = productResponse(1, 'PH')
    Object.assign(product.data.data, { payment_channel_ids: '[1]' })
    api.getProduct.mockResolvedValue(product)
    api.getPaymentChannels.mockResolvedValue({ data: { data: [
      { id: 1, name: 'Primary', is_active: true },
      { id: 2, name: 'Invoice', is_active: true, payment_types: ['order'] },
      { id: 3, name: 'Inactive', is_active: false },
      { id: 4, name: 'Wallet only', is_active: true, payment_types: ['wallet'] },
      { id: 5, name: 'Hosted', is_active: true, provider_type: 'quefa' },
      { id: 6, name: 'Balance', is_active: true, provider_type: 'wallet' },
    ] } })
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()
    const toggle = host.querySelector<HTMLButtonElement>('#invoice_reissue_enabled')!
    expect(toggle.getAttribute('aria-checked')).toBe('false')
    toggle.click()
    await nextTick()
    const modes = host.querySelectorAll<HTMLInputElement>('input[name="invoice-reissue-mode"]')
    expect(modes[0]!.checked).toBe(true)
    modes[1]!.click()
    await nextTick()
    const channels = host.querySelectorAll<HTMLInputElement>('input[name="invoice-reissue-channel"]')
    expect([...channels].map(option => option.value)).toEqual(['1', '2'])
    host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    expect(api.updateProduct).not.toHaveBeenCalled()
    expect(notifyError).toHaveBeenCalledWith(expect.stringContaining('admin.products.form.invoiceReissueRequired'))
    channels[1]!.click()
    await nextTick()
    expect(submitUpdate()).toMatchObject({
      payment_channel_ids: [1], invoice_reissue_enabled: true, invoice_reissue_payment_channel_ids: [2],
    })
  })

  it('loads the saved custom channel and allows switching back to product methods', async () => {
    const product = productResponse(1, 'PH')
    Object.assign(product.data.data, { invoice_reissue_enabled: true, invoice_reissue_payment_channel_ids: '[2]' })
    api.getProduct.mockResolvedValue(product)
    api.getPaymentChannels.mockResolvedValue({ data: { data: [{ id: 2, name: 'Invoice', is_active: true }] } })
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()
    expect(host.querySelector<HTMLInputElement>('input[name="invoice-reissue-channel"]')!.checked).toBe(true)
    host.querySelector<HTMLInputElement>('input[name="invoice-reissue-mode"]')!.click()
    await nextTick()
    expect(submitUpdate()).toMatchObject({ invoice_reissue_enabled: true, invoice_reissue_payment_channel_ids: [] })
  })

  it.each([
    { saved: undefined, toggle: true, expected: false },
    { saved: false, toggle: false, expected: false },
    { saved: false, toggle: true, expected: true },
  ])('submits $expected when saved is $saved and toggle is $toggle', async ({ saved, toggle, expected }) => {
    const product = productResponse(1, 'PH')
    if (saved !== undefined) Object.assign(product.data.data, { invoice_enabled: saved })
    api.getProduct.mockResolvedValue(product)
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()
    expect(invoiceSwitch().getAttribute('aria-checked')).toBe(String(saved ?? true))
    if (toggle) invoiceSwitch().click()
    await nextTick()
    const payload = submitUpdate()
    expect(payload.invoice_enabled).toBe(expected)
    expect(payload).not.toHaveProperty('skus')
  })

  it('resets to enabled for a new product and can create it with invoices disabled', async () => {
    const context = mountModal()
    context.open = true
    await flushRequests()
    invoiceSwitch().click()
    context.open = false
    await nextTick()
    context.open = true
    await flushRequests()
    expect(invoiceSwitch().getAttribute('aria-checked')).toBe('true')
    expect(host.querySelector('#chatgpt_billing_enabled')).toBeNull()
    expect(host.querySelector('#self_check_enabled')).toBeNull()
    expect(host.querySelector('#delivery-ui-module')).toBeNull()

    const enter = () => new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    host.querySelector('[role="combobox"]')!.dispatchEvent(enter())
    await flushRequests()
    const category = [...document.querySelectorAll('[role="option"]')].find(el => el.textContent?.trim() === 'category')
    category!.dispatchEvent(enter())
    await flushRequests()
    invoiceSwitch().click()
    await nextTick()
    host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    expect(api.createProduct).toHaveBeenCalledWith(expect.objectContaining({ invoice_enabled: false }))
  })
})

describe('ProductEditModal OrbitCard drafts', () => {
  const options = [
    { sku_code: 'OC-PLUS-PH', plan: 'plus', country: 'PH', label: 'Plus', available: true, catalog_revision: 2, estimated_cost_cny: 100.25 },
    { sku_code: 'OC-PLUS-US', plan: 'plus', country: 'US', label: 'Plus', available: false, catalog_revision: 2 },
  ]
  const selectOrbit = async () => {
    const enter = () => new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    const trigger = [...host.querySelectorAll('[role="combobox"]')].find(el => el.textContent?.includes('kafuda.type'))
    expect(trigger).toBeDefined()
    trigger!.dispatchEvent(enter())
    await flushRequests()
    const item = [...document.querySelectorAll('[role=option]')].find(el => el.textContent?.trim() === 'orbitcard.directType')
    expect(item).toBeDefined()
    item!.dispatchEvent(enter())
    await flushRequests()
  }

  it('offers OrbitCard in the selector and isolates SKU IDs, prices and markups when switching suppliers', async () => {
    api.getProduct.mockResolvedValue(productResponse(7, 'PH'))
    orbit.directCatalog.mockResolvedValue({ options })
    const context = mountModal()
    context.productId = 7
    context.open = true
    await flushRequests()
    await selectOrbit()
    expect(orbit.directCatalog).toHaveBeenCalledOnce()
    expect(host.textContent).toContain('orbitcard.draftOnly')
    expect(host.querySelector<HTMLButtonElement>('#is_active')?.disabled).toBe(true)
    const codes = [...host.querySelectorAll<HTMLInputElement>('input[placeholder="admin.products.form.skuCodePlaceholder"]')]
    expect(codes.map(row => row.value)).toEqual(['OC-PLUS-PH', 'OC-PLUS-US'])
    const prices = [...host.querySelectorAll<HTMLInputElement>('input[aria-label="admin.products.form.skuPrice"]')]
    const costs = [...host.querySelectorAll<HTMLInputElement>('input[aria-label="admin.products.form.skuCostPrice"]')]
    expect(prices.map(row => row.value)).toEqual(['111', ''])
    expect(costs.map(row => row.value)).toEqual(['100.25', ''])
    expect(costs.every(row => row.disabled)).toBe(true)
    expect(prices[1]!.closest('.rounded-lg')?.querySelector<HTMLButtonElement>('button[role=switch]')?.disabled).toBe(true)
    const markup = host.querySelector<HTMLInputElement>('input[aria-label="kafuda.skuMarkupLabel"]')!
    markup.value = '25'
    markup.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(prices[0]?.value).toBe('126')
    const payload = submitUpdate()
    expect(payload).toMatchObject({ fulfillment_type: 'orbitcard', is_active: false, orbitcard_pricing: { percent: 10, max_markup: 150 } })
    for (const key of ['price_amount', 'cost_price_amount', 'avanfinity_pricing', 'kafuda_pricing', 'quefa_pricing']) {
      expect(payload).not.toHaveProperty(key)
    }
    expect(payload.skus[0]).toMatchObject({ sku_code: 'OC-PLUS-PH', direct_markup_percent: 25, direct_catalog_revision: 2, is_active: false })
    for (const sku of payload.skus) {
      expect(sku).not.toHaveProperty('id')
      expect(sku).not.toHaveProperty('price_amount')
      expect(sku).not.toHaveProperty('cost_price_amount')
    }
  })

  it('retains historical prices without applying markup to a missing quote', async () => {
    const product = productResponse(33, 'US')
    Object.assign(product.data.data, {
      fulfillment_type: 'orbitcard', is_active: false, orbitcard_pricing: { percent: '13.5', max_markup: '25' },
    })
    Object.assign(product.data.data.skus[0]!, {
      sku_code: 'OC-PLUS-US', price_amount: 145, cost_price_amount: 109.1, direct_catalog_revision: 2,
    })
    api.getProduct.mockResolvedValue(product)
    orbit.directCatalog.mockResolvedValue({ options: [options[1]] })
    const context = mountModal()
    context.productId = 33
    context.open = true
    await flushRequests()
    const price = host.querySelector<HTMLInputElement>('input[aria-label="admin.products.form.skuPrice"]')!
    expect(price.value).toBe('145')
    expect(host.textContent).toContain('orbitcard.keepPrice')
    const markup = host.querySelector<HTMLInputElement>('input[aria-label="kafuda.skuMarkupLabel"]')!
    markup.value = '50'
    markup.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(price.value).toBe('145')
    const payload = submitUpdate()
    expect(payload).toMatchObject({ is_active: false, orbitcard_pricing: { percent: 13.5, max_markup: 25 } })
    expect(payload.skus[0]).toMatchObject({ id: 33, sku_code: 'OC-PLUS-US', direct_markup_percent: 50 })
    expect(payload.skus[0]).not.toHaveProperty('cost_price_amount')
    expect(api.getKafudaCatalog).not.toHaveBeenCalled()
    expect(api.getAvanfinityDirectCatalog).not.toHaveBeenCalled()
  })
})

describe('ProductEditModal Quefa storefront plan names', () => {
  const planInput = () => [...host.querySelectorAll('label')]
    .find(label => label.textContent?.includes('quefa.storefrontPlanLabel'))!.querySelector('input')!
  const clickButton = async (text: string) => {
    const button = [...host.querySelectorAll('button')].find(el => el.textContent?.trim() === text)!
    button.click()
    await flushRequests()
  }
  const selectTab = async (name: string) => {
    const tab = [...host.querySelectorAll('[role="tab"]')].find(el => el.textContent?.trim() === name)!
    tab.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
    await nextTick()
  }
  const editName = async (text: string) => {
    const input = planInput()
    input.value = text
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
  }
  const openProduct = async (mapped = false) => {
    const product = productResponse(9, 'PH').data.data
    const codes = ['chatgpt_plus_cdk_1m', 'chatgpt_plus_pro20x_ph_1m', 'chatgpt_pro20x_cdk_1m', 'codex_250', 'custom_bundle']
    const catalogItem = (product_code: string) => ({
      product_code, title: product_code, currency: 'CNY', supply_price: '100', available: true,
    })
    const products = codes.map(catalogItem)
    api.getProduct.mockResolvedValue({ data: { data: {
      ...product, fulfillment_type: 'quefa_hosted', is_mapped: mapped,
      skus: codes.map((code, index) => ({
        ...product.skus[0], id: index + 1, sku_code: code,
        spec_values: {
          product_code: code, 'zh-CN': 'SKU ' + index,
          ...(index === 0 && { 'plan_label_zh-CN': '原名称', 'plan_label_en-US': 'Original Plus' }),
          ...(index === 4 && { plan: 'pro_20x_1m' }),
        },
      })),
    } } })
    api.getQuefaCatalog.mockResolvedValue({ data: { data: { products } } })
    api.syncQuefaCatalog.mockResolvedValue({ data: { data: {
      products: [catalogItem('chatgpt_plus_eg_cdk_1m'), ...products],
    } } })
    const context = mountModal()
    context.productId = 9
    context.open = true
    await flushRequests()
  }

  it('shares translated labels across channels and new regions while keeping other plans and SKU names separate', async () => {
    await openProduct()
    expect(planInput().value).toBe('原名称')
    expect(planInput().placeholder).toBe('Plus 1个月')
    await editName('  自定义月卡  ')
    await selectTab('Plus Pro 20x 1M (1)')
    expect(planInput().value.trim()).toBe('自定义月卡')
    await clickButton('admin.common.lang.zhTW')
    expect(planInput().placeholder).toBe('Plus 1個月')
    expect(planInput().value).toBe('')
    await editName('自訂月卡')
    await clickButton('admin.common.lang.enUS')
    expect(planInput().value).toBe('Original Plus')
    await selectTab('Pro 20x 1M (1)')
    expect(planInput().placeholder).toBe('Pro 200 1 month')
    expect(planInput().value).toBe('')
    await editName('Premium')
    await selectTab('Custom Bundle (1)')
    expect(planInput().value).toBe('Premium')
    await selectTab('Codex 250 (1)')
    expect(planInput().placeholder).toBe('250')
    await editName('250 credits')
    await clickButton('quefa.syncCatalog')
    expect(api.syncQuefaCatalog).toHaveBeenCalledOnce()
    const { skus } = submitUpdate()
    expect(skus).toHaveLength(6)
    for (const sku of skus.slice(0, 3)) {
      expect(sku.spec_values).toMatchObject({
        'plan_label_zh-CN': '自定义月卡', 'plan_label_zh-TW': '自訂月卡', 'plan_label_en-US': 'Original Plus',
      })
    }
    expect(skus[0].is_active).toBe(false)
    expect(skus[1].spec_values['zh-CN']).toBe('SKU 0')
    expect(skus[2].spec_values['zh-CN']).toBe('SKU 1')
    expect(skus[3].spec_values['plan_label_en-US']).toBe('Premium')
    expect(skus[4].spec_values['plan_label_en-US']).toBe('250 credits')
    expect(skus[5].spec_values).toMatchObject({ plan: 'pro_20x_1m', 'plan_label_en-US': 'Premium' })
  })

  it('clears only the selected locale across the plan and never persists placeholder text', async () => {
    await openProduct()
    await selectTab('Plus Pro 20x 1M (1)')
    await editName(' ')
    await clickButton('quefa.syncCatalog')
    const { skus } = submitUpdate()
    for (const sku of skus) {
      expect(sku.spec_values).not.toHaveProperty('plan_label_zh-CN')
      expect(sku.spec_values).not.toHaveProperty('plan_label_zh-TW')
    }
    expect(skus[0].spec_values['plan_label_en-US']).toBe('Original Plus')
  })

  it('disables the storefront name on mapped products', async () => {
    await openProduct(true)
    expect(planInput().disabled).toBe(true)
  })
})

describe('ProductEditModal Direct SKU edits', () => {
  it('explains a missing cost and accepts an explicitly entered zero', async () => {
    const product = productResponse(1, 'PH')
    product.data.data.skus[0]!.direct_cost_configured = false
    api.getProduct.mockResolvedValue(product)
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()

    const cost = host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.skuCostPricePlaceholder"]')
    expect(cost?.value).toBe('')
    expect(host.textContent).toContain('kafuda.costMissing')
    host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    expect(api.updateProduct).not.toHaveBeenCalled()

    cost!.value = '0'
    cost!.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(host.textContent).not.toContain('kafuda.costMissing')
    const payload = submitUpdate()
    expect(payload.skus).toHaveLength(1)
    expect(payload.skus[0]).toMatchObject({ id: 1, cost_price_amount: 0 })
  })

  it('saves an explicitly confirmed historical cost at the existing amount after catalog refresh', async () => {
    const product = productResponse(1, 'PH')
    Object.assign(product.data.data.skus[0]!, { cost_price_amount: 45, direct_cost_configured: false })
    product.data.data.skus.push(productResponse(2, 'US').data.data.skus[0]!)
    api.getProduct.mockResolvedValue(product)
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()

    const findButton = (text: string) => [...host.querySelectorAll('button')].find((button) => button.textContent?.trim() === text)
    expect(host.textContent).toContain('kafuda.costUnconfirmed')
    const confirm = findButton('kafuda.confirmCost')
    expect(confirm).toBeDefined()
    confirm!.click()
    await nextTick()
    expect(host.textContent).not.toContain('kafuda.costUnconfirmed')
    expect(api.updateProduct).not.toHaveBeenCalled()

    findButton('kafuda.sync')!.click()
    await flushRequests()
    expect(host.textContent).not.toContain('kafuda.costUnconfirmed')
    const payload = submitUpdate()
    expect(payload.skus).toHaveLength(1)
    expect(payload.skus[0]).toMatchObject({ id: 1, sku_code: 'KGPT_PH', cost_price_amount: 45 })
    for (const field of ['price_amount', 'is_active', 'sort_order', 'direct_cost_configured']) {
      expect(payload.skus[0]).not.toHaveProperty(field)
    }
  })

  it('shows the catalog block once and replaces it after refresh', async () => {
    api.getProduct.mockResolvedValue(productResponse(1, 'PH'))
    api.getKafudaCatalog.mockResolvedValue({ data: { data: { options: catalogOptions, stale: true, sales_block_reason: 'catalog_stale' } } })
    api.syncKafudaCatalog.mockResolvedValue({ data: { data: { options: catalogOptions, stale: false, sales_block_reason: 'card_product_unavailable' } } })
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()

    const staleMessage = 'kafuda.salesBlockReasons.catalog_stale'
    expect([...host.querySelectorAll('p')].filter((element) => element.textContent?.trim() === staleMessage)).toHaveLength(1)

    const refresh = [...host.querySelectorAll('button')].find((button) => button.textContent?.trim() === 'kafuda.sync')
    expect(refresh).toBeDefined()
    refresh!.click()
    await flushRequests()

    expect(host.textContent).not.toContain(staleMessage)
    expect(host.querySelector('p[role="status"]')?.textContent?.trim()).toBe('kafuda.salesBlockReasons.card_product_unavailable')
  })

  it('keeps a catalog read error visible and retries without refreshing the supplier', async () => {
    api.getProduct.mockResolvedValue(productResponse(1, 'PH'))
    api.getKafudaCatalog.mockRejectedValueOnce(Object.assign(new Error('Access denied'), { __notified: true }))
    api.getKafudaCatalog.mockResolvedValueOnce({ data: { data: { options: catalogOptions, sales_block_reason: 'worker_not_ready' } } })
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()

    expect(host.querySelector('[role="alert"]')?.textContent?.trim()).toBe('Access denied')
    expect(host.textContent).not.toContain('kafuda.unavailable')
    expect(host.textContent).not.toContain('kafuda.salesBlockReasons.catalog_stale')
    expect(notifyError).not.toHaveBeenCalled()

    const retry = [...host.querySelectorAll('button')].find((button) => button.textContent?.trim() === 'kafuda.retryRead')
    expect(retry).toBeDefined()
    retry!.click()
    await flushRequests()
    expect(api.getKafudaCatalog).toHaveBeenCalledTimes(2)
    expect(api.syncKafudaCatalog).not.toHaveBeenCalled()
    expect(host.querySelector('[role="alert"]')).toBeNull()
    expect(host.querySelector('p[role="status"]')?.textContent?.trim()).toBe('kafuda.salesBlockReasons.worker_not_ready')
  })

  it('keeps the last loaded catalog and pending edits when refreshing fails', async () => {
    api.getProduct.mockResolvedValue(productResponse(1, 'PH'))
    api.syncKafudaCatalog.mockRejectedValueOnce(Object.assign(new Error('Rate limited'), { __notified: true }))
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()

    const cost = host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.skuCostPricePlaceholder"]')
    cost!.value = '5'
    cost!.dispatchEvent(new Event('input', { bubbles: true }))
    const refresh = [...host.querySelectorAll('button')].find((button) => button.textContent?.trim() === 'kafuda.sync')
    refresh!.click()
    await flushRequests()

    expect(host.querySelector('[role="alert"]')?.textContent?.trim()).toBe('Rate limited')
    expect(host.textContent).not.toContain('kafuda.unavailable')
    const payload = submitUpdate()
    expect(payload.skus).toHaveLength(1)
    expect(payload.skus[0]).toMatchObject({ id: 1, cost_price_amount: 5 })
  })

  it('submits only edited fields from each plan after refreshing the catalog', async () => {
    const product = productResponse(1, 'PH')
    product.data.data.skus.push(productResponse(2, 'US', 'pro').data.data.skus[0]!)
    api.getProduct.mockResolvedValue(product)
    const options = [catalogOptions[0]!, { ...catalogOptions[1]!, plan: 'pro' }]
    api.getKafudaCatalog.mockResolvedValue(catalogResponse(options))
    api.syncKafudaCatalog.mockResolvedValue(catalogResponse(options))
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()

    const changeInput = async (selector: string, value: string) => {
      const input = host.querySelector<HTMLInputElement>(selector)
      expect(input).not.toBeNull()
      input!.value = value
      input!.dispatchEvent(new Event('input', { bubbles: true }))
      await nextTick()
    }
    const selectPlan = async (index: number) => {
      const tab = host.querySelectorAll('[role="tab"]')[index]
      expect(tab).toBeDefined()
      tab!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
      await nextTick()
      expect(tab!.getAttribute('aria-selected')).toBe('true')
    }
    await selectPlan(0)
    await changeInput('input[aria-label="kafuda.skuMarkupLabel"]', '15')
    await selectPlan(1)
    await changeInput('input[placeholder="admin.products.form.skuCostPricePlaceholder"]', '5')
    const refresh = [...host.querySelectorAll('button')].find((button) => button.textContent?.trim() === 'kafuda.sync')
    expect(refresh).toBeDefined()
    refresh!.click()
    await flushRequests()
    expect(api.syncKafudaCatalog).toHaveBeenCalledOnce()

    const payload = submitUpdate()
    expect(payload.skus).toHaveLength(2)
    const [philippines, unitedStates] = payload.skus
    expect(philippines).toMatchObject({ id: 1, sku_code: 'KGPT_PH', direct_markup_percent: 15, direct_catalog_revision: 0 })
    expect(philippines).not.toHaveProperty('cost_price_amount')
    expect(unitedStates).toMatchObject({ id: 2, sku_code: 'KGPT_US', cost_price_amount: 5, direct_catalog_revision: 0 })
    expect(unitedStates).not.toHaveProperty('price_amount')
    for (const sku of payload.skus) {
      expect(sku).not.toHaveProperty('is_active')
      expect(sku).not.toHaveProperty('sort_order')
    }
    expect(payload).not.toHaveProperty('is_active')
  })

  it('submits intentional activation using the revision shown for review', async () => {
    api.getProduct.mockResolvedValue(productResponse(1, 'PH'))
    api.getKafudaCatalog.mockResolvedValue(catalogResponse([{ ...catalogOptions[0]!, catalog_revision: 2 }]))
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()
    expect(host.textContent).toContain('kafuda.review')

    const price = host.querySelector<HTMLInputElement>('input[aria-label="admin.products.form.skuPrice"]')
    const activate = price?.closest('.rounded-lg')?.querySelector<HTMLButtonElement>('button[role="switch"]')
    expect(activate?.getAttribute('aria-checked')).toBe('false')
    activate!.click()
    host.querySelector<HTMLButtonElement>('#is_active')?.click()
    await nextTick()

    const payload = submitUpdate()
    expect(payload.is_active).toBe(false)
    expect(payload.skus).toHaveLength(1)
    expect(payload.skus[0]).toMatchObject({ id: 1, sku_code: 'KGPT_PH', is_active: true, direct_catalog_revision: 2 })
    for (const field of ['price_amount', 'cost_price_amount', 'sort_order']) {
      expect(payload.skus[0]).not.toHaveProperty(field)
    }
  })

  it('replaces a configured zero with the Kafuda cost and refreshes it even if the rounded sale stays the same', async () => {
    api.getProduct.mockResolvedValue(productResponse(1, 'PH'))
    api.getKafudaCatalog.mockResolvedValue(catalogResponse([{ ...catalogOptions[0]!, estimated_cost_cny: 100.25 }]))
    api.syncKafudaCatalog.mockResolvedValue(catalogResponse([{ ...catalogOptions[0]!, estimated_cost_cny: 100.35 }]))
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()

    const cost = () => host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.skuCostPricePlaceholder"]')!
    const productCost = () => host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.costPriceAmountPlaceholder"]')!
    expect(cost().value).toBe('100.25')
    expect(productCost().value).toBe('100.25')
    expect(cost().disabled).toBe(true)
    expect(host.textContent).toContain('admin.products.form.costPriceAutoFromUpstream')
    const sync = [...host.querySelectorAll('button')].find(button => button.textContent?.trim() === 'kafuda.sync')
    sync!.click()
    await flushRequests()
    expect(cost().value).toBe('100.35')
    expect(productCost().value).toBe('100.35')
    expect(submitUpdate().skus[0]).toMatchObject({ id: 1, cost_price_amount: 100.35 })
  })

  it('groups one plan across regions, defaults to cost order and previews capped prices', async () => {
    const product = productResponse(1, 'PH')
    product.data.data.skus[0]!.cost_price_amount = 100
    product.data.data.skus[0]!.direct_cost_configured = true
    api.getProduct.mockResolvedValue({ data: { data: {
      ...product.data.data,
      kafuda_pricing: { percent: '10', max_markup: '8' },
    } } })
    api.getKafudaCatalog.mockResolvedValue(catalogResponse([
      { ...catalogOptions[0]!, estimated_cost_cny: 120 },
      { ...catalogOptions[1]!, estimated_cost_cny: 50.5 },
    ]))
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()

    const markupInput = host.querySelector<HTMLInputElement>('input[aria-label="kafuda.markupLabel"]')
    expect(markupInput?.value).toBe('10')
    expect(host.querySelector<HTMLInputElement>('input[aria-label="quefa.maxMarkup"]')?.value).toBe('8')
    expect([...host.querySelectorAll('[role="tab"]')].map(tab => tab.textContent?.trim())).toEqual(['Plus (2)'])
    const codeOrder = () => [...host.querySelectorAll<HTMLInputElement>('input[placeholder="admin.products.form.skuCodePlaceholder"]')].map(input => input.value)
    expect(codeOrder()).toEqual(['KGPT_US', 'KGPT_PH'])
    expect(host.textContent).toContain('菲律宾')
    expect(host.textContent).toContain('美国')

    const manualSort = [...host.querySelectorAll('label')].find(label => label.textContent?.includes('kafuda.skuManualSort'))
    manualSort!.querySelector('input')!.click()
    await nextTick()
    const sortInputs = host.querySelectorAll<HTMLInputElement>('input[placeholder="admin.products.form.skuSortPlaceholder"]')
    sortInputs[1]!.value = '5'
    sortInputs[1]!.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(codeOrder()).toEqual(['KGPT_PH', 'KGPT_US'])

    const prices = [...host.querySelectorAll<HTMLInputElement>('input[aria-label="admin.products.form.skuPrice"]')]
    expect(prices.map(input => input.value)).toEqual(['128', '56'])
    expect(prices.every(input => input.readOnly)).toBe(true)

    const payload = submitUpdate()
    expect(payload.skus).toHaveLength(2)
    expect(payload.direct_sku_manual_sort).toBe(true)
    expect(payload.kafuda_pricing).toEqual({ percent: 10, max_markup: 8 })
    expect(payload.cost_price_amount).toBe(120)
    expect(payload.skus[0]).toMatchObject({ sku_code: 'KGPT_PH', sort_order: 5, cost_price_amount: 120 })
    expect(payload.skus[1]).toMatchObject({ sku_code: 'KGPT_US', cost_price_amount: 50.5 })
  })

  it('previews and saves independent Kafuda markups, including clearing an override', async () => {
    const base = productResponse(1, 'PH').data.data
    api.getProduct.mockResolvedValue({
      data: {
        data: {
          ...base,
          kafuda_pricing: { percent: '10', max_markup: '150' },
          skus: [
            { ...base.skus[0], sku_code: 'KGPT_PH', price_amount: 188, cost_price_amount: 100, direct_markup_percent: '25' },
          ],
        },
      },
    })
    api.getKafudaCatalog.mockResolvedValue(catalogResponse([
      { ...catalogOptions[0]!, sku_code: 'KGPT_PH', estimated_cost_cny: 100 },
      { ...catalogOptions[1]!, sku_code: 'KGPT_US', estimated_cost_cny: 50 },
    ]))

    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()

    const markups = [...host.querySelectorAll<HTMLInputElement>('input[aria-label="kafuda.skuMarkupLabel"]')]
    const prices = [...host.querySelectorAll<HTMLInputElement>('input[aria-label="admin.products.form.skuPrice"]')]
    expect(markups.map(input => input.value)).toEqual(['', '25'])
    expect(prices.map(input => input.value)).toEqual(['55', '125'])

    markups[0]!.value = '0'
    markups[0]!.dispatchEvent(new Event('input', { bubbles: true }))
    markups[1]!.value = ''
    markups[1]!.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(prices.map(input => input.value)).toEqual(['50', '110'])

    const payload = submitUpdate()
    expect(payload.kafuda_pricing).toEqual({ percent: 10, max_markup: 150 })
    expect(payload.skus.find((sku: any) => sku.sku_code === 'KGPT_PH')).toMatchObject({ direct_markup_percent: null })
    expect(payload.skus.find((sku: any) => sku.sku_code === 'KGPT_US')).toMatchObject({ direct_markup_percent: 0 })
    for (const sku of payload.skus) expect(sku).not.toHaveProperty('price_amount')
  })

  it('populates editable direct SKU code and spec name from catalog defaults', async () => {
    api.getProduct.mockResolvedValue(productResponse(1, 'PH'))
    api.getKafudaCatalog.mockResolvedValue(catalogResponse([
      { ...catalogOptions[0]!, sku_code: 'GPT-PLUS-PH', label: 'ChatGPT Plus (PH)' },
      { ...catalogOptions[1]!, sku_code: '', plan: 'pro_monthly', country: 'US', label: 'ChatGPT Pro (US)' },
    ]))
    const context = mountModal()
    context.productId = 1
    context.open = true
    await flushRequests()

    const codeInput = host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.skuCodePlaceholder"]')
    const specInput = host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.skuSpecPlaceholder"]')
    expect(codeInput?.value).toBe('KGPT_PH')
    expect(specInput?.value).toBe('ChatGPT Plus (PH)')

    codeInput!.value = 'CUSTOM-GPT-PH'
    codeInput!.dispatchEvent(new Event('input', { bubbles: true }))
    specInput!.value = '菲律宾 Plus 月卡'
    specInput!.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()

    const tabs = host.querySelectorAll('[role="tab"]')
    tabs[1]!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
    await nextTick()
    const usCodeInput = host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.skuCodePlaceholder"]')
    const usSpecInput = host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.skuSpecPlaceholder"]')
    expect(usCodeInput?.value).toBe('GPT-PRO-MONTHLY-US')
    expect(usSpecInput?.value).toBe('ChatGPT Pro (US)')

    usCodeInput!.value = 'CUSTOM-GPT-US'
    usCodeInput!.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()

    const payload = submitUpdate()
    expect(payload.skus).toHaveLength(2)
    expect(payload.skus[0]).toMatchObject({
      id: 1,
      sku_code: 'CUSTOM-GPT-PH',
      spec_values: expect.objectContaining({ plan: 'plus', country: 'PH', 'zh-CN': '菲律宾 Plus 月卡' }),
    })
    expect(payload.skus[1]).toMatchObject({
      sku_code: 'CUSTOM-GPT-US',
      spec_values: expect.objectContaining({ plan: 'pro_monthly', country: 'US', 'zh-CN': 'ChatGPT Pro (US)' }),
    })
  })
})

describe('ProductEditModal Quefa Hosted SKU auto-sync', () => {
  it('refreshes a zero Quefa cost in an unlisted product and keeps the last valid cost when quotes stop', async () => {
    const product = productResponse(7, 'PH').data.data
    const code = 'chatgpt_pro_5x_cdk_1m'
    api.getProduct.mockResolvedValue({ data: { data: {
      ...product, is_active: false, fulfillment_type: 'quefa_hosted', quefa_pricing: { percent: '8.3', max_markup: '500' },
      skus: [{ ...product.skus[0], sku_code: 'custom-pro', spec_values: { product_code: code }, price_amount: 691 }],
    } } })
    const catalog = (supply: string, currency = 'CNY') => ({ data: { data: { products: [
      { product_code: code, title: 'Pro', currency, supply_price: supply, available: true },
    ] } } })
    api.getQuefaCatalog.mockResolvedValue(catalog('638'))
    api.syncQuefaCatalog.mockResolvedValueOnce(catalog('638.01')).mockResolvedValueOnce(catalog('25', 'USD'))
    const context = mountModal()
    context.productId = 7
    context.open = true
    await flushRequests()

    const cost = () => host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.skuCostPricePlaceholder"]')!
    const productCost = () => host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.costPriceAmountPlaceholder"]')!
    const sync = () => [...host.querySelectorAll('button')].find(button => button.textContent?.trim() === 'quefa.syncCatalog')!.click()
    expect(cost().disabled).toBe(true)
    expect(cost().value).toBe('638')
    expect(productCost().disabled).toBe(true)
    expect(productCost().value).toBe('638')
    sync()
    await flushRequests()
    expect(cost().value).toBe('638.01')
    expect(productCost().value).toBe('638.01')
    expect(host.querySelector<HTMLInputElement>('input[aria-label="admin.products.form.skuPrice"]')?.value).toBe('691')
    sync()
    await flushRequests()
    expect(cost().value).toBe('638.01')
    expect(cost().disabled).toBe(true)
    expect(host.textContent).toContain('quefa.skuCostUnavailable')
    expect(submitUpdate().skus[0]).toMatchObject({ sku_code: 'custom-pro', cost_price_amount: 638.01, is_active: false })
  })

  it('loads a saved automatic rule, previews its cap, and saves a SKU markup override', async () => {
    const product = productResponse(9, 'PH').data.data
    api.getProduct.mockResolvedValue({ data: { data: {
      ...product, fulfillment_type: 'quefa_hosted', quefa_pricing: { percent: '20', max_markup: '15' },
      skus: [{ ...product.skus[0], sku_code: 'local-plus', spec_values: { product_code: 'plus' } }],
    } } })
    api.getQuefaCatalog.mockResolvedValue({ data: { data: { products: [
      { product_code: 'plus', title: 'Plus', currency: 'CNY', supply_price: '100', min_sale_price: '0', available: true },
    ] } } })
    const context = mountModal()
    context.productId = 9
    context.open = true
    await flushRequests()
    expect(host.querySelector<HTMLInputElement>('input[readonly][type="number"]')?.value).toBe('115')
    const markup = host.querySelector<HTMLInputElement>('input[aria-label="kafuda.skuMarkupLabel"]')!
    markup.value = '22.01'
    markup.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(host.querySelector<HTMLInputElement>('input[readonly][type="number"]')?.value).toBe('123')
    const payload = submitUpdate()
    expect(payload.quefa_pricing).toEqual({ percent: 20, max_markup: 15 })
    expect(payload.skus[0]).toMatchObject({ direct_markup_percent: 22.01 })
    expect(payload.skus[0]).not.toHaveProperty('price_amount')
  })
  it('groups Quefa catalog SKUs by plan and previews supplier price floors', async () => {
    api.getProduct.mockResolvedValue({
      data: {
        data: {
          id: 9,
          slug: 'quefa-plus',
          title: { 'zh-CN': 'Quefa Plus' },
          category_id: 1,
          fulfillment_type: 'quefa_hosted',
          skus: [{
            id: 91,
            sku_code: 'local-plus',
            spec_values: { product_code: 'chatgpt_plus_cdk_1m', 'zh-CN': 'Plus 月卡自定义' },
            price_amount: 145,
            cost_price_amount: 112,
            is_active: true,
            sort_order: 0,
          }],
        },
      },
    })
    api.getQuefaCatalog.mockResolvedValue({
      data: {
        data: {
          stale: false,
          synced_at: '2026-11-24T00:00:00Z',
          readiness: { ready: true, block_reasons: [] },
          products: [
            {
              product_code: 'chatgpt_plus_cdk_1m',
              title: 'ChatGPT Plus 月卡',
              payment_country: 'PH',
              supply_price: '110.00',
              min_sale_price: '115.00',
              quote_required: false,
              currency: 'CNY',
              available: true,
            },
            {
              product_code: 'chatgpt_pro_cdk_1m',
              title: 'ChatGPT Pro 月卡',
              payment_country: 'PH',
              supply_price: '1000.00',
              min_sale_price: '1050.00',
              quote_required: false,
              currency: 'CNY',
              available: true,
            },
            {
              product_code: 'chatgpt_plus_us_direct_1m',
              title: 'ChatGPT Plus US 直充',
              payment_country: 'US',
              supply_price: '0.00',
              min_sale_price: '0.00',
              quote_required: true,
              currency: 'CNY',
              available: true,
            },
          ],
        },
      },
    })

    const context = mountModal()
    context.productId = 9
    context.open = true
    await flushRequests()

    expect(api.getQuefaCatalog).toHaveBeenCalledTimes(1)
    const tabs = [...host.querySelectorAll('[role="tab"]')]
    expect(tabs).toHaveLength(2)
    expect(tabs[0]?.textContent?.trim()).toBe('Plus 1M (2)')
    expect(tabs[1]?.textContent?.trim()).toBe('Pro 1M (1)')

    const plusCodeInputs = [...host.querySelectorAll<HTMLInputElement>('input[placeholder="admin.products.form.skuCodePlaceholder"]')]
    expect(plusCodeInputs.map((el) => el.value)).toEqual([
      'local-plus',
      'chatgpt_plus_us_direct_1m',
    ])
    expect(plusCodeInputs[0]?.parentElement?.textContent).toContain('chatgpt_plus_cdk_1m')
    expect(host.textContent).toContain('ChatGPT Plus 月卡')
    expect(host.textContent).toContain('quefa.skuQuoteRequired')

    const priceInputs = [...host.querySelectorAll<HTMLInputElement>('input[aria-label="admin.products.form.skuPrice"]')]
    const costInputs = [...host.querySelectorAll<HTMLInputElement>('input[placeholder="admin.products.form.skuCostPricePlaceholder"]')]
    expect(priceInputs[0]?.value).toBe('115')
    expect(costInputs[0]?.value).toBe('110')
    expect(costInputs[0]?.disabled).toBe(true)
    expect(costInputs[1]?.disabled).toBe(true)
    expect(priceInputs[0]?.parentElement?.textContent).toContain('115.00 CNY')
    expect(costInputs[0]?.parentElement?.textContent).toContain('110.00 CNY')
    expect(priceInputs[1]?.value).toBe('0')

    // The Pro tab contains the other Philippines SKU.
    tabs[1]!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
    await nextTick()
    expect(tabs[1]!.getAttribute('aria-selected')).toBe('true')
    const proCodeInputs = [...host.querySelectorAll<HTMLInputElement>('input[placeholder="admin.products.form.skuCodePlaceholder"]')]
    expect(proCodeInputs.map((el) => el.value)).toEqual(['chatgpt_pro_cdk_1m'])
    expect(host.querySelector<HTMLInputElement>('input[placeholder="admin.products.form.skuCostPricePlaceholder"]')?.value).toBe('1000')

    expect(host.querySelector<HTMLInputElement>('input[aria-label="admin.products.form.skuPrice"]')?.value).toBe('1050')

    const payload = submitUpdate()
    expect(payload.skus).toHaveLength(3)
    expect(payload.cost_price_amount).toBe(110)
    expect(payload.skus[0]).toMatchObject({
      id: 91,
      sku_code: 'local-plus',
      spec_values: expect.objectContaining({ product_code: 'chatgpt_plus_cdk_1m', country: 'PH' }),
      cost_price_amount: 110,
      is_active: true,
    })
    expect(payload.skus[1]).toMatchObject({
      sku_code: 'chatgpt_pro_cdk_1m',
      spec_values: expect.objectContaining({ product_code: 'chatgpt_pro_cdk_1m', country: 'PH' }),
      cost_price_amount: 1000,
      is_active: false,
    })
    expect(payload.skus[2]).toMatchObject({
      sku_code: 'chatgpt_plus_us_direct_1m',
      spec_values: expect.objectContaining({ product_code: 'chatgpt_plus_us_direct_1m', country: 'US' }),
      is_active: false,
    })
  })

  it('sorts Quefa plan tabs by lowest cost by default and follows max sort_order in manual sort mode', async () => {
    const product = productResponse(9, 'PH').data.data
    api.getProduct.mockResolvedValue({
      data: {
        data: {
          ...product,
          fulfillment_type: 'quefa_hosted',
          quefa_pricing: { percent: '10', max_markup: '150' },
          skus: [
            { ...product.skus[0], id: 101, sku_code: 'chatgpt_pro_50x_cdk_1m', cost_price_amount: 3200, sort_order: 0, spec_values: { product_code: 'chatgpt_pro_50x_cdk_1m', country: 'PH' } },
            { ...product.skus[0], id: 102, sku_code: 'chatgpt_pro_20x_cdk_1m', cost_price_amount: 1000, sort_order: 20, spec_values: { product_code: 'chatgpt_pro_20x_cdk_1m', country: 'PH' } },
            { ...product.skus[0], id: 103, sku_code: 'chatgpt_pro_5x_cdk_1m', cost_price_amount: 600, sort_order: 5, spec_values: { product_code: 'chatgpt_pro_5x_cdk_1m', country: 'PH' } },
          ],
        },
      },
    })
    api.getQuefaCatalog.mockResolvedValue({
      data: {
        data: {
          products: [
            { product_code: 'chatgpt_pro_50x_cdk_1m', title: 'Pro 50x', currency: 'CNY', supply_price: '3200', min_sale_price: '0', available: true },
            { product_code: 'chatgpt_pro_20x_cdk_1m', title: 'Pro 20x', currency: 'CNY', supply_price: '1000', min_sale_price: '0', available: true },
            { product_code: 'chatgpt_pro_5x_cdk_1m', title: 'Pro 5x', currency: 'CNY', supply_price: '600', min_sale_price: '0', available: true },
          ],
        },
      },
    })

    const context = mountModal()
    context.productId = 9
    context.open = true
    await flushRequests()

    const tabLabels = () => [...host.querySelectorAll('[role="tab"]')].map((tab) => tab.textContent?.trim())
    expect(tabLabels()).toEqual(['Pro 5x 1M (1)', 'Pro 20x 1M (1)', 'Pro 50x 1M (1)'])

    const manualSort = [...host.querySelectorAll('label')].find((label) => label.textContent?.includes('kafuda.skuManualSort'))
    manualSort!.querySelector('input')!.click()
    await nextTick()

    expect(tabLabels()).toEqual(['Pro 20x 1M (1)', 'Pro 5x 1M (1)', 'Pro 50x 1M (1)'])
  })
})

describe('ProductEditModal Avanfinity Direct SKU edits', () => {
  it('loads and syncs /admin/avanfinity/direct/catalog and submits avanfinity_pricing without kafuda_pricing', async () => {
    api.getProduct.mockResolvedValue({
      data: {
        data: {
          id: 21,
          slug: 'chatgpt-avanfinity',
          title: { 'zh-CN': 'ChatGPT Avanfinity' },
          category_id: 1,
          fulfillment_type: 'avanfinity',
          avanfinity_pricing: { percent: '10', max_markup: '40' },
          skus: [{
            id: 211,
            sku_code: 'AV-PLUS-US',
            spec_values: { plan: 'plus', country: 'US', 'zh-CN': 'Plus (US)' },
            price_amount: 210,
            cost_price_amount: 190,
            direct_cost_configured: true,
            is_active: true,
          }],
        },
      },
    })
    api.getAvanfinityDirectCatalog.mockResolvedValue({
      data: {
        data: {
          enabled: true,
          stale: false,
          options: [
            { sku_code: 'AV-PLUS-US', plan: 'plus', country: 'US', label: 'Plus', available: true, catalog_revision: 3, estimated_cost_cny: 190 },
            { sku_code: 'AV-PLUS-JP', plan: 'plus', country: 'JP', label: 'Plus', available: true, catalog_revision: 4, estimated_cost_cny: 180 },
          ],
        },
      },
    })
    api.syncAvanfinityDirectCatalog.mockResolvedValue({
      data: {
        data: {
          enabled: true,
          stale: false,
          options: [
            { sku_code: 'AV-PLUS-US', plan: 'plus', country: 'US', label: 'Plus', available: true, catalog_revision: 5, estimated_cost_cny: 195 },
            { sku_code: 'AV-PLUS-JP', plan: 'plus', country: 'JP', label: 'Plus', available: true, catalog_revision: 6, estimated_cost_cny: 185 },
          ],
        },
      },
    })

    const context = mountModal()
    context.productId = 21
    context.open = true
    await flushRequests()

    expect(api.getAvanfinityDirectCatalog).toHaveBeenCalledTimes(1)
    expect(api.getKafudaCatalog).not.toHaveBeenCalled()

    const syncButton = [...host.querySelectorAll('button')].find(button => button.textContent?.trim() === 'kafuda.sync')
    expect(syncButton).toBeDefined()
    syncButton!.click()
    await flushRequests()
    expect(api.syncAvanfinityDirectCatalog).toHaveBeenCalledTimes(1)

    const payload = submitUpdate()
    expect(payload.fulfillment_type).toBe('avanfinity')
    expect(payload.avanfinity_pricing).toEqual({ percent: 10, max_markup: 40 })
    expect(payload).not.toHaveProperty('kafuda_pricing')
    expect(payload.skus).toEqual(expect.arrayContaining([
      expect.objectContaining({
        id: 211,
        sku_code: 'AV-PLUS-US',
        spec_values: expect.objectContaining({ plan: 'plus', country: 'US' }),
      }),
    ]))
  })

  it('allows entering a manual cost to price and activate an available Avanfinity SKU without upstream quote', async () => {
    api.getProduct.mockResolvedValue({
      data: {
        data: {
          id: 22,
          slug: 'chatgpt-go-avanfinity',
          title: { 'zh-CN': 'ChatGPT Go Avanfinity' },
          category_id: 1,
          fulfillment_type: 'avanfinity',
          avanfinity_pricing: { percent: '10', max_markup: '40' },
          skus: [{
            id: 221,
            sku_code: 'AV-GO-PH',
            spec_values: { plan: 'go', country: 'PH', 'zh-CN': 'Go (PH)' },
            price_amount: 40,
            cost_price_amount: 36.06,
            direct_cost_configured: true,
            direct_catalog_revision: 1,
            is_active: true,
          }],
        },
      },
    })
    api.getAvanfinityDirectCatalog.mockResolvedValue({
      data: {
        data: {
          enabled: true,
          stale: false,
          options: [
            { sku_code: 'AV-GO-PH', plan: 'go', country: 'PH', label: 'Go', available: true, catalog_revision: 1, estimated_cost_cny: 36.06 },
            { sku_code: 'AV-GO-US', plan: 'go', country: 'US', label: 'Go', available: true, catalog_revision: 1 },
          ],
        },
      },
    })

    const context = mountModal()
    context.productId = 22
    context.open = true
    await flushRequests()

    const codeInputs = [...host.querySelectorAll<HTMLInputElement>('input[placeholder="admin.products.form.skuCodePlaceholder"]')]
    const usIndex = codeInputs.findIndex(input => input.value === 'AV-GO-US')
    expect(usIndex).toBeGreaterThanOrEqual(0)

    const priceInputs = [...host.querySelectorAll<HTMLInputElement>('input[aria-label="admin.products.form.skuPrice"]')]
    const costInputs = [...host.querySelectorAll<HTMLInputElement>('input[placeholder="admin.products.form.skuCostPricePlaceholder"]')]
    const usCost = costInputs[usIndex]!
    const usPrice = priceInputs[usIndex]!
    const usSwitch = usPrice.closest('.rounded-lg')?.querySelector<HTMLButtonElement>('button[role="switch"]')

    expect(usCost.disabled).toBe(false)
    expect(usPrice.value).toBe('0')
    expect(usSwitch?.disabled).toBe(true)

    usCost.value = '60'
    usCost.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()

    expect(usPrice.value).toBe('66')
    expect(usSwitch?.disabled).toBe(false)

    usSwitch!.click()
    await nextTick()
    expect(usSwitch?.getAttribute('aria-checked')).toBe('true')

    const payload = submitUpdate()
    expect(payload.skus).toEqual(expect.arrayContaining([
      expect.objectContaining({
        sku_code: 'AV-GO-US',
        cost_price_amount: 60,
        is_active: true,
        direct_catalog_revision: 1,
      }),
    ]))
  })
})

describe('ProductEditModal Spotlight showcase split ratio', () => {
  it('hydrates saved showcase_split_ratio and submits preset or slider updates', async () => {
    const product = productResponse(31, 'PH')
    Object.assign(product.data.data, { showcase_split_ratio: 52 })
    api.getProduct.mockResolvedValue(product)
    const context = mountModal()
    context.productId = 31
    context.open = true
    await flushRequests()

    const slider = host.querySelector<HTMLInputElement>('#showcase_split_ratio')
    expect(slider).not.toBeNull()
    expect(slider!.value).toBe('52')

    const presetBtn = host.querySelector<HTMLButtonElement>('[data-split-preset="50"]')
    expect(presetBtn).not.toBeNull()
    presetBtn!.click()
    await nextTick()
    expect(slider!.value).toBe('50')

    const payload = submitUpdate()
    expect(payload.showcase_split_ratio).toBe(50)
  })

  it('hydrates saved stage_footer_config and submits interval preset updates', async () => {
    const product = productResponse(32, 'PH')
    Object.assign(product.data.data, {
      stage_footer_config: {
        mode: 'slide',
        interval_seconds: 5,
        flip_effect: 'flip_card',
        slide_effect: 'slide_down',
      },
    })
    api.getProduct.mockResolvedValue(product)
    const context = mountModal()
    context.productId = 32
    context.open = true
    await flushRequests()

    const intervalInput = host.querySelector<HTMLInputElement>('#stage_footer_interval')
    expect(intervalInput).not.toBeNull()
    expect(intervalInput!.value).toBe('5')
    expect(host.querySelector('#stage_footer_slide_effect')).not.toBeNull()
    expect(host.querySelector('#stage_footer_flip_effect')).toBeNull()

    const presetBtn = host.querySelector<HTMLButtonElement>('[data-stage-interval-preset="8"]')
    expect(presetBtn).not.toBeNull()
    presetBtn!.click()
    await nextTick()
    expect(intervalInput!.value).toBe('8')

    const payload = submitUpdate()
    expect(payload.stage_footer_config).toEqual({
      mode: 'slide',
      interval_seconds: 8,
      flip_effect: 'flip_card',
      slide_effect: 'slide_down',
    })
    expect(payload.mobile_card_transition).toBe('droplet_tension')
  })

  it('hydrates and submits saved mobile_card_transition mode', async () => {
    const product = productResponse(33, 'PH')
    Object.assign(product.data.data, {
      mobile_card_transition: 'droplet_ripple',
    })
    api.getProduct.mockResolvedValue(product)
    const context = mountModal()
    context.productId = 33
    context.open = true
    await flushRequests()

    expect(host.querySelector('#mobile_card_transition')).not.toBeNull()
    const payload = submitUpdate()
    expect(payload.mobile_card_transition).toBe('droplet_ripple')
  })
})
