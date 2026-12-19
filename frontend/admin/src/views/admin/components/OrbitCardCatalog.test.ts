import { afterEach, describe, expect, it } from 'vitest'
import { createApp, h, nextTick, ref, shallowRef, type App } from 'vue'
import type { OrbitCatalog, Plan } from '@/api/orbitcard'
import i18n from '@/i18n'
import OrbitCardCatalog from './OrbitCardCatalog.vue'

const t = (key: string) => i18n.global.t('orbitcard.' + key)
const fetched_at = '2026-01-01T11:00:00Z'
const plan: Plan = {
  name: 'Plus', type: 'gpt-plus', category: 'subscription', service_code: 'chatgpt',
  requires_seat_quantity: false, fee_configured: true, service_fee: '0.15000001',
}
const snapshot = (): OrbitCatalog => ({
  plans: { fetched_at, data: {
    enabled: true, tier_name: 'Tier 1', plans: [
      plan,
      { ...plan, type: 'gpt-team', name: 'Team', requires_seat_quantity: true, seat_configuration: '2-1' },
      { ...plan, type: 'credits', name: 'Codex', service_fee: '0.00' },
      { ...plan, type: 'super', name: 'Super', service_code: 'grok', service_fee: null, fee_configured: false },
      { ...plan, type: 'extra', name: 'Add-on', service_code: 'new-service' },
    ],
  } },
  regions: {
    'gpt-plus': { fetched_at, data: [{ code: 'PH', default: false }, { code: 'US', default: true }] },
    'gpt-team': { fetched_at, data: [] },
  },
  products: { fetched_at, data: [{
    product_code: 'CARD-1', issuing_area: 'GB', card_type: 'debit', network: 'Visa',
    min_initial_amount: '10.00', min_retained_balance: '1.50', remaining_open_card_num: 0, open_card_inventory_mode: 'limited',
  }] },
  failed: { products: false, plans: false, regions: [] },
})
let app: App
let host: HTMLElement
function mount(data = snapshot()) {
  const catalog = shallowRef(data)
  const enabled = ref(true)
  host = document.createElement('div')
  document.body.appendChild(host)
  app = createApp({ render: () => h(OrbitCardCatalog, { catalog: catalog.value, busy: false, enabled: enabled.value }) })
  app.use(i18n).mount(host)
  return { catalog, enabled }
}
afterEach(() => {
  app.unmount()
  host.remove()
})
function find(selector: string) {
  const el = host.querySelector<HTMLButtonElement>(selector)
  if (!el) throw new Error('Missing ' + selector)
  return el
}
async function click(selector: string) {
  find(selector).click()
  await nextTick()
}
async function search(text: string) {
  const input = find('[type=search]')
  input.value = text
  input.dispatchEvent(new Event('input'))
  await nextTick()
}

describe('OrbitCard catalog snapshot', () => {
  it('groups real services, searches by name or code and resets stale filters after sync', async () => {
    const { catalog } = mount()
    expect(host.querySelectorAll('[data-catalog-detail]')).toHaveLength(4)
    await click('[data-catalog-next]')
    expect(find('tbody').textContent).toContain('Add-on')
    await search('GPT-PLuS')
    expect(host.querySelectorAll('[data-catalog-detail]')).toHaveLength(1)
    expect(find('tbody').textContent).toContain('Plus')
    await search('no match')
    expect(host.textContent).toContain(t('catalogNoMatch'))
    await click('[data-catalog-filter="service:grok"]')
    expect(find('tbody').textContent).toContain('Super')
    expect(find('tbody').textContent).toContain(t('unready'))
    expect(find('tbody').textContent).not.toContain('0.00')
    await click('[data-catalog-filter="service:new-service"]')
    expect(find('tbody').textContent).toContain('Add-on')
    const updated = snapshot()
    updated.plans!.data.plans = [plan]
    catalog.value = updated
    await nextTick()
    expect(find('[data-catalog-filter="plans"]').getAttribute('aria-pressed')).toBe('true')
    expect(find('tbody').textContent).toContain('Plus')
  })

  it('does not mix plan regions or invent prices, preserves precise service fees and highlights stale rows', async () => {
    const data = snapshot()
    data.failed.plans = true
    data.failed.regions = ['gpt-plus']
    mount(data)
    expect(host.textContent).toContain(t('catalogStale'))
    expect(find('time').getAttribute('datetime')).toBe(fetched_at)
    expect(find('tbody').textContent).toContain('0.15000001')
    expect(find('tbody').textContent).toContain('0.00')
    expect(find('tbody').textContent).not.toContain('CNY')
    expect(find('[data-catalog-detail="gpt-plus"]').closest('tr')?.textContent).toContain('+1')
    await click('[data-catalog-detail="gpt-plus"]')
    expect(find('tbody').textContent).toContain(t('regionStale'))
    expect(find('tbody').textContent).toContain('PH')
    expect(find('tbody').textContent).toContain(t('default'))
    await click('[data-catalog-detail="gpt-team"]')
    expect(find('tbody').textContent).not.toContain('PH')
    expect(find('tbody').textContent).toContain('2-1')
  })

  it('distinguishes no snapshot, a failed sync and a valid zero inventory', async () => {
    const data = snapshot()
    data.plans = null
    const { enabled, catalog } = mount(data)
    expect(host.textContent).toContain(t('catalogEmpty'))
    catalog.value = { ...data, failed: { ...data.failed, plans: true } }
    await nextTick()
    expect(host.textContent).toContain(t('catalogFailed'))
    await click('[data-catalog-filter="products"]')
    expect(host.textContent).not.toContain(t('catalogFailed'))
    expect(find('thead').textContent).toContain(t('issuingRegion'))
    expect(find('thead').textContent).not.toContain('USDT')
    await click('[data-catalog-detail="CARD-1"]')
    expect(host.textContent).toContain('0 limited')
    expect(host.textContent).toContain('1.50')
    enabled.value = false
    await nextTick()
    expect(host.textContent).not.toContain('CARD-1')
    expect(host.textContent).toContain(t('enableFirst'))
  })
})
