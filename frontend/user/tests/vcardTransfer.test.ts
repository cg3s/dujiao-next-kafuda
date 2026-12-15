import test from 'node:test'
import assert from 'node:assert/strict'
import { transferQuote, type CardState, type VirtualCard } from '../src/utils/vcard.ts'

test('simulation costs use cents and the same FX rounding as the server',()=>{
  const s={rate:72300,topup_bps:300,transfer_bps:200} as CardState
  const c={basis:72300,balance:4000} as VirtualCard
  assert.equal(transferQuote('recharge',2000,s,c),14900)
  assert.equal(transferQuote('refund',2000,s,c),14072)
  assert.equal(transferQuote('refund',3901,s,c),null)
  assert.equal(transferQuote('close',4000,s,c),28145)
  assert.equal(transferQuote('close',3900,s,c),null)
  assert.equal(transferQuote('refund',2000,s,{...c,basis:70000}),13720)
  assert.equal(transferQuote('recharge',499,s,c),null)
})
