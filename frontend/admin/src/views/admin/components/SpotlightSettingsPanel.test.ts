import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import SpotlightSettingsPanel from './SpotlightSettingsPanel.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

it('keeps translated tutorial titles and explicit false options and omits a cleared promise', async () => {
  const app = createApp(SpotlightSettingsPanel, {
    currentLang: 'en-US',
    modelValue: {
      header_max_products: 3, show_all_products_entry: false, hide_empty_categories: false, rebate_dock: false,
      buy_card_promise: { 'en-US': 'Example' },
      product_tag_styles: [
        { tag: ' 限新购 ', product_slug: ' item ', style: 'restriction', description: { 'zh-CN': '仅限新用户' } },
        { tag: '   ', style: 'neutral' },
      ],
      product_tutorial_links: [
        { product_slug: 'item', tutorial_slug: 'guide', title: { 'zh-CN': '教程', 'en-US': 'Guide' } },
        { category_slug: 'empty' },
      ],
    },
  })
  const el = document.createElement('div')
  const panel = app.mount(el) as unknown as InstanceType<typeof SpotlightSettingsPanel>
  try {
    const input = (id: string, value: string) => {
      const field = el.querySelector<HTMLInputElement>(id)!
      field.value = value
      field.dispatchEvent(new Event('input', { bubbles: true }))
    }
    input('#sp-promise', '')
    input('#sp-tag-description-0', 'New users only')
    input('#sp-header-max', '10')
    input('#sp-pinned-slugs', 'one, two，three')
    await nextTick()
    const payload = panel.buildSpotlightPayload()
    expect(payload).toMatchObject({
      header_max_products: 6, show_all_products_entry: false, hide_empty_categories: false, rebate_dock: false,
      pinned_product_slugs: ['one', 'two', 'three'],
      product_tag_styles: [{
        tag: '限新购', product_slug: 'item', style: 'restriction',
        description: { 'zh-CN': '仅限新用户', 'zh-TW': '', 'en-US': 'New users only' },
      }],
      product_tutorial_links: [{ product_slug: 'item', tutorial_slug: 'guide', title: { 'zh-CN': '教程', 'en-US': 'Guide' } }],
    })
    expect(payload).not.toHaveProperty('buy_card_promise')
  } finally {
    app.unmount()
  }
})

it('links to the rebate editor instead of providing a second layout control', () => {
  const app = createApp(SpotlightSettingsPanel, { currentLang: 'zh-CN', modelValue: {} })
  const el = document.createElement('div')
  const panel = app.mount(el) as unknown as InstanceType<typeof SpotlightSettingsPanel>
  try {
    expect(el.querySelector('#sp-rebate-dock')).toBeNull()
    expect(el.querySelector('a[href$="/affiliates/rebate-bar"]')?.getAttribute('target')).toBe('_blank')
    expect(panel.buildSpotlightPayload().rebate_dock).toBe(true)
  } finally {
    app.unmount()
  }
})

it('inserts the 3 trust presets and submits separate icon and text colors', async () => {
  const app = createApp(SpotlightSettingsPanel, { currentLang: 'zh-CN', modelValue: {} })
  const el = document.createElement('div')
  const panel = app.mount(el) as unknown as InstanceType<typeof SpotlightSettingsPanel>
  try {
    const presetBtn = el.querySelector<HTMLButtonElement>('[data-apply-feature-presets]')
    expect(presetBtn).not.toBeNull()
    presetBtn!.click()
    await nextTick()

    const textColorInput = el.querySelector<HTMLInputElement>('#sp-tag-text-color-0')!
    textColorInput.value = '#1D1D1F'
    textColorInput.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()

    const payload = panel.buildSpotlightPayload()
    expect(payload.product_tag_styles).toEqual([
      expect.objectContaining({ tag: '自动直充', style: 'feature_solid', icon: 'zap', icon_color: '#10b981', text_color: '#1d1d1f' }),
      expect.objectContaining({ tag: '秒级开通', style: 'feature_ring', icon: 'timer', icon_color: '#10b981' }),
      expect.objectContaining({ tag: '失败全额退款', style: 'feature_solid', icon: 'shield_check', icon_color: '#10b981' }),
    ])
  } finally {
    app.unmount()
  }
})

it('shows and round-trips the main-menu activity placement without changing the other positions', async () => {
  const app = createApp(SpotlightSettingsPanel, { currentLang: 'zh-CN', modelValue: { activities_position: 'menu' } })
  const el = document.createElement('div')
  const panel = app.mount(el) as unknown as InstanceType<typeof SpotlightSettingsPanel>
  try {
    const field = el.querySelector<HTMLSelectElement>('#sp-activities-position')!
    expect(Array.from(field.options).map(option => option.value)).toEqual(['top', 'bottom', 'menu', 'hidden'])
    expect(field.value).toBe('menu')
    for (const position of ['top', 'bottom', 'hidden', 'menu']) {
      field.value = position
      field.dispatchEvent(new Event('change', { bubbles: true }))
      await nextTick()
      expect(panel.buildSpotlightPayload().activities_position).toBe(position)
    }
  } finally {
    app.unmount()
  }
})
