import { api, userApi } from './client'

export interface LotteryEntry {
  campaign_id: number
  show_entry: boolean
  ends_at?: string | null
  remaining_chances: number
  order_chances: number
}

export interface LotteryPrizePublic {
  id: number
  slot_index: number
  name: Record<string, string>
  subtitle?: Record<string, string>
  icon_url?: string
  prize_type: 'wallet_balance' | 'coupon' | 'cdk' | 'thanks'
  reward_amount: string
  coupon_type?: 'fixed' | 'percent'
  coupon_min_amount?: string
  coupon_valid_days?: number
  is_highlight: boolean
  in_stock: boolean
}

export interface LotteryWinnerTickerItem {
  record_no: string
  masked_user: string
  prize_id?: number
  prize_name: Record<string, string>
  prize_type: string
  reward_amount: string
  reward_currency: string
  coupon_type?: 'fixed' | 'percent' | string
  is_highlight?: boolean
  created_at: string
}

export interface LotteryWinnerSummary {
  total_count: number
  highlight_count: number
  by_prize_type?: Record<string, number>
}

export interface LotteryRecordItem {
  id: number
  record_no: string
  campaign_id: number
  prize_id: number
  slot_index: number
  prize_name: Record<string, string>
  prize_type: 'wallet_balance' | 'coupon' | 'cdk' | 'thanks'
  reward_amount: string
  reward_currency: string
  reward_code?: string
  status: string
  created_at: string
}

export const lotteryGrantSourceKey = (source: string) =>
  source === 'review' ? 'lottery.grantSourceReview' : source === 'order' ? 'lottery.grantSourceOrder' : 'lottery.grantSourceAdmin'

export interface LotteryGrantItem {
  id: number
  campaign_id: number
  source: 'order' | 'admin' | 'review'
  source_ref: string
  total_chances: number
  used_chances: number
  revoked_chances: number
  remark?: string
  expires_at?: string | null
  created_at: string
}

export interface LotteryPublicCampaign {
  id: number
  slug: string
  title: Record<string, string>
  subtitle?: Record<string, string>
  rules?: Record<string, string>
  banner_url?: string
  status: string
  starts_at?: string | null
  ends_at?: string | null
  min_order_amount: string
  chances_per_order: number
  order_step_amount: string
  max_chances_per_order: number
  daily_draw_limit: number
  total_draw_limit: number
  guarantee_after: number
  show_entry: boolean
  currency: string
  prizes: LotteryPrizePublic[]
  recent_winners: LotteryWinnerTickerItem[]
  winner_summary?: LotteryWinnerSummary
}

export interface LotteryUserCampaign extends LotteryPublicCampaign {
  remaining_chances: number
  today_draws: number
  total_draws: number
  my_recent_records: LotteryRecordItem[]
}

export interface LotteryDrawResult {
  record: LotteryRecordItem
  slot_index: number
  remaining_chances: number
  today_draws: number
  total_draws: number
}

export const lotteryAPI = {
  // A background badge lookup must not redirect a shopper away from checkout
  // when their session expires. The member endpoint still requires authentication.
  async getEntry(token: string, orderNo?: string): Promise<LotteryEntry | null> {
    const response = token
      ? await api.get('/lottery/entry', {
          headers: { Authorization: `Bearer ${token}` },
          params: { order_no: orderNo || undefined },
          silentBusinessError: true,
        })
      : await api.get('/public/lottery/entry', { silentBusinessError: true })
    return response.data?.data ?? null
  },
  getActive: () => api.get('/public/lottery/active'),
  listPublicWinners: (params?: {
    campaign_id?: number
    prize_type?: string
    highlight_only?: boolean
    page?: number
    page_size?: number
  }) => api.get('/public/lottery/winners', { params }),
  getUserCampaign: (id: number | 'active' = 'active') => userApi.get(`/lottery/campaigns/${id}`),
  draw: (campaignId: number, idempotencyKey: string) =>
    userApi.post(`/lottery/campaigns/${campaignId}/draw`, {}, {
      headers: { 'Idempotency-Key': idempotencyKey },
    }),
  listRecords: (params?: { campaign_id?: number; page?: number; page_size?: number }) =>
    userApi.get('/lottery/records', { params }),
  listGrants: (params?: { campaign_id?: number; page?: number; page_size?: number }) =>
    userApi.get('/lottery/grants', { params }),
}
