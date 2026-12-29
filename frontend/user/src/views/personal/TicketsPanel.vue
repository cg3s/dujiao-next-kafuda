<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { MessagesSquare, Plus, RefreshCw } from 'lucide-vue-next'
import PanelHeading from '../../components/shared/PanelHeading.vue'
import TicketList from '../../components/ticket/TicketList.vue'
import TicketDialog from '../../components/ticket/TicketDialog.vue'
import TicketHours from '../../components/ticket/TicketHours.vue'
import { Button } from '../../components/ui/button'
import { useTicketList } from '../../composables/useTicketList'
import { usePageQuery } from '../../composables/usePageQuery'
import { useTicketStore } from '../../stores/ticket'
import { useUserAuthStore } from '../../stores/userAuth'
import { useAppStore } from '../../stores/app'
import type { Ticket } from '../../api/ticket'
import { currentUserToken } from '../../utils/memberView'
import { availableBusinesses, ticketBusinesses, ticketFilters, type ServiceRequest } from '../../utils/ticket'

const TicketThread = defineAsyncComponent(() => import('../../components/ticket/TicketThread.vue'))
const ServiceRequestDialog = defineAsyncComponent(() => import('../../components/ticket/ServiceRequestDialog.vue'))
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const patchQuery = usePageQuery()
const auth = useUserAuthStore()
const app = useAppStore()
const store = useTicketStore()
const ticketNo = computed(() => typeof route.query.ticket_no === 'string' && /^[\w-]{1,80}$/.test(route.query.ticket_no) ? route.query.ticket_no : '')
const creating = ref<{ initial?: ServiceRequest; related?: string }>()
const { data, filter, business, loading, page, error, refresh } = useTicketList(undefined, () => store.member, () => !ticketNo.value && !creating.value)
const canCreateService = computed(() => availableBusinesses(data.value?.businesses).some(key => key !== 'order'))

function select(no = '') {
  creating.value = undefined
  patchQuery({ ticket_no: no || undefined })
}
function updated() {
  void refresh()
  if (business.value || filter.value !== 'all') void store.refresh()
}
function followUp(ticket: Ticket) {
  if (!ticket.business || ticket.business === 'order') return
  select()
  creating.value = {
    initial: { business: ticket.business, reference_type: ticket.reference_type, reference_no: ticket.reference_no },
    related: ticket.ticket_no,
  }
}
function created(no: string) {
  select(no)
  updated()
}
watch(() => auth.token, () => { void router.replace('/me/orders') })
useEventListener(window, 'storage', event => {
  if ((event.key === 'user_token' || event.key === null) && auth.token !== currentUserToken()) {
    window.location.reload()
  }
})
</script>

<template>
  <div v-if="store.member" class="space-y-4">
    <PanelHeading :title="t('tickets.title')" :description="t('tickets.subtitle')" :icon="MessagesSquare">
      <template #actions>
        <Button size="sm" variant="outline" class="rounded-full" :disabled="loading" @click="refresh">
          <RefreshCw :class="{ 'animate-spin': loading }" />{{ t('tickets.refresh') }}
        </Button>
        <Button v-if="canCreateService" size="sm" class="rounded-full" @click="creating = {}">
          <Plus />{{ t('tickets.center.create') }}
        </Button>
        <Button v-else as-child size="sm" class="rounded-full">
          <RouterLink to="/me/orders">{{ t('orders.title') }}</RouterLink>
        </Button>
      </template>
    </PanelHeading>
    <p v-if="app.config?.tickets?.mode === 'paused'" role="status" class="text-sm text-muted-foreground">{{ t('tickets.paused') }}</p>
    <TicketHours :hours="data?.hours" />
    <div class="rounded-2xl border bg-card p-4 sm:p-5">
      <div class="mb-2 flex flex-wrap items-center gap-1.5">
        <select v-model="business" class="mr-2 rounded-xl border bg-background px-2 py-2 text-sm" :aria-label="t('tickets.center.allBusinesses')" @change="page = 1">
          <option value="">{{ t('tickets.center.allBusinesses') }}</option>
          <option v-for="key in ticketBusinesses" :key="key" :value="key">{{ t('tickets.businesses.' + key) }}</option>
        </select>
        <button v-for="key in ticketFilters" :key="key" type="button" :aria-pressed="key === filter"
          class="rounded-full px-3.5 py-2 text-xs font-semibold transition-colors sm:text-sm"
          :class="key === filter ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-secondary'"
          @click="filter = key; page = 1">
          {{ t('tickets.filters.' + key) }}
          <span v-if="data?.counts?.[key] != null" class="ml-1 text-xs tabular-nums opacity-80">{{ data.counts[key] }}</span>
        </button>
      </div>
      <TicketList v-model:page="page" show-order :data="data" :loading="loading" :error="error" @open="select" @refresh="refresh" />
    </div>
    <TicketDialog v-if="ticketNo" :title="t('tickets.thread')" :description="ticketNo" @dismiss="select()">
      <TicketThread :key="ticketNo" :ticket-no="ticketNo" @updated="updated" @follow-up="followUp" />
    </TicketDialog>
    <ServiceRequestDialog v-else-if="creating" v-bind="creating" @dismiss="creating = undefined" @open="created" />
  </div>
</template>
