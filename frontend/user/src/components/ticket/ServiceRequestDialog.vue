<script setup lang="ts">
import { computed, onMounted, onScopeDispose, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, Gift, Headset, LoaderCircle, MessageSquareText, ReceiptText, Search, Users, Wallet } from 'lucide-vue-next'
import { Button } from '../ui/button'
import { ticketAPI, ticketPageSize, type TicketPage, type TicketSource } from '../../api/ticket'
import { availableBusinesses, ticketReference, ticketSources, type ServiceBusiness, type ServiceRequest, type TicketSourceType } from '../../utils/ticket'
import TicketCreate from './TicketCreate.vue'
import TicketDialog from './TicketDialog.vue'
import TicketList from './TicketList.vue'
import TicketSourceSummary from './TicketSourceSummary.vue'

const props = defineProps<{ initial?: ServiceRequest; related?: string }>()
const emit = defineEmits<{ open: [no: string]; dismiss: [] }>()
const { t } = useI18n()
const api = ticketAPI()
const icons = { order: ReceiptText, consult: Headset, wallet: Wallet, sms: MessageSquareText, lottery: Gift, affiliate: Users }
const business = ref<ServiceBusiness>()
const options = ref<TicketPage>()
const businessList = computed(() => availableBusinesses(options.value?.businesses))
const screen = ref<'services' | 'records' | 'draft' | 'history'>('services')
const loading = ref(false)
const error = ref('')
const page = ref(1)
const records = ref<TicketSource[]>([])
const total = ref(0)
const search = ref('')
const exactNo = ref('')
const type = ref<TicketSourceType>()
const selection = ref<TicketSource>()
const types = computed(() => business.value ? ticketSources[business.value] : [])
const optional = computed(() => business.value === 'lottery' || business.value === 'affiliate')
const locked = !!props.initial?.reference_no
const canBack = computed(() => {
  if (props.related) return false
  if (locked) return screen.value === 'draft' && !!options.value?.total
  if (screen.value === 'records') return !props.initial
  return screen.value === 'draft' && (business.value !== 'consult' || !props.initial)
})
const service = computed<ServiceRequest | undefined>(() => business.value ? {
  business: business.value, reference_type: selection.value?.type, reference_no: selection.value?.reference,
} : undefined)
let request = 0
onScopeDispose(() => { request++ })

function draft(source?: TicketSource) {
  request++
  loading.value = false
  error.value = ''
  selection.value = source
  screen.value = 'draft'
}

async function loadRecords(next = 1) {
  if (!type.value) return
  const token = ++request
  loading.value = true
  error.value = ''
  records.value = []
  try {
    const result = await api.sources(type.value, next, exactNo.value)
    if (token !== request) return
    if (locked) {
      const source = result.items.find(item => item.type === type.value && String(item.reference) === exactNo.value)
      if (!source) error.value = t('tickets.center.notFound')
      else draft(source)
      return
    }
    page.value = next
    total.value = result.total
    records.value = result.items
  } catch (e) {
    if (token === request) error.value = (e as Error).message
  } finally {
    if (token === request) loading.value = false
  }
}

function chooseType(value: TicketSourceType) {
  type.value = value
  search.value = exactNo.value = ''
  void loadRecords()
}

function choose(key: ServiceBusiness) {
  business.value = key
  if (key === 'consult' || (props.related && !locked)) return draft()
  screen.value = 'records'
  if (props.initial?.reference_type && locked) {
    type.value = props.initial.reference_type
    exactNo.value = props.initial.reference_no!
    void loadRecords()
  } else {
    chooseType(types.value[0]!)
  }
}

async function load(next = 1) {
  const token = ++request
  loading.value = true
  error.value = ''
  try {
    const result = await api.list(next, 'all', ticketPageSize, props.initial)
    if (token !== request) return
    options.value = result
    page.value = next
    if (locked && result.total && !props.related) {
      business.value = props.initial?.business
      screen.value = 'history'
    } else if (!result.can_create || (props.initial && !result.businesses?.[props.initial.business])) {
      error.value = t('tickets.center.unavailable')
    } else if (props.initial) choose(props.initial.business)
  } catch (e) {
    if (token === request) error.value = (e as Error).message
  } finally {
    if (token === request) loading.value = false
  }
}

function back() {
  request++
  error.value = ''
  loading.value = false
  if (locked) {
    screen.value = 'history'
  } else if (screen.value === 'draft' && business.value !== 'consult') {
    screen.value = 'records'
  } else {
    business.value = undefined
    screen.value = 'services'
  }
}

function find() {
  exactNo.value = search.value.trim()
  if (exactNo.value && !ticketReference.test(exactNo.value)) {
    request++
    loading.value = false
    records.value = []
    total.value = 0
    error.value = ''
    return
  }
  void loadRecords()
}

onMounted(() => load())
</script>

