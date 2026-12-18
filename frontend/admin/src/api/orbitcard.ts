import { api } from './client'

export interface OrbitSettings {
  version: number
  mode: 'mock' | 'read_only'
  enabled: boolean
  detail_reconcile_enabled: boolean
}

export interface OrbitConfig extends OrbitSettings {
  read_ready: boolean
  detail_ready: boolean
  live_writes: false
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

interface Plan {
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

interface Product {
  product_code: string
  card_type: string
  network: string
  issuing_area: string
  remaining_open_card_num: number | null
  open_card_inventory_mode: string
  min_initial_amount: string | null
  min_retained_balance: string | null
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
export interface OrbitRegion { code: string; default: boolean }

export interface OrbitPricing {
  service_fee_usdt: string
  open_fee_usd: string
  funding_bps: number
  payment_bps: number
  shares: number
  markup_percent: string
}

export interface OrbitSKU {
  code: string
  service_code: string
  plan_type: string
  name: string
  region: string
  category: string
  seat_configuration?: string
  amount_usd?: string
  deposit_usd?: string
  subtotal_cny?: string
  payment_fee_cny?: string
  cost_cny?: string
  sale_cny?: string
  pricing: OrbitPricing
  available: boolean
}

export type Scenario = 'success' | 'captcha' | 'captcha_rotate' | 'timeout' | 'failed' | 'late_success' | 'fee_pending'
export type Buyer = 'member' | 'guest'
export interface SimOrder {
  id: number
  order_no: string
  child_no: string
  sku: OrbitSKU
  buyer: Buyer
  scenario: Scenario
  stage: string
  fee_status: string
  subscription_cancelled?: boolean | null
  card_id?: number
  delivered: boolean
  verification_round?: number
}
export interface OrbitState { version: number; skus: OrbitSKU[]; cart: string[]; orders: SimOrder[]; synced_at?: string }
export type Advance =
  | { action: 'sync' | 'recover' }
  | { action: 'price'; sku: string; pricing: OrbitPricing }
  | { action: 'add' | 'remove'; sku: string }
  | { action: 'checkout'; sku: string; scenario: Scenario; buyer: Buyer }
  | { action: 'authorize'; order_id: number; card_id: number }
  | { action: 'query' | 'verify' | 'pay' | 'refund' | 'reconcile'; order_id: number }

export type CardAction = 'create' | 'recharge' | 'refund' | 'freeze' | 'unfreeze' | 'delete'
export type CardScenario = 'success' | 'processing' | 'timeout' | 'failed'
export interface CardCommand {
  action: CardAction
  key: string
  scenario: CardScenario
  card_id?: number
  amount?: string
  quantity?: number
}
export interface CardBook {
  mode: 'mock'
  currency: string
  balance: string
  reserved: string
  fee_balance_usdt: string
  fee_reserved_usdt: string
  cards: Array<{id: number; status: string; balance: string; currency: string; held: string; operation_id: number; order_id: number}>
  operations: Array<{id: number; action: CardAction; card_id: number; amount: string; quantity: number; scenario: CardScenario; status: string; actor: number; approver: number; card_ids?: number[]}>
  flows: Array<{id: number; action: string; card_id: number; operation_id: number; order_id: number; amount: string; card_balance: string; balance: string; created_at: string}>
}

const root = '/admin/orbitcard'
const readConfig = (data: OrbitConfig) => {
  if (!['mock', 'read_only'].includes(data.mode) || data.live_writes !== false || data.sales_enabled !== false ||
      typeof data.enabled !== 'boolean' || !Number.isSafeInteger(data.version)) throw new Error('Invalid OrbitCard configuration')
  return data
}
const cardBook = (data: CardBook) => {
  if (data.mode !== 'mock') throw new Error('Invalid OrbitCard simulation')
  return data
}
const validCard = (id: number) => Number.isSafeInteger(id) && id > 0
const workspace = (state: OrbitState) => ({
  ...state, skus: state.skus ?? [], cart: state.cart ?? [], orders: state.orders ?? [],
})

export const orbit = {
  async snapshot<R extends 'balance' | 'plans' | 'products' | 'regions'>(version: number, resource: R, plan_type?: string) {
    const { data } = await api.get(root + '/snapshot', { params: { version, resource, plan_type } })
    type Data = { balance: OrbitBalance; plans: OrbitQueries['plans']; products: Product[]; regions: OrbitRegion[] }
    return data.data as { fetched_at: string; data: Data[R] }
  },
  async config(): Promise<OrbitConfig> {
    return readConfig((await api.get(root + '/config')).data.data)
  },
  async save({ enabled, mode, version, detail_reconcile_enabled }: OrbitSettings) {
    if (!enabled || mode !== 'read_only') detail_reconcile_enabled = false
    return readConfig((await api.put(root + '/config', { enabled, mode, version, detail_reconcile_enabled })).data.data)
  },
  async query(version: number, kind: Query, page = 1, card?: number, type?: FlowType): Promise<OrbitResult> {
    if (['flows', 'transactions'].includes(kind) && (!card || !validCard(card))) throw new Error('Invalid card')
    const params = ['orders', 'cards', 'flows', 'transactions'].includes(kind)
      ? { version, page, card_id: card, type } : { version }
    const { data } = await api.get(root + '/' + kind, { params })
    if (kind === 'plans') data.data.plans ??= []
    else if (kind !== 'balance') data.data.items ??= []
    return { kind, data: data.data } as OrbitResult
  },
  async regions(version: number, plan_type: string): Promise<Rows<OrbitRegion>> {
    const { data } = await api.get(root + '/regions', { params: { version, plan_type } })
    return { items: data.data.items ?? [] }
  },
  async card(version: number, id: number): Promise<Card> {
    if (!validCard(id)) throw new Error('Invalid card')
    const card = (await api.get(root + '/cards/' + id, { params: { version } })).data.data
    if (card?.card_id !== id) throw new Error('Card mismatch')
    return card
  },
  async verify(version: number, task_no: string): Promise<OrbitEvidence> {
    const { data } = await api.post(root + '/orders/verify', { task_no, confirmed: true }, { params: { version } })
    if (data.data?.task_no !== task_no) throw new Error('Order mismatch')
    return data.data
  },
  async simulation(): Promise<OrbitState> {
    return workspace((await api.get(root + '/simulation')).data.data)
  },
  async advance(version: number, command: Advance): Promise<OrbitState> {
    return workspace((await api.post(root + '/simulation/advance', { version, ...command })).data.data)
  },
  async book() {
    return cardBook((await api.get(root + '/cardsim')).data.data)
  },
  async request(command: CardCommand) {
    return cardBook((await api.post(root + '/cardsim/request', command)).data.data)
  },
  async review(id: number, action: 'approve' | 'reject' | 'verify') {
    const path = action === 'verify' ? '/cardsim/reconcile' : '/cardsim/approve'
    return cardBook((await api.post(root + path, { id, action })).data.data)
  },
}
