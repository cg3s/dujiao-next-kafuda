<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ticketRecordTypes, type Ticket, type TicketDetail } from '@/api/tickets'
import { formatDate } from '@/utils/format'
import { channelTypeLabel } from '@/utils/paymentChannelDisplay'
import { orderStatusLabel, rechargeStatusLabel } from '@/utils/status'

const props = defineProps<{ ticket: Ticket; source?: TicketDetail['source'] }>()
const { t, te, locale } = useI18n()

// Only render the read-only fields supported by each business. A new field on
// the source API must never make SMS codes, payout accounts or identities visible.
const fieldsByType: Record<string, string[]> = {
  recharge: ['amount', 'payable_amount', 'fee_amount', 'refunded_amount', 'channel', 'paid_at', 'credited_amount', 'transaction_count'],
  sms_order: ['service', 'country', 'phone_masked', 'amount', 'wait_seconds', 'received_at', 'expires_at', 'refunded_at'],
  draw: ['campaign_id', 'prize_type', 'amount', 'credited_amount', 'coupon_status', 'expires_at'],
  grant: ['campaign_id', 'source', 'order_no', 'total_chances', 'used_chances', 'revoked_chances', 'remaining_chances', 'expires_at'],
  lottery_order: ['amount', 'paid_at', 'total_chances', 'used_chances', 'revoked_chances', 'remaining_chances'],
  commission: ['base_amount', 'rate_percent', 'amount', 'confirm_at', 'available_at'],
  withdraw: ['channel', 'amount', 'processed_at'],
  profile: ['click_count', 'valid_order_count'],
}

const record = computed(() => {
  const { source, ticket } = props
  if (!source || !ticket.reference_no || source.reference !== ticket.reference_no ||
      source.type !== ticket.reference_type || !ticket.business || !ticketRecordTypes[ticket.business]?.includes(source.type)) return
  const keys = ['status', ...(fieldsByType[source.type] ?? []), 'created_at']
  const fields = (source.fields || []).filter(field => keys.includes(field.key) && field.value !== '')
  const order = fields.slice().sort((a, b) => keys.indexOf(a.key) - keys.indexOf(b.key))
  const title = source.type === 'draw' && source.title !== '#' + source.reference ? source.title : ''
  return { type: source.type, fields: order, title }
})

function fieldTitle(type: string, key: string) {
  if (key === 'amount') return t('tickets.record.amount.' + type)
  if (key === 'channel' && type === 'withdraw') return t('admin.affiliatesWithdraws.table.channel')
  return t('tickets.record.fields.' + key)
}

function enumLabel(prefix: string, value: string) {
  const key = prefix + '.' + value
  return /^[a-z_]+$/.test(value) && te(key) ? t(key) : t('tickets.unknown')
}

function fieldValue(type: string, key: string, value: string) {
  if (key.endsWith('_at')) return formatDate(value)
  if (key === 'phone_masked' && !/[*•…]/.test(value)) return t('tickets.unknown')
  if (key === 'wait_seconds') return t('tickets.record.seconds', { n: value })
  if (key === 'channel') {
    if (value === 'bank' || value === 'bank_card') return t('tickets.record.values.bank')
    return channelTypeLabel(t, value === 'wxpay' ? 'wechat' : value)
  }
  if (key === 'country' && /^[A-Z]{2}$/.test(value) && Intl.DisplayNames) {
    return new Intl.DisplayNames([locale.value], { type: 'region' }).of(value) || value
  }
  if (key === 'prize_type') return enumLabel('lottery.prizeTypes', value)
  if (key === 'source' || key === 'coupon_status') return enumLabel('tickets.record.values', value)
  if (key !== 'status') return value
  if (type === 'lottery_order') return orderStatusLabel(t, value)
  if (type === 'recharge') return rechargeStatusLabel(t, value)
  if (type === 'commission' || type === 'withdraw') {
    const prefix = type === 'commission' ? 'admin.affiliatesCommissions.status' : 'admin.affiliatesWithdraws.status'
    if (value === 'pending_confirm') return t('admin.affiliatesCommissions.status.pendingConfirm')
    if (value === 'pending_review') return t('admin.affiliatesWithdraws.status.pendingReview')
    return enumLabel(prefix, value)
  }
  return enumLabel('tickets.record.values', value)
}
</script>

<template>
  <div>
    <dt class="text-muted-foreground">{{ t('tickets.business.label') }}</dt>
    <dd class="mt-1 font-semibold">{{ t('tickets.business.' + ticket.business) }}</dd>
  </div>
  <div v-if="ticket.reference_no">
    <dt class="text-muted-foreground">{{ record ? t('tickets.record.kind.' + record.type) : t('tickets.business.reference') }}</dt>
    <dd class="mt-1 break-all font-mono">{{ ticket.reference_no }}</dd>
    <dd v-if="record?.title" class="mt-1 font-medium [overflow-wrap:anywhere]">{{ record.title }}</dd>
  </div>
  <template v-if="record">
    <div v-for="field in record.fields" :key="field.key"
      class="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1 tabular-nums">
      <dt class="text-muted-foreground">{{ fieldTitle(record.type, field.key) }}</dt>
      <dd class="font-medium [overflow-wrap:anywhere]">{{ fieldValue(record.type, field.key, field.value) }}</dd>
    </div>
  </template>
  <div v-else class="rounded-md bg-muted p-2.5 leading-5 text-muted-foreground">
    <dt class="sr-only">{{ t('tickets.business.details') }}</dt>
    <dd>{{ t(ticket.reference_no ? 'tickets.business.unavailable' : 'tickets.business.unlinked') }}</dd>
  </div>
</template>
