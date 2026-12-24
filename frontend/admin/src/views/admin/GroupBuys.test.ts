import { createApp, nextTick, type App } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createGroupBuyWriter, languages, type Campaign } from '@/api/groupBuys'
import i18n from '@/i18n'
import GroupBuys from './GroupBuys.vue'
import { campaignPayload, cents, commitments, editCampaign, newDraft, pilotMembers, validateCampaign } from './groupBuys/campaign'
import { csvRow, difference, exportGroups } from './groupBuys/reconciliation'

const { api, hasPermission } = vi.hoisted(() => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn() },
  hasPermission: vi.fn((_key: string) => true),
}))
vi.mock('@/api/client', () => ({ api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn() }))
vi.mock('@/utils/confirm', () => ({ confirmAction: vi.fn(async () => true) }))

function campaign(): Campaign {
  const row = newDraft()
  for (const lang of languages) {
    row.names[lang] = 'Example ' + lang
    row.terms[lang] = 'Terms'
  }
  return { ...row, id: 9, version: 4, name: row.names['zh-CN'], product_id: 2, sku_ids: [7],
    starts_at: '2032-01-01T17:00:00Z', ends_at: '2032-02-01T17:00:00Z' }
}
let app: App | undefined
const host = document.createElement('div')
async function flush() {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}
async function mount() {
  document.body.append(host)
  app = createApp(GroupBuys).use(i18n)
  app.component('RouterLink', { template: '<a><slot /></a>' })
  app.mount(host)
  await flush()
}
const byText = (value: string) => [...document.querySelectorAll('button')].find(el => el.textContent?.trim() === value)
const ok = (data: unknown) => ({ data: { data } })
const setMoney = (name: string, value: string) => {
  const input = host.querySelector<HTMLInputElement>(`input[name="${name}"]`)!
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
}
async function confirmChange(reason: string) {
  const area = document.querySelector<HTMLTextAreaElement>('[role=dialog] textarea')!
  area.value = reason
  area.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  byText('确认')!.click()
  await flush()
}
beforeEach(() => {
  hasPermission.mockReturnValue(true)
  api.get.mockResolvedValue(ok({ items: [], total: 0 }))
})
afterEach(() => {
  app?.unmount()
  app = undefined
  host.remove()
  vi.resetAllMocks()
})

it('keeps times in the campaign zone and reserves the largest whole-tier exposure in cents', () => {
  const row = editCampaign(campaign())
  expect(row.starts_at).toBe('2032-01-02T01:00:00')
  expect(Date.parse(campaignPayload(row).starts_at)).toBe(Date.parse(campaign().starts_at))
  row.starts_at = '2032-01-02T01:00'
  expect(campaignPayload(row).starts_at).toBe('2032-01-02T01:00:00+08:00')
  expect(validateCampaign(row)).toBe('')
  row.tiers = [
    { size: 3, leader_reward: '10.00', member_reward: '20.01' },
    { size: 5, leader_reward: '2.00', member_reward: '3.00' },
  ]
  expect(commitments(row).reserve).toBe(7003)
  expect(campaignPayload(row).tiers.map(tier => tier.size)).toEqual([2, 3, 5])
  expect(campaignPayload(row)).not.toHaveProperty('spent')
  expect(campaignPayload(row)).not.toHaveProperty('fee_reserve')
  row.budget = '70.02'
  expect(validateCampaign(row)).toBe('invalidBudget')
  row.member_reward = '0'
  expect(validateCampaign(row)).toBe('invalidMoney')
  expect(cents('1.005')).toBeNaN()
  expect(cents('1e2')).toBeNaN()
  expect(cents('0.29')).toBe(29)
})

it('reuses the request key only for a retry of the same unconfirmed change', async () => {
  const write = createGroupBuyWriter()
  const action = { title: '', description: '', path: 'retries', body: { group_id: 'G' } }
  api.post.mockRejectedValueOnce(new Error('offline')).mockResolvedValue(ok({}))
  await expect(write(action, 'check')).rejects.toThrow('offline')
  await write(action, 'check')
  await write(action, 'new request')
  const keys = api.post.mock.calls.map(call => call[2].headers['Idempotency-Key'])
  expect(keys[0]).toBeTruthy()
  expect(keys[1]).toBe(keys[0])
  expect(keys[2]).not.toBe(keys[1])
})

