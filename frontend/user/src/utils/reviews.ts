import type { PointsSummary } from '../api/points'
import type { ReviewItem } from '../api/review'
import { pointsName } from './points.ts'
import { ticketTextError } from './ticket.ts'

export const reviewGroups = ['plus', 'pro', 'codex'] as const
export type ReviewGroup = typeof reviewGroups[number]
export const maxTags = 3
export const AI_WEIGHT_MIN_CHARS = 15
export const reviewTags = {
  positive: ['fast', 'clear', 'helpful', 'value'],
  issues: ['slow', 'unclear', 'invoice', 'support'],
}

export interface ReviewPointsIncentive {
  points: number
  balance: number
  targetGift?: {
    name: string
    cost: number
  }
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

export function resolveReviewPointsIncentive(
  summary: PointsSummary | undefined,
  locale: string,
): ReviewPointsIncentive | null {
  if (!summary?.enabled) return null
  const rule = summary.earning_rules?.review
  if (!rule?.enabled || !Number.isSafeInteger(rule.points) || rule.points < 1) return null
  const candidates = (summary.campaigns || [])
    .filter(c => c.enabled && c.status === 'active' && c.remaining_stock > 0 && c.cost > 0)
    .sort((a, b) => a.cost - b.cost)
  const cheapest = candidates[0]
  const giftName = cheapest ? pointsName(cheapest.name, locale) : ''
  return {
    points: rule.points,
    balance: Number.isFinite(summary.balance) ? Math.max(0, Number(summary.balance)) : 0,
    targetGift: cheapest && giftName ? { name: giftName, cost: cheapest.cost } : undefined,
  }
}

export function reviewQualifiesForPoints(draft: Pick<ReviewDraft, 'rating' | 'tags' | 'content'>): boolean {
  return draft.rating > 0 && (draft.tags.length > 0 || draft.content.trim().length > 0)
}

export function reviewQualifiesForAiWeight(draft: Pick<ReviewDraft, 'rating' | 'content'>): boolean {
  return draft.rating > 0 && Array.from(draft.content.trim()).length >= AI_WEIGHT_MIN_CHARS
}

export function reviewRemainingAiChars(content: string): number {
  return Math.max(0, AI_WEIGHT_MIN_CHARS - Array.from(content.trim()).length)
}
