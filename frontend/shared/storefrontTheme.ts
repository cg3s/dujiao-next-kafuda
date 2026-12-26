// An empty value keeps the template's own palette, including per-product accents.
export function normalizeStorefrontColor(value: unknown): string {
  if (typeof value !== 'string') return ''
  const color = value.trim()
  return /^#[0-9a-f]{6}$/i.test(color) ? color.toUpperCase() : ''
}

function parseHexRgb(hex: string): [number, number, number] {
  const clean = hex.slice(1)
  return [
    parseInt(clean.slice(0, 2), 16),
    parseInt(clean.slice(2, 4), 16),
    parseInt(clean.slice(4, 6), 16),
  ]
}

function rgbToHex(r: number, g: number, b: number): string {
  const clamp = (n: number) => Math.max(0, Math.min(255, Math.round(n)))
  return `#${[clamp(r), clamp(g), clamp(b)].map((v) => v.toString(16).padStart(2, '0')).join('')}`
}

export function mixHex(hexA: string, hexB: string, ratioB: number): string {
  const [r1, g1, b1] = parseHexRgb(hexA)
  const [r2, g2, b2] = parseHexRgb(hexB)
  const t = Math.max(0, Math.min(1, ratioB))
  return rgbToHex(r1 + (r2 - r1) * t, g1 + (g2 - g1) * t, b1 + (b2 - b1) * t)
}

export function hexToRgba(hex: string, alpha: number): string {
  const [r, g, b] = parseHexRgb(hex)
  return `rgba(${r}, ${g}, ${b}, ${alpha})`
}

export function relativeLuminance(hex: string): number {
  const [r, g, b] = parseHexRgb(hex).map((v) => {
    const c = v / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
}

// Keep the chosen fill exact. Lift dark links on dark surfaces and shade pale
// ones on light surfaces, without replacing the product artwork or status colors.
export function storefrontPalette(value: unknown, dark = false) {
  const primary = normalizeStorefrontColor(value)
  if (!primary) return null
  const foreground = relativeLuminance(primary) > 0.179 ? '#000000' : '#ffffff'
  const hover = mixHex(primary, foreground === '#ffffff' ? '#000000' : '#ffffff', 0.12)
  const target = dark ? '#ffffff' : '#000000'
  let accent = primary
  for (let step = 1; step <= 10; step++) {
    const luminance = relativeLuminance(accent)
    if (dark ? luminance >= 0.32 : luminance <= 0.16) break
    accent = mixHex(primary, target, step / 10)
  }
  return {
    primary, foreground, hover, accent,
    accentHover: mixHex(accent, target, 0.14),
    soft: hexToRgba(accent, dark ? 0.16 : 0.1),
  }
}
