import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { createServer } from 'vite'
import {
  AI_WEIGHT_MIN_CHARS,
  maxTags,
  resolveReviewPointsIncentive,
  reviewDraft,
  reviewGroups,
  reviewQualifiesForAiWeight,
  reviewQualifiesForPoints,
  reviewRemainingAiChars,
  reviewTags,
  reviewTextError,
  selectRating,
  tagsForRating,
  toggleTag,
} from '../src/utils/reviews.ts'

const item = { product_id: 41, title: { 'zh-CN': '测试商品' }, sku_label: 'Plus', can_review: true }

test('review drafts start unselected and edits preserve the server version without copying private fields', () => {
  assert.deepEqual(reviewDraft(item), { product_id: 41, rating: 0, tags: [], content: '', version: 0 })
  const tags = ['slow', 'support']
  const draft = reviewDraft({ ...item, review: {
    id: 10, alias: 'MY22', rating: 2, sku_label: 'Plus', content: 'Please improve', status: 'returned',
    tags, version: 3, reason: 'Private moderation message', created_at: '2026-01-01T00:00:00Z',
  } })
  assert.deepEqual(draft, { product_id: 41, rating: 2, tags, content: 'Please improve', version: 3 })
  selectRating(draft, 3, 3)
  assert.deepEqual(draft.tags, tags)
  selectRating(draft, 4, 3)
  assert.deepEqual(draft.tags, [])
  assert.deepEqual(tags, ['slow', 'support'])
  assert.equal(tagsForRating(4, 4), reviewTags.issues)
  assert.equal(tagsForRating(2, 1), reviewTags.positive)
  for (const tag of reviewTags.positive) toggleTag(draft.tags, tag)
  assert.equal(draft.tags.length, maxTags)
  toggleTag(draft.tags, 'clear')
  assert.deepEqual(draft.tags, ['fast', 'helpful'])
})

test('comments may be empty, respect configurable Unicode length and block common secret pastes', () => {
  assert.equal(reviewTextError('', 1), '')
  assert.equal(reviewTextError('好👍', 2), '')
  assert.equal(reviewTextError('好👍', 1), 'length')
  for (const text of ['DJ12345678901234', 'guest@example.org', 'https://example.org', '139 1234 5678',
    '{"accessToken":"example"}', '验证码 123456', '<script>']) {
    assert.equal(reviewTextError(text, 200), 'sensitive')
  }
})

test('review points incentive and AI weighting helpers enforce publication and character thresholds', () => {
  assert.equal(resolveReviewPointsIncentive(undefined, 'zh-CN'), null)
  assert.equal(resolveReviewPointsIncentive({
    enabled: true,
    registration_enabled: false,
    registration_points: 0,
    earning_rules: { review: { enabled: false, unit: 1, points: 50 } },
    campaigns: [],
  }, 'zh-CN'), null)

  const incentive = resolveReviewPointsIncentive({
    enabled: true,
    registration_enabled: false,
    registration_points: 0,
    balance: 80,
    earning_rules: { review: { enabled: true, unit: 1, points: 50 } },
    campaigns: [
      { id: 1, name: { 'zh-CN': '已售罄卡' }, starts_at: '', ends_at: '', enabled: true, status: 'active', cost: 50, per_user_limit: 1, claimed: 0, remaining_stock: 0, total_stock: 10, version: 1 },
      { id: 2, name: { 'zh-CN': '¥10 余额卡' }, starts_at: '', ends_at: '', enabled: true, status: 'active', cost: 200, per_user_limit: 1, claimed: 0, remaining_stock: 5, total_stock: 10, version: 1 },
      { id: 3, name: { 'zh-CN': '¥5 余额卡' }, starts_at: '', ends_at: '', enabled: true, status: 'active', cost: 100, per_user_limit: 1, claimed: 0, remaining_stock: 3, total_stock: 10, version: 1 },
    ],
  }, 'zh-CN')
  assert.deepEqual(incentive, { points: 50, balance: 80, targetGift: { name: '¥5 余额卡', cost: 100 } })

  assert.equal(reviewQualifiesForPoints({ rating: 5, tags: [], content: '   ' }), false)
  assert.equal(reviewQualifiesForPoints({ rating: 5, tags: ['fast'], content: '' }), true)
  assert.equal(reviewQualifiesForPoints({ rating: 5, tags: [], content: '秒到账' }), true)
  assert.equal(reviewQualifiesForPoints({ rating: 0, tags: ['fast'], content: '秒到账' }), false)

  const shortText = '到账很快体验很棒'
  assert.equal(reviewQualifiesForAiWeight({ rating: 5, content: shortText }), false)
  assert.equal(reviewRemainingAiChars(shortText), AI_WEIGHT_MIN_CHARS - 8)
  const detailedText = '自动直充速度非常快，官方账单报销也很方便！'
  assert.equal(reviewQualifiesForAiWeight({ rating: 5, content: detailedText }), true)
  assert.equal(reviewRemainingAiChars(detailedText), 0)
  assert.equal(reviewQualifiesForAiWeight({ rating: 0, content: detailedText }), false)
})

