import { api, type ApiResponse } from './client'

export type ReviewStatus = 'pending' | 'published' | 'returned' | 'rating'

export interface Review {
  id: number
  product_id: number
  product_title: string
  order_id: number
  order_no: string
  alias: string
  sku_label: string
  rating: number
  tags: string[]
  content: string
  status: ReviewStatus
  reason?: string
  reply?: string
  reward_granted: boolean
  version: number
  updated_at: string
}

export interface ReviewStats {
  pending: number
  low: number
  low_rating: number
}

export interface ReviewSettings {
  enabled: boolean
  guest_enabled: boolean
  allow_edit: boolean
  review_days: number
  moderation: 'manual' | 'auto'
  max_length: number
  low_rating: number
  reward_enabled: boolean
  reward_chances: number
}

const base = '/admin/reviews'
const settings = '/admin/settings/reviews'

export const reviewAPI = {
  list: async (params: {
    page: number
    page_size: number
    status?: ReviewStatus
    low?: boolean
    product_id?: number
    order_no?: string
  }): Promise<ApiResponse<Review[]>> => (await api.get(base, { params })).data,
  stats: async (): Promise<ReviewStats> => (await api.get('/admin/review-stats')).data.data,
  moderate: (id: number, action: 'approve' | 'return', reason: string, version: number) =>
    api.post(base + '/' + id + '/moderate', { action, reason, version }),
  reply: (id: number, reply: string, version: number) =>
    api.post(base + '/' + id + '/reply', { reply, version }),
  settings: async (): Promise<ReviewSettings> => (await api.get(settings)).data.data,
  saveSettings: async (data: ReviewSettings): Promise<ReviewSettings> => (await api.put(settings, data)).data.data,
}
