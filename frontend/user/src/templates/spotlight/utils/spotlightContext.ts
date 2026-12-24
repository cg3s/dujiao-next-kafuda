import type { ComputedRef, InjectionKey } from 'vue'
import type { RebateBarFeed } from '../../../composables/useRebateBar'

export interface SpotlightHeaderSwitcherItem {
  id: number | string
  slug: string
  title: string
  image: string
  monogram: string
}

export interface SpotlightHeaderShowcaseState {
  active: boolean
  items: SpotlightHeaderSwitcherItem[]
  selectedSlug: string
  hasMore: boolean
  hiddenCount: number
  onSelect: ((slug: string) => void) | null
}

export const SPOTLIGHT_HEADER_SHOWCASE_KEY: InjectionKey<SpotlightHeaderShowcaseState> =
  Symbol('spotlight-header-showcase')

export const SPOTLIGHT_REBATE_FEED_KEY: InjectionKey<ComputedRef<RebateBarFeed | null>> = Symbol('spotlight-rebate-feed')
