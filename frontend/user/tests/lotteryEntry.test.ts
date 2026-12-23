import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test, { type TestContext } from 'node:test'
import { createRenderer, h, ref } from 'vue'
import type { LotteryEntry } from '../src/api/lottery.ts'
import { provideLotteryEntry, useLotteryEntry } from '../src/composables/useLotteryEntry.ts'

const renderer = createRenderer({
  createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
  insert() {}, remove() {}, patchProp() {}, setText() {}, setElementText() {},
  parentNode: () => null, nextSibling: () => null,
})

const active = { campaign_id: 1, show_entry: true, remaining_chances: 4, order_chances: 2 }

function setup(t: TestContext, token: string, lookup: (token: string, order?: string) => Promise<LotteryEntry | null>) {
  const doc = new EventTarget()
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'document')
  Object.defineProperty(globalThis, 'document', { configurable: true, value: doc })
  const session = ref(token)
  const enabled = ref(true)
  let count!: ReturnType<typeof provideLotteryEntry>
  let context!: NonNullable<ReturnType<typeof useLotteryEntry>>
  const Child = { setup() {
    context = useLotteryEntry()!
    return () => null
  } }
  const app = renderer.createApp({ setup() {
    count = provideLotteryEntry(() => session.value, lookup, () => enabled.value)
    return () => h(Child)
  } })
  app.mount({})
  t.after(() => {
    app.unmount()
    if (previous) Object.defineProperty(globalThis, 'document', previous)
    else Reflect.deleteProperty(globalThis, 'document')
  })
  return { session, count, context, doc, enabled }
}

test('the activity card shares the header entry and hidden pages discard pending lookups', async t => {
  let calls = 0
  let resolve!: (value: LotteryEntry) => void
  const { count, context, doc, enabled } = setup(t, 'member', () => {
    calls++
    return new Promise(done => { resolve = done })
  })
  assert.equal(context.chances, count)
  assert.equal(context.resolved.value, false)
  assert.equal(calls, 1)
  enabled.value = false
  resolve(active)
  await Promise.resolve()
  doc.dispatchEvent(new Event('visibilitychange'))
  assert.equal(calls, 1)
  assert.equal(context.chances.value, null)
  assert.equal(context.resolved.value, true)
  enabled.value = true
  assert.equal(context.resolved.value, false)
  resolve(active)
  await Promise.resolve()
  assert.equal(context.chances.value, 4)
  assert.equal(context.resolved.value, true)
  assert.equal(calls, 2)
})

test('guest entry requires an active visible campaign and never shows personal balances', async t => {
  let result: LotteryEntry | null = active
  const { count, context, doc } = setup(t, '', async () => result)
  await Promise.resolve()
  assert.equal(count.value, 0)
  assert.equal(context.orderChances.value, 0)
  result = { ...active, show_entry: false }
  doc.dispatchEvent(new Event('visibilitychange'))
  await Promise.resolve()
  assert.equal(count.value, null)
  result = { ...active, ends_at: new Date(Date.now() - 1000).toISOString() }
  await context.refresh()
  assert.equal(count.value, null)
  result = null
  await context.refresh()
  assert.equal(count.value, null)
})

test('order rewards use only that order and stale member responses cannot restore a badge after logout', async t => {
  let resolveOld!: (value: LotteryEntry) => void
  let remaining = 4
  const { count, context, session } = setup(t, 'member', (token, order) => {
    if (!token) return Promise.resolve(null)
    if (order === 'delayed') return new Promise(resolve => { resolveOld = resolve })
    return Promise.resolve({ ...active, remaining_chances: remaining, order_chances: order === 'mine' ? 2 : 0 })
  })
  await Promise.resolve()
  assert.equal(count.value, 4)
  context.orderNo.value = 'mine'
  await Promise.resolve()
  assert.equal(context.orderChances.value, 2)
  context.orderNo.value = 'other'
  assert.equal(context.orderChances.value, 0)
  await Promise.resolve()
  assert.equal(count.value, 4)
  assert.equal(context.orderChances.value, 0)
  remaining = 0
  await context.refresh()
  assert.equal(count.value, 0)
  context.orderNo.value = 'delayed'
  session.value = ''
  resolveOld(active)
  await Promise.resolve()
  assert.equal(count.value, null)
  assert.equal(context.orderChances.value, 0)
  assert.equal(context.endsAt.value, null)
})

test('order lottery reward slot stays above group buy and reviews stays at the bottom', () => {
  const source = readFileSync(new URL('../src/views/OrderDetail.vue', import.meta.url), 'utf8')
  const paidReward = source.indexOf('<slot v-if="paymentSucceeded" name="order-reward"')
  const paidGroup = source.indexOf('<GroupOrderCard v-if="paymentSucceeded"')
  const normalReward = source.indexOf('<slot v-if="!paymentSucceeded" name="order-reward"')
  const normalGroup = source.indexOf('<GroupOrderCard v-if="!paymentSucceeded"')
  const reviews = source.indexOf('<OrderReviews')
  assert.ok(paidReward > 0 && paidGroup > paidReward)
  assert.ok(normalReward > 0 && normalGroup > normalReward)
  assert.ok(reviews > normalGroup)
  assert.equal(source.indexOf('name="order-reward"', reviews), -1)
})
