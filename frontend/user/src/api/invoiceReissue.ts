import { userApi } from './client'
import { withGuestAuth } from './order'
import type { GuestOrderAuth } from '../utils/guestOrderAuth'
import type { InvoiceInfo } from '../composables/useInvoiceForm'
import type { PaymentCreateResult } from './types'
import type { InvoiceBreakdown } from '../utils/invoiceFee'

export interface ReissueChannel {
  id: number
  name: string
  icon?: string
  fee_amount: string
  payable_amount: string
}

export interface InvoiceQuote extends InvoiceBreakdown {
  available: boolean
  status: 'unavailable' | 'ready' | 'pending_payment' | 'submitted' | 'review' | 'failed' | 'expired'
  order_no: string
  invoice_type: InvoiceInfo['invoice_type']
  currency: string
  net_amount: string
  fee_rate_percent: string
  fee_amount: string
  channels?: ReissueChannel[] | null
  request_no?: string
  payment?: PaymentCreateResult & { status: string; amount: string; review_required?: boolean }
}

export function invoiceReissueAPI(orderNo: string, auth: GuestOrderAuth | string) {
  const guest = typeof auth !== 'string'
  const base = `${guest ? '/guest' : ''}/orders/${encodeURIComponent(orderNo)}/invoice-reissue`
  const options = { silentBusinessError: true, sensitiveBody: true }
  const post = async (action: string, body: object): Promise<InvoiceQuote> => {
    const response = await userApi.post(base + action, body, guest
      ? withGuestAuth(auth, options).options
      : { ...options, authToken: auth })
    return response.data.data
  }
  return {
    preview: (invoice_type: InvoiceInfo['invoice_type']) => post('/preview', { invoice_type }),
    submit: (invoice_info: InvoiceInfo, expected_fee_amount: string, channel_id: number, expected_payable_amount?: string) =>
      post('', { invoice_info, expected_fee_amount, channel_id, expected_payable_amount }),
    status: (request_no: string) => post('/status', { request_no }),
  }
}
