import { languages, type Campaign, type PreviewRules, type Tier } from '@/api/groupBuys'

export const limitFields = ['open_hours', 'invite_hours', 'confirm_hours', 'monthly_limit'] as const
export const modes = ['merchant', 'platform_collect'] as const
export const rewardFields = ['leader_reward', 'member_reward'] as const
export const memberOptions = ['allow_existing_unpaid', 'allow_existing_paid'] as const

export function memberAudience(c: Pick<Campaign, typeof memberOptions[number]>, t: (key: string) => string) {
  return [
    t('groupBuys.memberAudience'), t('groupBuys.invitedMembers'),
    ...memberOptions.filter(key => c[key]).map(key => t('groupBuys.' + key)),
  ].join(' · ')
}

const copy = () => ({ 'zh-CN': '', 'zh-TW': '', 'en-US': '' })
export function newDraft(): Campaign {
  return {
    id: 0, version: 0, status: 'draft', name: '', names: copy(), poster: copy(), terms: copy(),
    timezone: 'Asia/Shanghai', starts_at: '', ends_at: '', mode: 'merchant',
    product_id: 0, sku_ids: [], leader_reward: '5.00', member_reward: '5.00', profit_floor: '8.00',
    budget: '100.00', reserved: '0.00', spent: '0.00', open_hours: 24,
    invite_hours: 24, confirm_hours: 24, monthly_limit: 1, allow_public: false, allow_discounts: true, tiers: [],
    allow_existing_unpaid: false, allow_existing_paid: false,
    rollout_percent: 100, pilot_user_ids: [],
  }
}

// datetime-local 不带时区，按活动时间回显，不能由浏览器时区决定日期。
export function shanghaiDate(raw: string, hours = 0) {
  const time = Date.parse(raw)
  if (!Number.isFinite(time)) return ''
  return new Date(time + (8 + hours) * 3600000).toISOString().slice(0, 19)
}
export const withOffset = (local: string) => local ? local + (local.length === 16 ? ':00' : '') + '+08:00' : ''

export function editCampaign(source: Campaign, duplicate = false): Campaign {
  const draft = { ...source, names: { ...copy(), ...source.names }, terms: { ...copy(), ...source.terms },
    allow_existing_unpaid: source.allow_existing_unpaid ?? false, allow_existing_paid: source.allow_existing_paid ?? false,
    rollout_percent: source.rollout_percent ?? 100, pilot_user_ids: [...(source.pilot_user_ids ?? [])],
    poster: { ...copy(), ...source.poster }, tiers: (source.tiers ?? []).filter(tier => tier.size > 2).map(tier => ({ ...tier })),
    sku_ids: [...(source.sku_ids ?? [])], starts_at: shanghaiDate(source.starts_at), ends_at: shanghaiDate(source.ends_at) }
  draft.names['zh-CN'] ||= source.name
  if (duplicate) Object.assign(draft, { id: 0, version: 0, status: 'draft', reserved: '0.00', spent: '0.00' })
  return draft
}

export function previewRules(draft: Campaign): PreviewRules {
  return {
    mode: draft.mode, product_id: draft.product_id, sku_ids: [...draft.sku_ids],
    leader_reward: draft.leader_reward, member_reward: draft.member_reward,
    profit_floor: draft.profit_floor, budget: draft.budget,
    tiers: draft.tiers.length
      ? [{ size: 2, leader_reward: draft.leader_reward, member_reward: draft.member_reward }, ...draft.tiers.map(tier => ({ ...tier }))]
      : [],
  }
}

export function campaignPayload(draft: Campaign) {
  return {
    ...previewRules(draft),
    version: draft.version, name: draft.names['zh-CN'].trim(), names: draft.names, terms: draft.terms, poster: draft.poster,
    timezone: draft.timezone, starts_at: withOffset(draft.starts_at), ends_at: withOffset(draft.ends_at),
    open_hours: draft.open_hours, invite_hours: draft.invite_hours, confirm_hours: draft.confirm_hours, monthly_limit: draft.monthly_limit,
    rollout_percent: draft.rollout_percent, pilot_user_ids: draft.pilot_user_ids,
    allow_discounts: draft.allow_discounts, allow_public: draft.allow_public,
    allow_existing_unpaid: draft.allow_existing_unpaid, allow_existing_paid: draft.allow_existing_paid,
  }
}

export function cents(raw: string) {
  if (!/^\d+(\.\d{1,2})?$/.test(raw)) return NaN
  const [integer, fractional = ''] = String(raw).split('.')
  const value = Number(integer) * 100 + Number(fractional.padEnd(2, '0'))
  return Number.isSafeInteger(value) && value <= 10000000000 && String(raw).length <= 18 ? value : NaN
}

export function commitments(form: Campaign) {
  const base: Tier = { size: 2, leader_reward: form.leader_reward, member_reward: form.member_reward }
  const tiers = [base, ...form.tiers.filter(tier => tier.size !== 2)].sort((a, b) => a.size - b.size)
  let reserve = 0
  for (let n = 2; n <= tiers[tiers.length - 1]!.size; n++) {
    const tier = tiers.filter(item => item.size <= n).pop()!
    reserve = Math.max(reserve, cents(tier.leader_reward) + (n - 1) * cents(tier.member_reward))
  }
  return { reserve, available: cents(form.budget) - cents(form.spent) - cents(form.reserved) }
}

export function pilotMembers(raw: string) {
  if (!raw.trim()) return []
  const tokens = raw.split(/[\s,，、;；]+/).filter(Boolean)
  // Invalid entries must block the draft instead of silently widening a targeted rollout.
  if (!tokens.length) return [NaN]
  return [...new Set(tokens.map(id => /^\d+$/.test(id) ? Number(id) : NaN))]
}

export function validateAudience(form: Campaign) {
  if (!Number.isInteger(form.rollout_percent) || form.rollout_percent < 0 || form.rollout_percent > 100) return 'invalidRollout'
  if (form.pilot_user_ids.length > 500) return 'manyPilots'
  if (form.pilot_user_ids.some(id => !Number.isSafeInteger(id) || id < 1)) return 'invalidPilots'
  return ''
}

export function validatePreview(form: Campaign) {
  if (!form.product_id || !form.sku_ids.length || form.sku_ids.length > 100) return 'missingSku'
  if (!Number.isFinite(cents(form.profit_floor)) || (form.budget && !Number.isFinite(cents(form.budget)))
    || [form, ...form.tiers].some(tier => rewardFields.some(key => !(cents(tier[key]) > 0)))) return 'invalidMoney'
  return ''
}

export function validateCampaign(form: Campaign) {
  const targeting = validateAudience(form)
  if (targeting) return targeting
  if (languages.some(lang => !form.names[lang].trim() || !form.terms[lang].trim())) return 'missingCopy'
  if (!(Date.parse(withOffset(form.starts_at)) < Date.parse(withOffset(form.ends_at)))) return 'invalidTime'
  if (limitFields.some(key => !Number.isSafeInteger(form[key]) || form[key] < 1 || form[key] > (key === 'monthly_limit' ? 100 : 720))) return 'invalidLimit'
  const previewError = validatePreview(form)
  if (previewError) return previewError
  if (!form.budget) return 'invalidMoney'
  const { reserve, available } = commitments(form)
  if (!Number.isSafeInteger(reserve) || !(available >= reserve)) return 'invalidBudget'
  return ''
}
