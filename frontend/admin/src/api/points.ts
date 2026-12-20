import { api } from './client'

export const languages = ['zh-CN', 'zh-TW', 'en-US'] as const
export type Names = Record<typeof languages[number], string>
export const earningGroups = {
  amounts: ['order', 'recharge', 'commission'],
  milestones: ['first_order', 'first_recharge', 'enterprise'],
  participation: ['checkin', 'review', 'group_buy', 'lottery'],
} as const
export type EarningKey = typeof earningGroups[keyof typeof earningGroups][number]
export interface EarningRule {
  enabled: boolean
  unit: number
  points: number
}
export type EarningRules = Record<EarningKey, EarningRule>
export interface PointSettings {
  enabled: boolean
  registration_enabled: boolean
  registration_points: number
  earning_rules?: EarningRules
  version: number
}
export interface CampaignInput {
  name: Names
  image_url: string
  starts_at: string
  ends_at: string
  enabled: boolean
  cost: number
  per_user_limit: number
  version: number
}
export interface Campaign extends CampaignInput {
  id: number
  status: 'active' | 'upcoming' | 'ended' | 'sold_out' | 'paused'
  remaining_stock: number
  total_stock: number
  issued_count: number
}
export interface GrantResult {
  count: number
  points: number
  total: number
  more: boolean
}
export interface GrantPreview extends GrantResult {
  token: string
}
export interface StockResult {
  imported: number
  duplicates: number
  remaining_stock: number
}
export type RecordTab = 'batches' | 'redemptions' | 'ledger'
export interface ActivityRecord {
  id: number
  campaign_id?: number
  name?: Names
  created_at: string
  admin_id?: number
  user_id?: number
  imported?: number
  duplicates?: number
  cost?: number
  kind?: 'registration' | 'redeem' | 'backfill' | EarningKey | 'adjustment'
  source_kind?: EarningKey
  source_id?: number
  amount?: number
  balance?: number
}
interface Page<T> { items: T[]; total: number }
interface Filters { campaign_id?: number; user_id?: number; page: number; page_size: number }

const base = '/admin/points/'
export const points = {
  async settings(): Promise<PointSettings> {
    return (await api.get(base + 'settings')).data.data
  },
  async saveSettings(input: PointSettings): Promise<PointSettings> {
    return (await api.put(base + 'settings', input)).data.data
  },
  async campaigns(): Promise<Campaign[]> {
    return (await api.get(base + 'campaigns')).data.data.items ?? []
  },
  async saveCampaign(id: number, input: CampaignInput): Promise<Campaign> {
    const path = base + 'campaigns'
    const response = id ? await api.put(path + '/' + id, input) : await api.post(path, input)
    return response.data.data
  },
  async importCodes(id: number, codes: string[]): Promise<StockResult> {
    return (await api.post(base + 'campaigns/' + id + '/import', { codes })).data.data
  },
  async preview(): Promise<GrantPreview> {
    return (await api.post(base + 'backfill/preview', {})).data.data
  },
  async backfill(token: string): Promise<GrantResult> {
    return (await api.post(base + 'backfill', { token })).data.data
  },
  async records(tab: RecordTab, params: Filters): Promise<Page<ActivityRecord>> {
    return (await api.get(base + tab, { params })).data.data
  },
}