it('preserves a four-person cap and reserves the highest payout even if five pays less', () => {
  const row = editCampaign(campaign())
  row.tiers = [{ size: 4, leader_reward: '55.00', member_reward: '17.50' }]
  const four = campaignPayload(row)
  expect(four.tiers.map(tier => tier.size)).toEqual([2, 4])
  expect(commitments(row).reserve).toBe(10750)
  expect(editCampaign({ ...campaign(), ...four }).tiers).toEqual(row.tiers)
  row.tiers.push({ size: 5, leader_reward: '20.00', member_reward: '10.00' })
  row.budget = '107.49'
  expect(validateCampaign(row)).toBe('invalidBudget')
  row.budget = '107.50'
  expect(validateCampaign(row)).toBe('')
  row.tiers[0]!.member_reward = '0'
  expect(validateCampaign(row)).toBe('invalidMoney')
})

it('defaults to invited first purchases and keeps both existing-user options when copying a campaign', () => {
  expect(campaignPayload(newDraft())).toMatchObject({ allow_existing_unpaid: false, allow_existing_paid: false })
  for (const allow_existing_unpaid of [false, true]) {
    for (const allow_existing_paid of [false, true]) {
      const flags = { allow_existing_unpaid, allow_existing_paid }
      const copy = editCampaign({ ...campaign(), ...flags }, true)
      expect(campaignPayload(copy)).toMatchObject({ ...flags, version: 0 })
    }
  }
})

it('changes member eligibility independently of leader targeting and confirms the selected users before saving', async () => {
  hasPermission.mockImplementation(key => ['GET:/admin/group-buys/campaigns', 'GET:/admin/group-buys/campaigns/:id',
    'PUT:/admin/group-buys/campaigns/:id'].includes(key))
  const row = { ...campaign(), allow_existing_unpaid: true, pilot_user_ids: [42] }
  const saved = { ...row, allow_existing_unpaid: false, allow_existing_paid: true, version: 5 }
  api.get.mockResolvedValueOnce(ok({ items: [row], total: 1 })).mockResolvedValueOnce(ok(row)).mockResolvedValueOnce(ok(saved))
  api.put.mockResolvedValueOnce(ok(saved))
  await mount()
  byText('编辑活动')!.click()
  await flush()
  const unpaid = host.querySelector<HTMLButtonElement>('[aria-label="已注册但从未付费的用户"]')!
  const paid = host.querySelector<HTMLButtonElement>('[aria-label="已有付费记录的用户"]')!
  expect(unpaid.getAttribute('aria-checked')).toBe('true')
  expect(paid.getAttribute('aria-checked')).toBe('false')
  paid.click()
  await nextTick()
  expect(unpaid.getAttribute('aria-checked')).toBe('true')
  expect(paid.getAttribute('aria-checked')).toBe('true')
  unpaid.click()
  await nextTick()
  byText('保存草稿')!.click()
  await flush()
  const summary = document.querySelector('[role=dialog]')!.textContent
  expect(summary).toContain('通过本团邀请注册并首购的新用户')
  expect(summary).toContain('已有付费记录的用户')
  expect(summary).not.toContain('已注册但从未付费的用户')
  await confirmChange('allow returning buyers')
  expect(api.put.mock.calls[0]?.[1]).toMatchObject({ allow_existing_unpaid: false, allow_existing_paid: true, pilot_user_ids: [42] })
})

