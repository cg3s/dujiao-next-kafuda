import type { Directive } from 'vue'

export type IconTone = 'mono-dark' | 'mono-light' | 'transparent-color' | 'opaque'

export interface IconColorProfile {
  tone: IconTone
  /** Average RGB of visible pixels (useful for transparent-color icons) */
  r: number
  g: number
  b: number
  hue: number
  saturation: number
  luminance: number
}

const SAMPLE_SIZE = 32
const TRANSPARENT_ALPHA_MAX = 20
const VISIBLE_ALPHA_MIN = 40
const SOLID_ALPHA_MIN = 120
const MAX_CHROMA_FOR_MONO = 28

const profileCache = new Map<string, IconColorProfile>()

function srgbToLinear(channel: number): number {
  const s = Math.max(0, Math.min(255, channel)) / 255
  return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4)
}

function relativeLuminance(r: number, g: number, b: number): number {
  return 0.2126 * srgbToLinear(r) + 0.7152 * srgbToLinear(g) + 0.0722 * srgbToLinear(b)
}

function hueDegrees(r: number, g: number, b: number): number {
  const max = Math.max(r, g, b)
  const chroma = max - Math.min(r, g, b)
  if (!chroma) return 0
  const sector = max === r ? (g - b) / chroma : max === g ? (b - r) / chroma + 2 : (r - g) / chroma + 4
  return (sector * 60 + 360) % 360
}

