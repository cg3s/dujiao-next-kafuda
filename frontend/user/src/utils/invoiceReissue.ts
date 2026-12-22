import { amountToCents } from './money.ts'
import { isPaidOrderStatus, readPaymentQueryFlag, readPaymentQueryValue } from './paymentResumePolicy.ts'
import { validGuestOrderNo } from './guestOrderClaim.ts'
import type { OrderDisplayData } from './orderPresentation.ts'
import type { InvoiceQuote } from '../api/invoiceReissue.ts'

export function canPreviewReissue(order: OrderDisplayData) {
  return validGuestOrderNo(order.order_no) && isPaidOrderStatus(order.status) && !order.invoice_requested
    && !order.invoice_reissue_no && !order.payment_review_pending && !(Number(order.refunded_amount) > 0)
}

export function invoiceCartRoute(orderNo: string, guest: boolean) {
  return { name: 'invoice-reissue-cart', params: { order_no: orderNo }, query: guest ? { guest: '1' } : {} }
}

export function invoiceReturnRoute(query: Record<string, unknown>) {
  const orderNo = readPaymentQueryValue(query, 'order_no')
  if (readPaymentQueryValue(query, 'biz_type') !== 'invoice_reissue' || !validGuestOrderNo(orderNo)) return null
  return invoiceCartRoute(orderNo, readPaymentQueryFlag(query, 'guest'))
}

export function validInvoiceQuote(quote: InvoiceQuote, orderNo: string) {
  if (!quote || quote.order_no !== orderNo) return false
  if (quote.status !== 'ready') return ['pending_payment', 'submitted', 'review', 'unavailable', 'failed', 'expired'].includes(quote.status)
  return quote.available && Boolean(quote.currency) && ['normal', 'special'].includes(quote.invoice_type)
    && (amountToCents(quote.fee_amount) ?? -1) >= 0 && (amountToCents(quote.net_amount) ?? -1) >= 0
}

export function canSubmitReissue(quote: InvoiceQuote, channelID: number) {
  if (quote.status !== 'ready' || !validInvoiceQuote(quote, quote.order_no)) return false
  const fee = amountToCents(quote.fee_amount)
  if (fee === 0) return channelID === 0
  const channel = quote.channels?.find(item => item.id === channelID)
  return !!channel && channelID > 0 && (amountToCents(channel.payable_amount) ?? 0) > 0
}

export function invoicePaymentURL(raw?: string) {
  if (!raw) return ''
  try {
    const url = new URL(raw)
    return ['https:', 'http:'].includes(url.protocol) && !url.username && !url.password ? url.href : ''
  } catch {
    return ''
  }
}
