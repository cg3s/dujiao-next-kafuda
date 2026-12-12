import type { Directive } from 'vue'

export type IconTone = 'mono-dark' | 'mono-light' | 'transparent-color' | 'opaque'

const SAMPLE_SIZE = 32
const TRANSPARENT_ALPHA_MAX = 20
const VISIBLE_ALPHA_MIN = 40
const SOLID_ALPHA_MIN = 120
const MAX_CHROMA_FOR_MONO = 28

const toneCache = new Map<string, IconTone>()

/**
 * Pure pixel classifier for a sampled RGBA buffer (e.g. 32x32 offscreen canvas).
 *
 * - Transparent background + monochrome dark foreground  -> 'mono-dark'
 * - Transparent background + monochrome light foreground -> 'mono-light'
 * - Transparent background + colorful foreground         -> 'transparent-color'
 * - Solid / opaque background or mixed B&W badge         -> 'opaque'
 */
export function classifyIconPixels(
  data: ArrayLike<number>,
  width = SAMPLE_SIZE,
  height = SAMPLE_SIZE,
): IconTone {
  const totalPixels = Math.floor(data.length / 4)
  if (totalPixels <= 0) return 'opaque'

  let transparentCount = 0
  let borderPixels = 0
  let borderTransparent = 0

  let visibleCount = 0
  let lowChromaVisible = 0

  let solidCount = 0
  let solidDark = 0
  let solidLight = 0

  let fallbackDark = 0
  let fallbackLight = 0

  const hasGrid = width > 0 && height > 0 && width * height === totalPixels

  for (let i = 0; i < totalPixels; i++) {
    const offset = i * 4
    const r = data[offset] ?? 0
    const g = data[offset + 1] ?? 0
    const b = data[offset + 2] ?? 0
    const a = data[offset + 3] ?? 0

    const isBorder = hasGrid
      ? (() => {
          const x = i % width
          const y = Math.floor(i / width)
          return x === 0 || y === 0 || x === width - 1 || y === height - 1
        })()
      : false

    if (isBorder) borderPixels++

    if (a < TRANSPARENT_ALPHA_MAX) {
      transparentCount++
      if (isBorder) borderTransparent++
      continue
    }

    if (a < VISIBLE_ALPHA_MIN) continue

    visibleCount++
    const maxC = Math.max(r, g, b)
    const minC = Math.min(r, g, b)
    if (maxC - minC <= MAX_CHROMA_FOR_MONO) {
      lowChromaVisible++
    }

    const lum = 0.299 * r + 0.587 * g + 0.114 * b
    if (lum <= 95) fallbackDark++
    else if (lum >= 160) fallbackLight++

    if (a >= SOLID_ALPHA_MIN) {
      solidCount++
      if (lum <= 95) solidDark++
      else if (lum >= 160) solidLight++
    }
  }

  if (visibleCount === 0) return 'opaque'

  const transparentRatio = transparentCount / totalPixels
  const borderTransparentRatio = borderPixels > 0 ? borderTransparent / borderPixels : 0
  const hasTransparentBg = transparentRatio >= 0.12 || borderTransparentRatio >= 0.35

  if (!hasTransparentBg) {
    return 'opaque'
  }

  const lowChromaRatio = lowChromaVisible / visibleCount
  if (lowChromaRatio < 0.9) {
    return 'transparent-color'
  }

  const sampleBase = solidCount >= 8 ? solidCount : visibleCount
  const darkRatio = (solidCount >= 8 ? solidDark : fallbackDark) / sampleBase
  const lightRatio = (solidCount >= 8 ? solidLight : fallbackLight) / sampleBase

  // Guard against solid B&W badges (e.g. black rounded square with white glyph or vice versa)
  // which contain both significant dark and light areas even with transparent rounded corners.
  if (darkRatio >= 0.85 && lightRatio <= 0.08) {
    return 'mono-dark'
  }
  if (lightRatio >= 0.85 && darkRatio <= 0.08) {
    return 'mono-light'
  }

  return 'opaque'
}

/**
 * Analyzes an already-loaded HTMLImageElement via a 32x32 offscreen canvas and
 * caches the detected tone by image URL. Fails gracefully to 'opaque' for
 * cross-origin tainted canvases or unsupported environments.
 */
