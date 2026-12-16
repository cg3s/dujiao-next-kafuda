import assert from 'node:assert/strict'
import test from 'node:test'
import { spotlightMenuName, spotlightMenuPrice } from '../src/templates/spotlight/utils/spotlightMenu.ts'

test('menu keeps nicknames and masks numeric logins and email fallbacks', () => {
  assert.equal(spotlightMenuName(null), '')
  assert.equal(spotlightMenuName({ display_name: ' Kai ', nickname: 'demo' }), 'Kai')
  assert.equal(spotlightMenuName({ display_name: ' ', nickname: '123456789' }), '12••••789')
  assert.equal(spotlightMenuName({ display_name: '+86 138 0000 0000' }), '86••••000')
  assert.equal(spotlightMenuName({ email: 'demo@example.invalid' }), 'd•••@example.invalid')
})

test('menu shows the lowest active price and distinguishes fixed and starting prices', () => {
  const skus = [
    { is_active: true, price_amount: '128' },
    { is_active: false, price_amount: '1' },
    { is_active: true, price_amount: '87.00' },
  ]
  assert.deepEqual(spotlightMenuPrice({ skus }, 'CNY'), { amount: '¥87', starting: true })
  assert.deepEqual(spotlightMenuPrice({ skus: skus.slice(0, 2) }, 'USD'), { amount: '$128', starting: false })
  assert.deepEqual(spotlightMenuPrice({ price_amount: '0.00' }, 'CNY'), { amount: '¥0', starting: false })
})

test('menu labels variable SMS pricing but skips unpriced direct links and invalid prices', () => {
  const item = { route_path: '/sms?service=demo' }
  assert.deepEqual(spotlightMenuPrice({ ...item, price_amount: '4.50' }, 'CNY'), { amount: '¥4.50', starting: true })
  for (const price_amount of ['0', 'invalid', '-1', undefined]) {
    assert.deepEqual(spotlightMenuPrice({ ...item, price_amount }, 'CNY'), { amount: '', starting: false })
  }
})
