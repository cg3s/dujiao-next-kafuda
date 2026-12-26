import { isHostedRechargeType } from './directPurchase.ts'
import { amountToCents } from './money.ts'

export type RefundPolicy = 'pending' | 'choose' | 'shop' | 'balance' | 'online' | 'split' | 'unknown'

export interface RefundProduct {
  fulfillment_type?: string
  payment_channel_ids?: unknown
}

interface PaymentChannel {
  id?: unknown
  provider_type?: unknown
  channel_type?: unknown
  name?: unknown
  is_active?: boolean
}

function provider(channel?: PaymentChannel | null) {
  return typeof channel?.provider_type === 'string' ? channel.provider_type.trim().toLowerCase() : ''
}

// Public channels may omit member-only methods. A missing ID must not turn a
// mixed product into a promise that all online payments return to their source.
export function productRefundPolicy(
  product: RefundProduct,
  channels: readonly PaymentChannel[] | undefined,
  walletOnly = false,
): RefundPolicy {
  const ids = product.payment_channel_ids
  if (walletOnly || !Array.isArray(ids) || !ids.length || !Array.isArray(channels)) return 'pending'
  let policy: RefundPolicy | undefined
  for (const id of ids) {
    if (!Number.isSafeInteger(id) || id <= 0) return 'pending'
    const channel = channels.find(ch => ch?.id === id)
    const type = provider(channel)
    if (!type || channel?.is_active === false) return 'pending'
    if (type === 'quefa' && !isHostedRechargeType(product.fulfillment_type)) return 'pending'
    const next = type === 'quefa' ? 'split' : 'shop'
    if (policy && next !== policy) return 'pending'
    policy = next
  }
  return policy ?? 'pending'
}

interface PaymentSelection {
  channel?: PaymentChannel | null
  requiresOnline: boolean
  walletCents: number
  payment?: { provider_type?: unknown; wallet_paid_amount?: unknown } | null
  orderWalletAmount?: unknown
}

export function paymentRefundPolicy(selection: PaymentSelection): RefundPolicy {
  const { channel, requiresOnline, walletCents, payment, orderWalletAmount } = selection
  // A created payment is authoritative, even if its channel was reconfigured.
  // Latest-payment responses omit wallet_paid_amount, which is on the order.
  if (!payment) {
    if (!requiresOnline) return walletCents > 0 ? 'balance' : 'unknown'
    if (!channel || channel.is_active === false) return 'choose'
  }
  const type = provider(payment ?? channel)
  if (!type) return 'unknown'
  if (type === 'wallet') return 'balance'
  if (type !== 'quefa') return 'shop'
  const wallet = payment ? amountToCents(payment.wallet_paid_amount ?? orderWalletAmount) : walletCents
  return wallet === 0 ? 'online' : 'split'
}

// Channel names are merchant-defined. Never echo a private provider label.
export function paymentMethodName(channel: PaymentChannel, t: (key: string) => string): string {
  const name = typeof channel.name === 'string' ? channel.name.trim() : ''
  if (name && !/quefa|托管代收|託管代收/i.test(name)) return name
  const type = String(channel.channel_type ?? '').toLowerCase()
  if (type === 'alipay' || type === 'usdt') return t(`payment.channelTypes.${type}`)
  return t('payment.onlinePayLabel')
}
