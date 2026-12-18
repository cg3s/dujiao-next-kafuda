import type { CatalogFeeConfig, CatalogFeePatch } from '@/api/admin'

// Config saves can be made independently of the credentials and card form.
// Verify each requested change, including a switch back to the supplier.
export function catalogFeesSaved(data: CatalogFeeConfig, patch: CatalogFeePatch) {
  const fields = ['service_fee_cents', 'open_fee_cents', 'funding_fee_rate_bps', 'payment_fee_rate_bps'] as const
  return fields.every(key => patch[key] === undefined || patch[key] === data[key])
    && (!patch.clear_service_fee || data.service_fee_cents === null)
    && (!patch.clear_open_fee || data.open_fee_cents === null)
    && (!patch.clear_funding_fee_rate || data.funding_fee_rate_bps === null)
}
