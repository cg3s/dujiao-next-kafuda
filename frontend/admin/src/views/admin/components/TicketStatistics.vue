<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, RefreshCw } from 'lucide-vue-next'
import { ticketAPI, type TicketStatistics, type TicketCategory } from '@/api/tickets'
import { Button } from '@/components/ui/button'

const { t, n } = useI18n()
const emit = defineEmits<{ select: [from: string, to: string, category: TicketCategory | '', overdue: boolean] }>()
const data = ref<TicketStatistics>()
const loading = ref(false)
const failed = ref(false)
const start = ref('')
const end = ref('')
const invalid = computed(() => !!start.value && !!end.value &&
  (end.value < start.value || Date.parse(end.value) - Date.parse(start.value) >= 366 * 86400000))
const metrics = ['total', 'waiting', 'overdue', 'resolved', 'reopened', 'first_response_minutes', 'resolution_minutes'] as const
const duration = (minutes: number | null) => {
  if (minutes == null) return '—'
  const options = { maximumFractionDigits: 1 }
  return minutes < 60 ? t('tickets.stats.minutes', { n: n(minutes, options) })
    : t('tickets.stats.hours', { n: n(minutes / 60, options) })
}
let disposed = false
async function fetchStats(initial = false) {
  if (loading.value || (!initial && (invalid.value || !start.value || !end.value))) return
  loading.value = true
  failed.value = false
  try {
    const result = await ticketAPI.statistics(initial ? {} : { from: start.value, to: end.value })
    if (disposed) return
    data.value = result
    start.value = result.from
    end.value = result.to
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
function select(category: TicketCategory | '', overdue = false) {
  if (data.value) emit('select', data.value.from, data.value.to, category, overdue)
}
onMounted(() => fetchStats(true))
onUnmounted(() => { disposed = true })
</script>

<template>
  <div class="min-w-0 rounded-xl border bg-card p-4 shadow-sm">
    <form class="flex flex-wrap items-center gap-2 text-xs" @submit.prevent="fetchStats()">
      <h2 class="mr-auto text-sm font-semibold">{{ t('tickets.stats.title') }}</h2>
      <label class="inline-flex flex-wrap items-center gap-1">
        {{ t('tickets.from') }}
        <input v-model="start" type="date" class="h-8 min-w-0 rounded-md border bg-background px-2" :disabled="loading" :max="end" required />
      </label>
      <label class="inline-flex flex-wrap items-center gap-1">
        {{ t('tickets.to') }}
        <input v-model="end" type="date" class="h-8 min-w-0 rounded-md border bg-background px-2" :disabled="loading" :min="start" required />
      </label>
      <Button type="submit" variant="secondary" size="sm" :disabled="loading || invalid || !start || !end">{{ t('tickets.stats.apply') }}</Button>
      <Button type="button" variant="ghost" size="sm" :disabled="loading" @click="fetchStats(true)">
        <RefreshCw :class="{ 'animate-spin': loading }" />{{ t('tickets.stats.recent') }}
      </Button>
    </form>
    <p v-if="invalid || failed" role="alert" class="mt-2 text-xs text-destructive">{{ t(invalid ? 'tickets.stats.range' : 'tickets.loadFailed') }}</p>
    <div v-if="loading && !data" class="mt-4 h-32 animate-pulse rounded-md bg-muted" />
    <template v-if="data">
      <p class="mt-2 text-xs leading-5 text-muted-foreground">
        {{ data.from }} – {{ data.to }} · {{ data.timezone }} · {{ t('tickets.stats.hint') }}
      </p>
      <div class="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4">
        <component :is="key === 'overdue' ? 'button' : 'div'" v-for="key in (['total', 'overdue', 'first_response_minutes', 'resolution_minutes'] as const)"
          :key="key" class="rounded-lg bg-muted/60 px-3 py-2.5 text-left" :class="{ 'hover:bg-destructive/10': key === 'overdue' }"
          @click="key === 'overdue' && select('', true)">
          <div class="flex items-center gap-1 text-xs text-muted-foreground">{{ t('tickets.stats.' + key) }}<ArrowUpRight v-if="key === 'overdue'" class="size-3" /></div>
          <div class="mt-1 text-lg font-semibold tabular-nums" :class="{ 'text-destructive': key === 'overdue' && data.total.overdue > 0 }">
            {{ key === 'total' || key === 'overdue' ? data.total[key] : duration(data.total[key]) }}
          </div>
        </component>
      </div>
      <div class="mt-3 overflow-x-auto">
        <table class="w-full whitespace-nowrap text-right text-xs tabular-nums">
          <thead><tr class="border-b text-muted-foreground">
            <th class="sticky left-0 bg-card py-2 pr-2 text-left font-medium">{{ t('tickets.category') }}</th>
            <th v-for="key in metrics" :key="key" class="px-2 py-2 font-medium">{{ t('tickets.stats.' + key) }}</th>
          </tr></thead>
          <tbody>
            <tr v-for="row in data.items" :key="row.category" class="border-b last:border-b-0">
              <th class="sticky left-0 bg-card pr-2 text-left font-medium">
                <button type="button" class="inline-flex items-center gap-1 py-2.5 text-primary hover:underline" @click="select(row.category)">
                  {{ t('tickets.categories.' + row.category) }}<ArrowUpRight class="size-3" />
                </button>
              </th>
              <td v-for="key in metrics" :key="key" class="px-2">
                <button v-if="key === 'overdue' && row.overdue" class="font-semibold text-destructive underline underline-offset-4"
                  :aria-label="t('tickets.categories.' + row.category) + ' ' + t('tickets.queue.overdue')" @click="select(row.category, true)">{{ row.overdue }}</button>
                <template v-else>{{ key.endsWith('_minutes') ? duration(row[key]) : row[key] }}</template>
              </td>
            </tr>
          </tbody>
          <tfoot><tr class="border-t bg-muted/40 font-semibold">
            <th class="sticky left-0 bg-card py-2.5 text-left">{{ t('admin.common.all') }}</th>
            <td v-for="key in metrics" :key="key" class="px-2">{{ key.endsWith('_minutes') ? duration(data.total[key]) : data.total[key] }}</td>
          </tr></tfoot>
        </table>
      </div>
    </template>
  </div>
</template>
