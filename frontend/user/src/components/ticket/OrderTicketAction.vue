<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { ChevronRight, Headset, Plus } from 'lucide-vue-next'
import { Button } from '../ui/button'
import { useAppStore } from '../../stores/app'
import { useTicketStore } from '../../stores/ticket'
import { useUserAuthStore } from '../../stores/userAuth'
import { useTicketList } from '../../composables/useTicketList'
import { toast } from '../../composables/useToast'
import type { TicketPage, TicketScope } from '../../api/ticket'
import type { OrderDisplayData } from '../../utils/orderPresentation'
import { hasContactChannels } from '../../utils/siteContact'
import { orderTicketLabels } from '../../utils/ticket'
import { isMemberView } from '../../utils/memberView'
import TicketDialog from './TicketDialog.vue'
import TicketList from './TicketList.vue'

const TicketThread = defineAsyncComponent(() => import('./TicketThread.vue'))
const TicketCreate = defineAsyncComponent(() => import('./TicketCreate.vue'))
const props = defineProps<{ order: OrderDisplayData; guestAuth?: TicketScope['guest']; dialogOnly?: boolean; adminAssist?: boolean; assistData?: TicketPage }>()
const emit = defineEmits<{ dismiss: [] }>()
const { t } = useI18n()
const app = useAppStore()
const auth = useUserAuthStore()
const store = useTicketStore()
const route = useRoute()
const scope = { orderNo: props.order.order_no, guest: props.guestAuth }
const active = computed(() => props.adminAssist ? Boolean(props.assistData) : (props.dialogOnly ? store.canStart('order') : store.active && (!!scope.guest || auth.isAuthenticated)))
const screen = ref<'list' | 'create' | 'thread'>()
const ticketNo = ref('')
const related = ref('')
const { data: fetchedData, page, error, loading, refresh } = useTicketList(scope, () => !props.adminAssist && active.value, () => screen.value === 'list')
const data = computed(() => props.adminAssist ? props.assistData : fetchedData.value)
const readOnly = isMemberView()
const canCreate = computed(() => !readOnly && data.value?.can_create && !!data.value.categories?.length)
const labels = computed(() => orderTicketLabels(props.order))
const title = computed(() => t(screen.value === 'thread' ? 'tickets.thread' : screen.value === 'list' ? 'tickets.history' : labels.value.action))

function dismiss() {
  screen.value = undefined
  ticketNo.value = ''
  related.value = ''
  emit('dismiss')
}

function create(previous = '') {
  related.value = previous
  screen.value = 'create'
}

function open(no: string) {
  if (props.adminAssist) {
    toast.info(t('orderDetail.adminAssistReadOnly'))
    return
  }
  ticketNo.value = no
  screen.value = 'thread'
}

function start() {
  if (!data.value?.total) {
    if (canCreate.value) create()
  } else if (!readOnly && !props.adminAssist && data.value.total === 1 && data.value.items[0]) open(data.value.items[0].ticket_no)
  else screen.value = 'list'
}

defineExpose({ start, available: computed(() => active.value && (canCreate.value || !!data.value?.total)) })

watch([() => auth.token, active], dismiss)
watch(data, (result, previous) => {
  if (previous || !result || screen.value) return
  if (props.dialogOnly) return start()
  if (canCreate.value && route.query.open_ticket === '1' && !scope.guest) {
    const prior = route.query.related
    if (typeof prior === 'string' && /^TK[A-Z0-9]{1,62}$/.test(prior)) create(prior)
    else if (!prior) start()
  }
})
</script>

<template>
  <template v-if="active">
    <button v-if="!dialogOnly && data && (canCreate || data.total)" type="button" aria-haspopup="dialog"
      class="group flex w-full items-center gap-2 rounded-2xl border border-indigo-200 bg-indigo-50/80 p-3 text-left transition-colors hover:border-indigo-400 hover:bg-indigo-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-500 sm:gap-3 sm:px-4 dark:border-indigo-400/30 dark:bg-indigo-400/10 dark:hover:border-indigo-400/60 dark:hover:bg-indigo-400/15"
      @click="start">
      <span class="grid shrink-0 place-items-center text-indigo-600 sm:size-10 sm:rounded-full sm:bg-indigo-100 dark:text-indigo-300 dark:sm:bg-indigo-400/15">
        <Headset aria-hidden="true" class="size-5 sm:size-6" />
      </span>
      <span class="min-w-0 flex-1">
        <span class="block text-sm font-semibold text-foreground">{{ t(data.total ? labels.progress : 'tickets.orderHelp') }}</span>
        <span v-if="!data.total" class="mt-0.5 hidden text-xs text-foreground/70 sm:block">{{ t('tickets.orderHelpHint') }}</span>
        <span v-else class="flex flex-wrap items-center gap-x-2 text-xs text-foreground/75">
          <span v-if="data.total === 1 && data.items[0]">{{ t('tickets.status.' + data.items[0].status) }}</span>
          <span v-if="data.unread_count" class="inline-flex items-center gap-1 font-semibold text-indigo-700 dark:text-indigo-200">
            <span class="size-1.5 rounded-full bg-current" />{{ t('tickets.unread') }}
          </span>
        </span>
      </span>
      <span class="inline-flex h-9 shrink-0 items-center gap-1 rounded-full bg-indigo-600 px-3 text-sm font-semibold text-white shadow-sm transition-colors group-hover:bg-indigo-700 sm:h-10 sm:px-4">
        {{ t(data.total ? 'tickets.view' : labels.action) }}
        <ChevronRight aria-hidden="true" class="size-4" />
      </span>
    </button>
    <span v-else-if="!dialogOnly && data && app.config?.tickets?.mode === 'paused'" class="text-xs text-muted-foreground">
      {{ t('tickets.paused') }} {{ hasContactChannels(app.config?.contact) ? t('tickets.useContact') : '' }}
    </span>
    <TicketDialog v-if="dialogOnly || screen" :title="title" :description="screen === 'thread' ? ticketNo : scope.orderNo"
      :back="!!data && screen !== 'list' && (data.total > 1 || (screen === 'create' && data.total > 0))"
      @back="screen = 'list'" @dismiss="dismiss">
      <div v-if="!data || screen === 'list'" class="overflow-y-auto px-4 sm:px-6">
        <TicketList v-model:page="page" :data="data" :loading="loading" :error="error" @open="open" @refresh="refresh" />
      </div>
      <p v-else-if="!screen" role="status" class="p-6 text-sm text-muted-foreground">
        {{ t('tickets.center.unavailable') }} {{ hasContactChannels(app.config?.contact) ? t('tickets.useContact') : '' }}
      </p>
      <TicketCreate v-else-if="screen === 'create'" :scope="scope" :order="order" :categories="data.categories"
        :targets="data.targets" :related="related" :hours="data.hours" :attachments-enabled="data.attachments_enabled"
        :admin-assist="adminAssist" @open="open($event); refresh()" />
      <TicketThread v-else :key="ticketNo" :scope="scope" :ticket-no="ticketNo" :can-create="canCreate"
        @updated="refresh" @create="create" />
      <div v-if="canCreate && screen !== 'create'" class="shrink-0 border-t px-4 py-2 text-center">
        <Button type="button" variant="ghost" size="sm" class="rounded-full" @click="create()"><Plus />{{ t('tickets.another') }}</Button>
      </div>
    </TicketDialog>
  </template>
</template>
