import { createApp, nextTick, type App } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { Campaign, EarningKey, EarningRules } from '@/api/points'
import i18n from '@/i18n'
import Points from './Points.vue'
import { campaignDraft, campaignInput, earningKeys, parseCodes, validRule } from './points/form'

const { api, hasPermission, confirmAction } = vi.hoisted(() => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn() },
  hasPermission: vi.fn((_key: string) => true),
  confirmAction: vi.fn(async () => true),
}))
vi.mock('@/api/client', () => ({ api }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn(), notifyError: vi.fn() }))
vi.mock('@/utils/confirm', () => ({ confirmAction }))

const earning_rules = Object.fromEntries(earningKeys.map(key => [key, {
  enabled: true, unit: ['order', 'recharge'].includes(key) ? 10 : 1, points: 1,
}])) as EarningRules
const settings = { enabled: true, registration_enabled: true, registration_points: 100, version: 4, earning_rules }
function campaign(): Campaign {
  return {
    id: 7, version: 3, enabled: true, status: 'active', image_url: '',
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
const form = (key: EarningKey) => host.querySelector<HTMLFormElement>('[data-rule=' + key + ']')!
const save = (key: EarningKey) => form(key).querySelector<HTMLButtonElement>('button[type=submit]')!
async function enter(selector: string, value: string) {
  const el = document.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector)!
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
}
async function upload(file = new File(['image'], 'banner.png', { type: 'image/png' })) {
  const el = host.querySelector<HTMLInputElement>('input[type=file]')!
  Object.defineProperty(el, 'files', { value: [file], configurable: true })
  el.dispatchEvent(new Event('change', { bubbles: true }))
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

it('uploads to the shared media endpoint, waits for completion, then saves the cover only with its campaign', async () => {
  await mount()
  const url = '/uploads/common/2032/02/banner.png'
  let resolveUpload!: (value: ReturnType<typeof ok>) => void
  api.post.mockReturnValueOnce(new Promise(resolve => { resolveUpload = resolve }))
  await upload()
  expect(api.post).toHaveBeenCalledWith('/admin/upload', expect.any(FormData))
  const data = api.post.mock.calls[0]![1] as FormData
  expect(data.get('scene')).toBe('common')
  expect((data.get('file') as File).name).toBe('banner.png')
  expect(button('new')!.disabled).toBe(true)
  expect(button('saveCampaign')!.disabled).toBe(true)
  expect(api.put).not.toHaveBeenCalled()
  resolveUpload(ok({ url }))
  await flush()
  expect(host.querySelector('form img')?.getAttribute('src')).toContain(url)
  expect(button('image.replace')).toBeDefined()
  expect(api.put).not.toHaveBeenCalled()
  api.put.mockResolvedValueOnce(ok({ ...campaign(), version: 4, image_url: url }))
  button('saveCampaign')!.click()
  await flush()
  expect(api.put).toHaveBeenCalledWith('/admin/points/campaigns/7', expect.objectContaining({ version: 3, image_url: url }))
  button('image.clear')!.click()
  await flush()
  expect(host.querySelector('form img')).toBeNull()
  api.put.mockResolvedValueOnce(ok({ ...campaign(), version: 5 }))
  button('saveCampaign')!.click()
  await flush()
  expect(api.put).toHaveBeenLastCalledWith('/admin/points/campaigns/7', expect.objectContaining({ version: 4, image_url: '' }))
})

it('preserves the previous image after upload errors and discards a pending replacement on a new campaign', async () => {
  const original = '/uploads/old.webp'
  api.get.mockResolvedValueOnce(ok(settings)).mockResolvedValueOnce(ok({ items: [{ ...campaign(), image_url: original }] }))
  await mount()
  await upload(new File(['svg'], 'test.svg', { type: 'image/svg+xml' }))
  expect(api.post).not.toHaveBeenCalled()
  api.post.mockRejectedValueOnce(new Error('network'))
  await upload()
  api.post.mockResolvedValueOnce(ok({ url: 'https://other.test/new.png' }))
  await upload()
  expect(host.querySelector('form img')?.getAttribute('src')).toContain(original)
  for (const path of ['/uploads/../secret.png', '/uploads/test.svg', '//other.test/url.jpg', '/uploads/test.jpg?x=1']) {
    expect(campaignInput({ ...campaignDraft(campaign()), image_url: path })).toBeUndefined()
  }
  api.post.mockResolvedValueOnce(ok({ url: '/uploads/new.gif' }))
  await upload()
  expect(host.querySelector('form img')?.getAttribute('src')).toContain('/uploads/new.gif')
  button('new')!.click()
  await flush()
  expect(confirmAction).toHaveBeenCalledWith(i18n.global.t('points.discard'))
  expect(host.querySelector('form img')).toBeNull()
  expect(host.querySelector<HTMLInputElement>('[name=zh-CN]')!.value).toBe('')
  expect(api.put).not.toHaveBeenCalled()
})

it('requires upload permission for picking a file and write permission for clearing the image', async () => {
  hasPermission.mockImplementation(key => key !== 'POST:/admin/upload')
  api.get.mockResolvedValueOnce(ok(settings)).mockResolvedValueOnce(ok({ items: [{ ...campaign(), image_url: '/uploads/a.jpeg' }] }))
  await mount()
  expect(host.querySelector('input[type=file]')).toBeNull()
  expect(button('image.clear')).toBeDefined()
  expect(host.querySelector('form img')?.getAttribute('src')).toContain('/uploads/a.jpeg')
})

it('respects read-only permissions for settings, campaign updates, imports and grants', async () => {
  hasPermission.mockImplementation(key => key.startsWith('GET:'))
  api.get.mockResolvedValueOnce(ok(settings)).mockResolvedValueOnce(ok({ items: [{ ...campaign(), image_url: '/uploads/a.jpeg' }] }))
  await mount()
  expect(host.querySelector('input[type=file]')).toBeNull()
  expect(button('image.clear')).toBeUndefined()
  expect(host.querySelector('[name=per_user_limit]')!.matches(':disabled')).toBe(true)
  expect(host.querySelector('[name=registration_points]')!.matches(':disabled')).toBe(true)
  for (const key of ['saveCampaign', 'new', 'preview', 'import', 'saveRewards']) expect(button(key)).toBeUndefined()
  button('earning')!.click()
  await flush()
  expect(host.querySelector('[name=order_unit]')!.matches(':disabled')).toBe(true)
  expect(form('order').querySelector('[role=switch]')!.matches(':disabled')).toBe(true)
  expect(save('order')).toBeNull()
})

it('groups all ten rules, previews full increments and validates units and points', async () => {
  await mount()
  button('earning')!.click()
  await flush()
  expect(host.querySelectorAll('[data-rule]')).toHaveLength(10)
  expect(host.querySelectorAll('[name$="_unit"]')).toHaveLength(3)
  for (const key of earningKeys) {
    expect(form(key).textContent).toContain(i18n.global.t('points.kinds.' + key))
    expect(form(key).textContent).toContain(i18n.global.t('points.earn.hints.' + key))
    expect(save(key).disabled).toBe(true)
  }
  await enter('[name=order_unit]', '25')
  await enter('[name=order_points]', '2')
  expect(form('order').textContent).toContain(i18n.global.t('points.earn.example', { amount: 128, n: 10 }))
  expect(save('order').disabled).toBe(false)
  await enter('[name=order_unit]', '0')
  expect(save('order').disabled).toBe(true)
  await enter('[name=enterprise_points]', '1.5')
  expect(save('enterprise').disabled).toBe(true)
  expect(validRule('enterprise', { enabled: true, unit: 10, points: 2 })).toBe(false)
  expect(validRule('order', { enabled: false, unit: 10, points: 1000000 })).toBe(false)
})

it('saves one earning rule at a time while keeping other drafts and using the newest version', async () => {
  await mount()
  await enter('[name=registration_points]', '300')
  button('earning')!.click()
  await flush()
  await enter('[name=order_points]', '3')
  form('recharge').querySelector<HTMLButtonElement>('[role=switch]')!.click()
  await flush()
  const updated = { ...earning_rules, recharge: { ...earning_rules.recharge, enabled: false } }
  const saved = { ...settings, earning_rules: updated, version: 5 }
  api.put.mockResolvedValueOnce(ok(saved))
  save('recharge').click()
  await flush()
  expect(api.put).toHaveBeenCalledWith('/admin/points/settings', { ...settings, earning_rules: updated })
  expect(save('recharge').disabled).toBe(true)
  expect(save('order').disabled).toBe(false)
  expect(form('order').querySelector<HTMLInputElement>('[name=order_points]')!.value).toBe('3')
  api.put.mockRejectedValueOnce(new Error('version conflict'))
  save('order').click()
  await flush()
  expect(api.put).toHaveBeenLastCalledWith('/admin/points/settings', {
    ...saved, earning_rules: { ...updated, order: { ...updated.order, points: 3 } },
  })
  expect(save('order').disabled).toBe(false)
  form('order').querySelector<HTMLButtonElement>('button[title]')!.click()
  await flush()
  expect(save('order').disabled).toBe(true)
  button('settings')!.click()
  await flush()
  expect(host.querySelector<HTMLInputElement>('[name=registration_points]')!.value).toBe('300')
  api.put.mockResolvedValueOnce(ok({ ...saved, registration_points: 300, version: 6 }))
  button('saveRewards')!.click()
  await flush()
  expect(api.put).toHaveBeenLastCalledWith('/admin/points/settings', { ...saved, registration_points: 300 })
})

it('keeps unsaved earning edits separate from master changes and asks before refreshing them', async () => {
  await mount()
  button('earning')!.click()
  await flush()
  await enter('[name=checkin_points]', '9')
  api.put.mockResolvedValueOnce(ok({ ...settings, enabled: false, version: 5 }))
  host.querySelector<HTMLButtonElement>('[role=switch]')!.click()
  await flush()
  expect(api.put).toHaveBeenCalledWith('/admin/points/settings', { ...settings, enabled: false })
  confirmAction.mockResolvedValueOnce(false)
  const refresh = [...host.querySelectorAll('button')].find(el => el.textContent?.trim() === i18n.global.t('admin.common.refresh'))!
  refresh.click()
  await flush()
  expect(confirmAction).toHaveBeenLastCalledWith(i18n.global.t('points.discard'))
  expect(host.querySelector<HTMLInputElement>('[name=checkin_points]')!.value).toBe('9')
})

it('identifies automatic grants and reversals in the ledger without exposing raw source keys', async () => {
  await mount()
  api.get.mockResolvedValueOnce(ok({ items: [
    { id: 31, user_id: 1, amount: 17, kind: 'first_order', source_id: 72, created_at: campaign().starts_at },
    { id: 32, user_id: 1, amount: -17, kind: 'adjustment', source_id: 72, source_kind: 'first_order', created_at: campaign().starts_at },
  ], total: 2 }))
  button('ledger')!.click()
  await flush()
  expect(host.textContent).toContain(i18n.global.t('points.kinds.adjustment'))
  expect(host.textContent).toContain(i18n.global.t('points.kinds.first_order') + ' #72')
  expect(host.textContent).toContain('+17')
  expect(host.textContent).toContain('-17')
  expect(host.textContent).not.toContain('first_order')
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
  expect(host.textContent).toContain(i18n.global.t('points.rewardHint'))
  expect(host.textContent).toMatch(/Google.*Telegram/)
  await enter('[name=registration_points]', '150')
  expect(button('preview')!.disabled).toBe(true)
  await enter('[name=registration_points]', '100')
  button('preview')!.click()
  await flush()
  expect(api.post.mock.calls).toEqual([['/admin/points/backfill/preview', {}]])
  expect(document.querySelector('[role=dialog]')?.textContent).toMatch(/Google.*Telegram/)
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
