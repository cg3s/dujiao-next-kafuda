import test from 'node:test'
import assert from 'node:assert/strict'
import { canIssue, issueTotal, type CardState } from '../src/utils/vcard.ts'

test('card quote rounds only after conversion and includes issuance once', () => {
  assert.equal(issueTotal(2000, 72300, 1000), 15500)
  assert.equal(issueTotal(2000, 72500, 1000), 15500)
  assert.equal(issueTotal(2001, 72500, 1000), 15600)
  assert.equal(issueTotal(0, 72500, 1000), null)
  assert.equal(issueTotal(50.5, 72500, 1000), null)
})

test('card issuance never available with paused sales or occupied slots', () => {
  const state = {enabled:true,visible:true,paused:false,deposit:10000,account:{status:'approved',deposit:10000,quota:1},cards:[],products:[{code:'USD'}]} as unknown as CardState
  assert.equal(canIssue(state),true)
  assert.equal(canIssue({...state,enabled:false}),false)
  assert.equal(canIssue({...state,paused:true}),false)
  for(const status of ['frozen','opening','risk_frozen','closing']){
    assert.equal(canIssue({...state,cards:[{id:1,status,blocked:false,balance:0,last4:''}]}),false)
  }
})
