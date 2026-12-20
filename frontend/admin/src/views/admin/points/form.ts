import { earningGroups, type Campaign, type CampaignInput, type EarningKey, type EarningRule, type EarningRules } from '@/api/points'
import { isLocalUploadImage } from '@/utils/image'

const day = 86400000
const offset = 8 * 3600000
// Activity dates are inclusive in UTC+8. The API uses an exclusive end instant.
function dateText(time: number) {
  return new Date(time + offset).toISOString().slice(0, 10)
}

export function campaignDraft(c?: Campaign): CampaignInput {
  return {
    name: c ? { ...c.name } : { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    image_url: c?.image_url ?? '',
    starts_at: dateText(c ? Date.parse(c.starts_at) : Date.now()),
    ends_at: dateText(c ? Date.parse(c.ends_at) - 1 : Date.now() + 29 * day),
    cost: c?.cost ?? 100,
    per_user_limit: c?.per_user_limit ?? 1,
    enabled: c?.enabled ?? false,
    version: c?.version ?? 0,
  }
}

export function validNumber(value: number) {
  return Number.isInteger(value) && value >= 1 && value <= 999999
}

export const earningKeys = Object.values(earningGroups).flat()

export function ruleDraft(source: EarningRules): EarningRules {
  const draft = {} as EarningRules
  for (const key of earningKeys) draft[key] = { ...source[key] }
  return draft
}

export function validRule(key: EarningKey, rule: EarningRule) {
  return validNumber(rule.points) && validNumber(rule.unit)
    && (earningGroups.amounts.some(k => k === key) || rule.unit === 1)
}

export function changedRule(current: EarningRule, saved: EarningRule) {
  return current.enabled !== saved.enabled || current.unit !== saved.unit || current.points !== saved.points
}

export function campaignInput(draft: CampaignInput, current?: Campaign): CampaignInput | undefined {
  if (!validNumber(draft.cost) || !validNumber(draft.per_user_limit)) return
  if (draft.image_url && !isLocalUploadImage(draft.image_url)) return
  const name = { ...draft.name }
  for (const key of Object.keys(name) as (keyof typeof name)[]) name[key] = name[key].trim()
  if (!Object.values(name).some(Boolean) || Object.values(name).some(s => [...s].length > 80 || /[<>\r\n\0]/.test(s))) return
  const start = Date.parse(draft.starts_at + 'T00:00:00+08:00')
  const end = Date.parse(draft.ends_at + 'T00:00:00+08:00')
  if (!Number.isFinite(start) || !Number.isFinite(end) || start > end || new Date(start).getUTCFullYear() < 2000 ||
    dateText(start) !== draft.starts_at || dateText(end) !== draft.ends_at) return
  const original = current && campaignDraft(current)
  const starts_at = current && draft.starts_at === original?.starts_at ? current.starts_at : new Date(start).toISOString()
  const ends_at = current && draft.ends_at === original?.ends_at ? current.ends_at : new Date(end + day).toISOString()
  return { ...draft, name, starts_at, ends_at }
}

export function parseCodes(lines: string) {
  const codes = lines.split(/\r?\n/).map(code => code.trim()).filter(Boolean)
  const bytes = new TextEncoder()
  const invalid = codes.length > 2000 || codes.some(c => /[\r\n\0]/.test(c) || bytes.encode(c).byteLength > 512)
    || bytes.encode(JSON.stringify({ codes })).byteLength > 2 * 1024 * 1024
  return { codes, invalid, unique: new Set(codes).size }
}
