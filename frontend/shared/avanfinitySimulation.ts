export type SimulationStage = 'pending_payment' | 'awaiting_authorization' | 'processing' | 'manual_review' | 'declined' | 'completed' | 'refunded'
export type SimulationAction = 'pay' | 'confirm' | 'query' | 'reconcile' | 'refund'

export interface SimulationPreview {
  mode: 'mock'
  title: string
  plan: string
  buyer: 'member' | 'guest'
  country: string
  order_no: string
  sale_cny: string
  stage: SimulationStage
  reason: string
  version: number
  completed_at?: string
}

export function simulationActions(stage: SimulationStage, reason: string): SimulationAction[] {
  switch (stage) {
    case 'pending_payment': return ['pay']
    case 'awaiting_authorization': return ['confirm', 'refund']
    case 'processing': return ['query']
    case 'manual_review': return reason === 'timeout' ? ['query'] : ['reconcile']
    case 'declined': return ['refund']
    default: return []
  }
}

export const simulationKeyPattern = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/
