import { createApp, nextTick } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import AvanfinityDirect from './AvanfinityDirect.vue'
import { simulator } from '@/api/avanfinity'
import { simulationActions } from '../../../../shared/avanfinitySimulation'

const requests = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }))
vi.mock('@/api/client', () => ({ api: requests }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission: () => true }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn(), notifyError: vi.fn() }))

const flush = async () => {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}

describe('Avanfinity Direct page', () => {
  it('renders production direct configuration directly without legacy query or simulator tabs', async () => {
    requests.get.mockImplementation(async (url: string) => {
      if (url === '/admin/avanfinity/direct/config') {
        return {
          data: {
            data: {
              api_base_url: 'https://www.avanfinity.com',
              config_source: 'default',
              version: 0,
              sales_enabled: false,
              configured: false,
              catalog_stale: true,
              catalog_options_count: 0,
              cards: [],
            },
          },
        }
      }
      if (url === '/admin/avanfinity/direct/catalog') {
        return { data: { data: { options: [], cards: [], stale: true, configured: false } } }
      }
      throw new Error(`Unexpected GET ${url}`)
    })
    const host = document.createElement('div')
    document.body.appendChild(host)
    const app = createApp(AvanfinityDirect)
    app.use(i18n).mount(host)
    try {
      await flush()
      expect(host.querySelector('h1')?.textContent?.trim()).toBe(i18n.global.t('avanfinity.direct.title'))
      expect(host.textContent).not.toContain(i18n.global.t('avanfinity.live.tab'))
      expect(host.textContent).not.toContain(i18n.global.t('avanfinity.live.simulator'))
    } finally {
      app.unmount()
      host.remove()
    }
  })

  it('does not accept a live configuration, sales or another delivery type in simulator client', async () => {
    const safe = { mode: 'mock', sales_enabled: false, live_writes_enabled: false, fulfillment_type: 'avanfinity' }
    for (const override of [{ mode: 'live' }, { sales_enabled: true }, { live_writes_enabled: true }, { fulfillment_type: 'kafuda_gpt_direct' }]) {
      requests.get.mockResolvedValueOnce({ data: { data: { ...safe, ...override } } })
      await expect(simulator.read()).rejects.toThrow()
    }
  })

  it('only offers original-order lookup after a lost response and blocks repeated completion', () => {
    expect(simulationActions('manual_review', 'timeout')).toEqual(['query'])
    expect(simulationActions('manual_review', 'partial')).toEqual(['reconcile'])
    expect(simulationActions('completed', '')).toEqual([])
    expect(simulationActions('refunded', '')).toEqual([])
  })
})
