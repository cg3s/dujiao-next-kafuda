<template>
  <GroupProgress v-if="result?.group" :key="result.group.id" :group="result.group" in-order @update="result.group = $event" />
  <section v-else-if="result?.offer && (result.eligible || awaitingDelivery)" class="rounded-[22px] border border-indigo-500/15 bg-indigo-500/6 p-5 text-sm sm:p-6">
    <div class="flex flex-wrap items-center gap-4">
      <GroupFaces :count="1" :size="2" />
      <div class="min-w-48 flex-1">
        <h2 class="text-base font-semibold">{{ t('groupBuy.preview', { reward: '¥' + (result.offer.tiers?.[0]?.leader_reward || result.offer.leader_reward) }) }}</h2>
        <p class="mt-1 text-muted-foreground">{{ t(awaitingDelivery ? 'groupBuy.afterDelivery' : 'groupBuy.inviteTime', { hours: result.offer.invite_hours }) }}</p>
      </div>
      <button v-if="result.eligible && !awaitingDelivery" ref="invite" class="min-h-11 rounded-full bg-indigo-600 px-5 font-semibold text-white" type="button"
        :aria-expanded="expanded" @click="expanded = !expanded">{{ t('groupBuy.invite') }}</button>
    </div>
    <div v-if="expanded && result.eligible && !awaitingDelivery" class="mt-4 space-y-3">
      <GroupRules :offer="result.offer" />
      <p v-if="error" role="alert" class="text-destructive">{{ error }}</p>
      <button type="button" class="min-h-11 rounded-full bg-foreground px-5 font-semibold text-background disabled:opacity-50" :disabled="busy || readOnly" @click="create">
        {{ t('groupBuy.create') }}
      </button>
      <p v-if="readOnly" class="text-xs text-muted-foreground">{{ t('memberView.readOnlyAction') }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useDocumentVisibility, useElementVisibility } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { type Eligibility, groupBuyAPI } from '@/api/groupBuy'
import { useAppStore } from '@/stores/app'
import { useUserAuthStore } from '@/stores/userAuth'
import { groupKey } from '@/utils/groupBuy'
import { isMemberView } from '@/utils/memberView'
import { useGroupEvents } from '@/composables/useGroupEvents'
import { orderProductGroups, type OrderDisplayData } from '@/utils/orderPresentation'
import GroupProgress from './GroupProgress.vue'
import GroupFaces from './GroupFaces.vue'
import GroupRules from './GroupRules.vue'

const props = defineProps<{ order: OrderDisplayData }>()
const readOnly = isMemberView()
const app = useAppStore()
const auth = useUserAuthStore()
const { t } = useI18n()
const result = ref<Eligibility>()
const busy = ref(false)
const expanded = ref(false)
const error = ref('')
const awaitingDelivery = computed(() => !['completed', 'delivered'].includes(props.order.status))
const inviteVisible = useElementVisibility(useTemplateRef<HTMLButtonElement>('invite'))
const visibility = useDocumentVisibility()
const record = useGroupEvents()
watch([inviteVisible, visibility, result], ([visible, state, checked]) => {
  if (!visible || state !== 'visible' || awaitingDelivery.value || !checked?.eligible || !checked.offer || checked.group) return
  if (checked.expires_at && Date.parse(checked.expires_at) <= app.getServerTime()) return
  record({ order_no: props.order.order_no, campaign_id: checked.offer.campaign_id, action: 'exposed' })
}, { flush: 'post' })
let key = ''
watch(() => [props.order.order_no, props.order.status, auth.token, app.isResellerTenant], (_, __, cleanup) => {
  result.value = undefined
  expanded.value = false
  key = ''
  error.value = ''
  if (!auth.isAuthenticated || app.isResellerTenant || !props.order.order_no) return
  let current = true
  cleanup(() => { current = false })
  groupBuyAPI.eligibility(props.order.order_no).then(async data => {
    if (!current) return
    if (!data.group && !data.offer && ['paid', 'fulfilling'].includes(props.order.status)) {
      const items = orderProductGroups(props.order).flatMap(row => row.items)
      const sku = Number((items[0]?.sku_snapshot as { sku_id?: unknown })?.sku_id)
      if (items.length === 1 && items[0]?.quantity === 1 && sku > 0) {
        const hints = await groupBuyAPI.offers(undefined, sku)
        if (hints.enabled) data.offer = hints.items?.find(row => row.sku_ids.includes(sku))
      }
    }
    if (current) result.value = data
  }).catch(() => { /* A failed promotion lookup must not cover delivery actions. */ })
}, { immediate: true })

async function create() {
  const checked = result.value
  if (readOnly || !checked?.eligible || !checked.offer || busy.value || awaitingDelivery.value) return
  error.value = ''
  busy.value = true
  try {
    const group = await groupBuyAPI.create(props.order.order_no, checked.offer, key ||= groupKey())
    if (checked === result.value) checked.group = group
  } catch (e) {
    if (checked === result.value) error.value = e instanceof Error ? e.message : t('groupBuy.failed')
  } finally { busy.value = false }
}
</script>
