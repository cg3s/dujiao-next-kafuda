<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ExternalLink, Files } from 'lucide-vue-next'
import type { Ticket, TicketDetail } from '@/api/tickets'
import { useAdminAuthStore } from '@/stores/auth'
import { formatDate, formatMoney } from '@/utils/format'
import { orderStatusLabel } from '@/utils/status'
import { adminUrl } from '@/utils/adminBase'

defineProps<{ ticket: Ticket; order?: TicketDetail['order'] }>()
const { t, te, locale } = useI18n()
const auth = useAdminAuthStore()

function regionName(code?: string) {
  if (!code) return t('tickets.unknown')
  if (!/^[A-Z]{2}$/.test(code) || !Intl.DisplayNames) return code
  return new Intl.DisplayNames([locale.value], { type: 'region' }).of(code) || code
}

function progressName(status: string) {
  for (const prefix of ['admin.orders.directReview.stages.', 'quefa.orderStages.']) {
    if (te(prefix + status)) return t(prefix + status)
  }
  return status
}
</script>

<template>
  <aside class="min-w-0 space-y-4 bg-muted/20 p-4 text-xs">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-semibold">{{ t('admin.orders.detailTitle') }}</h3>
      <a v-if="auth.hasPermission('GET:/admin/tickets')"
        :href="adminUrl('/tickets?order_no=' + encodeURIComponent(ticket.order_no))" target="_blank" rel="noopener"
        class="inline-flex items-center gap-1 text-primary hover:underline">
        <Files class="size-3.5" />{{ t('tickets.related') }}
      </a>
    </div>
    <dl class="space-y-3">
      <div>
        <dt>{{ t('tickets.orderNo') }}</dt>
        <dd>
          <a v-if="auth.hasPermission('GET:/admin/orders') && auth.hasPermission('GET:/admin/orders/:id')"
            :href="adminUrl('/orders?order_id=' + ticket.order_id)" target="_blank" rel="noopener"
            class="font-mono text-primary underline-offset-2 hover:underline">
            {{ ticket.order_no }} <ExternalLink class="inline size-3" />
          </a>
          <span v-else>{{ ticket.order_no }}</span>
        </dd>
      </div>
      <div>
        <dt>{{ t('admin.orders.detailUser') }}</dt>
        <dd>{{ ticket.user_id ? t('tickets.member', { id: ticket.user_id }) : t('tickets.guest') }}</dd>
      </div>
      <div>
        <dt>{{ t('tickets.scope.' + ticket.target_type) }} <span v-if="ticket.target_type !== 'order'">#{{ ticket.target_id }}</span></dt>
        <dd>{{ ticket.product || '—' }}</dd>
      </div>
      <template v-if="order">
        <div>
          <dt>{{ t('admin.orders.detailStatus') }}</dt>
          <dd>{{ orderStatusLabel(t, order.status) }} · {{ formatMoney(order.amount, order.currency) }}</dd>
        </div>
        <div v-if="order.paid_at"><dt>{{ t('tickets.paid') }}</dt><dd>{{ formatDate(order.paid_at) }}</dd></div>
        <div v-if="order.region || order.direct_status || ticket.category === 'direct'">
          <dt>{{ t('tickets.region') }}</dt>
          <dd>{{ regionName(order.region) }}</dd>
        </div>
        <div v-if="order.direct_status">
          <dt>{{ t('tickets.progress') }}</dt>
          <dd>{{ progressName(order.direct_status) }}</dd>
        </div>
        <div v-if="order.invoice_status">
          <dt>{{ t('admin.orders.invoice.sectionTitle') }}</dt>
          <dd>{{ te('admin.orders.invoice.status.' + order.invoice_status) ? t('admin.orders.invoice.status.' + order.invoice_status) : order.invoice_status }}</dd>
        </div>
      </template>
      <div class="border-t pt-3"><dt>{{ t('tickets.created') }}</dt><dd>{{ formatDate(ticket.created_at) }}</dd></div>
      <div v-if="ticket.related_ticket_no"><dt>{{ t('tickets.previous') }}</dt><dd>{{ ticket.related_ticket_no }}</dd></div>
      <div v-if="ticket.first_response_at"><dt>{{ t('tickets.firstResponse') }}</dt><dd>{{ formatDate(ticket.first_response_at) }}</dd></div>
      <div v-if="ticket.close_due_at"><dt>{{ t('tickets.due') }}</dt><dd>{{ formatDate(ticket.close_due_at) }}</dd></div>
      <div v-if="ticket.closed_at"><dt>{{ t('tickets.closed') }}</dt><dd>{{ formatDate(ticket.closed_at) }}</dd></div>
    </dl>
  </aside>
</template>

<style scoped>
dt { color: var(--muted-foreground); }
dd { margin-top: 0.25rem; overflow-wrap: anywhere; line-height: 1.4; }
</style>
