import { api, userApi } from './client'
import { withGuestAuth } from './order'
import type { TicketScope } from './ticket'
import type { ReviewDraft, ReviewGroup } from '../utils/reviews'

export interface Review {
  id: number
  alias: string
  rating: number
  sku_label: string
  tags?: string[]
  content?: string
  reply?: string
  created_at: string
}

export interface ProductReviews {
  enabled: boolean
  average: number
  count: number
  distribution: number[]
  low_rating: number
  public_count: number
  groups: ReviewGroup[]
  items: Review[]
  total: number
}

export interface BuyerReview extends Review {
  status: 'rating' | 'pending' | 'published' | 'returned'
  version: number
  reason?: string
}

export interface ReviewItem {
  product_id: number
  title: Record<string, string>
  sku_label: string
  can_review: boolean
  review?: BuyerReview
}

export interface OrderReviews {
  enabled: boolean
  allow_edit: boolean
  max_length: number
  low_rating: number
  moderation: 'manual' | 'auto'
  reward_enabled: boolean
  reward_available: boolean
  reward_granted: boolean
  reward_chances: number
  items: ReviewItem[]
}

export async function getProductReviews(productId: number, page = 1, group?: ReviewGroup, low = false): Promise<ProductReviews> {
  const res = await api.get(`/public/products/${productId}/reviews`, {
    params: { page, page_size: 5, group, low: low || undefined }, silentBusinessError: true,
  })
  return res.data.data
}

// Guest credentials only travel in the same Authorization header used for order lookup.
export async function orderReviews(scope: TicketScope, input?: ReviewDraft): Promise<OrderReviews> {
  const path = `${scope.guest ? '/guest' : ''}/orders/${encodeURIComponent(scope.orderNo)}/reviews`
  const options = {
    ...(scope.guest ? withGuestAuth(scope.guest).options : {}),
    silentBusinessError: true,
    sensitiveBody: true,
  }
  const res = input
    ? await userApi.post(path, input, options)
    : scope.guest
      ? await userApi.post(path + '/query', {}, options)
      : await userApi.get(path, options)
  return res.data.data
}