export function detectImageIconTone(img: HTMLImageElement | null | undefined): IconTone {
  if (!img || !img.complete || img.naturalWidth <= 0 || img.naturalHeight <= 0) {
    return 'opaque'
  }
  const cacheKey = img.currentSrc || img.src || ''
  if (cacheKey && toneCache.has(cacheKey)) {
    return toneCache.get(cacheKey)!
  }
  if (typeof document === 'undefined') {
    return 'opaque'
  }
  try {
    const canvas = document.createElement('canvas')
    canvas.width = SAMPLE_SIZE
    canvas.height = SAMPLE_SIZE
    const ctx = canvas.getContext('2d', { willReadFrequently: true })
    if (!ctx) return 'opaque'

    ctx.clearRect(0, 0, SAMPLE_SIZE, SAMPLE_SIZE)
    ctx.drawImage(img, 0, 0, SAMPLE_SIZE, SAMPLE_SIZE)
    const { data } = ctx.getImageData(0, 0, SAMPLE_SIZE, SAMPLE_SIZE)
    const tone = classifyIconPixels(data, SAMPLE_SIZE, SAMPLE_SIZE)
    if (cacheKey) toneCache.set(cacheKey, tone)
    return tone
  } catch {
    // Cross-origin image without CORS headers or unavailable canvas readback.
    if (cacheKey) toneCache.set(cacheKey, 'opaque')
    return 'opaque'
  }
}

export function getCachedIconTone(src: string | null | undefined): IconTone | undefined {
  const key = String(src || '').trim()
  return key ? toneCache.get(key) : undefined
}

export function clearIconToneCache(): void {
  toneCache.clear()
}

export function applyAdaptiveIconClasses(img: HTMLImageElement, tone: IconTone): void {
  img.classList.toggle('is-mono-dark', tone === 'mono-dark')
  img.classList.toggle('is-mono-light', tone === 'mono-light')
  img.dataset.iconTone = tone
}

export function clearAdaptiveIconClasses(img: HTMLImageElement): void {
  img.classList.remove('is-mono-dark', 'is-mono-light')
  delete img.dataset.iconTone
}

interface AdaptiveIconState {
  lastSrc: string
  onLoad: () => void
  onError: () => void
}

const elementStates = new WeakMap<HTMLImageElement, AdaptiveIconState>()

function syncElement(el: HTMLImageElement, enabled: boolean): void {
  if (!enabled) {
    clearAdaptiveIconClasses(el)
    return
  }
  if (el.complete && el.naturalWidth > 0) {
    const tone = detectImageIconTone(el)
    applyAdaptiveIconClasses(el, tone)
  }
}

/**
 * Vue directive `v-adaptive-icon`: inspects loaded <img> pixels via a 32x32
 * offscreen canvas and applies `.is-mono-dark` / `.is-mono-light` automatically
 * so monochrome transparent icons stay legible across light and dark themes.
 * Pass `v-adaptive-icon="false"` to opt out.
 */
export const adaptiveIconDirective: Directive<HTMLImageElement, boolean | undefined> = {
  mounted(el, binding) {
    if (!(el instanceof HTMLImageElement)) return
    const enabled = binding.value !== false
    const onLoad = () => {
      const currentEnabled = elementStates.get(el) ? true : false
      if (!currentEnabled) return
      const tone = detectImageIconTone(el)
      applyAdaptiveIconClasses(el, tone)
    }
    const onError = () => {
      clearAdaptiveIconClasses(el)
    }
    elementStates.set(el, { lastSrc: el.getAttribute('src') || '', onLoad, onError })
    if (enabled) {
      el.addEventListener('load', onLoad)
      el.addEventListener('error', onError)
      syncElement(el, true)
    }
  },
  updated(el, binding) {
    if (!(el instanceof HTMLImageElement)) return
    const enabled = binding.value !== false
    const state = elementStates.get(el)
    const nextSrc = el.getAttribute('src') || ''
    if (!enabled) {
      if (state) {
        el.removeEventListener('load', state.onLoad)
        el.removeEventListener('error', state.onError)
      }
      clearAdaptiveIconClasses(el)
      return
    }
    if (state) {
      el.removeEventListener('load', state.onLoad)
      el.removeEventListener('error', state.onError)
      el.addEventListener('load', state.onLoad)
      el.addEventListener('error', state.onError)
      if (state.lastSrc !== nextSrc) {
        state.lastSrc = nextSrc
        clearAdaptiveIconClasses(el)
      }
    }
    syncElement(el, true)
  },
  unmounted(el) {
    if (!(el instanceof HTMLImageElement)) return
    const state = elementStates.get(el)
    if (state) {
      el.removeEventListener('load', state.onLoad)
      el.removeEventListener('error', state.onError)
      elementStates.delete(el)
    }
  },
}
