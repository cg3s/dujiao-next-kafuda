<script setup lang="ts">
import { Clock3, RefreshCw, WifiOff } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import type { PaymentWindow } from '../composables/useOrderPaymentWindow'
import { toast } from '../composables/useToast'
import { Button } from './ui/button'

defineProps<{ payment: PaymentWindow; guest?: boolean; adminAssist?: boolean }>()
const { t } = useI18n()
const notifyAdminReadOnly = () => toast.info(t('orderDetail.adminAssistReadOnly'))
</script>

<template>
  <div class="flex w-full min-w-0 items-center gap-3 rounded-2xl border bg-muted/35 px-3 py-3 sm:gap-4 sm:px-4">
    <div class="min-w-0 flex-1">
      <div class="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm font-semibold">
        <component :is="payment.offline ? WifiOff : payment.expired ? RefreshCw : Clock3"
          aria-hidden="true" class="size-4 shrink-0 text-muted-foreground" />
        <span role="status">
          {{ t(payment.offline ? 'orderDetail.offline' : payment.expired ? 'payment.reviewPending' : payment.countdown ? 'orderDetail.paymentTimeLeft' : 'order.status.pending_payment') }}
        </span>
        <span v-if="payment.countdown" role="timer" class="font-bold tabular-nums text-amber-700 dark:text-amber-400">{{ payment.countdown }}</span>
      </div>
      <p class="mt-1 text-xs leading-5 text-muted-foreground">
        {{ t(payment.expired ? 'orderDetail.paymentCheckingHint' : 'orderDetail.paymentAutoCloseHint') }}
      </p>
    </div>
    <Button v-if="!payment.expired && !payment.offline && adminAssist" type="button" size="sm" class="shrink-0 rounded-full bg-foreground px-4 font-semibold text-background hover:bg-foreground/85" @click="notifyAdminReadOnly">
      {{ t(guest ? 'orders.payNow' : 'orderDetail.payNow') }}
    </Button>
    <Button v-else-if="!payment.expired && !payment.offline" as-child size="sm" class="shrink-0 rounded-full bg-foreground px-4 font-semibold text-background hover:bg-foreground/85">
      <RouterLink :to="{ path: '/pay', query: { ...(guest ? { guest: '1' } : {}), order_no: payment.orderNo } }">
        {{ t(guest ? 'orders.payNow' : 'orderDetail.payNow') }}
      </RouterLink>
    </Button>
  </div>
</template>
