import { ref, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAssistOrderAPI, guestOrderAPI, userOrderAPI } from '../api'
import type { GuestOrderAuth } from '../utils/guestOrderAuth'
import { invoiceDownloadState, type OrderDisplayData } from '../utils/orderPresentation'
import { toast } from './useToast'
import { isMemberView } from '../utils/memberView'

type InvoiceAccess = {
  isCurrent: () => boolean
  adminAssist?: Ref<boolean>
  guestAuth?: Ref<GuestOrderAuth>
}

export function useOrderInvoiceDownload(order: Readonly<Ref<OrderDisplayData | null>>, access: InvoiceAccess) {
  const { t } = useI18n()
  const invoiceDownloading = ref(false)

  const handleDownloadInvoice = async () => {
    const current = order.value
    const assist = access.adminAssist?.value
    if (isMemberView()) return void toast.info(t('memberView.readOnlyAction'))
    if (invoiceDownloading.value || !current || !access.isCurrent() || invoiceDownloadState(current, assist) !== 'ready') return
    const stillCurrent = () => access.isCurrent() && access.adminAssist?.value === assist && order.value?.order_no === current.order_no
    invoiceDownloading.value = true
    try {
      const { data } = assist
        ? await adminAssistOrderAPI.downloadInvoice(current.invoice_info!.admin_order_id!)
        : access.guestAuth
          ? await guestOrderAPI.downloadInvoice(current.order_no, access.guestAuth.value)
          : await userOrderAPI.downloadInvoice(current.order_no)
      if (!stillCurrent()) return
      // Business errors can arrive as a JSON response with HTTP 200.
      if (!(data instanceof Blob) || !data.size || !/^(application\/(pdf|ofd|octet-stream)|image\/(png|jpeg))(;|$)/i.test(data.type)) {
        toast.error(t('invoice.downloadFailed'))
        return
      }
      const url = URL.createObjectURL(data)
      try {
        const link = document.createElement('a')
        link.href = url
        link.download = current.invoice_info?.file_name || `invoice-${current.order_no}.pdf`
        link.click()
      } finally {
        setTimeout(() => URL.revokeObjectURL(url), 0)
      }
    } catch {
      if (stillCurrent()) toast.error(t('invoice.downloadFailed'))
    } finally {
      invoiceDownloading.value = false
    }
  }

  return { invoiceDownloading, handleDownloadInvoice }
}
