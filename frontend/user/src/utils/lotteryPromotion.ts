import type { LotteryPrizePublic, LotteryPublicCampaign } from '../api/lottery'

// Slots advance clockwise. The page and the poster share the same layout.
export const lotteryGrid = [0, 1, 2, 7, null, 3, 6, 5, 4] as const

export function lotteryPromotion(
  campaign: LotteryPublicCampaign,
  origin: string,
  brand: string,
  localized: (text?: Record<string, string>) => string,
  t: (key: string) => string,
) {
  // Both guests and members land on the active public campaign. Never share
  // query parameters, invitation hashes, winner details or the member record.
  const url = new URL('/lottery', origin)
  const prizes = new Map(campaign.prizes?.map(prize => [prize.slot_index, prize]))
  return {
    url: url.href,
    host: url.host,
    brand: brand.trim() || url.host,
    title: localized(campaign.title) || t('lottery.navLabel'),
    subtitle: localized(campaign.subtitle),
    action: t('lottery.drawButton'),
    scan: t('lottery.posterScan'),
    note: t('lottery.posterNote'),
    cells: lotteryGrid.map(slot => {
      if (slot === null) return null
      const prize = prizes.get(slot)
      if (!prize) return undefined
      return {
        type: prize.prize_type,
        label: localized(prize.name) || t('lottery.prizeTypes.' + prize.prize_type),
        soldOut: !prize.in_stock,
        badge: !prize.in_stock ? t('lottery.soldOut') : prize.is_highlight ? t('lottery.grandBadge') : '',
      }
    }),
  }
}

export type LotteryPromotion = ReturnType<typeof lotteryPromotion>
export type LotteryArt = Record<LotteryPrizePublic['prize_type'], string>