it('preserves zero rollout and rejects malformed pilot lists instead of reopening the campaign to everyone', () => {
  const draft = editCampaign(campaign())
  expect(campaignPayload(draft)).toMatchObject({ rollout_percent: 100, pilot_user_ids: [] })
  draft.rollout_percent = 0
  draft.pilot_user_ids = pilotMembers('1，2、3\n1')
  expect(validateCampaign(draft)).toBe('')
  expect(campaignPayload(draft)).toMatchObject({ rollout_percent: 0, pilot_user_ids: [1, 2, 3] })
  for (const raw of ['1.2', '1,invalid', '0', '-4', '1e3', '、,', '9007199254740992']) {
    draft.pilot_user_ids = pilotMembers(raw)
    expect(validateCampaign(draft)).toBe('invalidPilots')
  }
  draft.pilot_user_ids = Array.from({ length: 501 }, (_, i) => i + 1)
  expect(validateCampaign(draft)).toBe('manyPilots')
  draft.pilot_user_ids = []
  for (const rate of [-1, 0.5, 101]) {
    draft.rollout_percent = rate
    expect(validateCampaign(draft)).toBe('invalidRollout')
  }
})

it('opens the authorized campaign funnel on demand and flags nonpositive lift', async () => {
  hasPermission.mockImplementation(key => ['GET:/admin/group-buys/campaigns', 'GET:/admin/group-buys/campaigns/:id/metrics'].includes(key))
  const row = { ...campaign(), pilot_user_ids: [11, 12] }
  api.get.mockResolvedValueOnce(ok({ items: [row], total: 1 })).mockResolvedValueOnce(ok({
    eligible: 2, control: 10, exposed: 2, opened: 1, shared: 1, visitors: 3, registered: 1, paid: 1,
    delivered: 1, confirming: 0, rewarded: 2, refunded: 0, attributed: 1, control_attributed: 5, repeat_7d: 0,
    repeat_30d: 1, spent: '10.00', lift_per_100: '0.00', acquisition_cost: null, contribution: '-10.00',
  }))
  await mount()
  expect(host.textContent).toContain('仅限名单内 2 位会员')
  expect(api.get).toHaveBeenCalledTimes(1)
  byText('活动效果')!.click()
  await flush()
  expect(api.get).toHaveBeenLastCalledWith('/admin/group-buys/campaigns/9/metrics')
  const dialog = document.querySelector('[role=dialog]')!
  expect(dialog.textContent).toContain('未观察到正增量')
  expect(dialog.textContent).toContain('10 名合资格会员 · 5 位首购新客')
  expect(dialog.textContent).toContain('¥-10.00')
  expect(dialog.textContent).not.toContain('¥null')
})

it('keeps unverified remittances blank, protects CSV cells and rejects a changing export', async () => {
  const member = { role: 'leader', order_no: 'A', status: 'paid', reward: '5', upstream_margin: '1.03' }
  expect(difference({ ...member, settled: null })).toBeUndefined()
  expect(difference({ ...member, settled: '1.02' })).toBe('0.01')
  expect(csvRow(['\t=CMD()', 'a,"b"', null, '-0.01'])).toBe(`"' =CMD()","a,""b""","","-0.01"\r\n`)
  api.get.mockResolvedValueOnce(ok({ items: [{ id: 'G1', members: [member] }], total: 2 }))
    .mockResolvedValueOnce(ok({ items: [{ id: 'G1', members: [member] }], total: 2 }))
  expect(await exportGroups({ q: 'A' }, 2, key => key)).toBe(false)
  expect(api.get).toHaveBeenLastCalledWith('/admin/group-buys/export', { params: { q: 'A', page: 2, page_size: 100 } })
})

it('does not expose CSV with reconciliation read access alone', async () => {
  hasPermission.mockImplementation(key => key === 'GET:/admin/group-buys/reconciliation')
  await mount()
  expect(byText('导出对账 CSV')).toBeUndefined()
  expect(api.get).toHaveBeenCalledTimes(1)
  expect(api.get.mock.calls[0]?.[0]).toBe('/admin/group-buys/reconciliation')
})

