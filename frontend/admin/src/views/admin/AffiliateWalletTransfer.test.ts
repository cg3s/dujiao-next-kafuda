import { createApp, nextTick, type App } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import i18n from '@/i18n'
import AffiliateSettings from './AffiliateSettings.vue'
import AffiliateWithdraws from './AffiliateWithdraws.vue'

const api = vi.hoisted(() => ({
  getAffiliateSettings: vi.fn(),
  updateAffiliateSettings: vi.fn(),
  getAffiliateWithdraws: vi.fn(),
}))
vi.mock('@/api/admin', () => ({ adminAPI: api }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn(), notifyError: vi.fn() }))
vi.mock('@/components/ComplianceGuardWrapper.vue', () => ({ default: { template: '<slot />' } }))

const host = document.createElement('div')
let app: App
const original = { enabled: true, commission_rate: 8, confirm_days: 2, min_withdraw_amount: 50, withdraw_channels: ['PayPal'] }

async function mount(page: typeof AffiliateSettings | typeof AffiliateWithdraws = AffiliateSettings) {
  document.body.append(host)
  app = createApp(page).use(i18n)
  app.mount(host)
  await nextTick()
  await nextTick()
}

const save = () => [...host.querySelectorAll('button')].find(button =>
  button.textContent?.trim() === i18n.global.t('admin.settings.actions.save'))!
const toggle = () => host.querySelector<HTMLButtonElement>('#affiliate-wallet-transfer')!
async function enter(field: 'bonus' | 'min', value: string) {
  const el = host.querySelector<HTMLInputElement>('#affiliate-transfer-' + field)!
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  await nextTick()
}

beforeEach(() => {
  vi.clearAllMocks()
  api.getAffiliateSettings.mockResolvedValue({ data: { data: original } })
  api.updateAffiliateSettings.mockImplementation(async data => ({ data: { data } }))
})
afterEach(() => {
  app.unmount()
  host.remove()
  i18n.global.locale.value = 'zh-CN'
})

it('defaults older settings, floors bonuses to cents and saves both transfer and withdrawal rules', async () => {
  await mount()
  expect(toggle().getAttribute('aria-checked')).toBe('true')
  expect(host.textContent).toContain('到账 100.00')
  await enter('bonus', '5')
  expect(host.textContent).toContain('到账 105.00')
  await enter('min', '100.19')
  await enter('bonus', '5.01')
  expect(host.textContent).toContain('额外奖励 5.01')
  expect(host.textContent).toContain('到账 105.20')
  save().click()
  expect(api.updateAffiliateSettings).toHaveBeenCalledWith({
    ...original, wallet_transfer_enabled: true, min_wallet_transfer_amount: 100.19, wallet_transfer_bonus_percent: 5.01,
  })
})

it('restores a disabled switch and retains the configured minimum and bonus', async () => {
  const settings = { ...original, wallet_transfer_enabled: false, min_wallet_transfer_amount: 0.01, wallet_transfer_bonus_percent: 100 }
  api.getAffiliateSettings.mockResolvedValue({ data: { data: settings } })
  await mount()
  expect(toggle().getAttribute('aria-checked')).toBe('false')
  expect(host.textContent).not.toContain('到账 200.00')
  toggle().click()
  await nextTick()
  expect(host.textContent).toContain('到账 200.00')
  toggle().click()
  await nextTick()
  save().click()
  expect(api.updateAffiliateSettings).toHaveBeenCalledWith(settings)
})

it('blocks missing values, invalid ranges and sub-cent precision', async () => {
  await mount()
  for (const value of ['', '-1', '100.01', '5.001']) {
    await enter('bonus', value)
    expect(save().disabled).toBe(true)
  }
  await enter('bonus', '0')
  expect(save().disabled).toBe(false)
  for (const value of ['', '0', '0.011']) {
    await enter('min', value)
    expect(save().disabled).toBe(true)
  }
  expect(api.updateAffiliateSettings).not.toHaveBeenCalled()
})

it('shows booked wallet credits and rewards separately from withdrawals requiring review', async () => {
  api.getAffiliateWithdraws.mockResolvedValue({ data: { data: [
    { id: 1, status: 'paid', channel: 'wallet_transfer', wallet_transfer: true, amount: '50.00',
      bonus_percent: '5.00', bonus_amount: '2.50', credited_amount: '52.50' },
    { id: 2, status: 'pending_review', channel: 'PayPal', account: 'test', amount: '75.00' },
  ] } })
  await mount(AffiliateWithdraws)
  const [transfer, withdrawal] = host.querySelectorAll('tbody tr')
  expect(transfer!.textContent).toContain('转入余额')
  expect(transfer!.textContent).toContain('到账 52.50')
  expect(transfer!.textContent).toContain('含奖励 2.50（5.00%）')
  expect(transfer!.lastElementChild!.querySelector('button')).toBeNull()
  expect(withdrawal!.textContent).toContain('PayPal')
  expect(withdrawal!.lastElementChild!.querySelectorAll('button:enabled')).toHaveLength(2)
})
