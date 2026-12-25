<template>
  <GroupProgress v-if="result?.group" :key="result.group.id" :group="result.group" :admin-assist="adminAssist" in-order @update="result.group = $event" />
  <section
    v-else-if="isMemberOrder"
    data-testid="group-member-order-notice"
    class="rounded-2xl border border-emerald-500/25 bg-emerald-500/7 px-4 py-3.5 text-sm text-emerald-900 dark:text-emerald-100 sm:px-5 sm:py-4"
  >
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0 space-y-1.5">
        <div class="flex flex-wrap items-center gap-2">
          <GroupOrderBadge role="member" />
          <span class="font-semibold">{{ t('groupBuy.tracking') }}</span>
        </div>
        <p class="text-[13px] leading-5 text-foreground/85">
          {{ t('groupBuy.memberOrderNotice') }}
        </p>
      </div>
      <RouterLink
        to="/me/group-buys"
        class="inline-flex min-h-10 items-center justify-center rounded-full border border-emerald-500/30 bg-background px-4 text-xs font-semibold text-emerald-700 hover:bg-emerald-500/10 dark:text-emerald-200"
      >
        {{ t('groupBuy.mine') }}
      </RouterLink>
    </div>
  </section>
  <section v-else-if="result?.offer && (canOpen || awaitingDelivery)"
    class="rounded-2xl border border-emerald-500/25 bg-emerald-500/7 px-4 py-3.5 text-sm text-emerald-800 dark:text-emerald-200 sm:px-5 sm:py-4">
    <div class="flex flex-wrap items-center gap-x-5 gap-y-3">
      <div class="flex min-w-0 flex-1 basis-64 items-start gap-3">
        <GroupFaces v-if="canOpen" class="shrink-0" :count="1" :size="result.offer.tiers?.[0]?.size ?? 2" />
        <UsersRound v-else class="mt-0.5 size-5 shrink-0" aria-hidden="true" />
        <div class="min-w-0">
          <GroupRewardSummary :offer="result.offer" />
          <p class="mt-1 text-[13px] leading-5 text-foreground">
            {{ t(awaitingDelivery ? 'groupBuy.pendingHint' : 'groupBuy.inviteTime', { hours: result.offer.invite_hours }) }}
          </p>
          <p v-if="canOpen && result.expires_at" class="mt-1 text-xs text-muted-foreground">
            {{ t('groupBuy.openBy', { date: deadline(result.expires_at) }) }}
          </p>
        </div>
      </div>
      <button ref="invite" type="button" :aria-expanded="expanded" :aria-controls="rulesId"
        class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full font-semibold"
        :class="canOpen && !readOnly ? 'bg-emerald-600 px-5 text-white hover:bg-emerald-700 max-sm:w-full' : 'text-[13px] hover:underline'"
        @click="expanded = !expanded">
        {{ ctaLabel }}
        <ChevronDown class="size-4 motion-safe:transition-transform" :class="{ 'rotate-180': expanded }" aria-hidden="true" />
      </button>
    </div>
    <div v-show="expanded" :id="rulesId" class="mt-3 space-y-3 border-t border-emerald-500/15 pt-3">
      <GroupRules :offer="result.offer" />
      <p v-if="error" role="alert" class="text-destructive">{{ error }}</p>
      <button v-if="canOpen && !readOnly" type="button" class="min-h-11 rounded-full bg-foreground px-5 font-semibold text-background disabled:opacity-50 max-sm:w-full" :disabled="busy" @click="create">
        {{ t(busy ? 'common.loading' : 'groupBuy.create') }}
      </button>
      <p v-if="readOnly" class="text-xs text-muted-foreground">{{ t('memberView.readOnlyAction') }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, useId, useTemplateRef, watch } from 'vue'