it('only queries the granted tab and cannot expose a finance action to support', async () => {
  hasPermission.mockImplementation(key => ['GET:/admin/group-buys/groups', 'GET:/admin/group-buys/groups/:id', 'POST:/admin/group-buys/cases'].includes(key))
  const item = { id: 'G1', mode: 'merchant', status: 'confirming', members: [], events: [] }
  api.get.mockResolvedValueOnce(ok({ items: [item], total: 1 })).mockResolvedValueOnce(ok(item))
  await mount()
  expect(api.get).toHaveBeenCalledTimes(1)
  expect(api.get.mock.calls[0]?.[0]).toBe('/admin/group-buys/groups')
  expect(byText('新建草稿')).toBeUndefined()
  byText('查看详情')!.click()
  await flush()
  expect(byText('提交复核')).toBeTruthy()
  expect(byText('按原记录重试')).toBeUndefined()
  expect(byText('确认无资格')).toBeUndefined()
  expect(api.post).not.toHaveBeenCalled()
})

it('previews every group size before saving and updates the shortfall as rewards or the floor change', async () => {
  const product = { id: 2, title: { 'zh-CN': 'Example' }, is_active: true, skus: [{ id: 7, is_active: true, price_amount: '661.00' }] }
  api.get.mockResolvedValueOnce(ok({ items: [], total: 0 })).mockResolvedValueOnce(ok([product])).mockResolvedValueOnce(ok(product))
  const item = { sku_id: 7, price: '661.00', cost: '609.00', eligible: true, outcomes: [
    { size: 2, total_reward: '52.00', profit: '52.00', average_profit: '26.00', shortfall: '0.00' },
    { size: 3, total_reward: '80.00', profit: '76.00', average_profit: '25.33', shortfall: '0.00' },
    { size: 4, total_reward: '100.00', profit: '108.00', average_profit: '27.00', shortfall: '0.00' },
    { size: 5, total_reward: '140.00', profit: '120.00', average_profit: '24.00', shortfall: '0.00' },
  ] }
  const preview = { items: [item], max_groups: 1, reserve_per_group: '140.00' }
  api.post.mockResolvedValueOnce(ok(preview))
  await mount()
  byText('新建草稿')!.click()
  await flush()
  expect(host.querySelector('input[name=fee_reserve]')).toBeNull()
  const select = host.querySelector<HTMLSelectElement>('select[aria-label]')!
  select.value = '2'
  select.dispatchEvent(new Event('change', { bubbles: true }))
  await flush()
  host.querySelector<HTMLInputElement>('input[type=checkbox]')!.click()
  for (const n of [3, 5]) host.querySelector<HTMLButtonElement>(`[aria-label="${n} 人档"]`)!.click()
  await nextTick()
  for (const [name, value] of Object.entries({ leader_reward: '40', member_reward: '12', leader_reward_3: '40',
    member_reward_3: '20', leader_reward_5: '60', member_reward_5: '20', profit_floor: '20', budget: '140' })) setMoney(name, value)
  await vi.waitFor(() => expect(host.querySelectorAll('tbody tr')).toHaveLength(4))
  expect(api.post).toHaveBeenCalledTimes(1)
  expect(api.post.mock.calls[0]?.slice(0, 2)).toEqual(['/admin/group-buys/campaigns/0/preview', {
    version: 0, rules: { product_id: 2, sku_ids: [7], mode: 'merchant', profit_floor: '20', budget: '140',
      leader_reward: '40', member_reward: '12', tiers: [
        { size: 2, leader_reward: '40', member_reward: '12' }, { size: 3, leader_reward: '40', member_reward: '20' },
        { size: 5, leader_reward: '60', member_reward: '20' },
      ] },
  }])
  expect(host.textContent).toContain('剩余预算最多可开 1 团')
  expect(host.textContent).toContain('4 人按 3 人档发奖')
  expect([...host.querySelectorAll<HTMLTableRowElement>('tbody tr')].map(row => [...row.cells].map(cell => cell.textContent?.trim()))).toEqual([
    ['2 人', '¥52.00', '¥52.00', '¥26.00'], ['3 人', '¥80.00', '¥76.00', '¥25.33'],
    ['4 人', '¥100.00', '¥108.00', '¥27.00'], ['5 人', '¥140.00', '¥120.00', '¥24.00'],
  ])
  const outcomes = item.outcomes.map(row => row.size === 5 ? { ...row, shortfall: '5.00' } : row)
  api.post.mockResolvedValueOnce(ok({ ...preview, items: [{ ...item, eligible: false, reason: 'MARGIN_LOW', outcomes }] }))
  setMoney('profit_floor', '25')
  setMoney('budget', '')
  await vi.waitFor(() => expect(host.querySelector('tbody .text-destructive')?.textContent).toContain('整团还差 ¥5.00'))
  expect(api.post.mock.calls[1]?.[1].rules).toMatchObject({ profit_floor: '25', budget: '' })
  expect(byText('保存草稿')!.disabled).toBe(true)
  expect(api.put).not.toHaveBeenCalled()
})

