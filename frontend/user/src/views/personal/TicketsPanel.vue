<script setup lang="ts">
import { computed, defineAsyncComponent, watch } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { MessagesSquare, RefreshCw } from 'lucide-vue-next'
import PanelHeading from '../../components/shared/PanelHeading.vue'
import TicketList from '../../components/ticket/TicketList.vue'
import TicketDialog from '../../components/ticket/TicketDialog.vue'
import TicketHours from '../../components/ticket/TicketHours.vue'
import { Button } from '../../components/ui/button'
import { useTicketList } from '../../composables/useTicketList'
import { useTicketStore } from '../../stores/ticket'
import { useUserAuthStore } from '../../stores/userAuth'
import { useAppStore } from '../../stores/app'
import { ticketFilters } from '../../utils/ticket'

const TicketThread = defineAsyncComponent(() => import('../../components/ticket/TicketThread.vue'))
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useUserAuthStore()
const app = useAppStore()
const store = useTicketStore()
const ticketNo = computed(() => typeof route.query.ticket_no === 'string' && /^[\w-]{1,80}$/.test(route.query.ticket_no) ? route.query.ticket_no : '')
const { data, filter, loading, page, error, refresh } = useTicketList(undefined, () => store.member, () => !ticketNo.value)

function select(no = '') {
  void router.replace({ path: '/me/tickets', query: no ? { ticket_no: no } : {} })
}
function updated() {
  void refresh()
  if (filter.value !== 'all') void store.refresh()
}
watch(() => auth.token, () => { void router.replace('/me/orders') })
useEventListener(window, 'storage', event => {
  if ((event.key === 'user_token' || event.key === null) && auth.token !== localStorage.getItem('user_token')) {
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
        <Button as-child size="sm" class="rounded-full">
          <RouterLink to="/me/orders">{{ t('orders.title') }}</RouterLink>
        </Button>
      </template>
    </PanelHeading>
    <p v-if="app.config?.tickets?.mode === 'paused'" role="status" class="text-sm text-muted-foreground">{{ t('tickets.paused') }}</p>
    <TicketHours :hours="data?.hours" />
    <div class="rounded-2xl border bg-card p-4 sm:p-5">
      <div class="mb-2 flex flex-wrap gap-1.5">
        <button v-for="key in ticketFilters" :key="key" type="button" :aria-pressed="key === filter"
          class="rounded-full px-3.5 py-2 text-xs font-semibold transition-colors sm:text-sm"
          :class="key === filter ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-secondary'"
          @click="filter = key">{{ t('tickets.filters.' + key) }}</button>
      </div>
      <TicketList v-model:page="page" show-order :data="data" :loading="loading" :error="error" @open="select" @refresh="refresh" />
    </div>
    <TicketDialog v-if="ticketNo" :title="t('tickets.thread')" :description="ticketNo" @dismiss="select()">
      <TicketThread :key="ticketNo" :ticket-no="ticketNo" @updated="updated" />
    </TicketDialog>
  </div>
</template>