test('review translations cover ratings, statuses, tags, product groups and the lottery source', () => {
  const messages = ['zh-CN', 'zh-TW', 'en-US'].map(lang =>
    JSON.parse(readFileSync(new URL('../src/i18n/locales/' + lang + '.json', import.meta.url), 'utf8')))
  for (const message of messages) {
    assert.deepEqual(Object.keys(message.reviews), Object.keys(messages[0].reviews))
    assert.ok(message.lottery.grantSourceReview)
    for (const key of reviewGroups) assert.ok(message.reviews.groups[key])
    for (const tag of Object.values(reviewTags).flat()) assert.ok(message.reviews.tags[tag])
    for (let i = 0; i <= 5; i++) assert.ok(message.reviews.rating[i])
    for (const state of ['pending', 'returned', 'published', 'rating']) assert.ok(message.reviews.status[state])
  }
})

test('review API isolates public, guest and member access and never sends credentials in review bodies or URLs', async t => {
  const saved = ['window', 'localStorage', 'fetch'].map(key => [key, Object.getOwnPropertyDescriptor(globalThis, key)] as const)
  t.after(() => {
    for (const [key, property] of saved) {
      if (property) Object.defineProperty(globalThis, key, property)
      else Reflect.deleteProperty(globalThis, key)
    }
  })
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { setTimeout, clearTimeout, performance } })
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: { getItem: (k: string) => k === 'user_token' ? 'member' : null } })
  const server = await createServer({
    configFile: false, envFile: false, appType: 'custom',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { middlewareMode: true, hmr: false, watch: null, ws: false },
  })
  t.after(() => server.close())
  const { getProductReviews, orderReviews } = await server.ssrLoadModule('/src/api/review.ts') as typeof import('../src/api/review.ts')
  const { lotteryGrantSourceKey } = await server.ssrLoadModule('/src/api/lottery.ts') as typeof import('../src/api/lottery.ts')
  assert.equal(lotteryGrantSourceKey('review'), 'lottery.grantSourceReview')
  assert.equal(lotteryGrantSourceKey('order'), 'lottery.grantSourceOrder')
  assert.equal(lotteryGrantSourceKey('admin'), 'lottery.grantSourceAdmin')
  const calls: unknown[] = []
  globalThis.fetch = async (url, opts) => {
    const headers = new Headers(opts?.headers)
    calls.push([opts?.method, String(url), headers.get('Authorization'), opts?.body && JSON.parse(String(opts.body))])
    if (String(url).includes('/orders/')) {
      assert.equal(opts?.cache, 'no-store')
      assert.equal(opts?.redirect, 'error')
    }
    return Response.json({ status_code: 0, data: { enabled: false } })
  }
  const guest = { email: 'guest@example.test', order_password: 'private-order-pass' }
  const guestHeader = 'Guest ' + Buffer.from([guest.email, guest.order_password].join(String.fromCharCode(10))).toString('base64url')
  const orderNo = 'DJ/123'
  const draft = { ...reviewDraft(item), rating: 1 }
  assert.equal((await getProductReviews(41)).enabled, false)
  await getProductReviews(41, 2, 'pro', true)
  await orderReviews({ orderNo })
  await orderReviews({ orderNo }, draft)
  await orderReviews({ orderNo, guest })
  await orderReviews({ orderNo, guest }, draft)
  assert.deepEqual(calls, [
    ['GET', '/api/v1/public/products/41/reviews?page=1&page_size=5', null, undefined],
    ['GET', '/api/v1/public/products/41/reviews?page=2&page_size=5&group=pro&low=true', null, undefined],
    ['GET', '/api/v1/orders/DJ%2F123/reviews', 'Bearer member', undefined],
    ['POST', '/api/v1/orders/DJ%2F123/reviews', 'Bearer member', draft],
    ['POST', '/api/v1/guest/orders/DJ%2F123/reviews/query', guestHeader, {}],
    ['POST', '/api/v1/guest/orders/DJ%2F123/reviews', guestHeader, draft],
  ])
})