it('inserts an independent four-person tier between three and five and restores fallback hints on removal', async () => {
  hasPermission.mockImplementation(key => key.includes('/group-buys/campaigns'))
  const row = campaign()
  row.tiers = [
    { size: 2, leader_reward: row.leader_reward, member_reward: row.member_reward },
    { size: 3, leader_reward: '40', member_reward: '15' },
    { size: 5, leader_reward: '70', member_reward: '20' },
  ]
  api.get.mockResolvedValueOnce(ok({ items: [row], total: 1 })).mockResolvedValueOnce(ok(row))
  api.post.mockResolvedValue(ok({ items: [], max_groups: 0 }))
  await mount()
  byText('编辑活动')!.click()
  await flush()
  const toggle = async (size: number) => {
    host.querySelector<HTMLButtonElement>(`[aria-label="${size} 人档"]`)!.click()
    await nextTick()
  }
  expect(host.textContent).toContain('4 人按 3 人档发奖')
  await toggle(4)
  expect(host.textContent).not.toContain('4 人按 3 人档发奖')
  expect(host.querySelector<HTMLInputElement>('input[name=leader_reward_4]')!.value).toBe('40')
  expect(host.querySelector<HTMLInputElement>('input[name=member_reward_4]')!.value).toBe('15')
  setMoney('leader_reward_4', '55')
  setMoney('member_reward_4', '17.50')
  await vi.waitFor(() => expect(api.post.mock.lastCall?.[1].rules?.tiers).toEqual([
    row.tiers[0], row.tiers[1], { size: 4, leader_reward: '55', member_reward: '17.50' }, row.tiers[2],
  ]))
  await toggle(3)
  expect(host.textContent).toContain('3 人按 2 人档发奖')
  await toggle(4)
  expect(host.querySelector('input[name=leader_reward_4]')).toBeNull()
  expect(host.textContent).toContain('3、4 人按 2 人档发奖')
  await toggle(5)
  expect(host.textContent).not.toContain('按 2 人档发奖')
})