import { useDocumentVisibility, useElementVisibility } from '@vueuse/core'
import { ChevronDown, UsersRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { type Eligibility, groupBuyAPI } from '@/api/groupBuy'
import { useAppStore } from '@/stores/app'
import { useUserAuthStore } from '@/stores/userAuth'
import { groupKey, maxReward, rewardTiers } from '@/utils/groupBuy'
import { isMemberView } from '@/utils/memberView'
import { useGroupEvents } from '@/composables/useGroupEvents'
import { useGroupTime } from '@/composables/useGroupTime'
import { toast } from '@/composables/useToast'
import { orderProductGroups, type OrderDisplayData } from '@/utils/orderPresentation'
import GroupProgress from './GroupProgress.vue'
import GroupFaces from './GroupFaces.vue'
import GroupOrderBadge from './GroupOrderBadge.vue'
import GroupRewardSummary from './GroupRewardSummary.vue'
import GroupRules from './GroupRules.vue'

const props = defineProps<{ order: OrderDisplayData; adminAssist?: boolean; assistData?: Eligibility }>()
const readOnly = isMemberView()
const app = useAppStore()
const auth = useUserAuthStore()
const { t } = useI18n()
const result = ref<Eligibility>()
const busy = ref(false)
const expanded = ref(false)
const error = ref('')
const rulesId = useId()
const { now, deadline } = useGroupTime()
const isMemberOrder = computed(() => props.order.group_buy_role === 'member' || Boolean(props.order.group_buy))
const awaitingDelivery = computed(() => ['paid', 'fulfilling'].includes(props.order.status))
const canOpen = computed(() => !isMemberOrder.value && result.value?.eligible && ['completed', 'delivered'].includes(props.order.status)
  && (!result.value.expires_at || Date.parse(result.value.expires_at) > now.value))
const ctaLabel = computed(() => {
  if (!canOpen.value || readOnly) return t('groupBuy.rules')
  const offer = result.value?.offer
  if (!offer) return t('groupBuy.invite')
  const amount = maxReward(offer, 'leader')
  return rewardTiers(offer).length > 1
    ? t('groupBuy.beLeaderUpTo', { amount })
    : t('groupBuy.beLeader', { amount })
})
const inviteVisible = useElementVisibility(useTemplateRef<HTMLButtonElement>('invite'))
const visibility = useDocumentVisibility()
const record = useGroupEvents()
watch([inviteVisible, visibility, result], ([visible, state, checked]) => {
  if (!visible || state !== 'visible' || readOnly || props.adminAssist || !canOpen.value || !checked?.offer || checked.group) return
  if (checked.expires_at && Date.parse(checked.expires_at) <= app.getServerTime()) return
  record({ order_no: props.order.order_no, campaign_id: checked.offer.campaign_id, action: 'exposed' })
}, { flush: 'post' })
let key = ''
watch([() => props.order.order_no, () => props.order.status, () => auth.token, () => app.isResellerTenant, () => props.adminAssist, () => props.assistData], (_, __, cleanup) => {
  result.value = undefined
  expanded.value = false
  key = ''
  error.value = ''
  if (app.isResellerTenant || !props.order.order_no) return
  let current = true
  cleanup(() => { current = false })
  const resolveOfferHint = async (data: Eligibility) => {
    if (isMemberOrder.value) {
      if (current) result.value = { ...data, eligible: false, offer: undefined }
      return
    }
    if (!data.group && !data.offer && awaitingDelivery.value) {
      const items = orderProductGroups(props.order).flatMap(row => row.items)
      const sku = Number((items[0]?.sku_snapshot as { sku_id?: unknown })?.sku_id)
      if (items.length === 1 && items[0]?.quantity === 1 && sku > 0) {
        const hints = await groupBuyAPI.offers(undefined, sku)
        if (hints.enabled) data.offer = hints.items?.find(row => row.sku_ids.includes(sku))
      }
    }
    if (current) result.value = data
  }
  if (props.adminAssist) {
    if (!props.assistData) return
    void resolveOfferHint({ ...props.assistData }).catch(() => {})
    return
  }
  if (!auth.isAuthenticated) return
  groupBuyAPI.eligibility(props.order.order_no).then(data => {
    if (!current) return
    return resolveOfferHint(data)
  }).catch(() => { /* A failed promotion lookup must not cover delivery actions. */ })
}, { immediate: true })

async function create() {
  const checked = result.value
  if (props.adminAssist) {
    toast.info(t('orderDetail.adminAssistReadOnly'))
    return
  }
  if (readOnly || !canOpen.value || !checked?.offer || busy.value) return
  if (checked.expires_at && Date.parse(checked.expires_at) <= app.getServerTime()) return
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
