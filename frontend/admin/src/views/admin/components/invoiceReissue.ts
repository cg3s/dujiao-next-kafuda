import type { AdminPaymentChannel } from '@/api/types'

export interface InvoiceReissueSiteConfig {
  enabled: boolean
  premium: number
  premiumMaxAmount: number
  normal: number
  special: number
  minimum: number
}

export const readInvoiceReissueConfig = (raw: unknown): InvoiceReissueSiteConfig | undefined => {
  if (!raw || typeof raw !== 'object') return
  const invoice = raw as Record<string, unknown>
  const normal = Number(invoice.surcharge_rate_percent ?? 10)
  return {
    enabled: invoice.enabled === true,
    premium: Number(invoice.premium_rate_percent ?? 0),
    premiumMaxAmount: Number(invoice.premium_max_amount ?? 0),
    normal,
    special: Number(invoice.special_surcharge_rate_percent ?? normal),
    minimum: Number(invoice.min_amount ?? 0),
  }
}

export const parsePaymentChannelIDs = (raw: string | number[] | null | undefined): number[] => {
  if (!raw) return []
  if (Array.isArray(raw)) return raw.filter((id) => Number.isFinite(id) && id > 0)
  if (typeof raw === 'string') {
    const trimmed = raw.trim()
    if (!trimmed || trimmed === '[]') return []
    try {
      const parsed = JSON.parse(trimmed)
      if (Array.isArray(parsed)) return parsed.filter((id: unknown) => typeof id === 'number' && id > 0)
    } catch { /* ignore */ }
  }
  return []
}

export const filterInvoiceReissueChannels = (channels: AdminPaymentChannel[]): AdminPaymentChannel[] =>
  channels.filter(channel =>
    channel.provider_type !== 'quefa'
    && channel.provider_type !== 'wallet'
    && (!channel.payment_types?.length || channel.payment_types.includes('order')))

export const resolveSelectedReissueChannels = (
  channels: AdminPaymentChannel[],
  custom: boolean,
  customChannelIDs: number[],
  inheritChannelIDs: number[] = [],
): AdminPaymentChannel[] => {
  const eligible = filterInvoiceReissueChannels(channels)
  const ids = custom ? customChannelIDs : inheritChannelIDs
  return eligible.filter(channel => (!custom && !ids.length) || ids.includes(channel.id))
}
