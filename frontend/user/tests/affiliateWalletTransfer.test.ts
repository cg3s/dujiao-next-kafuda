import assert from 'node:assert/strict'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { createRenderer, reactive, ssrContextKey } from 'vue'
import type { AffiliateWalletTransferPayload } from '../src/api/types.ts'

test('affiliate transfers preview cents, retry the original payment and refresh stale pricing', { timeout: 120_000 }, async t => {
  const storage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true, value: { getItem: (key: string) => key === 'user_token' ? 'test-session' : null },
  })
  t.after(() => {
    if (storage) Object.defineProperty(globalThis, 'localStorage', storage)
    else Reflect.deleteProperty(globalThis, 'localStorage')
  })
  const vite = await createServer({
    root: fileURLToPath(new URL('..', import.meta.url)), envFile: false, appType: 'custom',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { middlewareMode: true, hmr: false, watch: null, ws: false },
  })
  t.after(() => vite.close())
  const { default: i18n } = await vite.ssrLoadModule('/src/i18n/index.ts')
  const { default: Transfer } = await vite.ssrLoadModule('/src/views/personal/AffiliateWalletTransfer.vue')
  const { ApiRequestError, userApi } = await vite.ssrLoadModule('/src/api/client.ts')
  const { walletAPI } = await vite.ssrLoadModule('/src/api/index.ts')
  const dashboard = reactive({
    status: 'active', available_commission: '100.00', wallet_transfer_enabled: true,
    wallet_transfer_bonus_percent: 5, min_wallet_transfer_amount: 0.01,
  })
  const refreshes: boolean[] = []
  const requests: AffiliateWalletTransferPayload[] = []
  const renderer = createRenderer({
    createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
    insert() {}, remove() {}, patchProp() {}, setText() {}, setElementText() {},
    parentNode: () => null, nextSibling: () => null,
  })
  let form: ReturnType<typeof Transfer.setup>
  const app = renderer.createApp({ setup(_, context) {
    form = Transfer.setup({
      dashboard, currency: 'CNY', refresh: async (credited: boolean) => { refreshes.push(credited) },
    }, context)
    return () => null
  } }).use(i18n).provide(ssrContextKey!, { modules: new Set() })
  app.mount({})
  t.after(() => app.unmount())
  t.mock.method(walletAPI, 'account', async () => ({ data: { data: { balance: '108.50' } } }))
  t.mock.method(userApi, 'post', async (path: string, data: AffiliateWalletTransferPayload) => {
    assert.equal(path, '/affiliate/wallet-transfers')
    requests.push({ ...data })
    if (requests.length === 1) throw new ApiRequestError('timeout', 'timeout')
    if (requests.length === 3) throw new ApiRequestError('rate changed', 'business', 400)
    return { data: { data: { wallet_transfer: true, credited_amount: '105.00', bonus_amount: '5.00' } } }
  })
  for (const amount of ['0', '-1', '1.999', '1e1', '100.01']) {
    form.amount.value = amount
    assert.equal(form.preview.value, null)
    await form.submit()
  }
  form.amount.value = '0.19'
  assert.equal(form.preview.value.bonus, '0.00')
  dashboard.min_wallet_transfer_amount = 1
  assert.equal(form.preview.value, null)
  dashboard.wallet_transfer_bonus_percent = 4.99
  form.amount.value = '10.01'
  assert.equal(form.preview.value.credited, '10.50')
  dashboard.wallet_transfer_bonus_percent = 5
  form.amount.value = '100'
  assert.equal(form.preview.value.credited, '105.00')
  dashboard.wallet_transfer_enabled = false
  await form.submit()
  dashboard.wallet_transfer_enabled = true
  dashboard.status = 'disabled'
  await form.submit()
  dashboard.status = 'active'
  assert.equal(requests.length, 0)

  await Promise.all([form.submit(), form.submit()])
  assert.equal(requests.length, 1)
  assert.match(requests[0]!.request_id, /^[a-zA-Z0-9_-]{16,64}$/)
  assert.equal(requests[0]!.amount, '100.00')
  assert.equal(requests[0]!.bonus_percent, '5.00')
  await form.submit()
  assert.deepEqual(requests[0], requests[1])
  assert.deepEqual(refreshes, [true])
  assert.equal(form.receipt.value.credited_amount, '105.00')
  assert.equal(form.balance.value, '108.50')
  assert.equal(form.amount.value, '')
  form.amount.value = '100'
  await form.submit()
  assert.notEqual(requests[0]!.request_id, requests[2]!.request_id)
  assert.deepEqual(refreshes, [true, false])
  assert.equal(form.error.value, 'rate changed')
  assert.equal(form.pending.value, undefined)
})
