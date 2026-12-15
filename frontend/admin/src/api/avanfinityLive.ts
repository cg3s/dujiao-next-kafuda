import { api } from './client'

export interface LiveConnection {
  mode: 'read_only'
  version: number
  enabled: boolean
  configured: boolean
  readable: boolean
  key_ready: boolean
  app_id_suffix: string
  sales_enabled: false
  live_writes_enabled: false
  webhook: { path: string; enabled: boolean; configured: boolean; readable: boolean }
}

export type HookChange = { action: 'enable' | 'disable' | 'clear' }
  | { action: 'save' | 'replace'; webhook_secret: string }

export interface HookHistory {
  events: Array<{
    event_id: string
    topic: string
    order_id: string
    revision: number | null
    state: 'test' | 'unlinked' | 'pending' | 'working' | 'retry' | 'synced' | 'stale' | 'review'
    attempts: number
    received_at: string
  }>
  orders: Array<{ order: LiveOrder; synced_at: string }>
}

export interface LiveOrder {
  id: string
  revision: number
  plan: string
  status: string
  operationStatus: string
  payment: { status: string; targetConfirmed: boolean }
  processing: { active: boolean; status: string }
  updatedAt: string
}

interface Results {
  plans: {
    version: number
    plans: Array<{ key: string; currency: string; enabled: boolean; customerServiceFee: string;
      expectedAmountMinor: number | null; minAmountMinor: number | null; maxAmountMinor: number | null }>
    checkoutCountries: Array<{ country: string; currency: string }>
  }
  products: Array<{ productCode: string; openFee: string; rechargeRate: string; minAmount: string;
    maxAmount: string; canOpen: boolean | null; openAiBlocked: boolean | null;
    openaiDisabled: boolean | null; googleChatgptBlocked: boolean | null }>
  quotes: Array<{ plan: string; country: string; currency: string; amountMajor: string;
    amountUsd: string; observedAt: string; fxDate: string }>
  balance: { balance: string; totalBalance: string; riskLockedBalance: string; retryReservedBalance: string }
  orders: { total: number; list: LiveOrder[] }
  order: LiveOrder
}

export type Resource = keyof Results
export type LiveSnapshot = { [K in Resource]: { resource: K; as_of: string; data: Results[K] } }[Resource]
const root = '/admin/avanfinity/live/'
export const isOrderID = (value: string) => /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value)
  && value !== '00000000-0000-0000-0000-000000000000'

export const merchant = {
  async config(): Promise<LiveConnection> {
    const { data } = await api.get(root + 'config')
    const value = data.data as LiveConnection
    if (value.mode !== 'read_only' || value.sales_enabled !== false || value.live_writes_enabled !== false) {
      throw new Error('invalid merchant mode')
    }
    return value
  },
  access: (version: number, enabled: boolean) => api.put(root + 'config', { version, enabled }),
  hook: (version: number, change: HookChange) => api.put(root + 'webhook', { version, ...change }),
  async history(version: number): Promise<HookHistory> {
    const { data } = await api.get(root + 'webhook/events', { params: { version } })
    return data.data
  },
  retry: (version: number, event_id: string) => api.post(root + 'webhook/retry', { version, event_id }),
  save: (version: number, replace: boolean, app_id: string, app_secret: string) =>
    api.put(root + 'credentials', { version, action: replace ? 'replace' : 'save', app_id, app_secret }),
  clear: (version: number) => api.put(root + 'credentials', { version, action: 'clear' }),
  async query(resource: Resource, version: number, page = 1, id = ''): Promise<LiveSnapshot> {
    if (resource === 'order' && !isOrderID(id)) throw new Error('invalid order ID')
    const path = resource === 'order' ? 'orders/' + id : resource
    const { data } = await api.get(root + path, { params: resource === 'orders' ? { version, page } : { version } })
    return { resource, as_of: data.data.as_of, data: data.data.data } as LiveSnapshot
  },
}
