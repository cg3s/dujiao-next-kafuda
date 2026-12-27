import assert from 'node:assert/strict'
import test from 'node:test'
import { isExtraMenuLink, spotlightMenuEmail, spotlightMenuEntries, spotlightMenuName } from '../src/templates/spotlight/utils/spotlightMenu.ts'

test('menu shows the logged-in user nickname or email without masking', () => {
  assert.equal(spotlightMenuName(null), '')
  assert.equal(spotlightMenuName({ display_name: ' Kai ', nickname: 'demo' }), 'Kai')
  assert.equal(spotlightMenuName({ display_name: ' ', nickname: '123456789' }), '123456789')
  assert.equal(spotlightMenuName({ display_name: '+86 138 0000 0000' }), '+86 138 0000 0000')
  assert.equal(spotlightMenuName({ email: 'demo@example.invalid' }), 'demo@example.invalid')
  assert.equal(spotlightMenuEmail({ display_name: 'Kai', email: 'demo@example.invalid' }), 'demo@example.invalid')
  assert.equal(spotlightMenuEmail({ email: 'demo@example.invalid' }), '')
})

const defaults = {
  desktop: true, blogEnabled: true, hasOffers: true, cartCount: 2, hasCartableProducts: true, showAll: true, hasProductNav: true,
}

test('blog follows its own switch and has one entry regardless of promotions', () => {
  for (const desktop of [true, false]) {
    for (const blogEnabled of [true, false]) {
      for (const hasOffers of [true, false]) {
        const entries = spotlightMenuEntries({ ...defaults, desktop, blogEnabled, hasOffers })
        assert.equal(entries.headerBlog, desktop && blogEnabled)
        assert.equal(entries.menuBlog, !desktop && blogEnabled)
      }
    }
  }
})

test('blog index links are handled by the built-in entry, preserving specific destinations', () => {
  for (const path of ['/blog', '/blog/']) assert.equal(isExtraMenuLink(path), false)
  for (const path of ['/blog?tags=claude', '/blog/guide', '/blog#latest', '/notice']) {
    assert.equal(isExtraMenuLink(path), true)
  }
})

test('cart and offers have a single home on each viewport', () => {
  for (const desktop of [true, false]) {
    for (const hasOffers of [true, false]) {
      for (const cartCount of [0, 2]) {
        for (const hasCartableProducts of [true, false]) {
          const entries = spotlightMenuEntries({ ...defaults, desktop, hasOffers, cartCount, hasCartableProducts })
          assert.equal(entries.headerCart, desktop && cartCount > 0)
          assert.equal(entries.menuCart, !desktop && (cartCount > 0 || hasCartableProducts))
          assert.equal(entries.headerOffers, desktop && hasOffers)
          assert.equal(entries.menuOffers, !desktop && hasOffers)
        }
      }
    }
  }
})

test('mobile menu adds the catalog only when the page lacks it and the entry is enabled', () => {
  const mobile = { ...defaults, desktop: false }
  assert.equal(spotlightMenuEntries(mobile).menuProducts, false)
  assert.equal(spotlightMenuEntries({ ...mobile, hasProductNav: false }).menuProducts, true)
  assert.equal(spotlightMenuEntries({ ...mobile, hasProductNav: false, showAll: false }).menuProducts, false)
  assert.equal(spotlightMenuEntries({ ...defaults, hasProductNav: false }).menuProducts, false)
})

test('the lottery has a single entry independent of promotions, with a badge only for usable chances', () => {
  for (const desktop of [false, true]) {
    for (const hasOffers of [false, true]) {
      for (const lotteryChances of [null, 0, 3, 100]) {
        const entries = spotlightMenuEntries({ ...defaults, desktop, hasOffers, lotteryChances })
        assert.equal(entries.headerLottery, desktop && lotteryChances !== null)
        assert.equal(entries.menuLottery, !desktop && lotteryChances !== null)
        assert.equal(entries.menuDraws, desktop ? 0 : lotteryChances ?? 0)
        assert.equal(entries.lotteryBadge, lotteryChances === 100 ? '99+' : lotteryChances ? '3' : '')
      }
    }
  }
  assert.equal(isExtraMenuLink('/lottery/'), false)
})

test('home activity cards replace only the desktop lottery link, even with zero chances', () => {
  for (const lotteryChances of [null, 0, 3]) {
    const desktop = { ...defaults, lotteryChances }
    const home = spotlightMenuEntries({ ...desktop, hasHomeActivities: true })
    assert.equal(home.headerLottery, false)
    assert.equal(home.menuLottery, false)
    assert.equal(home.headerOffers, true)

    const otherPage = spotlightMenuEntries({ ...desktop, hasHomeActivities: false })
    assert.equal(otherPage.headerLottery, lotteryChances !== null)
    assert.deepEqual(otherPage, spotlightMenuEntries(desktop))

    const mobile = { ...desktop, desktop: false }
    const menu = spotlightMenuEntries({ ...mobile, hasHomeActivities: true })
    assert.equal(menu.menuLottery, lotteryChances !== null)
    assert.equal(menu.menuDraws, lotteryChances ?? 0)
    assert.deepEqual(menu, spotlightMenuEntries(mobile))
  }
})

test('main menu activities suppress duplicate lottery entries but retain mobile draw hints', () => {
  for (const desktop of [true, false]) {
    const entries = spotlightMenuEntries({ ...defaults, desktop, activityMenu: true, lotteryChances: 3 })
    assert.equal(entries.headerLottery, false)
    assert.equal(entries.menuLottery, false)
    assert.equal(entries.menuDraws, desktop ? 0 : 3)
  }
})

test('the mobile ticket uses the full chance count and only prompts for usable draws', () => {
  const mobile = { ...defaults, desktop: false, hasOffers: false }
  assert.equal(spotlightMenuEntries(mobile).menuLottery, false)
  for (const lotteryChances of [undefined, null, 0, -1, NaN, 0.5]) {
    assert.equal(spotlightMenuEntries({ ...mobile, lotteryChances }).menuDraws, 0)
  }
  assert.equal(spotlightMenuEntries({ ...mobile, lotteryChances: 120 }).menuDraws, 120)
})

test('account routes cannot reappear as separate menu rows', () => {
  for (const target of ['/auth/login', '/auth/register/', '/me', '/me/']) {
    assert.equal(isExtraMenuLink(target), false)
  }
  assert.equal(isExtraMenuLink('/me/profile'), true)
})

test('custom links do not duplicate built-in actions or discard specific campaign targets', () => {
  assert.equal(isExtraMenuLink('/tools/numbers/', '/tools/numbers'), false)
  assert.equal(isExtraMenuLink('/sms', '/tools/numbers'), false)
  assert.equal(isExtraMenuLink('/tools/numbers?ref=demo', '/tools/numbers'), true)
  assert.equal(isExtraMenuLink('/tools/numbers', '/other'), true)
  for (const target of ['/products', '/cart/', '/sms', '/invoice', '/promotions', '/me/orders', '/guest/orders/']) {
    assert.equal(isExtraMenuLink(target), false)
  }
  for (const target of ['/about', '/products/demo', '/promotions?campaign=example', 'https://example.invalid/cart']) {
    assert.equal(isExtraMenuLink(target), true)
  }
})
