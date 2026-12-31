import { classifySpotlightOrderBucket, type SpotlightOrderBucket } from '../../spotlight/utils/spotlightShowcase.ts'

export const guestOrderBuckets = ['all', 'active', 'completed', 'closed'] as const

export function filterGuestOrders<T extends { order_no: string; status?: string }>(
  page: readonly T[], status: SpotlightOrderBucket, orderNumber: string,
) {
  const search = orderNumber.trim().toLowerCase()
  const counts = { all: page.length, active: 0, completed: 0, closed: 0 }
  const rows = page.filter(order => {
    const bucket = classifySpotlightOrderBucket(order.status)
    counts[bucket]++
    return (status === 'all' || bucket === status) && (!search || order.order_no.toLowerCase().includes(search))
  })
  return { counts, rows }
}