<template>
  <TicketDialog :title="t(screen === 'history' ? 'tickets.history' : 'tickets.center.create')"
    :description="business ? t('tickets.businesses.' + business) : t('tickets.center.select')"
    :back="canBack" @back="back" @dismiss="emit('dismiss')">
    <div v-if="screen === 'history'" class="flex min-h-0 flex-1 flex-col">
      <div class="flex-1 overflow-y-auto p-4 sm:px-6">
        <TicketList :page="page" :data="options" :loading="loading" :error="error" show-order
          @update:page="load" @open="emit('open', $event)" @refresh="load(page)" />
      </div>
      <div v-if="business && options?.can_create && options.businesses?.[business]" class="border-t p-4">
        <Button class="w-full rounded-full" @click="choose(business)">{{ t('tickets.another') }}</Button>
      </div>
    </div>
    <TicketCreate v-else-if="screen === 'draft' && service && options" :service="service" :source="selection"
      :related="related" :hours="options.hours" :attachments-enabled="options.attachments_enabled" @open="emit('open', $event)" />
    <div v-else class="min-h-0 flex-1 space-y-4 overflow-y-auto overscroll-contain p-4 sm:p-6">
      <div v-if="screen === 'records' && !locked" class="space-y-3">
        <p class="text-sm text-muted-foreground">{{ t('tickets.center.chooseRecord') }}</p>
        <div v-if="types.length > 1" class="flex flex-wrap gap-1.5">
          <button v-for="key in types" :key="key" type="button" :aria-pressed="type === key"
            class="rounded-full px-3 py-2 text-xs font-semibold"
            :class="key === type ? 'bg-primary text-primary-foreground' : 'bg-muted hover:bg-secondary'" @click="chooseType(key)">
            {{ t('tickets.sources.' + key) }}
          </button>
        </div>
        <form class="flex gap-2" @submit.prevent="find">
          <input v-model="search" type="search" autocomplete="off" maxlength="128"
            class="min-w-0 flex-1 rounded-xl border bg-background px-3 py-2 text-base sm:text-sm"
            :aria-label="t('tickets.center.search')" :placeholder="t('tickets.center.search')" @search="!search && find()" />
          <Button type="submit" variant="outline" size="icon" :aria-label="t('tickets.center.search')"><Search /></Button>
        </form>
      </div>
      <p v-if="loading" role="status" class="flex justify-center gap-2 py-8 text-sm text-muted-foreground"><LoaderCircle class="size-4 animate-spin" />{{ t('common.loading') }}</p>
      <div v-else-if="error" role="alert" class="flex items-center justify-between gap-2 text-sm text-destructive">
        {{ error }}
        <Button size="sm" variant="outline" @click="screen === 'records' ? loadRecords() : load()">{{ t('errorBoundary.retry') }}</Button>
      </div>
      <div v-else-if="screen === 'services'" class="grid gap-2">
        <template v-for="key in businessList" :key="key">
          <RouterLink v-if="key === 'order'" to="/me/orders" class="service-type">
            <span><ReceiptText /></span>
            <div class="flex-1"><b>{{ t('tickets.businesses.order') }}</b><p>{{ t('tickets.serviceHints.order') }}</p></div>
            <ChevronRight class="size-4" />
          </RouterLink>
          <button v-else class="service-type" type="button" @click="choose(key)">
            <span><component :is="icons[key]" /></span>
            <div class="flex-1"><b>{{ t('tickets.businesses.' + key) }}</b><p>{{ t('tickets.serviceHints.' + key) }}</p></div>
            <ChevronRight class="size-4" />
          </button>
        </template>
      </div>
      <template v-else-if="screen === 'records' && !locked">
        <p v-if="!records.length" class="py-8 text-center text-sm text-muted-foreground">{{ t('tickets.center.noRecords') }}</p>
        <div v-else class="divide-y rounded-2xl border">
          <button v-for="record in records" :key="record.reference" type="button" class="flex w-full items-center justify-between gap-2 rounded-xl p-4 hover:bg-muted"
            @click="draft(record)">
            <TicketSourceSummary :source="record" compact />
            <ChevronRight class="size-4 shrink-0 text-muted-foreground" />
          </button>
        </div>
        <div v-if="total > ticketPageSize" class="flex items-center justify-between">
          <Button variant="outline" size="sm" :disabled="page === 1" @click="loadRecords(page - 1)">{{ t('orders.prevPage') }}</Button>
          <span class="text-xs tabular-nums text-muted-foreground">{{ page }} / {{ Math.ceil(total / ticketPageSize) }}</span>
          <Button variant="outline" size="sm" :disabled="page * ticketPageSize >= total" @click="loadRecords(page + 1)">{{ t('orders.nextPage') }}</Button>
        </div>
      </template>
    </div>
    <footer v-if="screen === 'records' && optional && !locked" class="shrink-0 border-t p-4">
      <Button type="button" variant="ghost" class="w-full rounded-full text-primary" @click="draft()">{{ t('tickets.center.noReference') }}</Button>
    </footer>
  </TicketDialog>
</template>

<style scoped>
.service-type {
  display: flex;
  align-items: center;
  gap: 0.875rem;
  padding: 1rem;
  text-align: start;
  color: var(--foreground);
  border: 1px solid var(--border);
  border-radius: 1rem;
  font-size: 0.9375rem;
}
.service-type:hover, .service-type:focus-visible { background: var(--muted); }
.service-type > span {
  display: grid;
  place-items: center;
  border-radius: 0.875rem;
  width: 2.625rem;
  height: 2.625rem;
  background: color-mix(in srgb, var(--primary) 9%, transparent);
  color: var(--primary);
}
.service-type p { margin-top: 0.25rem; font-size: 0.8125rem; color: var(--muted-foreground); }
</style>
