import { api, userApi } from './client'
import { currentUserToken, isMemberView } from '../utils/memberView'

export type PointsName = Partial<Record<string, string>>
export type EarningKind = 'order' | 'recharge' | 'commission' | 'first_order' | 'first_recharge'
  | 'review' | 'checkin' | 'group_buy' | 'enterprise' | 'lottery'
export interface EarningRule {
  enabled: boolean
  unit: number
  points: number
}
export interface CheckinResult {
  balance: number
  debt: number
  checked_in: boolean
  awarded: number
}
export interface PointsCampaign {
  id: number
  name: PointsName
  image_url?: string
  starts_at: string
  ends_at: string
  enabled: boolean
  status: 'active' | 'upcoming' | 'ended' | 'sold_out' | 'paused'
  cost: number
  per_user_limit: number
  claimed: number
  remaining_stock: number
  total_stock: number
  version: number
}
export interface PointsSummary {
  enabled: boolean
  registration_enabled: boolean
  registration_points: number
  earning_rules?: Partial<Record<EarningKind, EarningRule>>
  checked_in?: boolean
  debt?: number
  balance?: number
  has_history?: boolean
  registration_awarded?: boolean
  verified?: boolean
  campaigns: PointsCampaign[]
}
export interface PointsCard {
  id: number
  campaign_id: number
  name: PointsName
  cost: number
  created_at: string
}
export interface PointsEntry {
  id: number
  campaign_id: number
  name: PointsName
  kind: 'registration' | 'backfill' | 'redeem' | EarningKind | 'adjustment'
  source_kind?: EarningKind
  source_id?: number
  amount: number
  balance: number
  created_at: string
}
export interface RedemptionRequest { quantity: number; version: number; request_id: string }
export interface RedemptionResult { balance: number; quantity: number; spent: number; card_ids: number[] }
interface Page<T> { items: T[]; total: number }

const privateOptions = { sensitiveBody: true, silentBusinessError: true }
const data = async <T>(request: Promise<{ data: { data: T } }>): Promise<T> => (await request).data.data
const member = (token: string) => {
  if (!token || token !== currentUserToken()) throw new Error('Inactive points session')
  return { ...privateOptions, authToken: token }
}
const owner = (token: string) => {
  if (isMemberView()) throw new Error('Read-only points session')
  return member(token)
}

export const pointsAPI = {
  summary: (token: string) => data<PointsSummary>(token || isMemberView()
    ? userApi.get('/points', member(token))
    : api.get('/public/points', privateOptions)),
  cards: (token: string, page: number, page_size: number) =>
    data<Page<PointsCard>>(userApi.get('/points/redemptions', { ...member(token), params: { page, page_size } })),
  ledger: (token: string, page: number, page_size: number) =>
    data<Page<PointsEntry>>(userApi.get('/points/ledger', { ...member(token), params: { page, page_size } })),
  checkin: (token: string) => data<CheckinResult>(userApi.post('/points/checkin', {}, owner(token))),
  redeem: (token: string, id: number, request: RedemptionRequest) =>
    data<RedemptionResult>(userApi.post(`/points/campaigns/${id}/redeem`, request, owner(token))),
  reveal: (token: string, id: number) =>
    data<{ code: string }>(userApi.post(`/points/redemptions/${id}/reveal`, {}, owner(token))),
}