function parseHexRgb(hex: string | null | undefined): { r: number; g: number; b: number } | null {
  const cleaned = String(hex || '').trim().replace(/^#/, '')
  if (!/^[0-9a-f]{6}$/i.test(cleaned)) return null
  return {
    r: parseInt(cleaned.slice(0, 2), 16),
    g: parseInt(cleaned.slice(2, 4), 16),
    b: parseInt(cleaned.slice(4, 6), 16),
  }
}

/**
 * Pure pixel analyzer for a sampled RGBA buffer (e.g. 32x32 offscreen canvas).
 * Returns both tone classification and dominant foreground color metrics so
 * colored logos can be guarded against low-contrast card backgrounds.
 */
export function analyzeIconPixels(
  data: ArrayLike<number>,
  width = SAMPLE_SIZE,
  height = SAMPLE_SIZE,
): IconColorProfile {
  const totalPixels = Math.floor(data.length / 4)
  if (totalPixels <= 0) {
    return { tone: 'opaque', r: 128, g: 128, b: 128, hue: 0, saturation: 0, luminance: 0.2 }
  }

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

  let chromaWeightSum = 0
  let chromaR = 0
  let chromaG = 0
  let chromaB = 0

  let visR = 0
  let visG = 0
  let visB = 0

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
    visR += r
    visG += g
    visB += b

    const maxC = Math.max(r, g, b)
    const minC = Math.min(r, g, b)
    const chroma = maxC - minC
    if (chroma <= MAX_CHROMA_FOR_MONO) {
      lowChromaVisible++
    } else if (a >= SOLID_ALPHA_MIN) {
      chromaWeightSum += chroma
      chromaR += r * chroma
      chromaG += g * chroma
      chromaB += b * chroma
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

  if (visibleCount === 0) {
    return { tone: 'opaque', r: 128, g: 128, b: 128, hue: 0, saturation: 0, luminance: 0.2 }
  }

  const avgR = chromaWeightSum > 0 ? Math.round(chromaR / chromaWeightSum) : Math.round(visR / visibleCount)
  const avgG = chromaWeightSum > 0 ? Math.round(chromaG / chromaWeightSum) : Math.round(visG / visibleCount)
  const avgB = chromaWeightSum > 0 ? Math.round(chromaB / chromaWeightSum) : Math.round(visB / visibleCount)
  const maxAvg = Math.max(avgR, avgG, avgB)
  const minAvg = Math.min(avgR, avgG, avgB)
  const saturation = maxAvg > 0 ? (maxAvg - minAvg) / maxAvg : 0
  const luminance = relativeLuminance(avgR, avgG, avgB)

  const transparentRatio = transparentCount / totalPixels
  const borderTransparentRatio = borderPixels > 0 ? borderTransparent / borderPixels : 0
  const hasTransparentBg = transparentRatio >= 0.12 || borderTransparentRatio >= 0.35

  let tone: IconTone = 'opaque'
  if (hasTransparentBg) {
    const lowChromaRatio = lowChromaVisible / visibleCount
    if (lowChromaRatio < 0.9) {
      tone = 'transparent-color'
    } else {
      const sampleBase = solidCount >= 8 ? solidCount : visibleCount
      const darkRatio = (solidCount >= 8 ? solidDark : fallbackDark) / sampleBase
      const lightRatio = (solidCount >= 8 ? solidLight : fallbackLight) / sampleBase
      // Guard against solid B&W badges (e.g. black rounded square with white glyph or vice versa)
      // which contain both significant dark and light areas even with transparent rounded corners.
      if (darkRatio >= 0.85 && lightRatio <= 0.08) {
        tone = 'mono-dark'
      } else if (lightRatio >= 0.85 && darkRatio <= 0.08) {
        tone = 'mono-light'
      }
    }
  }

  return { tone, r: avgR, g: avgG, b: avgB, hue: hueDegrees(avgR, avgG, avgB), saturation, luminance }
}

/**
 * Pure pixel classifier for a sampled RGBA buffer (e.g. 32x32 offscreen canvas).
 */
export function classifyIconPixels(
  data: ArrayLike<number>,
  width = SAMPLE_SIZE,
  height = SAMPLE_SIZE,
): IconTone {
  return analyzeIconPixels(data, width, height).tone
}

/**
 * Determines whether a colorful transparent icon needs a frosted light badge
 * backing when placed on a metallic card (e.g. a cobalt-blue SMS icon on a
 * cobalt-sapphire card) to preserve legibility.
 */
export function needsLightBackdropOnCard(
  profile: IconColorProfile | null | undefined,
  cardBgHex: string | null | undefined,
  isLightCard = false,
): boolean {
  if (!profile || profile.tone !== 'transparent-color' || isLightCard) {
    return false
  }
  const cardRgb = parseHexRgb(cardBgHex)
  if (!cardRgb) return false

  const dr = profile.r - cardRgb.r
  const dg = profile.g - cardRgb.g
  const db = profile.b - cardRgb.b
  const rgbDistance = Math.sqrt(dr * dr + dg * dg + db * db)

  const cardLum = relativeLuminance(cardRgb.r, cardRgb.g, cardRgb.b)
  const l1 = Math.max(profile.luminance, cardLum)
  const l2 = Math.min(profile.luminance, cardLum)
  const contrastRatio = (l1 + 0.05) / (l2 + 0.05)

  const hueGap = Math.abs(profile.hue - hueDegrees(cardRgb.r, cardRgb.g, cardRgb.b))
  const similarHue = profile.saturation > 0.25 && Math.min(hueGap, 360 - hueGap) < 24
  return rgbDistance < 120 || contrastRatio < 2.6 || (similarHue && contrastRatio < 3)
}

/**
 * Analyzes an already-loaded HTMLImageElement via a 32x32 offscreen canvas and
 * caches the detected profile by image URL. Fails gracefully to 'opaque' for
 * cross-origin tainted canvases or unsupported environments.
 */
export function detectImageIconProfile(img: HTMLImageElement | null | undefined): IconColorProfile {
  const fallback: IconColorProfile = { tone: 'opaque', r: 128, g: 128, b: 128, hue: 0, saturation: 0, luminance: 0.2 }
  if (!img || !img.complete || img.naturalWidth <= 0 || img.naturalHeight <= 0) {
    return fallback
  }
  const cacheKey = img.currentSrc || img.src || ''
  if (cacheKey && profileCache.has(cacheKey)) {
    return profileCache.get(cacheKey)!
  }
  if (typeof document === 'undefined') {
    return fallback
  }
  try {
    const canvas = document.createElement('canvas')
    canvas.width = SAMPLE_SIZE
    canvas.height = SAMPLE_SIZE
    const ctx = canvas.getContext('2d', { willReadFrequently: true })
    if (!ctx) return fallback

    ctx.clearRect(0, 0, SAMPLE_SIZE, SAMPLE_SIZE)
    ctx.drawImage(img, 0, 0, SAMPLE_SIZE, SAMPLE_SIZE)
    const { data } = ctx.getImageData(0, 0, SAMPLE_SIZE, SAMPLE_SIZE)
    const profile = analyzeIconPixels(data, SAMPLE_SIZE, SAMPLE_SIZE)
    if (cacheKey) profileCache.set(cacheKey, profile)
    return profile
  } catch {
    if (cacheKey) profileCache.set(cacheKey, fallback)
    return fallback
  }
}

export function detectImageIconTone(img: HTMLImageElement | null | undefined): IconTone {
  return detectImageIconProfile(img).tone
}

export function getCachedIconProfile(src: string | null | undefined): IconColorProfile | undefined {
  const key = String(src || '').trim()
  return key ? profileCache.get(key) : undefined
}

export function getCachedIconTone(src: string | null | undefined): IconTone | undefined {
  return getCachedIconProfile(src)?.tone
}

export function clearIconToneCache(): void {
  profileCache.clear()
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
