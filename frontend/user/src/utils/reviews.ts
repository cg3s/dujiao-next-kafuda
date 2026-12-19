import type { ReviewItem } from '../api/review'
import { ticketTextError } from './ticket.ts'

export const reviewGroups = ['plus', 'pro', 'codex'] as const
export type ReviewGroup = typeof reviewGroups[number]
export const maxTags = 3
export const reviewTags = {
  positive: ['fast', 'clear', 'helpful', 'value'],
  issues: ['slow', 'unclear', 'invoice', 'support'],
}

export interface ReviewDraft {
  product_id: number
  rating: number
  tags: string[]
  content: string
  version: number
}

export function reviewDraft(item: ReviewItem): ReviewDraft {
  const saved = item.review
  return {
    product_id: item.product_id, rating: saved?.rating ?? 0,
    tags: [...(saved?.tags || [])], content: saved?.content ?? '', version: saved?.version ?? 0,
  }
}

export function tagsForRating(rating: number, low: number) {
  return rating <= low ? reviewTags.issues : reviewTags.positive
}

export function selectRating(draft: ReviewDraft, rating: number, low: number) {
  draft.rating = rating
  draft.tags = draft.tags.filter(tag => tagsForRating(rating, low).includes(tag))
}

export function toggleTag(tags: string[], tag: string) {
  const idx = tags.indexOf(tag)
  if (idx >= 0) tags.splice(idx, 1)
  else if (tags.length < maxTags) tags.push(tag)
}

export function reviewTextError(content: string, limit: number) {
  if (Array.from(content).length > limit) return 'length'
  const personal = /[@＠<>]|https?:\/\/|www\.|DJ\d{6,}|(?:\d[ -]?){11}|(?:access|refresh|session)[_-]?token|[a-z0-9_-]{32,}/i
  if (personal.test(content) || ticketTextError(content, false) === 'sensitive') return 'sensitive'
  return ''
}
