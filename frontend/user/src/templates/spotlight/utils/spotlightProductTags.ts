type TagStyle = 'restriction' | 'benefit' | 'neutral'

export interface SpotlightProductTag {
  name: string
  label: string
  style: TagStyle
  description: string
}

interface TagRule {
  tag: string
  product_slug?: string
  style: TagStyle
  description?: Record<string, string>
}

export function resolveSpotlightTags(
  rawTags: unknown,
  slug: string,
  rules: TagRule[] | undefined,
  getLocalizedText: (field?: Record<string, string>) => string,
  labels: { newOnly: string; instant: string },
  description: string,
): SpotlightProductTag[] {
  if (!Array.isArray(rawTags)) return []
  const names = new Set(rawTags.flatMap((tag) => typeof tag === 'string' && tag.trim() ? [tag.trim()] : []))
  const styles = Array.isArray(rules) ? rules : []
  // The first line is already shown as the subtitle. Reuse only a matching
  // restriction line from this product, never a policy from another product.
  const notes = description.split(/\r?\n/).map((line) => line.trim()).filter(Boolean).slice(1)
  return Array.from(names, (name) => {
    const rule = styles.find((item) => item?.tag === name && item.product_slug === slug)
      ?? styles.find((item) => item?.tag === name && !item.product_slug)
    const newOnly = name === '限新购' || name === labels.newOnly
    const instant = name === '秒级开通' || name === labels.instant
    const label = newOnly ? labels.newOnly : instant ? labels.instant : name
    const style = rule?.style ?? (newOnly ? 'restriction' : instant ? 'benefit' : 'neutral')
    const note = newOnly && !rule
      ? notes.find((line) => line.startsWith(label) || line.startsWith(name))
      : ''
    return { name, label, style, description: getLocalizedText(rule?.description) || note || '' }
  })
}