it.each(['active', 'paused'])('edits a %s campaign in place and resubmits the checked draft for approval', async status => {
  hasPermission.mockImplementation(key => ['GET:/admin/group-buys/campaigns', 'GET:/admin/group-buys/campaigns/:id',
    'PUT:/admin/group-buys/campaigns/:id', 'POST:/admin/group-buys/campaigns/:id/preview',
    'POST:/admin/group-buys/campaigns/:id/status', 'POST:/admin/group-buys/approvals'].includes(key))
  const row = { ...campaign(), status, spent: '10.00', reserved: '20.00', applicant_id: 1, approver_id: 2 }
  const draft = { ...row, status: 'draft', version: 5, budget: '40.00', applicant_id: 0, approver_id: 0 }
  const pending = { ...draft, status: 'pending', version: 6, applicant_id: 3 }
  const preview = { items: [{ sku_id: 7, eligible: true }], max_groups: 1, reserve_per_group: '10.00' }
  api.get.mockResolvedValueOnce(ok({ items: [row], total: 1 })).mockResolvedValueOnce(ok(row))
    .mockResolvedValueOnce(ok(draft)).mockResolvedValueOnce(ok(pending))
  api.put.mockResolvedValueOnce(ok(draft))
  api.post.mockImplementation(async path => ok(path.endsWith('/preview') ? preview : pending))
  await mount()
  byText('编辑活动')!.click()
  await flush()
  expect(host.textContent).toContain('原活动将转为草稿并停止新开团')
  expect(byText('保存草稿')!.disabled).toBe(true)
  expect(byText(status === 'paused' ? '发布活动' : '暂停开团')).toBeTruthy()
  expect(host.querySelector('input[name=budget]')!.closest('fieldset')!.disabled).toBe(false)
  setMoney('budget', '39.99')
  await flush()
  expect(byText('保存草稿')!.disabled).toBe(true)
  expect(byText('发布活动')).toBeUndefined()
  expect(byText('暂停开团')).toBeUndefined()
  setMoney('budget', '40.00')
  await vi.waitFor(() => expect(api.post.mock.lastCall?.[1]).toMatchObject({ version: 4, rules: { budget: '40.00' } }))
  expect(byText('提交预算审批')).toBeUndefined()
  byText('保存草稿')!.click()
  await flush()
  const summary = document.querySelector('[role=dialog]')!.textContent
  expect(summary).toContain('最新参团范围也适用于本活动中仍在招募且商品规格兼容的团')
  expect(summary).toContain('调整仅影响新参团者')
  expect(summary).toContain('已确认的参团资格和原团奖励标准不变')
  expect(api.put).not.toHaveBeenCalled()
  await confirmChange('revise budget')
  expect(api.put).toHaveBeenCalledWith('/admin/group-buys/campaigns/9',
    expect.objectContaining({ version: 4, budget: '40.00', reason: 'revise budget' }),
    { headers: { 'Idempotency-Key': expect.any(String) } })
  expect(host.textContent).toContain('#9 · 草稿 · v5')
  expect(api.post.mock.lastCall?.slice(0, 2)).toEqual(['/admin/group-buys/campaigns/9/preview', { version: 5 }])
  expect(byText('发布活动')).toBeUndefined()
  byText('提交预算审批')!.click()
  await flush()
  await confirmChange('review budget')
  expect(api.post).toHaveBeenCalledWith('/admin/group-buys/approvals',
    { campaign_id: 9, version: 5, reason: 'review budget' }, { headers: { 'Idempotency-Key': expect.any(String) } })
  expect(host.textContent).toContain('#9 · 待审批 · v6')
  expect(byText('保存草稿')).toBeUndefined()
})

it.each(['active', 'paused', 'pending', 'approved', 'ended'])('keeps %s read-only without edit permission or in a locked state', async status => {
  const permissions = ['GET:/admin/group-buys/campaigns', 'GET:/admin/group-buys/campaigns/:id']
  if (!['active', 'paused'].includes(status)) permissions.push('PUT:/admin/group-buys/campaigns/:id')
  hasPermission.mockImplementation(key => permissions.includes(key))
  const row = { ...campaign(), status }
  api.get.mockResolvedValueOnce(ok({ items: [row], total: 1 })).mockResolvedValueOnce(ok(row))
  await mount()
  expect(byText('编辑活动')).toBeUndefined()
  byText('查看详情')!.click()
  await flush()
  expect(host.querySelector('input[name=budget]')!.closest('fieldset')!.disabled).toBe(true)
  expect(host.querySelector<HTMLButtonElement>('[aria-label="已注册但从未付费的用户"]')!.disabled).toBe(true)
  expect(host.querySelector<HTMLButtonElement>('[aria-label="已有付费记录的用户"]')!.disabled).toBe(true)
  expect(byText('保存草稿')).toBeUndefined()
  expect(api.post).not.toHaveBeenCalled()
})

it('ignores a late preview for a previous version of the form', async () => {
  hasPermission.mockImplementation(key => key.includes('/group-buys/campaigns'))
  const row = campaign()
  api.get.mockResolvedValueOnce(ok({ items: [row], total: 1 })).mockResolvedValueOnce(ok(row))
  let resolveOld!: (response: unknown) => void
  api.post.mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve }))
    .mockResolvedValueOnce(ok({ items: [{ sku_id: 7, eligible: false, reason: 'MARGIN_LOW' }], max_groups: 1 }))
  await mount()
  byText('编辑活动')!.click()
  await flush()
  setMoney('leader_reward', '80')
  await vi.waitFor(() => expect(host.textContent).toContain('平均利润不足'))
  resolveOld(ok({ items: [{ sku_id: 7, eligible: true }], max_groups: 10 }))
  await flush()
  expect(host.textContent).toContain('平均利润不足')
  expect(byText('保存草稿')!.disabled).toBe(false)
})

