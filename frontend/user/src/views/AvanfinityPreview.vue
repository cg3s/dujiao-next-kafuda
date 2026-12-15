<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, FlaskConical, RefreshCw, ShieldCheck } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { simulationSession } from '../api/avanfinityPreview'
import { ApiRequestError } from '../api/client'
import { simulationActions, type SimulationAction, type SimulationPreview } from '../../../shared/avanfinitySimulation'

const props = defineProps<{ checkoutKey: string }>()
const { t } = useI18n()
const label = (key: string) => t('avanfinityPreview.' + key)
const session = simulationSession(props.checkoutKey)
const order = ref<SimulationPreview>()
const error = ref('')
const busy = ref(false)
const step = computed(() => {
  switch (order.value?.stage) {
    case 'pending_payment': return 0
    case 'awaiting_authorization': return 1
    case 'completed': return 3
    default: return 2
  }
})
const actions = computed(() => {
  const o = order.value
  return o ? simulationActions(o.stage, o.reason).filter(a => a !== 'reconcile') : []
})
let timer: number | undefined
let closed = false

function exit() {
  closed = true
  order.value = undefined
  window.clearTimeout(timer)
  error.value = label('error')
}
function check() {
  if (!session?.current()) exit()
}

async function load(action?: Exclude<SimulationAction, 'reconcile'>) {
  if (closed || busy.value) return
  if (!session?.current()) return exit()
  window.clearTimeout(timer)
  busy.value = true
  error.value = ''
  try {
    const next = await session.request(action && order.value ? { action, version: order.value.version } : undefined)
    if (closed || !session.current()) return exit()
    order.value = next
    // This moves only the local fixture forward. An ambiguous result
    // requires a deliberate lookup and never triggers another submission.
    if (next.stage === 'processing') timer = window.setTimeout(() => load('query'), 1600)
  } catch (err) {
    if (closed || !session.current() || (err instanceof ApiRequestError && [401, 403].includes(err.status ?? 0))) return exit()
    error.value = err instanceof ApiRequestError ? err.message : label('error')
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  window.addEventListener('storage', check)
  window.addEventListener('pageshow', check)
  window.addEventListener('focus', check)
  void load()
})
onBeforeUnmount(() => {
  exit()
  window.removeEventListener('storage', check)
  window.removeEventListener('pageshow', check)
  window.removeEventListener('focus', check)
})
</script>

<template>
  <main class="mx-auto w-full max-w-3xl space-y-5 px-4 py-8 sm:py-14">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="flex items-center gap-2 text-xl font-semibold"><FlaskConical class="size-5" />{{ label('title') }}</h1>
      <Button variant="outline" size="sm" :disabled="busy || !session?.current()" @click="load()">
        <RefreshCw class="size-4" :class="{ 'animate-spin': busy }" />{{ label('refresh') }}
      </Button>
    </header>
    <div class="flex items-start gap-2 rounded-xl border bg-muted/50 p-4 text-sm">
      <ShieldCheck class="size-5 shrink-0" />{{ label('notice') }}
    </div>
    <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
    <template v-if="order">
      <section class="rounded-3xl border bg-card p-5 shadow-sm sm:p-7">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b pb-4 text-xs text-muted-foreground">
          <span class="break-all font-mono">{{ order.order_no }}</span>{{ label(order.buyer) }}
        </div>
        <div class="flex flex-wrap items-center justify-between gap-4 pt-5">
          <div class="min-w-0">
            <h2 class="break-words text-xl font-bold">{{ order.title }}</h2>
            <p class="mt-1 text-sm text-muted-foreground">{{ order.plan }} · {{ order.country }} × 1</p>
          </div>
          <strong class="text-xl tabular-nums">{{ order.sale_cny }} CNY</strong>
        </div>
      </section>
      <section class="rounded-3xl border bg-card px-3 py-7 shadow-sm sm:p-8" aria-live="polite">
        <ol v-if="order.stage !== 'refunded'" class="grid grid-cols-3">
          <li v-for="(key, index) in ['step1','step2','step3']" :key="key" class="relative flex flex-col items-center gap-3">
            <div v-if="index < 2" class="absolute left-1/2 top-4 h-0.5 w-full" :class="index < step ? 'bg-emerald-600' : 'bg-muted'" />
            <span class="relative grid size-8 place-items-center rounded-full text-sm font-semibold"
              :class="index < step ? 'bg-emerald-600 text-white' : index === step ? 'bg-primary text-primary-foreground' : 'bg-muted text-muted-foreground'">
              <Check v-if="index < step" class="size-4" /><template v-else>{{ index + 1 }}</template>
            </span>
            <span class="text-center text-xs font-medium sm:text-sm">{{ label(key) }}</span>
          </li>
        </ol>
        <div class="mt-6 space-y-3 rounded-2xl p-5 text-center" :class="order.stage === 'completed' ? 'bg-emerald-500/10' : 'bg-muted/50'">
          <h2 class="text-lg font-semibold">{{ label(order.stage) }}</h2>
          <p v-if="order.reason" class="text-sm text-muted-foreground">{{ label(order.reason) }}</p>
          <p v-if="order.stage === 'awaiting_authorization'" class="text-sm">{{ label('account') }} · demo@example.test</p>
          <p v-if="order.completed_at" class="text-sm text-muted-foreground">{{ new Date(order.completed_at).toLocaleString() }}</p>
          <div v-if="actions.length" class="flex flex-wrap justify-center gap-2">
            <Button v-for="action in actions" :key="action" :disabled="busy" :variant="action === 'refund' ? 'outline' : 'default'" @click="load(action)">
              {{ label(action) }}
            </Button>
          </div>
        </div>
      </section>
    </template>
  </main>
</template>
