<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { MessageSquareText, Plus } from 'lucide-vue-next'
import { Button } from '../ui/button'
import { useAppStore } from '../../stores/app'
import { useTicketStore } from '../../stores/ticket'
import { useUserAuthStore } from '../../stores/userAuth'
import { useTicketList } from '../../composables/useTicketList'
import type { TicketScope } from '../../api/ticket'
import type { OrderDisplayData } from '../../utils/orderPresentation'
import { hasContactChannels } from '../../utils/siteContact'
import TicketDialog from './TicketDialog.vue'
import TicketList from './TicketList.vue'

const TicketThread = defineAsyncComponent(() => import('./TicketThread.vue'))
const TicketCreate = defineAsyncComponent(() => import('./TicketCreate.vue'))
const props = defineProps<{ order: OrderDisplayData; guestAuth?: TicketScope['guest'] }>()
const { t } = useI18n()
const app = useAppStore()
const auth = useUserAuthStore()
const store = useTicketStore()
const route = useRoute()
const scope = { orderNo: props.order.order_no, guest: props.guestAuth }
const active = computed(() => store.active && (!!scope.guest || auth.isAuthenticated))
const screen = ref<'list' | 'create' | 'thread'>()
const ticketNo = ref('')
const related = ref('')
const { data, page, error, loading, refresh } = useTicketList(scope, () => active.value, () => screen.value === 'list')
const canCreate = computed(() => data.value?.can_create && !!data.value.categories?.length)
const title = computed(() => t(screen.value === 'create' ? 'tickets.create' : screen.value === 'list' ? 'tickets.history' : 'tickets.thread'))

function dismiss() {
  screen.value = undefined
  ticketNo.value = ''
  related.value = ''
}

function create(previous = '') {
  related.value = previous
  screen.value = 'create'
}

function open(no: string) {
  ticketNo.value = no
  screen.value = 'thread'
}

function start() {
  if (!data.value?.total) create()
  else if (data.value.total === 1 && data.value.items[0]) open(data.value.items[0].ticket_no)
  else screen.value = 'list'
}

watch([() => auth.token, active], dismiss)
watch(data, (result, previous) => {
  if (!previous && result && canCreate.value && route.query.open_ticket === '1' && !scope.guest && !screen.value) {
    const prior = route.query.related
    if (typeof prior === 'string' && /^TK[A-Z0-9]{1,62}$/.test(prior)) create(prior)
    else if (!prior) start()
  }
})
</script>

<template>
  <template v-if="active && data">
    <Button v-if="canCreate || data.total" type="button" size="sm" variant="outline" class="rounded-full" @click="start">
      <MessageSquareText />
      {{ t(data.total ? 'tickets.view' : 'tickets.create') }}
      <span v-if="data.total === 1 && data.items[0]">· {{ t('tickets.status.' + data.items[0].status) }}</span>
      <span v-if="data.unread_count" role="img" :aria-label="t('tickets.unread')" class="size-2 rounded-full bg-blue-500" />
    </Button>
    <span v-else-if="app.config?.tickets?.mode === 'paused'" class="text-xs text-muted-foreground">
      {{ t('tickets.paused') }} {{ hasContactChannels(app.config?.contact) ? t('tickets.useContact') : '' }}
    </span>
    <TicketDialog v-if="screen" :title="title" :description="screen === 'thread' ? ticketNo : scope.orderNo"
      :back="screen !== 'list' && (data.total > 1 || (screen === 'create' && data.total > 0))"
      @back="screen = 'list'" @dismiss="dismiss">
      <div v-if="screen === 'list'" class="overflow-y-auto px-4 sm:px-6">
        <TicketList v-model:page="page" :data="data" :loading="loading" :error="error" @open="open" @refresh="refresh" />
      </div>
      <TicketCreate v-else-if="screen === 'create'" :scope="scope" :order="order" :categories="data.categories"
        :targets="data.targets" :related="related" :hours="data.hours" :attachments-enabled="data.attachments_enabled"
        @open="open($event); refresh()" />
      <TicketThread v-else :key="ticketNo" :scope="scope" :ticket-no="ticketNo" :can-create="canCreate"
        @updated="refresh" @create="create" />
      <div v-if="canCreate && screen !== 'create'" class="shrink-0 border-t px-4 py-2 text-center">
        <Button type="button" variant="ghost" size="sm" class="rounded-full" @click="create()"><Plus />{{ t('tickets.another') }}</Button>
      </div>
    </TicketDialog>
  </template>
</template>
