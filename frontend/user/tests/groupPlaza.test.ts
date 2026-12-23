import assert from 'node:assert/strict'
import test from 'node:test'
import { campaignTeams, maxReward, parsePlazaId, publicSeat, resolveActiveGroupDeal, resolvePublicGroupJoinBanner, rewardsAt, rewardTiers, teamSize, type Group, type Offer } from '../src/utils/groupBuy.ts'
import { campaignRoute, soloProductRoute } from '../src/utils/groupBuyLink.ts'

const offer = {
  campaign_id: 5, allow_public: true, leader_reward: '23', member_reward: '17',
  tiers: [
    { size: 2, leader_reward: '20', member_reward: '10.50' },
    { size: 5, leader_reward: '22.10', member_reward: '8' },
  ],
} as Offer

test('an absent campaign opens the plaza, invalid or repeated IDs must not select any offer', () => {
  assert.equal(parsePlazaId(undefined), undefined)
  assert.equal(parsePlazaId('5'), 5)
  for (const input of [null, '', '0', '0x10', '-3', '1e2', '2.2', '4294967296', ['5', '6']]) {
    assert.equal(parsePlazaId(input), null)
  }
})

test('a product link opens its campaign with the selected SKU and no invitation parameters', () => {
  assert.deepEqual(campaignRoute(5, 23), { path: '/group-buy', query: { campaign: 5, sku: 23 } })
})

test('buying separately takes the chosen SKU back to the product without a team or invitation', () => {
  assert.deepEqual(soloProductRoute('music', 23), {
    name: 'product-detail', params: { slug: 'music' }, query: { sku: 23 },
  })
})

test('each role has its own maximum and an intermediate size uses the last reached tier', () => {
  assert.equal(maxReward(offer, 'leader'), '22.10')
  assert.equal(maxReward(offer, 'member'), '10.50')
  assert.equal(rewardsAt(offer, 1), undefined)
  assert.equal(rewardsAt(offer, 2)?.leader_reward, '20')
  assert.equal(rewardsAt(offer, 4)?.leader_reward, '20')
  assert.equal(rewardsAt(offer, 5)?.member_reward, '8')
  const pair = { ...offer, tiers: [] }
  assert.equal(teamSize(pair), 2)
  assert.equal(teamSize(offer), 5)
  assert.deepEqual(rewardTiers(pair), [{ size: 2, leader_reward: '23', member_reward: '17' }])
  assert.equal(maxReward(pair, 'member'), '17')
})

test('only voluntarily listed, joinable seats for the chosen campaign appear in the plaza', () => {
  const now = Date.now()
  const group: Group = {
    id: 'open', public: true, status: 'open', count: 1, size: 5, offer,
    expires_at: new Date(now + 121000).toISOString(),
  }
  assert.equal(publicSeat(group, now), true)
  assert.equal(publicSeat(group, now, 5), true)
  assert.equal(publicSeat(group, now, 6), false)
  assert.equal(publicSeat(group, now + 1000), false)
  assert.equal(publicSeat({ ...group, id: '' }, now), false)
  assert.equal(publicSeat({ ...group, public: false }, now), false)
  assert.equal(publicSeat({ ...group, count: 5 }, now), false)
  assert.equal(publicSeat({ ...group, offer: { ...offer, allow_public: false } }, now), false)
})

test('open teams outlive their original offer without inheriting a later revision’s product or rewards', () => {
  const now = Date.now()
  const old = { ...offer, rule_version: 1, product_id: 9, sku_ids: [1], ends_at: new Date(now - 1000).toISOString() }
  const current = { ...old, rule_version: 2, sku_ids: [1, 2], ends_at: new Date(now + 3600000).toISOString() }
  const team: Group = {
    id: 'old', public: true, previous_rules: true, status: 'open', count: 1, size: 5, offer: old,
    expires_at: new Date(now + 1800000).toISOString(),
  }
  const newer = { ...team, id: 'current', previous_rules: false, offer: current }
  assert.ok(publicSeat(team, now, current.campaign_id))
  assert.deepEqual(campaignTeams(current, [newer]), { offer: current, mixed: false })
  assert.deepEqual(campaignTeams(current, [team]), { offer: current, mixed: true })
  assert.deepEqual(campaignTeams(current, [newer, team]), { offer: current, mixed: true })
  assert.deepEqual(campaignTeams(undefined, [team, newer]), { offer: undefined, mixed: true })
  assert.deepEqual(campaignTeams(undefined, [team]), { offer: old, mixed: false })
  assert.equal(campaignTeams({ ...current, product_id: 10 }, [newer]).mixed, true)
})

test('active SKU deal summary counts matching campaigns and reports the highest savings', () => {
  const smaller = { ...offer, campaign_id: 10, leader_reward: '10', member_reward: '5.00', tiers: [] }
  const bigger = { ...offer, campaign_id: 11, leader_reward: '15', member_reward: '18.50', tiers: [] }
  assert.deepEqual(resolveActiveGroupDeal([smaller]), { count: 1, campaignId: 10, maxSaving: '10' })
  assert.deepEqual(resolveActiveGroupDeal([smaller, bigger]), { count: 2, campaignId: 11, maxSaving: '18.50' })
  assert.deepEqual(resolveActiveGroupDeal([offer]), { count: 1, campaignId: 5, maxSaving: '22.10' })
  assert.deepEqual(resolveActiveGroupDeal([], offer), { count: 1, campaignId: 5, maxSaving: '10.50' })
  assert.equal(resolveActiveGroupDeal([]), null)
})

test('product-page public join banner only appears for open public teams and reports member savings', () => {
  const now = Date.now()
  const baseGroup: Group = {
    id: 'g1', public: true, status: 'open', count: 1, size: 5,
    expires_at: new Date(now + 3600_000).toISOString(),
    offer: { ...offer, campaign_id: 10, leader_reward: '70', member_reward: '20', tiers: [{ size: 2, leader_reward: '20', member_reward: '10' }, { size: 5, leader_reward: '70', member_reward: '20' }] },
  }
  const secondGroup: Group = {
    ...baseGroup, id: 'g2',
    offer: { ...offer, campaign_id: 11, leader_reward: '90', member_reward: '15', tiers: [] },
  }
  assert.equal(resolvePublicGroupJoinBanner([]), null)
  assert.equal(resolvePublicGroupJoinBanner([], 3), null)
  assert.deepEqual(resolvePublicGroupJoinBanner([baseGroup], 1), { count: 1, campaignId: 10, maxSaving: '20' })
  assert.deepEqual(resolvePublicGroupJoinBanner([secondGroup, baseGroup], 5), { count: 5, campaignId: 10, maxSaving: '20' })
})
