import { createApp, h, nextTick, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import AuroraSettingsPanel from './AuroraSettingsPanel.vue'

const api = vi.hoisted(() => ({
  getSettings: vi.fn().mockResolvedValue({ data: { data: { items: [] } } }),
  updateSettings: vi.fn().mockResolvedValue({ data: { data: {} } }),
}))

vi.mock('@/api/admin', () => ({ adminAPI: api }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

describe('AuroraSettingsPanel', () => {
  it('hydrates without reactive update loops and exposes buildAuroraPayload', async () => {
    const model = ref<Record<string, unknown>>({
      theme: {
        preset: 'emerald',
        primary: '#10a37f',
        secondary: '#059669',
      },
      hero: {
        badge: { 'zh-CN': '正价开通', 'zh-TW': '', 'en-US': '' },
        hot_category_slugs: ['gpt', 'claude'],
      },
      pricing_matrix: {
        enabled: true,
        title: { 'zh-CN': '热门 AI 订阅实时比价矩阵', 'zh-TW': '', 'en-US': '' },
        footer_note: { 'zh-CN': '报价即结算价，无手续费叠加', 'zh-TW': '', 'en-US': '' },
      },
      welcome_modal: {
        enabled: true,
        version: 'v2',
      },
    })
    const panelRef = ref<{ buildAuroraPayload: () => Record<string, any> } | null>(null)
    let renderCount = 0

    const host = document.createElement('div')
    document.body.append(host)
    const app = createApp({
      render() {
        renderCount++
        return h(AuroraSettingsPanel, {
          ref: panelRef,
          modelValue: model.value,
          currentLang: 'zh-CN',
        })
      },
    })
    app.mount(host)

    try {
      await nextTick()
      await nextTick()
      expect(renderCount).toBe(1)
      expect(api.getSettings).not.toHaveBeenCalled()

      const payload = panelRef.value!.buildAuroraPayload()
      expect(payload.theme).toEqual({
        preset: 'emerald',
        primary: '#10a37f',
        secondary: '#059669',
      })
      expect(payload.hero.badge['zh-CN']).toBe('正价开通')
      expect(payload.hero.hot_category_slugs).toEqual(['gpt', 'claude'])
      expect(payload.pricing_matrix.footer_note['zh-CN']).toBe('报价即结算价，无手续费叠加')
      expect(payload.welcome_modal.enabled).toBe(true)
      expect(payload.welcome_modal.version).toBe('v2')
    } finally {
      app.unmount()
      host.remove()
    }
  })
})
