// Catalog quotes are already rounded to cents. Use that total, not the sum
// of independently rounded fee columns. This estimate is for display only.
export function estimateCatalogPaymentFee(costCNY: number | null | undefined, rateBPS: number) {
  if (costCNY == null || !Number.isFinite(costCNY) || costCNY < 0) return null
  if (!Number.isInteger(rateBPS) || rateBPS < 0 || rateBPS > 10_000) return null

  const cents = Math.round(costCNY * 100)
  const weighted = cents * rateBPS
  if (!Number.isSafeInteger(cents) || !Number.isSafeInteger(weighted)) return null
  const fee = Math.round(weighted / 10_000)
  return {
    feeCNY: (fee / 100).toFixed(2),
    totalCNY: ((cents + fee) / 100).toFixed(2),
  }
}
