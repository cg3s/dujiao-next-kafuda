export type CardOffer = { code: string; network: string; min: number; max: number; restricted?: string[] }
export type CardAccount = { release_after: number; status: string; deposit: number; quota: number; version: number; reason?: string }
export type VirtualCard = {
  id: number; status: string; last4: string; balance: number; blocked: boolean; version: number
  basis: number; pending: string; service: string; appeal: boolean; last_spend: number; locked_until: number
}
export type CardState = {
  simulation:boolean; wallet:number; topup_bps:number; transfer_bps:number
  enabled: boolean; visible: boolean; paused: boolean; version: number
  account: CardAccount; agreement: string; deposit: number; open_fee: number; rate: number
  cards: VirtualCard[]
  products: CardOffer[] | null
  operations: { ref: string; kind: string; status: string; fen: number; amount:number }[]
  events: { id: number; action: string; amount: number; created_at: string }[]
}

export function issueTotal(cents: number, rate: number, fee: number) {
  if (![cents, rate, fee].every(Number.isSafeInteger) || cents < 1 || cents > 100_000_000 || rate < 10000 || rate > 200000 || fee < 0) return null
  return Math.ceil(cents * rate / 1_000_000) * 100 + fee
}

export function canIssue(state: CardState) {
  const a = state.account
  const active = state.cards.filter(card => !['failed', 'closed'].includes(card.status))
  return state.enabled && state.visible && !state.paused && a.status === 'approved'
    && a.deposit === state.deposit && active.length < a.quota
    && !active.some(card => card.blocked || card.status === 'opening') && !!state.products?.length
}
export function transferQuote(type:string, cents:number, state:CardState, card:VirtualCard):number|null {
  const load = type === 'recharge'
  const bps = load ? state.topup_bps : state.transfer_bps
  const rate = load ? state.rate : Math.min(71800, card.basis, state.rate)
  if (![bps, rate, cents].every(Number.isSafeInteger) || rate<10000 || rate>200000 || bps<0 || bps>=10000 || cents<0 || cents>50000) return null
  if (load) return cents<500 || cents+card.balance>50000 ? null : Math.ceil(cents*rate*(10000+bps)/10000000000)*100
  if (type==='refund' && (cents<1 || cents>card.balance-100)) return null
  if (type==='close' && cents!==card.balance) return null
  return Math.floor(cents*rate*(10000-bps)/100000000)
}