it('gates approval on a fresh successful SKU check and never writes on preview', async () => {
  hasPermission.mockImplementation(key => ['GET:/admin/group-buys/campaigns','GET:/admin/group-buys/campaigns/:id',
    'POST:/admin/group-buys/campaigns/:id/preview','POST:/admin/group-buys/approvals/:id/decide'].includes(key))
  const row = { ...campaign(), status: 'pending' }
  api.get.mockResolvedValueOnce(ok({ items: [row], total: 1 })).mockResolvedValueOnce(ok(row))
  api.post.mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValueOnce(ok({ items: [{ sku_id: 7, eligible: true }], max_groups: 10, reserve_per_group: '10' }))
    .mockResolvedValueOnce(ok({ items: [{ sku_id: 7, eligible: false, reason: 'MARGIN_LOW' }], max_groups: 10, reserve_per_group: '10' }))
  await mount()
  expect(byText('活动效果')).toBeUndefined()
  byText('查看详情')!.click()
  await flush()
  expect(byText('核准预算')).toBeUndefined()
  expect(api.post).toHaveBeenCalledTimes(1)
  expect(api.post.mock.calls[0]?.slice(0, 2)).toEqual(['/admin/group-buys/campaigns/9/preview', { version: 4 }])
  byText('刷新')!.click()
  await flush()
  expect(byText('核准预算')).toBeTruthy()
  byText('刷新')!.click()
  await flush()
  expect(byText('核准预算')).toBeUndefined()
  expect(byText('退回草稿')).toBeTruthy()
})

it('requires a reason and confirmation before applying a versioned real-payout switch', async () => {
  hasPermission.mockImplementation(key => key.endsWith('/group-buys/controls'))
  api.get.mockResolvedValue(ok({ version: 8, enabled: false, payout_enabled: false }))
  api.put.mockResolvedValue(ok({}))
  await mount()
  host.querySelector<HTMLButtonElement>('[aria-label="真实发奖"]')!.click()
  await flush()
  byText('保存')!.click()
  await flush()
  expect(api.put).not.toHaveBeenCalled()
  expect(byText('确认')!.disabled).toBe(true)
  await confirmChange('approved')
  expect(api.put).toHaveBeenCalledWith('/admin/group-buys/controls',
    { version: 8, enabled: false, mine_menu_enabled: true, payout_enabled: true, reason: 'approved' },
    { headers: { 'Idempotency-Key': expect.any(String) } })
})

it('saves the My Groups menu independently from the master and payout switches', async () => {
  hasPermission.mockImplementation(key => key.endsWith('/group-buys/controls'))
  const initial = { version: 8, enabled: true, payout_enabled: true, mine_menu_enabled: true }
  const saved = { ...initial, version: 9, mine_menu_enabled: false }
  api.get.mockResolvedValueOnce(ok(initial)).mockResolvedValueOnce(ok(saved))
  api.put.mockResolvedValueOnce(ok(saved))
  await mount()
  const menu = () => host.querySelector<HTMLButtonElement>('[aria-label="显示我的拼团菜单"]')!
  expect(menu().getAttribute('aria-checked')).toBe('true')
  menu().click()
  await flush()
  byText('保存')!.click()
  await flush()
  expect(document.querySelector('[role=dialog]')!.textContent).toContain('显示我的拼团菜单')
  await confirmChange('hide menu')
  expect(api.put.mock.calls[0]?.[1]).toEqual({ ...initial, mine_menu_enabled: false, reason: 'hide menu' })
  expect(menu().getAttribute('aria-checked')).toBe('false')
  expect(host.querySelector('[aria-label="拼团总开关"]')?.getAttribute('aria-checked')).toBe('true')
  expect(host.querySelector('[aria-label="真实发奖"]')?.getAttribute('aria-checked')).toBe('true')
})
