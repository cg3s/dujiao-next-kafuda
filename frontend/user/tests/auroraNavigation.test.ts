import assert from 'node:assert/strict'
import test from 'node:test'
import { homeActivitySlot } from '../src/utils/homeActivities.ts'
import { spotlightMenuEntries } from '../src/templates/spotlight/utils/spotlightMenu.ts'

test('activity placement is independent across Aurora, Spotlight and fallback templates', () => {
  const config = {
    aurora_config: { activities_position: 'menu' },
    spotlight_config: { activities_position: 'hidden' },
  }
  for (const route of ['home', 'product-detail', 'checkout', 'lottery']) {
    assert.equal(homeActivitySlot('aurora', config, route), 'menu')
    assert.equal(homeActivitySlot('spotlight', config, route), null)
    assert.equal(homeActivitySlot('classic', config, route), route === 'home' ? 'home' : null)
    assert.equal(homeActivitySlot('aurora', {}, route), route === 'home' ? 'home' : null)
  }
  config.spotlight_config.activities_position = 'menu'
  for (const activities_position of ['top', 'bottom', 'hidden']) {
    config.aurora_config.activities_position = activities_position
    assert.equal(homeActivitySlot('aurora', config, 'home'), activities_position === 'hidden' ? null : 'home')
    assert.equal(homeActivitySlot('aurora', config, 'product-detail'), null)
    assert.equal(homeActivitySlot('spotlight', config, 'checkout'), 'menu')
  }
})

test('Aurora activity placement keeps one desktop lottery entry and mobile chances', () => {
  for (const activities_position of ['top', 'bottom', 'menu', 'hidden']) {
    const slot = homeActivitySlot('aurora', { aurora_config: { activities_position } }, 'home')
    for (const desktop of [true, false]) {
      const entries = spotlightMenuEntries({
        desktop, blogEnabled: true, hasOffers: true, hasCartableProducts: true,
        hasProductNav: true, showAll: true, cartCount: 2, lotteryChances: 120,
        activityMenu: slot === 'menu', hasHomeActivities: slot === 'home',
      })
      assert.equal(entries.headerLottery, desktop && activities_position === 'hidden')
      assert.equal(entries.menuLottery, !desktop && activities_position !== 'menu')
      assert.equal(entries.menuDraws, desktop ? 0 : 120)
      assert.equal(entries.lotteryBadge, '99+')
      assert.equal(entries.menuOffers, !desktop)
      assert.equal(entries.headerOffers, desktop)
    }
  }
})
