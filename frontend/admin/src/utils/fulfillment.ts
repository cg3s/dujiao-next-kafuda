import type { TranslateFn } from './status'

export type FulfillmentLabelScope = 'orderDetail' | 'admin.orders'

export const fulfillmentTypeLabel = (t: TranslateFn, type?: string, scope: FulfillmentLabelScope = 'orderDetail') => {
  if (!type) return '-'
  if (type === 'kafuda_gpt_direct') return t('kafuda.type')
  if (type === 'avanfinity') return t('avanfinity.type')
  if (type === 'orbitcard') return t('orbitcard.directType')
  if (type === 'quefa_hosted') return t('quefa.type')
  const baseKey = `${scope}.fulfillmentTypes`
  const map: Record<string, string> = {
    manual: t(`${baseKey}.manual`),
    auto: t(`${baseKey}.auto`),
  }
  return map[type] || type
}

export const fulfillmentStatusLabel = (
  t: TranslateFn,
  status?: string,
  scope: FulfillmentLabelScope = 'orderDetail'
) => {
  if (!status) return '-'
  const baseKey = `${scope}.fulfillmentStatuses`
  const map: Record<string, string> = {
    pending: t(`${baseKey}.pending`),
    delivered: t(`${baseKey}.delivered`),
  }
  return map[status] || status
}
