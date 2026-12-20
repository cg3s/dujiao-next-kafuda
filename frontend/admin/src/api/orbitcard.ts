import { api } from './client'
import type { KafudaCatalogOption } from './admin'

export interface OrbitPricing {
  version: number
  sales_enabled: boolean
  card_product_code: string
  accounts_per_card: number
  service_fee_usdt: string
  open_card_fee: string
  recharge_fee_percent: string
  payment_fee_percent: string
}

export interface OrbitDirectCatalog {
  options: Array<KafudaCatalogOption & {
    quoted_amount?: string
    usd_cny?: number
    usdt_cny?: number
    usdt_estimated?: boolean
  }>
  pricing: OrbitPricing
  ready: boolean
  sales_effective: boolean
  synced_at?: string
  stale?: boolean
  fx_unavailable?: boolean
}

export interface OrbitSettings {
  version: number
  mode: 'production'
  enabled: boolean
  detail_reconcile_enabled: boolean
  card_operations_enabled: boolean
  allowed_actions: CardAction[]
  max_amount: string
}

interface OrbitSettingsInput extends OrbitSettings {
  api_key?: string
  api_secret?: string
  clear_credentials?: boolean
  confirm_card_operations?: boolean
}

export interface OrbitConfig extends OrbitSettings {
  credentials_configured: boolean
  key_ready: boolean
  read_ready: boolean
  detail_ready: boolean
  live_writes: boolean
  card_operations_ready: boolean
  sales_enabled: false
  blockers: string[]
}

export interface OrbitPanel {
  config: OrbitConfig
  busy: boolean
  can: (path: string, method?: 'GET' | 'POST' | 'PUT') => boolean
  run: (operation: () => Promise<void>) => Promise<void>
}

export interface OrbitBalance {
  available_balance: string | null
  frozen_balance: string | null
  total_balance: string | null
  pending_deposit_amount: string | null
  estimated_card_balance: string | null
  updated_at: string
}

export interface Plan {
  type: string
  name: string
  category: string
  service_code: string
  fee_configured: boolean
  service_fee: string | null
  requires_seat_quantity: boolean
  seat_configuration?: string
}

interface Card {
  card_id: number
  product_code: string
  status: string
  last_four: string
  balance: string | null
}

interface Summary {
  task_no: string
  client_order_no: string
  plan_type: string
  payment_region: string
  seat_configuration?: string
  service_code: string
  status: string
  stage?: string
  fee_status: string
  service_fee?: string
}

export interface OrbitEvidence {
  task_no: string
  outcome: string
  query_source?: string
  result_at?: string
  stage?: string
  subscription_cancelled?: boolean | null
  fee_status?: string
  payment?: { amount: number; currency: string }
}

export interface Product {
  product_code: string
  card_type: string
  network: string
  issuing_area: string
  remaining_open_card_num: number | null
  open_card_inventory_mode: string
  min_initial_amount: string | null
  min_retained_balance: string | null
  open_card_fee?: string | null
  recharge_fee?: string | null
  currency?: string
}

interface Transaction {
  transaction_id: string
  transaction_type: string
  status: string
  card_id: number
  authorization_amount: string | null
  authorization_currency: string
  settlement_amount: string | null
  settlement_currency: string
}

interface Flow {
  order_no: string
  status: string
  amount: string | null
  fee_amount: string | null
}

interface Rows<T> { items: T[] }
export interface OrbitQueries {
  balance: OrbitBalance
  products: Rows<Product>
  cards: Rows<Card>
  plans: { tier_name: string; enabled: boolean; plans: Plan[] }
  orders: Rows<Summary>
  transactions: Rows<Transaction>
  flows: Rows<Flow>
}

export type Query = keyof OrbitQueries
export type OrbitResult = { [K in Query]: { kind: K; data: OrbitQueries[K] } }[Query]
export type FlowType = 'recharge' | 'refund'
export interface OrbitRegion {
  code: string
  default: boolean
  quoted_amount?: string
  quoted_currency?: string
}
export interface OrbitCachePolicy {
  policy_version: number
  ttl_seconds: number
  refresh_interval_seconds: number
}
export interface OrbitCatalogCache extends OrbitCachePolicy {
  status: 'empty' | 'fresh' | 'stale' | 'partial' | 'failed'
  last_attempt_at?: string
  synced_at?: string
  expires_at?: string
  next_refresh_at?: string
  retry_at?: string
  refreshing: boolean
}
export interface OrbitSnapshot<T> { fetched_at: string; data: T }
export interface OrbitCatalog {
  cache?: OrbitCatalogCache
  plans: OrbitSnapshot<OrbitQueries['plans']> | null
  products: OrbitSnapshot<Product[]> | null
  regions: Record<string, OrbitSnapshot<OrbitRegion[]>>
  failed: { plans: boolean; products: boolean; regions: string[] }
}

export const cardActions = ['create', 'recharge', 'refund', 'freeze', 'unfreeze', 'delete'] as const
export type CardAction = typeof cardActions[number]
export type CardDecision = 'approve' | 'reject' | 'reconcile' | 'replay'

export interface CardRequest {
  action: CardAction
  request_id: string
  card_id?: number
  product_code?: string
  amount?: string
}

