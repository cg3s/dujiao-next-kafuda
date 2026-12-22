<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AdminOrder, AdminPaymentChannel, AdminProduct } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogDescription, DialogScrollContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { notifyError, notifySuccess } from '@/utils/notify'
import InvoiceReissueSettings from './InvoiceReissueSettings.vue'
import {
  parsePaymentChannelIDs,
  resolveSelectedReissueChannels,
  type InvoiceReissueSiteConfig,
} from './invoiceReissue'

const props = defineProps<{
  modelValue: boolean
  order: AdminOrder | null
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  saved: [order: AdminOrder]
}>()

const { t } = useI18n()

const loading = ref(false)
const submitting = ref(false)
const paymentChannels = ref<AdminPaymentChannel[]>([])
const inheritChannelIds = ref<number[]>([])
const invoiceConfig = ref<InvoiceReissueSiteConfig | undefined>(undefined)
const siteCurrency = ref('CNY')

const form = reactive({
  enabled: false,
  custom: false,
  channelIds: [] as number[],
})

const selectedCustomChannelIds = computed(() =>
  resolveSelectedReissueChannels(paymentChannels.value, true, form.channelIds).map(channel => channel.id),
)

const collectOrderProductIDs = (order: AdminOrder | null): number[] => {
  if (!order) return []
  const ids = new Set<number>()
  for (const item of order.items || []) {
    if (item.product_id > 0) ids.add(item.product_id)
  }
  for (const child of order.children || []) {
    for (const item of child.items || []) {
      if (item.product_id > 0) ids.add(item.product_id)
    }
  }
  return [...ids]
}

const syncFormFromOrder = (order: AdminOrder | null) => {
  const channelIDs = parsePaymentChannelIDs(order?.invoice_reissue_payment_channel_ids)
  form.enabled = Boolean(order?.invoice_reissue_enabled)
  form.custom = channelIDs.length > 0
  form.channelIds = channelIDs
  siteCurrency.value = String(order?.currency || 'CNY').trim().toUpperCase() || 'CNY'
}

let loadSeq = 0
const loadContext = async (order: AdminOrder) => {
  const seq = ++loadSeq
  loading.value = true
  inheritChannelIds.value = []
  try {
    const [channelsRes, settingsRes] = await Promise.allSettled([
      adminAPI.getPaymentChannels({ active_only: 'true', page: 1, page_size: 100 }),
      adminAPI.getSettings({ key: 'site_config' }),
    ])
    if (seq !== loadSeq) return
    if (channelsRes.status === 'fulfilled') {
      const list = channelsRes.value.data?.data
      paymentChannels.value = Array.isArray(list)
        ? list.filter((ch: AdminPaymentChannel) => ch.is_active)
        : []
    } else {
      paymentChannels.value = []
    }
    if (settingsRes.status === 'fulfilled') {
      const data = settingsRes.value.data?.data as Record<string, unknown> | undefined
      const rawCurrency = String(data?.currency || order.currency || 'CNY').trim().toUpperCase()
      siteCurrency.value = /^[A-Z]{3}$/.test(rawCurrency) ? rawCurrency : 'CNY'
      const invoice = data?.invoice_config as Record<string, unknown> | undefined
      if (invoice) {
        const normal = Number(invoice.surcharge_rate_percent ?? 10)
        invoiceConfig.value = {
          enabled: invoice.enabled === true,
          normal,
          special: Number(invoice.special_surcharge_rate_percent ?? normal),
          minimum: Number(invoice.min_amount ?? 0),
        }
      }
    }

    const productIDs = collectOrderProductIDs(order)
    if (productIDs.length > 0 && typeof adminAPI.getProduct === 'function') {
      const productResults = await Promise.allSettled(productIDs.map(id => adminAPI.getProduct(id)))
      if (seq !== loadSeq) return
      let common: number[] | null = null
      for (const result of productResults) {
        if (result.status !== 'fulfilled') continue
        const product = result.value.data?.data as AdminProduct | undefined
        const ids = parsePaymentChannelIDs(product?.payment_channel_ids)
        if (!ids.length) continue
        common = common === null ? [...ids] : common.filter(id => ids.includes(id))
      }
      if (common && common.length > 0) {
        inheritChannelIds.value = common
      }
    }
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

watch(
  () => [props.modelValue, props.order] as const,
  ([open, order]) => {
    if (open && order) {
      syncFormFromOrder(order)
      void loadContext(order)
    }
  },
  { immediate: true },
)

const close = () => {
  emit('update:modelValue', false)
}

const handleSave = async () => {
  if (!props.order || submitting.value) return
  const reissueIDs = form.custom ? selectedCustomChannelIds.value : []
  if (form.enabled && form.custom && !reissueIDs.length) {
    notifyError(t('admin.products.form.invoiceReissueRequired'))
    return
  }
  submitting.value = true
  try {
    const response = await adminAPI.updateOrderInvoiceReissue(props.order.id, {
      invoice_reissue_enabled: form.enabled,
      invoice_reissue_payment_channel_ids: form.enabled ? reissueIDs : [],
    })
    const updated = (response.data?.data || {
      ...props.order,
      invoice_reissue_enabled: form.enabled,
      invoice_reissue_payment_channel_ids: form.enabled && reissueIDs.length ? JSON.stringify(reissueIDs) : '',
    }) as AdminOrder
    notifySuccess(t('admin.orders.invoice.reissueSaved'))
    emit('saved', updated)
    close()
  } catch (err: any) {
    notifyError(err?.message || t('admin.orders.invoice.reissueSaveFailed'))
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <Dialog :open="modelValue" @update:open="(val: boolean) => emit('update:modelValue', val)">
    <DialogScrollContent class="w-full max-w-xl">
      <DialogHeader>
        <DialogTitle>{{ t('admin.orders.invoice.reissueDialogTitle') }}</DialogTitle>
        <DialogDescription class="leading-relaxed">
          {{ t('admin.orders.invoice.reissueDialogDesc') }}
        </DialogDescription>
      </DialogHeader>
      <div v-if="order" class="space-y-4">
        <div class="font-mono text-sm font-medium text-foreground">{{ order.order_no }}</div>

        <InvoiceReissueSettings
          v-model:enabled="form.enabled"
          v-model:custom="form.custom"
          v-model:channel-ids="form.channelIds"
          :payment-channels="paymentChannels"
          :inherit-channel-ids="inheritChannelIds"
          :invoice-config="invoiceConfig"
          :site-currency="siteCurrency"
          switch-id="order_invoice_reissue_enabled"
          mode-name="order-invoice-reissue-mode"
          channel-name="order-invoice-reissue-channel"
          :title="t('admin.orders.invoice.reissueOrderEnabled')"
          :tip="t('admin.orders.invoice.reissueOrderTip')"
        />

        <div class="flex justify-end gap-2 pt-2">
          <Button type="button" variant="outline" :disabled="submitting" @click="close">
            {{ t('admin.common.cancel') }}
          </Button>
          <Button type="button" :disabled="loading || submitting" @click="handleSave">
            {{ submitting ? t('admin.orders.invoice.savingInfo') : t('admin.common.save') }}
          </Button>
        </div>
      </div>
    </DialogScrollContent>
  </Dialog>
</template>
