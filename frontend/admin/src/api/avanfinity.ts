import { api } from './client'
import type { SimulationAction, SimulationStage } from '../../../shared/avanfinitySimulation'

export interface Quote {
  plan: string
  country: string
  currency: string
  amount_usd: string
}

export interface Selection {
  code: string
  active: boolean
  direct_markup_percent: string | null
}

export interface SimSku extends Selection {
  available: boolean
  quote: Quote
  price: { sale_cny: string; cost_cny: string; debit_usd: string }
}

export interface ProductInput {
  id: number
  version: number
  config_version: number
  title: string
  pricing: { percent: string; max_markup: string }
  skus: Selection[]
}

export interface SimProduct extends Omit<ProductInput, 'config_version' | 'skus'> {
  skus: SimSku[]
}

export interface SimOrder {
  order_no: string
  child_no: string
  checkout_key: string
  title: string
  buyer: string
  scenario: string
  version: number
  stage: SimulationStage
  reason: string
  sku: SimSku
  client_request_id?: string
  evidence?: {
    id: string
    operationStatus: string
    payment: { status: string; targetConfirmed: boolean }
  }
}

export interface SimState {
  mode: 'mock'
  fulfillment_type: 'avanfinity'
  live_writes_enabled: false
  sales_enabled: false
  config: {
    version: number
    enabled: boolean
    synced_at: string | null
    budget_usd: string
    held_usd: string
    spent_usd: string
    catalog: string
  }
  fresh: boolean
  options: Quote[]
  products: SimProduct[]
  orders: SimOrder[]
}

const root = '/admin/avanfinity'
export const simulator = {
  async read(): Promise<SimState> {
    const { data } = await api.get(root + '/catalog')
    const result = data.data as SimState
    if (result.mode !== 'mock' || result.fulfillment_type !== 'avanfinity' ||
        result.live_writes_enabled !== false || result.sales_enabled !== false) {
      throw new Error('invalid simulation')
    }
    return result
  },
  configure: (version: number, enabled: boolean, budget_usd: string) =>
    api.put(root + '/config', { version, enabled, budget_usd }),
  sync: (version: number, catalog: string) => api.post(root + '/catalog/sync', { version, catalog }),
  async product(payload: ProductInput, preview: boolean): Promise<SimProduct> {
    const { data } = await api.post(root + (preview ? '/products/preview' : '/products/save'), payload)
    return data.data
  },
  create: (payload: { product_id: number; product_version: number; code: string; scenario: string; buyer: string; checkout_key: string }) =>
    api.post(root + '/simulation/orders', payload),
  advance: (order: SimOrder, action: SimulationAction) =>
    api.post(root + '/simulation/advance', { checkout_key: order.checkout_key, version: order.version, action }),
}
