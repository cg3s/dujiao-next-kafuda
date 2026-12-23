<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, CircleCheck, Minus, Plus } from 'lucide-vue-next'
import { DialogDescription, DialogTitle } from 'reka-ui'
import { ApiRequestError } from '@/api/client'
import { pointsAPI, type PointsCampaign, type RedemptionRequest, type RedemptionResult } from '@/api/points'
import { useUserAuthStore } from '@/stores/userAuth'
import { toast } from '@/composables/useToast'
import { currentUserToken, isMemberView } from '@/utils/memberView'
import { pointsName, pointsRequestId, redemptionLimit } from '@/utils/points'
import PointsCardSecret from './PointsCardSecret.vue'

const props = defineProps<{ campaign: PointsCampaign; balance: number }>()
const emit = defineEmits<{ refresh: []; records: []; lock: [locked: boolean]; close: [] }>()
const { t, locale } = useI18n()
const auth = useUserAuthStore()
const quantity = ref(1)
const busy = ref(false)
const error = ref('')
const result = shallowRef<RedemptionResult>()
const maximum = computed(() => redemptionLimit(props.campaign, props.balance))
const valid = computed(() => Number.isSafeInteger(quantity.value) && quantity.value >= 1 && quantity.value <= maximum.value)
const spent = computed(() => valid.value ? quantity.value * props.campaign.cost : 0)
const pending = shallowRef<RedemptionRequest>()
let disposed = false
onScopeDispose(() => { disposed = true })

// Keep the same id, quantity and version if the server may have committed the request.
async function submit() {
  if (busy.value || result.value || error.value || !valid.value) return
  if (isMemberView()) {
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  const token = auth.token
  if (!token || token !== currentUserToken()) return
  pending.value ??= { quantity: quantity.value, request_id: pointsRequestId(), version: props.campaign.version }
  busy.value = true
  emit('lock', true)
  try {
    const receipt = await pointsAPI.redeem(token, props.campaign.id, pending.value)
    if (disposed || token !== currentUserToken()) return
    if (!receipt?.card_ids?.length) throw new Error()
    result.value = receipt
    pending.value = undefined
  } catch (cause) {
    if (disposed || token !== currentUserToken()) return
    if (cause instanceof ApiRequestError && cause.kind === 'business' && (cause.status ?? 0) < 500) {
      error.value = cause.message || t('points.loadFailed')
      pending.value = undefined
    }
  } finally {
    if (!disposed) {
      busy.value = false
      emit('lock', false)
      emit('refresh')
    }
  }
}
</script>

<template>
  <DialogTitle class="flex items-center gap-2 pr-9 text-xl font-bold">
    <CircleCheck v-if="result" class="size-6 text-success" aria-hidden="true" />
    {{ t(result ? 'points.success' : 'points.confirm') }}
  </DialogTitle>
  <DialogDescription class="mt-2 break-words text-sm leading-relaxed text-muted-foreground">
    {{ pointsName(campaign.name, locale) }} · {{ t('points.unit', { n: campaign.cost }) }}
  </DialogDescription>
  <div v-if="result" class="mt-5 space-y-4">
    <p role="status" class="rounded-xl bg-secondary p-3 text-sm">
      {{ t('points.receipt', { n: result.quantity, spent: result.spent, balance: result.balance }) }}
    </p>
    <PointsCardSecret v-if="result.card_ids[0]" :id="result.card_ids[0]" />
    <button type="button" class="primary" @click="emit('records')">{{ t('points.viewAll') }}</button>
  </div>
  <form v-else class="mt-5 space-y-4 text-sm" @submit.prevent="submit">
    <fieldset class="space-y-3" :disabled="!!pending || !!error">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <label for="points-qty" class="font-semibold">{{ t('points.quantity') }}</label>
        <div class="flex items-center rounded-xl border">
          <button type="button" class="grid size-11 place-items-center disabled:opacity-30" :aria-label="t('points.minus')"
            :disabled="!valid || quantity <= 1" @click="quantity--"><Minus class="size-4" /></button>
          <input id="points-qty" v-model.number="quantity" autocomplete="off" inputmode="numeric" type="number" min="1" :max="maximum"
            step="1" required class="h-11 w-14 bg-transparent text-center text-base font-semibold" />
          <button type="button" class="grid size-11 place-items-center disabled:opacity-30" :aria-label="t('points.plus')"
            :disabled="!valid || quantity >= maximum" @click="quantity++"><Plus class="size-4" /></button>
        </div>
      </div>
      <p class="text-xs leading-relaxed text-ink-secondary">
        {{ t('points.available', { n: maximum }) }} · {{ t('points.quota', { n: campaign.per_user_limit }) }}
        <span v-if="maximum === 100">{{ t('points.batch') }}</span>
      </p>
    </fieldset>
    <div class="space-y-2.5 rounded-xl bg-secondary p-4 tabular-nums" aria-live="polite">
      <div class="flex justify-between gap-2">
        {{ t('points.spend') }} <strong>{{ t('points.price', { n: spent }) }}</strong>
      </div>
      <div class="flex justify-between gap-2">
        {{ t('points.balance') }}
        <strong class="inline-flex items-center gap-2">{{ balance }} <ArrowRight class="size-4" /> {{ balance - spent }}</strong>
      </div>
    </div>
    <template v-if="error">
      <p role="alert" class="text-destructive">{{ error }}</p>
      <button class="primary" type="button" @click="emit('close')">{{ t('common.close') }}</button>
    </template>
    <template v-else>
      <p v-if="pending && !busy" role="alert" class="text-ink-secondary">{{ t('points.uncertain') }}</p>
      <button class="primary" type="submit" :disabled="!valid || busy">
        {{ t(busy ? 'common.loading' : pending ? 'points.retry' : 'points.confirm') }}
      </button>
      <button v-if="pending && !busy" type="button" class="min-h-10 w-full font-semibold" @click="emit('records')">
        {{ t('points.viewAll') }}
      </button>
    </template>
  </form>
</template>

<style scoped>
input[type='number'] { appearance: textfield; }
input::-webkit-inner-spin-button, input::-webkit-outer-spin-button { appearance: none; }
.primary { width: 100%; min-height: 46px; border-radius: 999px; background: #3957d5; color: #fff; font-weight: 700; }
.primary:hover { background: #2847bc; }
.primary:disabled { opacity: .55; }
</style>
