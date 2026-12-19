<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronDown } from 'lucide-vue-next'
import type { TicketSource } from '../../api/ticket'
import { lotteryGrantSourceKey } from '../../api/lottery'
import { visibleSourceFields } from '../../utils/ticket'
import { orderStatusLabel } from '../../utils/status'

const props = defineProps<{ source: TicketSource; compact?: boolean }>()
const { t, te, locale } = useI18n()
const fields = computed(() => visibleSourceFields(props.source.fields || []))
const title = computed(() => props.source.title || fields.value.find(field => field.key === 'amount')?.value)

function format(key: string, value: string) {
  if (key.endsWith('_at')) {
    const date = Date.parse(value)
    return Number.isFinite(date) ? new Date(date).toLocaleString(locale.value) : t('tickets.unknown')
  }
  if (key === 'wait_seconds') return t('tickets.center.seconds', { n: value })
  if (key === 'source') return t(lotteryGrantSourceKey(value))
  if (key === 'prize_type') return te('lottery.prizeTypes.' + value) ? t('lottery.prizeTypes.' + value) : t('tickets.unknown')
  if (key === 'status' || key === 'coupon_status') {
    if (props.source.type === 'lottery_order') return orderStatusLabel(t, value)
    const statusKey = props.source.type === 'sms_order' ? 'smsVerify.status.' + value
      : props.source.type === 'recharge' ? 'personalCenter.wallet.rechargeStatus.' + value : ''
    if (statusKey && te(statusKey)) return t(statusKey)
    return te('tickets.recordStates.' + value) ? t('tickets.recordStates.' + value) : t('tickets.unknown')
  }
  return value
}

const highlights = computed(() => ['status', 'created_at']
  .map(key => fields.value.find(field => field.key === key))
  .map(field => field && format(field.key, field.value)).filter(Boolean).join(' · '))
</script>

<template>
  <div v-if="compact" class="min-w-0 space-y-1 text-left">
    <p class="truncate text-sm font-semibold">{{ title || t('tickets.sources.' + source.type) }}</p>
    <p class="break-all font-mono text-xs text-muted-foreground">{{ source.reference }}</p>
    <p class="text-xs text-muted-foreground">{{ highlights }}</p>
  </div>
  <details v-else class="rounded-2xl bg-muted/60 p-4 text-sm">
    <summary class="flex cursor-pointer items-center gap-2">
      <span class="min-w-0 flex-1 space-y-1">
        <span class="block text-xs font-medium text-muted-foreground">{{ t('tickets.sources.' + source.type) }} · {{ source.reference }}</span>
        <span v-if="title" class="block break-words font-semibold">{{ title }}</span>
        <span class="block text-xs text-muted-foreground">{{ highlights }}</span>
      </span>
      <ChevronDown class="size-4 shrink-0" />
    </summary>
    <dl class="mt-3 space-y-2 border-t pt-3 text-xs">
      <div v-for="field in fields" :key="field.key" class="flex items-start justify-between gap-4">
        <dt class="text-muted-foreground">{{ t('tickets.recordFields.' + field.key) }}</dt>
        <dd class="min-w-0 break-words text-right tabular-nums">{{ format(field.key, field.value) }}</dd>
      </div>
    </dl>
  </details>
</template>
