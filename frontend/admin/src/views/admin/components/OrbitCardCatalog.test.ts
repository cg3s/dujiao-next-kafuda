import { afterEach, describe, expect, it } from 'vitest'
import { createApp, h, nextTick, ref, shallowRef, type App } from 'vue'
import type { OrbitCatalog, OrbitDirectCatalog, Plan } from '@/api/orbitcard'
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
function mount(data = snapshot(), direct?: OrbitDirectCatalog) {
  const catalog = shallowRef(data)
  const enabled = ref(true)
  host = document.createElement('div')
  document.body.appendChild(host)
  app = createApp({ render: () => h(OrbitCardCatalog, { catalog: catalog.value, direct, busy: false, enabled: enabled.value }) })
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

  it('keeps costs per region without substituting a different quote or the platform fee', async () => {
    const data = snapshot()
    data.regions['gpt-plus'] = { fetched_at, data: [
      { code: 'PH', default: false, quoted_amount: '880.00000001', quoted_currency: 'PHP' },
      { code: 'US', default: true },
    ] }
    data.regions['gpt-team'] = { fetched_at, data: [{ code: 'GB', default: true, quoted_amount: '0.00', quoted_currency: 'GBP' }] }
    mount(data)
    const row = find('[data-catalog-detail="gpt-plus"]').closest('tr')!
    expect(row.querySelector('[data-quote=planCost]')?.textContent).toContain(t('unquoted'))
    expect(row.querySelector('[data-quote=platformFee]')?.textContent).toContain('0.15000001 USDT')
    expect(row.textContent).not.toContain('880')
    expect(find('[data-catalog-detail="gpt-team"]').closest('tr')?.textContent).toContain('0.00 GBP')
    await click('[data-catalog-detail="gpt-plus"]')
    expect(find('[data-region=PH]').textContent).toContain('880.00000001 PHP')
    expect(find('[data-region=US]').textContent).toContain(t('unquoted'))
    expect(find('[data-region=US]').textContent).not.toContain('PHP')
  })

  it('matches pricing to the same plan, region, currency and quote, with explicit USDT fallback', async () => {
    const data = snapshot()
    data.regions['gpt-plus']!.data = [
      { code: 'PH', default: true, quoted_amount: '800', quoted_currency: 'PHP' },
      { code: 'US', default: false, quoted_amount: '19.99', quoted_currency: 'USD' },
    ]
    const option = {
      plan: 'gpt-plus', country: 'PH', label: 'Plus', sku_code: 'OC-PLUS-PH', catalog_revision: 1,
      available: true, estimated_cost_cny: 101.24, quoted_amount: '800', currency: 'PHP', usdt_estimated: true,
      usd_cny: 7.12, usdt_cny: 7.12, cost_breakdown: {
        fx_currency: 'PHP', fx_amount: '800', fx_rate: 0.12, base_cny: '96.00', service_fee_cny: '1.07',
        open_fee_cny: '2.37', open_fee_shares: 3, funding_fee_cny: '0.96', funding_fee_rate_bps: 100,
        payment_fee_cny: '0.84', payment_fee_rate_bps: 84,
      },
    }
    mount(data, {
      ready: false, sales_effective: false,
      pricing: { version: 1, accounts_per_card: 3, sales_enabled: false, card_product_code: '', service_fee_usdt: '',
        open_card_fee: '', recharge_fee_percent: '', payment_fee_percent: '0' },
      options: [option, { ...option, country: 'US', quoted_amount: '18', currency: 'USD' }],
    })
    expect(find('[data-quote=totalCost]').textContent).toContain('101.24 CNY')
    expect(host.textContent).toContain(t('usdtEstimated'))
    await click('[data-catalog-detail="gpt-plus"]')
    const text = find('[data-region=PH]').textContent
    for (const value of ['101.24 CNY', '0.84 CNY', '1.07 CNY', '0.96 CNY', '2.37 CNY', '7.12 CNY']) expect(text).toContain(value)
    expect(find('[data-region=US]').textContent).toContain(t('unquoted'))
    expect(find('[data-region=US]').textContent).not.toContain('101.24')
  })

  it('separates opening and top-up amounts from minimum loads, missing fees and unspecified currency', async () => {
    const data = snapshot()
    data.products!.data.push({
      ...data.products!.data[0]!, product_code: 'CARD-2', currency: 'USD', open_card_fee: '0', recharge_fee: '0.02500001',
    })
    mount(data)
    await click('[data-catalog-filter="products"]')
    const first = find('[data-catalog-detail="CARD-1"]').closest('tr')!
    expect(first.querySelector('[data-quote=openCardFee]')?.textContent).toContain(t('unquoted'))
    expect(first.querySelector('[data-quote=rechargeFee]')?.textContent).toContain(t('unquoted'))
    expect(first.querySelector('[data-quote=minimum]')?.textContent).toContain('10.00 ' + t('missingCurrency'))
    expect(first.textContent).not.toContain('USD')
    const second = find('[data-catalog-detail="CARD-2"]').closest('tr')!
    expect(second.querySelector('[data-quote=openCardFee]')?.textContent).toContain('0 USD')
    expect(second.querySelector('[data-quote=rechargeFee]')?.textContent).toContain('0.02500001 USD')
    expect(second.textContent).not.toContain('%')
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
