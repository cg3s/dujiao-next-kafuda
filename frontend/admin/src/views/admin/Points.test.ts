import { createApp, nextTick, type App } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { Campaign } from '@/api/points'
import i18n from '@/i18n'
import Points from './Points.vue'
import { campaignDraft, campaignInput, parseCodes } from './points/form'

const { api, hasPermission, confirmAction } = vi.hoisted(() => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn() },
  hasPermission: vi.fn((_key: string) => true),
  confirmAction: vi.fn(async () => true),
}))
vi.mock('@/api/client', () => ({ api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn(), notifyError: vi.fn() }))
vi.mock('@/utils/confirm', () => ({ confirmAction }))

const settings = { enabled: true, registration_enabled: true, registration_points: 100, version: 4 }
function campaign(): Campaign {
  return {
    id: 7, version: 3, enabled: true, status: 'active',
    name: { 'zh-CN': 'A', 'zh-TW': 'B', 'en-US': 'C' },
    starts_at: '2032-02-28T16:00:00Z', ends_at: '2032-02-29T16:00:00Z',
    cost: 50, per_user_limit: 1, total_stock: 18, remaining_stock: 16, issued_count: 2,
  }
}
let app: App | undefined
const host = document.createElement('div')
const ok = (data: unknown) => ({ data: { data } })
async function flush() {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}
async function mount() {
  document.body.append(host)
  app = createApp(Points).use(i18n)
  app.mount(host)
  await flush()
}
const button = (key: string) => [...document.querySelectorAll('button')].find(el =>
  el.textContent?.trim() === i18n.global.t('points.' + key))
async function enter(selector: string, value: string) {
  const el = document.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector)!
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
}
beforeEach(() => {
  hasPermission.mockReturnValue(true)
  confirmAction.mockResolvedValue(true)
  api.get.mockImplementation(async (path: string) =>
    ok(path.endsWith('/settings') ? { ...settings } : { items: [campaign()], total: 1 }))
})
afterEach(() => {
  app?.unmount()
  app = undefined
  host.remove()
  vi.resetAllMocks()
})

it('uses inclusive UTC+8 dates for new campaigns and preserves unchanged API instants', () => {
  const row = campaignDraft(campaign())
  expect(row.starts_at).toBe('2032-02-29')
  expect(row.ends_at).toBe('2032-02-29')
  const draft = campaignDraft()
  draft.starts_at = draft.ends_at = '2032-02-29'
  draft.name['en-US'] = ' Reward '
  expect(campaignInput(draft)).toMatchObject({
    starts_at: '2032-02-28T16:00:00.000Z', ends_at: '2032-02-29T16:00:00.000Z',
    name: { 'en-US': 'Reward' }, version: 0, enabled: false, per_user_limit: 1,
  })
  const timed = { ...campaign(), starts_at: '2032-02-29T09:00:00Z', ends_at: '2032-02-29T10:00:00Z' }
  expect(campaignInput(campaignDraft(timed), timed)).toMatchObject({ starts_at: timed.starts_at, ends_at: timed.ends_at })
  expect(campaignInput({ ...draft, starts_at: '2032-03-01' })).toBeUndefined()
  expect(campaignInput(campaignDraft())).toBeUndefined()
  for (const n of [0, -1, 1.5, 1000000, NaN]) {
    expect(campaignInput({ ...draft, cost: n })).toBeUndefined()
    expect(campaignInput({ ...draft, per_user_limit: n })).toBeUndefined()
  }
})

it('validates card imports in bytes and preserves duplicates for server-side batch counts', () => {
  expect(parseCodes(' A \r\nB\n\nA\n')).toEqual({ codes: ['A', 'B', 'A'], unique: 2, invalid: false })
  expect(parseCodes('A'.repeat(512)).invalid).toBe(false)
  expect(parseCodes('字'.repeat(171)).invalid).toBe(true)
  expect(parseCodes('A\n'.repeat(2001)).invalid).toBe(true)
})

