import { api } from './client'

export const languages = ['zh-CN', 'zh-TW', 'en-US'] as const
type Copy = Record<typeof languages[number], string>
export type CollectionMode = 'merchant' | 'platform_collect'
export const optionalTierSizes = [3, 4, 5] as const
export interface Tier {
  size: 2 | typeof optionalTierSizes[number]
  leader_reward: string
  member_reward: string
}

export interface Campaign {
  id: number
  applicant_id?: number
  approver_id?: number
  rule_version?: number
  version: number
  status: 'draft' | 'pending' | 'approved' | 'active' | 'paused' | 'ended'
  name: string
  names: Copy
  terms: Copy
  poster: Copy
  starts_at: string
  ends_at: string
  timezone: string
  mode: CollectionMode
  product_id: number
  sku_ids: number[]
  leader_reward: string
  member_reward: string
  profit_floor: string
  budget: string
  reserved: string
  spent: string
  open_hours: number
  invite_hours: number
  confirm_hours: number
  monthly_limit: number
  rollout_percent: number
  pilot_user_ids: number[]
  allow_public: boolean
  allow_discounts: boolean
  allow_existing_unpaid: boolean
  allow_existing_paid: boolean
  tiers: Tier[]
}

export const funnelStages = ['exposed', 'opened', 'shared', 'visitors', 'registered', 'paid', 'delivered', 'confirming', 'rewarded', 'refunded'] as const
export interface CampaignMetrics extends Record<typeof funnelStages[number], number> {
  eligible: number
  control: number
  attributed: number
  control_attributed: number
  repeat_7d: number
  repeat_30d: number
  lift_per_100: string | null
  acquisition_cost: string | null
  contribution: string | null
  spent: string
}

export type PreviewRules = Pick<Campaign, 'mode' | 'product_id' | 'sku_ids' | 'leader_reward' | 'member_reward' | 'profit_floor' | 'budget' | 'tiers'>

export interface OrderReactivation extends Pick<Campaign, 'name' | 'invite_hours' | 'allow_existing_unpaid' | 'allow_existing_paid' | 'leader_reward' | 'member_reward'> {
  order_id: number
  group_id: string
  version: number
  campaign_id: number
  rule_version: number
  previous_rule_version: number
  previous_reserved: string
  reserve_per_group: string
  public: boolean
  size: number
}

export interface Preview {
  max_groups: number
  reserve_per_group: string
  items: {
    sku_id: number
    price: string
    cost: string
    cost_source: string
    cost_at: string
    eligible: boolean
    reason: string
    outcomes: {
      size: number
      leader_reward: string
      member_reward: string
      total_reward: string
      profit: string
      average_profit: string
      shortfall: string
    }[]
  }[]
}

export const flags = ['enabled', 'mine_menu_enabled', 'quefa_enabled', 'payout_enabled', 'notify_enabled', 'public_enabled', 'tiers_enabled', 'frozen'] as const
export type Controls = Record<typeof flags[number], boolean> & { version: number }

export interface AuditEvent {
  action: string
  reason: string
  admin_id: number
  campaign_id: number
  group_id: string
  created_at: string
}

export const stages = ['open', 'reserved', 'payment_verifying', 'awaiting_delivery', 'confirming', 'review', 'rewarded', 'review_closed', 'expired', 'void'] as const
export const reviewReasons = [
  'MANUAL_REVIEW', 'ORDER_MISMATCH', 'MEMBER_MISMATCH', 'ACCOUNT_REVIEW', 'PAYMENT_VERIFYING',
  'PAYMENT_MISMATCH', 'FIRST_ORDER_REVIEW', 'LEADER_REFUND', 'DELIVERY_MISMATCH', 'DELIVERY_TIMEOUT', 'DUPLICATE_ACCOUNT',
  'WALLET_UNAVAILABLE', 'WALLET_MISMATCH', 'BUDGET_MISMATCH', 'MARGIN_LOW', 'POST_REWARD_DIFFERENCE',
] as const
export interface Group {
  id: string
  campaign_id: number
  name: string
  mode: CollectionMode
  status: typeof stages[number]
  size: number
  count: number
  expires_at: string
  confirm_at?: string
  reserved?: string
  spent?: string
  case_pending: boolean
  reason: string
  public: boolean
  created_at: string
  members: {
    role: string
    user_id?: number
    order_id?: number
    delivered_at?: string
    payment_id?: number
    order_no: string
    status: string
    amount?: string
    reward: string
    wallet_ref?: string
    commission?: string
    commission_amount?: string
    online?: string
    wallet?: string
    margin?: string
    upstream_margin?: string
    upstream_supply?: string
    upstream_paid_at?: string
    settled?: string | null
  }[]
  events: AuditEvent[]
}

export interface Action {
  title: string
  description: string
  path: string
  body: object
  method?: 'post' | 'put'
}

const base = '/admin/group-buys/'
export const groupBuys = {
  async list<T>(path: string, params: Record<string, unknown>): Promise<{ items: T[], total: number }> {
    const { data } = await api.get(base + path, { params })
    return { items: data.data.items ?? [], total: data.data.total }
  },
  async controls(): Promise<Controls> {
    return (await api.get(base + 'controls')).data.data
  },
  async campaign(id: number): Promise<Campaign> {
    return (await api.get(base + 'campaigns/' + id)).data.data
  },
  async metrics(id: number): Promise<CampaignMetrics> {
    return (await api.get(base + 'campaigns/' + id + '/metrics')).data.data
  },
  async group(id: string): Promise<Group> {
    return (await api.get(base + 'groups/' + encodeURIComponent(id))).data.data
  },
  async preview(id: number, version: number, rules?: PreviewRules): Promise<Preview> {
    return (await api.post(base + 'campaigns/' + id + '/preview', rules ? { version, rules } : { version },
      { headers: { 'Idempotency-Key': crypto.randomUUID() } })).data.data
  },
}

// 同一确认框内网络异常后重试沿用原键。更改金额、原因或版本后产生新的操作。
export function createGroupBuyWriter() {
  let previous = ''
  let key = ''
  return async (action: Action, reason: string) => {
    const { path, method = 'post' } = action
    const body = { ...action.body, reason: reason.trim() }
    const signature = JSON.stringify([method, path, body])
    if (signature !== previous) {
      key = crypto.randomUUID()
      previous = signature
    }
    const response = await api[method](base + path, body, { headers: { 'Idempotency-Key': key } })
    previous = ''
    return response.data.data
  }
}