export interface CardOperation {
  id: number
  action: CardAction
  actor: number
  approver: number
  product_code: string
  card_id: number
  amount: string
  status: 'awaiting_approval' | 'rejected' | 'submitting' | 'uncertain' | 'processing' | 'succeeded' | 'failed'
  order_no: string
  fee_amount: string
  open_card_fee?: string
  recharge_fee?: string
  total_debit_amount: string
  credit_amount: string
  refunded_amount: string
  created_at: string
  updated_at: string
  next_check_at?: string
  can_reconcile: boolean
  can_approve: boolean
}
export interface CardPage { admin_id: number; items: CardOperation[] }

const root = '/admin/orbitcard'
const operations = root + '/card-operations'
const validID = (id: number) => Number.isSafeInteger(id) && id > 0
const readConfig = (data: OrbitConfig) => {
  // Never infer permissions from the connection switch or stale configuration.
  if (data.mode !== 'production' || data.sales_enabled !== false || !validID(data.version) ||
      typeof data.enabled !== 'boolean' || typeof data.live_writes !== 'boolean' ||
      typeof data.credentials_configured !== 'boolean' || typeof data.key_ready !== 'boolean' ||
      typeof data.read_ready !== 'boolean' || typeof data.detail_ready !== 'boolean' ||
      !Array.isArray(data.allowed_actions) || typeof data.max_amount !== 'string' ||
      typeof data.card_operations_enabled !== 'boolean' || typeof data.card_operations_ready !== 'boolean' ||
      (data.live_writes && !(data.enabled && data.read_ready && data.card_operations_enabled && data.card_operations_ready))) {
    throw new Error('Invalid OrbitCard configuration')
  }
  return { ...data, allowed_actions: cardActions.filter(a => data.allowed_actions?.includes(a)), blockers: data.blockers ?? [] }
}

export const orbit = {
  async directCatalog(): Promise<OrbitDirectCatalog> {
    return (await api.get(root + '/direct-catalog')).data.data
  },
  async savePricing(pricing: OrbitPricing): Promise<OrbitPricing> {
    return (await api.put(root + '/pricing', pricing)).data.data
  },
  async balanceSnapshot(version: number): Promise<OrbitSnapshot<OrbitBalance> | null> {
    const { data } = await api.get(root + '/snapshot', { params: { version, resource: 'balance', optional: 1 } })
    return data.data ?? null
  },
  async catalog(version: number): Promise<OrbitCatalog> {
    return (await api.get(root + '/catalog', { params: { version } })).data.data
  },
  async syncCatalog(version: number): Promise<OrbitCatalog> {
    return (await api.post(root + '/catalog/sync', { version })).data.data
  },
  async saveCatalogCache(version: number, policy: OrbitCachePolicy): Promise<OrbitCatalog> {
    const { policy_version, ttl_seconds, refresh_interval_seconds } = policy
    return (await api.put(root + '/catalog/cache', { version, policy_version, ttl_seconds, refresh_interval_seconds })).data.data
  },
  async config(): Promise<OrbitConfig> {
    return readConfig((await api.get(root + '/config')).data.data)
  },
  async save(input: OrbitSettingsInput) {
    const { enabled, version, detail_reconcile_enabled, card_operations_enabled, allowed_actions, max_amount } = input
    return readConfig((await api.put(root + '/config', {
      mode: 'production', enabled, version, allowed_actions, max_amount,
      detail_reconcile_enabled: enabled && detail_reconcile_enabled,
      card_operations_enabled: enabled && card_operations_enabled,
      ...(input.clear_credentials && { clear_credentials: true }),
      ...(input.api_key && input.api_secret && { api_key: input.api_key, api_secret: input.api_secret }),
      ...(input.confirm_card_operations && { confirm_card_operations: true }),
    })).data.data)
  },
  async query(version: number, kind: Query, page = 1, card?: number, type?: FlowType): Promise<OrbitResult> {
    if (['flows', 'transactions'].includes(kind) && (!card || !validID(card))) throw new Error('Invalid card')
    const params = ['orders', 'cards', 'flows', 'transactions'].includes(kind)
      ? { version, page, card_id: card, type } : { version }
    const { data } = await api.get(root + '/' + kind, { params })
    if (kind === 'plans') data.data.plans ??= []
    else if (kind !== 'balance') data.data.items ??= []
    return { kind, data: data.data } as OrbitResult
  },
  async card(version: number, id: number): Promise<Card> {
    if (!validID(id)) throw new Error('Invalid card')
    const card = (await api.get(root + '/cards/' + id, { params: { version } })).data.data
    if (card?.card_id !== id) throw new Error('Card mismatch')
    return card
  },
  async verify(version: number, task_no: string): Promise<OrbitEvidence> {
    const { data } = await api.post(root + '/orders/verify', { task_no, confirmed: true }, { params: { version } })
    if (data.data?.task_no !== task_no) throw new Error('Order mismatch')
    return data.data
  },
  async operations(version: number, page: number): Promise<CardPage> {
    const { data } = await api.get(operations, { params: { version, page } })
    if (!validID(data.data.admin_id)) throw new Error('Missing reviewer identity')
    return { admin_id: data.data.admin_id, items: data.data.items ?? [] }
  },
  async request(version: number, command: CardRequest): Promise<CardOperation> {
    const { data } = await api.post(operations, { version, ...command })
    if (!validID(data.data?.id) || data.data.action !== command.action) throw new Error('Request mismatch')
    return data.data
  },
  async review(version: number, id: number, decision: CardDecision): Promise<CardOperation> {
    if (!validID(id)) throw new Error('Invalid operation')
    const { data } = await api.post(`${operations}/${id}/${decision}`, { version, confirmed: true })
    if (data.data?.id !== id) throw new Error('Operation mismatch')
    return data.data
  },
}