it('only sends editable fields plus the version when changing a published campaign limit', async () => {
  await mount()
  await enter('[name=per_user_limit]', '3')
  api.put.mockResolvedValue(ok({ ...campaign(), version: 4, per_user_limit: 3 }))
  confirmAction.mockResolvedValueOnce(false)
  button('saveCampaign')!.click()
  await flush()
  expect(api.put).not.toHaveBeenCalled()
  button('saveCampaign')!.click()
  await flush()
  expect(api.put).toHaveBeenCalledWith('/admin/points/campaigns/7', {
    ...campaignInput(campaignDraft(campaign()), campaign()), per_user_limit: 3,
  })
  expect(api.put.mock.calls[0]?.[1]).not.toHaveProperty('remaining_stock')
})

it('respects read-only permissions for settings, campaign updates, imports and grants', async () => {
  hasPermission.mockImplementation(key => key.startsWith('GET:'))
  await mount()
  expect(host.querySelector('[name=per_user_limit]')!.matches(':disabled')).toBe(true)
  expect(host.querySelector('[name=registration_points]')!.matches(':disabled')).toBe(true)
  for (const key of ['saveCampaign', 'new', 'preview', 'import', 'saveRewards']) expect(button(key)).toBeUndefined()
})

it('does not publish unsaved bonus changes when toggling the master switch', async () => {
  await mount()
  await enter('[name=registration_points]', '150')
  api.put.mockResolvedValue(ok({ ...settings, enabled: false, version: 5 }))
  host.querySelector<HTMLButtonElement>('[role=switch]')!.click()
  await flush()
  expect(api.put).toHaveBeenCalledWith('/admin/points/settings', { ...settings, enabled: false })
  expect(button('preview')!.disabled).toBe(true)
  expect(host.querySelector<HTMLInputElement>('[name=registration_points]')!.value).toBe('150')
  button('saveRewards')!.click()
  await flush()
  expect(api.put).toHaveBeenLastCalledWith('/admin/points/settings', { ...settings, enabled: false, registration_points: 150, version: 5 })
})

it('scopes redemption records to the selected campaign and shows the full account ledger', async () => {
  await mount()
  const entry = { id: 21, campaign_id: 7, name: campaign().name, user_id: 43, cost: 50, amount: -50,
    balance: 50, kind: 'redeem', created_at: campaign().starts_at, code: 'must-not-display' }
  api.get.mockResolvedValue(ok({ items: [entry], total: 1 }))
  button('redemptions')!.click()
  await flush()
  expect(api.get).toHaveBeenLastCalledWith('/admin/points/redemptions', { params: { campaign_id: 7, page: 1, page_size: 20 } })
  expect(host.textContent).not.toContain(entry.code)
  button('ledger')!.click()
  await flush()
  await enter('input[type=number]', '43')
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await flush()
  expect(api.get).toHaveBeenLastCalledWith('/admin/points/ledger', { params: { user_id: 43, page: 1, page_size: 20 } })
  expect(host.textContent).toContain('-50')
  expect(host.textContent).not.toContain(entry.code)
})

it('requires a fresh preview and explicit confirmation for each bonus batch', async () => {
  const batch = { count: 3, points: 100, total: 300, more: true }
  api.post.mockResolvedValueOnce(ok({ ...batch, token: 'confirmed' })).mockResolvedValueOnce(ok(batch))
  await mount()
  await enter('[name=registration_points]', '150')
  expect(button('preview')!.disabled).toBe(true)
  await enter('[name=registration_points]', '100')
  button('preview')!.click()
  await flush()
  expect(api.post.mock.calls).toEqual([['/admin/points/backfill/preview', {}]])
  expect(document.querySelector('[role=dialog]')?.textContent).toContain('300')
  button('confirmGrant')!.click()
  await flush()
  expect(api.post).toHaveBeenLastCalledWith('/admin/points/backfill', { token: 'confirmed' })
  expect(button('confirmGrant')).toBeUndefined()
  expect(button('nextPreview')).toBeDefined()
})

it('imports into the selected campaign and clears raw input after a successful import', async () => {
  await mount()
  api.post.mockResolvedValue(ok({ imported: 2, duplicates: 1, remaining_stock: 18 }))
  button('import')!.click()
  await flush()
  await enter('textarea', 'A1\nA2\nA1')
  button('confirmImport')!.click()
  await flush()
  expect(api.post).toHaveBeenCalledWith('/admin/points/campaigns/7/import', { codes: ['A1', 'A2', 'A1'] })
  button('import')!.click()
  await flush()
  expect(document.querySelector('textarea')!.value).toBe('')
})
