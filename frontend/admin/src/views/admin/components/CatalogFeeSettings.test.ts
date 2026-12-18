import { createApp, h, nextTick, reactive } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { CatalogFeeConfig, CatalogFeePatch } from '@/api/admin'
import i18n from '@/i18n'
import CatalogFeeSettings from './CatalogFeeSettings.vue'

let cleanup: () => void
afterEach(() => cleanup?.())

const mount = (provider: 'kafuda' | 'avanfinity', settings: CatalogFeeConfig) => {
  const host = document.createElement('div')
  document.body.appendChild(host)
  const state = reactive({ provider, settings, canEdit: true, busy: false })
  const onSave = vi.fn<(patch: CatalogFeePatch) => void>()
  const app = createApp({ render: () => h(CatalogFeeSettings, { ...state, onSave }) }).use(i18n)
  app.mount(host)
  cleanup = () => {
    app.unmount()
    host.remove()
  }
  const input = (name: string) => host.querySelector<HTMLInputElement>(`#catalog-${name}-fee`)!
  const enter = async (name: string, text: string) => {
    input(name).value = text
    input(name).dispatchEvent(new Event('input'))
    await nextTick()
    await nextTick()
  }
  const save = () => host.querySelector<HTMLButtonElement>('button[type="submit"]')!
  return { state, input, enter, save, onSave }
}

describe('CatalogFeeSettings', () => {
  it('requires the Kafuda funding rate and submits only changed values, including explicit zeros', async () => {
    const { state, input, enter, save, onSave } = mount('kafuda', { open_fee_cents: 100, payment_fee_rate_bps: 60 })
    expect(input('funding').value).toBe('1.00')
    expect(input('service').value).toBe('')
    expect(input('payment').value).toBe('0.60')
    expect(save().disabled).toBe(true)
    await enter('service', '0')
    await enter('open', '')
    for (const invalid of ['', '-1', '100.01', '1.001', '1e1']) {
      await enter('funding', invalid)
      expect(save().disabled).toBe(true)
    }
    await enter('funding', '0')
    state.settings = { ...state.settings, payment_fee_rate_bps: 70 }
    await nextTick()
    expect(input('payment').value).toBe('0.70')
    expect(input('service').value).toBe('0')
    save().click()
    save().click()
    expect(onSave).toHaveBeenCalledExactlyOnceWith({ service_fee_cents: 0, clear_open_fee: true, funding_fee_rate_bps: 0 })
    state.settings = { service_fee_cents: 0, open_fee_cents: null, funding_fee_rate_bps: 0, payment_fee_rate_bps: 70 }
    await nextTick()
    expect(input('funding').value).toBe('0.00')
    expect(save().disabled).toBe(true)
  })

  it('supports supplier defaults, precise USD limits and read-only or busy states', async () => {
    const { state, input, enter, save, onSave } = mount('avanfinity', {
      service_fee_cents: 0, open_fee_cents: null, funding_fee_rate_bps: 99, payment_fee_rate_bps: 0,
    })
    await enter('service', '')
    await enter('funding', '')
    await enter('payment', '100')
    for (const invalid of ['1000000.01', '0.001', '-1', '1e1']) {
      await enter('open', invalid)
      expect(save().disabled).toBe(true)
    }
    await enter('open', '1000000.00')
    state.busy = true
    await nextTick()
    expect(save().disabled).toBe(true)
    state.busy = false
    await nextTick()
    save().click()
    expect(onSave).toHaveBeenCalledExactlyOnceWith({
      clear_service_fee: true, clear_funding_fee_rate: true, open_fee_cents: 100_000_000, payment_fee_rate_bps: 10_000,
    })
    state.canEdit = false
    await nextTick()
    expect(input('funding').disabled).toBe(true)
    expect(save()).toBeNull()
    state.settings = {}
    await nextTick()
    expect(input('payment')).toBeNull()
  })
})
