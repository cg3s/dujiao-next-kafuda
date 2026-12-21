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
  api.post.mockResolvedValueOnce(ok(preview)).mockResolvedValueOnce(ok(preview)).mockResolvedValueOnce(ok(pending))
  await mount()
  byText('编辑活动')!.click()
  await flush()
  expect(host.textContent).toContain('原活动将转为草稿并停止新开团')
  expect(byText('保存草稿')!.disabled).toBe(true)
  byText('检查全部 SKU')!.click()
  await flush()
  expect(byText(status === 'paused' ? '发布活动' : '暂停开团')).toBeTruthy()
  const budget = host.querySelector<HTMLInputElement>('input[name=budget]')!
  expect(budget.closest('fieldset')!.disabled).toBe(false)
  budget.value = '39.99'
  budget.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  expect(byText('保存草稿')!.disabled).toBe(true)
  expect(byText('发布活动')).toBeUndefined()
  expect(byText('暂停开团')).toBeUndefined()
  budget.value = '40.00'
  budget.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  byText('保存草稿')!.click()
  await flush()
  expect(document.querySelector('[role=dialog]')!.textContent).toContain('已有拼单继续按原规则处理')
  expect(api.put).not.toHaveBeenCalled()
  await confirmChange('revise budget')
  expect(api.put).toHaveBeenCalledWith('/admin/group-buys/campaigns/9',
    expect.objectContaining({ version: 4, budget: '40.00', reason: 'revise budget' }),
    { headers: { 'Idempotency-Key': expect.any(String) } })
  expect(host.textContent).toContain('#9 · 草稿 · v5')
  expect(byText('提交预算审批')).toBeUndefined()
  byText('检查全部 SKU')!.click()
  await flush()
  expect(api.post.mock.calls[1]?.slice(0, 2)).toEqual(['/admin/group-buys/campaigns/9/preview', { version: 5, wallet: '0.00' }])
  expect(byText('发布活动')).toBeUndefined()
  byText('提交预算审批')!.click()
  await flush()
  await confirmChange('review budget')
  expect(api.post).toHaveBeenLastCalledWith('/admin/group-buys/approvals',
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
  expect(byText('保存草稿')).toBeUndefined()
})

it('gates approval on a fresh successful SKU check and never writes on preview', async () => {
  hasPermission.mockImplementation(key => ['GET:/admin/group-buys/campaigns','GET:/admin/group-buys/campaigns/:id',
    'POST:/admin/group-buys/campaigns/:id/preview','POST:/admin/group-buys/approvals/:id/decide'].includes(key))
  const row = { ...campaign(), status: 'pending' }
  api.get.mockResolvedValueOnce(ok({ items: [row], total: 1 })).mockResolvedValueOnce(ok(row))
  api.post.mockResolvedValue(ok({ items: [{ sku_id: 7, eligible: true }], max_groups: 10, reserve_per_group: '10' }))
  await mount()
  expect(byText('活动效果')).toBeUndefined()
  byText('查看详情')!.click()
  await flush()
  expect(byText('核准预算')).toBeUndefined()
  byText('检查全部 SKU')!.click()
  await flush()
  expect(api.post).toHaveBeenCalledTimes(1)
  expect(api.post.mock.calls[0]?.slice(0, 2)).toEqual(['/admin/group-buys/campaigns/9/preview', { version: 4, wallet: '0.00' }])
  expect(byText('核准预算')).toBeTruthy()
  const wallet = host.querySelector<HTMLInputElement>('input.w-40')!
  wallet.value = '1.00'
  wallet.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  expect(byText('核准预算')).toBeUndefined()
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
    { version: 8, enabled: false, payout_enabled: true, reason: 'approved' },
    { headers: { 'Idempotency-Key': expect.any(String) } })
})
