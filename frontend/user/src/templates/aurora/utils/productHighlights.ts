export interface ProductHighlights {
  summary: string
  features: string[]
}

const BULLET_PREFIX_RE = /^(?:[-*•·✓✔✅▪▸→]+|\d+[.、)])\s+/

export function parseProductHighlights(raw: unknown, maxFeatures = 6): ProductHighlights {
  const text = String(raw ?? '').trim()
  if (!text) {
    return { summary: '', features: [] }
  }

  const lines = text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)

  if (lines.length === 0) {
    return { summary: '', features: [] }
  }

  const stripBullet = (line: string) => line.replace(BULLET_PREFIX_RE, '').trim()
  const firstIsBullet = BULLET_PREFIX_RE.test(lines[0]!)

  if (lines.length === 1) {
    if (firstIsBullet) {
      const cleaned = stripBullet(lines[0]!)
      return { summary: '', features: cleaned ? [cleaned] : [] }
    }
    return { summary: lines[0]!, features: [] }
  }

  if (firstIsBullet) {
    const features = lines
      .map(stripBullet)
      .filter(Boolean)
      .slice(0, Math.max(0, maxFeatures))
    return { summary: '', features }
  }

  const summary = lines[0]!
  const features = lines
    .slice(1)
    .map(stripBullet)
    .filter(Boolean)
    .slice(0, Math.max(0, maxFeatures))

  return { summary, features }
}
