<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ChevronRight, MessageSquareText, RefreshCw } from 'lucide-vue-next'
import { Badge } from '../ui/badge'
import { Button } from '../ui/button'
import { ticketPageSize, type TicketPage } from '../../api/ticket'
import { ticketTone } from '../../utils/ticket'
import { isMemberView } from '../../utils/memberView'

defineProps<{ data?: TicketPage; loading: boolean; error: string; showOrder?: boolean }>()
const page = defineModel<number>('page', { required: true })
const emit = defineEmits<{ open: [no: string]; refresh: [] }>()
const { t, locale } = useI18n()
</script>

<template>
  <div :aria-busy="loading">
    <div v-if="error" role="alert" class="mb-3 flex items-center justify-between gap-3 text-sm text-destructive">
      {{ error }}
      <Button size="sm" variant="outline" :disabled="loading" @click="emit('refresh')"><RefreshCw />{{ t('errorBoundary.retry') }}</Button>
    </div>
    <div v-if="data?.items?.length" class="divide-y">
      <button v-for="ticket in data.items" :key="ticket.ticket_no" type="button" :disabled="isMemberView()"
        class="flex w-full items-center gap-2 rounded-lg py-4 text-left hover:bg-muted/60 sm:px-2"
        @click="emit('open', ticket.ticket_no)">
        <span class="min-w-0 flex-1 space-y-1.5">
          <span class="flex flex-wrap items-center gap-2 text-sm font-semibold">
            <span v-if="ticket.unread" role="img" :aria-label="t('tickets.unread')" class="size-2 rounded-full bg-blue-500" />
            <span v-if="showOrder" class="text-xs font-medium text-primary">{{ t('tickets.businesses.' + (ticket.business || 'order')) }}</span>
            {{ t('tickets.categories.' + ticket.category) }}
            <Badge :variant="ticketTone(ticket.status)" size="sm" class="rounded-full">{{ t('tickets.status.' + ticket.status) }}</Badge>
          </span>
          <span v-if="ticket.product" class="block truncate text-sm">{{ ticket.product }}</span>
          <span class="flex flex-wrap gap-x-3 gap-y-1 break-all text-xs text-muted-foreground">
            <span>{{ ticket.ticket_no }}</span>
            <span v-if="showOrder && (ticket.reference_no || ticket.order_no)">{{ ticket.reference_no || ticket.order_no }}</span>
            <time>{{ new Date(ticket.last_message_at || ticket.created_at).toLocaleString(locale) }}</time>
          </span>
        </span>
        <ChevronRight class="size-4 shrink-0 text-muted-foreground" />
      </button>
    </div>
    <div v-else-if="!error" class="flex flex-col items-center gap-3 py-12 text-center text-sm text-muted-foreground">
      <MessageSquareText class="size-8 opacity-60" />{{ loading ? t('common.loading') : t('tickets.empty') }}
    </div>
    <div v-if="data && data.total > ticketPageSize" class="mt-4 flex items-center justify-between gap-2">
      <Button variant="outline" size="sm" :disabled="page === 1 || loading" @click="page--">{{ t('orders.prevPage') }}</Button>
      <span class="text-xs text-muted-foreground">{{ page }} / {{ Math.ceil(data.total / ticketPageSize) }}</span>
      <Button variant="outline" size="sm" :disabled="page * ticketPageSize >= data.total || loading" @click="page++">{{ t('orders.nextPage') }}</Button>
    </div>
  </div>
</template>
