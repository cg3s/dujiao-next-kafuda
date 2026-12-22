import type { AdminPaymentChannel } from '@/api/types'

export interface InvoiceReissueSiteConfig {
  enabled: boolean
  normal: number
  special: number
  minimum: number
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
