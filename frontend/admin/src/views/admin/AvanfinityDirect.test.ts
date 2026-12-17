import { createApp, nextTick } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import AvanfinityDirect from './AvanfinityDirect.vue'
import { simulator } from '@/api/avanfinity'
import { simulationActions } from '../../../../shared/avanfinitySimulation'

const requests = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }))
vi.mock('@/api/client', () => ({ api: requests }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission: () => true }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn() }))

const flush = async () => {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}

describe('Avanfinity simulation', () => {
  it('does not accept a live configuration, sales or another delivery type', async () => {
    const safe = { mode: 'mock', sales_enabled: false, live_writes_enabled: false, fulfillment_type: 'avanfinity' }
    for (const override of [{ mode: 'live' }, { sales_enabled: true }, { live_writes_enabled: true }, { fulfillment_type: 'kafuda_gpt_direct' }]) {
      requests.get.mockResolvedValueOnce({ data: { data: { ...safe, ...override } } })
      await expect(simulator.read()).rejects.toThrow()
    }
  })
  it('opens disabled, then enables only the simulator with a versioned update', async () => {
    const config = { version: 0, enabled: false, budget_usd: '1000.0000', held_usd: '0', spent_usd: '0' }
    requests.get.mockImplementation(async (url: string) => {
      if (url === '/admin/avanfinity/direct/config') {
        return { data: { data: { api_base_url: 'https://www.avanfinity.com', config_source: 'default', version: 0, sales_enabled: false, configured: false, catalog_stale: true, catalog_options_count: 0, cards: [] } } }
      }
      if (url === '/admin/avanfinity/direct/catalog') {
        return { data: { data: { options: [], cards: [], stale: true, configured: false } } }
      }
      return { data: { data: {
        config, mode: 'mock', fulfillment_type: 'avanfinity', live_writes_enabled: false,
        sales_enabled: false, fresh: false, options: [], products: [], orders: [],
      } } }
    })
    requests.put.mockImplementation(async () => { config.enabled = true; config.version++ })
    const host = document.createElement('div')
    document.body.appendChild(host)
    const app = createApp(AvanfinityDirect)
    app.use(i18n).mount(host)
    try {
      await flush()
      const button = (key: string) => Array.from(host.querySelectorAll('button')).find(b => b.textContent?.trim() === i18n.global.t('avanfinity.' + key))
      // Switch to Simulator tab from default Live Direct Config tab
      button('live.simulator')!.click()
      await flush()
      expect(button('create')).toBeUndefined()
      expect(button('sync')?.disabled).toBe(true)
      expect(requests.post).not.toHaveBeenCalled()
      button('enable')!.click()
      await flush()
      expect(requests.put).toHaveBeenCalledWith('/admin/avanfinity/config', { enabled: true, version: 0, budget_usd: '1000.0000' })
      expect(button('sync')?.disabled).toBe(false)
      expect(requests.post).not.toHaveBeenCalled()
    } finally {
      app.unmount()
      host.remove()
    }
  })
  it('only offers original-order lookup after a lost response and blocks repeated completion', () => {
    expect(simulationActions('manual_review', 'timeout')).toEqual(['query'])
    expect(simulationActions('manual_review', 'partial')).toEqual(['reconcile'])
    expect(simulationActions('completed', '')).toEqual([])
    expect(simulationActions('refunded', '')).toEqual([])
  })
})
