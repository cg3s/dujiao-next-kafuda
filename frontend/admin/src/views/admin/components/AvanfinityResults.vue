<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import type { LiveSnapshot } from '@/api/avanfinityLive'
import { formatDate } from '@/utils/format'

const props = defineProps<{ result: LiveSnapshot; page: number; detail: boolean }>()
const emit = defineEmits<{ page: [number]; order: [string] }>()
const { t, te } = useI18n()
const label = (key: string) => t('avanfinity.live.' + key)
const state = (value: string) => te('avanfinity.live.states.' + value) ? label('states.' + value) : value
const yn = (flag: boolean | null) => flag == null ? '—' : label(flag ? 'yes' : 'no')
const balances = ['balance', 'totalBalance', 'riskLockedBalance', 'retryReservedBalance'] as const
const orders = computed(() => {
  const r = props.result
  return r.resource === 'orders' ? r.data.list : r.resource === 'order' ? [r.data] : []
})
</script>

<template>
  <div class="space-y-3 text-sm">
    <template v-if="result.resource === 'balance'">
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <div v-for="field in balances" :key="field" class="rounded-lg bg-muted/50 p-4">
          <p class="text-xs text-muted-foreground">{{ label('amounts.' + field) }}</p>
          <p class="mt-2 break-all font-mono text-lg font-semibold" :class="{ 'text-emerald-600 dark:text-emerald-400': field === 'balance' }">
            {{ result.data[field] }}
          </p>
        </div>
      </div>
      <p class="hint">{{ label('balanceHint') }}</p>
    </template>
    <template v-if="result.resource === 'plans'">
      <p class="hint">{{ label('version') }} {{ result.data.version }} · {{ label('plansHint') }}</p>
      <div v-if="result.data.plans.length" class="overflow-x-auto">
        <table>
          <thead><tr><th v-for="k in ['plan','enabled','currency','fee','expected','min','max']" :key="k">{{ label(k) }}</th></tr></thead>
          <tbody><tr v-for="p in result.data.plans" :key="p.key">
            <td>{{ p.key }}</td><td>{{ yn(p.enabled) }}</td><td>{{ p.currency }}</td><td>{{ p.customerServiceFee }}</td>
            <td>{{ p.expectedAmountMinor ?? '—' }}</td><td>{{ p.minAmountMinor ?? '—' }}</td><td>{{ p.maxAmountMinor ?? '—' }}</td>
          </tr></tbody>
        </table>
      </div>
      <p v-else class="hint">{{ label('none') }}</p>
      <div class="flex flex-wrap items-center gap-2">
        <span class="hint">{{ label('regions') }}</span>
        <span v-for="region in result.data.checkoutCountries" :key="region.country + region.currency" class="rounded-md bg-muted px-2 py-1 text-xs">
          {{ region.country }} · {{ region.currency }}
        </span>
      </div>
    </template>
    <template v-if="result.resource === 'products'">
      <p class="hint">{{ label('productsHint') }}</p>
      <div v-if="result.data.length" class="overflow-x-auto">
        <table>
          <thead><tr><th v-for="k in ['product','openFee','rate','min','max','canOpen','blocked']" :key="k">{{ label(k) }}</th></tr></thead>
          <tbody><tr v-for="p in result.data" :key="p.productCode">
            <td>{{ p.productCode }}</td><td>{{ p.openFee }}</td><td>{{ p.rechargeRate }}</td><td>{{ p.minAmount }}</td><td>{{ p.maxAmount }}</td>
            <td>{{ yn(p.canOpen) }}</td><td>{{ yn(p.openAiBlocked || p.openaiDisabled || p.googleChatgptBlocked ? true
              : p.openAiBlocked == null || p.openaiDisabled == null || p.googleChatgptBlocked == null ? null : false) }}</td>
          </tr></tbody>
        </table>
      </div>
      <p v-else class="hint">{{ label('none') }}</p>
    </template>
    <template v-if="result.resource === 'quotes'">
      <p class="hint">{{ label('quotesHint') }}</p>
      <div v-if="result.data.length" class="max-h-96 overflow-auto">
        <table>
          <thead><tr><th v-for="k in ['plan','region','local','usd','observedAt','fxDate']" :key="k">{{ label(k) }}</th></tr></thead>
          <tbody><tr v-for="q in result.data" :key="q.plan + q.country + q.currency">
            <td>{{ q.plan }}</td><td>{{ q.country }}</td><td>{{ q.amountMajor }} {{ q.currency }}</td><td>{{ q.amountUsd }}</td>
            <td>{{ formatDate(q.observedAt) }}</td><td>{{ q.fxDate }}</td>
          </tr></tbody>
        </table>
      </div>
      <p v-else class="hint">{{ label('none') }}</p>
    </template>
    <template v-if="result.resource === 'order' || result.resource === 'orders'">
      <p class="hint">{{ label('orderHint') }}</p>
      <article v-for="order in orders" :key="order.id" class="space-y-3 rounded-lg border p-3">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="min-w-0">
            <p class="break-all font-mono text-xs">{{ order.id }}</p>
            <p class="hint">{{ order.plan }} · {{ formatDate(order.updatedAt) }} · {{ label('revision') }} {{ order.revision }}</p>
          </div>
          <Button v-if="result.resource === 'orders' && detail" variant="outline" size="sm" @click="emit('order', order.id)">{{ label('lookup') }}</Button>
        </div>
        <dl class="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-5">
          <div><dt>{{ label('status') }}</dt><dd>{{ state(order.status) }}</dd></div>
          <div><dt>{{ label('payment') }}</dt><dd>{{ state(order.payment.status) }}</dd></div>
          <div><dt>{{ label('target') }}</dt><dd>{{ yn(order.payment.targetConfirmed) }}</dd></div>
          <div><dt>{{ label('processing') }}</dt><dd>{{ state(order.processing.status) }}</dd></div>
          <div><dt>{{ label('operation') }}</dt><dd>{{ order.operationStatus }}</dd></div>
        </dl>
      </article>
      <p v-if="!orders.length" class="hint">{{ label('none') }}</p>
      <div v-if="result.resource === 'orders'" class="flex flex-wrap items-center justify-end gap-2">
        <Button variant="outline" size="sm" :disabled="page <= 1" @click="emit('page', page - 1)">{{ label('prev') }}</Button>
        <span class="hint">{{ page }} / {{ Math.max(1, Math.ceil(result.data.total / 20)) }}</span>
        <Button variant="outline" size="sm" :disabled="page >= 100000 || page * 20 >= result.data.total" @click="emit('page', page + 1)">{{ label('next') }}</Button>
      </div>
    </template>
  </div>
</template>

<style scoped>
@reference "../../../style.css";
table { @apply w-full text-left text-sm tabular-nums; }
th, td { @apply whitespace-nowrap border-b px-3 py-2; }
th { @apply sticky top-0 bg-muted text-xs font-medium; }
dt, .hint { @apply text-xs leading-5 text-muted-foreground; }
dd { @apply break-words font-medium; }
</style>
