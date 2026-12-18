<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { MessageSquareText } from 'lucide-vue-next'
import { useTicketStore } from '../../stores/ticket'
import { useUserAuthStore } from '../../stores/userAuth'
import type { ServiceBusiness, TicketSourceType } from '../../utils/ticket'

const ServiceRequestDialog = defineAsyncComponent(() => import('./ServiceRequestDialog.vue'))
const props = defineProps<{ business: ServiceBusiness; referenceType?: TicketSourceType; reference?: string | number }>()
const { t } = useI18n()
const store = useTicketStore()
const auth = useUserAuthStore()
const router = useRouter()
const showing = ref(false)
const visible = computed(() => store.canStart(props.business) && (!props.referenceType || !!props.reference))
watch([() => auth.token, visible, () => props.reference], () => { showing.value = false })

function open(no: string) {
  showing.value = false
  void router.push({ path: '/me/tickets', query: { ticket_no: no } })
}
</script>

<template>
  <button v-if="visible" type="button"
    class="inline-flex shrink-0 items-center gap-1 rounded-lg py-1.5 text-xs font-medium text-primary hover:underline"
    @keydown.enter.stop @click.prevent.stop="showing = true">
    <MessageSquareText class="size-3.5" />{{ t('tickets.center.feedback') }}
  </button>
  <ServiceRequestDialog v-if="visible && showing"
    :initial="{ business, reference_type: referenceType, reference_no: reference?.toString() }"
    @open="open" @dismiss="showing = false" />
</template>
