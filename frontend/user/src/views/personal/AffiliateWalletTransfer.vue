<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, CircleCheck } from 'lucide-vue-next'
import { affiliateAPI, walletAPI, type AffiliateDashboardData, type AffiliateWalletTransferPayload, type AffiliateWithdrawData } from '@/api'
import { ApiRequestError } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { toast } from '@/composables/useToast'
import { currentUserToken, isMemberView } from '@/utils/memberView'
import { amountToCents, basisPointsToPercent, centsToAmount, rateToBasisPoints } from '@/utils/money'

const props = defineProps<{
  dashboard: AffiliateDashboardData
  currency: string
  refresh: (credited: boolean) => Promise<void>
}>()
const emit = defineEmits<{ lock: [locked: boolean] }>()
const { t } = useI18n()
const token = currentUserToken()
const amount = ref('')
const busy = ref(false)
const pending = shallowRef<AffiliateWalletTransferPayload>()
const receipt = shallowRef<AffiliateWithdrawData>()
const balance = ref('')
const error = ref('')
const available = computed(() => amountToCents(props.dashboard.available_commission) ?? 0)
const minimum = computed(() => amountToCents(props.dashboard.min_wallet_transfer_amount ?? 0.01) ?? 1)
const rate = computed(() => rateToBasisPoints(props.dashboard.wallet_transfer_bonus_percent))
const cents = computed(() => /^\d+(?:\.\d{1,2})?$/.test(amount.value.trim()) ? amountToCents(amount.value) : null)
const preview = computed(() => {
  const base = cents.value
  const bps = rate.value
  if (base === null || base <= 0 || base < minimum.value || base > available.value
    || bps === null || bps < 0 || bps > 10000) return null
  // Match the server's per-transfer floor to a whole cent, including fractional percentages.
  const bonus = Number(BigInt(base) * BigInt(bps) / 10000n)
  if (!Number.isSafeInteger(base + bonus)) return null
  return {
    amount: centsToAmount(base), bonus_percent: basisPointsToPercent(bps),
    bonus: centsToAmount(bonus), credited: centsToAmount(base + bonus),
  }
})
const validation = computed(() => {
  if (!amount.value || preview.value) return ''
  if (cents.value !== null && cents.value > available.value) return t('personalCenter.affiliate.transfer.insufficient')
  if (cents.value !== null && cents.value < minimum.value) return t('personalCenter.affiliate.transfer.minimum', { amount: centsToAmount(minimum.value), currency: props.currency })
  return t('personalCenter.affiliate.transfer.invalid')
})

let disposed = false
onScopeDispose(() => {
  disposed = true
  emit('lock', false)
})
watch(amount, () => {
  if (!busy.value) {
    receipt.value = undefined
    error.value = ''
  }
})

async function submit() {
  if (busy.value || (!preview.value && !pending.value)) return
  if (isMemberView()) return toast.info(t('memberView.readOnlyAction'))
  if (!token || currentUserToken() !== token) return toast.error(t('common.api.unauthorized'))
  if (!props.dashboard.wallet_transfer_enabled || props.dashboard.status !== 'active') return
  if (!pending.value && preview.value) {
    const { amount, bonus_percent } = preview.value
    const request_id = Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, '0')).join('')
    pending.value = { amount, bonus_percent, request_id }
  }
  if (!pending.value) return
  busy.value = true
  emit('lock', true)
  error.value = ''
  balance.value = ''
  try {
    const response = await affiliateAPI.transferToWallet(pending.value)
    if (disposed || currentUserToken() !== token) return
    const record: AffiliateWithdrawData = response.data.data
    if (!record?.wallet_transfer || !record.credited_amount) throw new Error()
    pending.value = undefined
    receipt.value = record
    amount.value = ''
    // A refresh failure must never turn a confirmed credit into a retry.
    await Promise.allSettled([
      props.refresh(true),
      walletAPI.account().then(res => {
        if (!disposed && currentUserToken() === token) balance.value = res.data.data?.balance || ''
      }),
    ])
  } catch (cause) {
    if (disposed || currentUserToken() !== token) return
    if (cause instanceof ApiRequestError && cause.kind === 'business' && (cause.status ?? 0) < 500) {
      pending.value = undefined
      error.value = cause.message
      await props.refresh(false)
      if (disposed) toast.error(cause.message)
    } else {
      // If the response was lost after the credit, retry the identical request only.
      error.value = t('personalCenter.affiliate.transfer.uncertain')
    }
  } finally {
    busy.value = false
    if (!disposed) emit('lock', !!pending.value)
  }
}
</script>

<template>
  <form class="mt-4 space-y-4 text-sm" @submit.prevent="submit">
    <p class="leading-relaxed text-muted-foreground">{{ t('personalCenter.affiliate.transfer.hint') }}</p>
    <div class="grid gap-4 md:grid-cols-2">
      <div>
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
          <Label for="affiliate-transfer">{{ t('personalCenter.affiliate.transfer.amount') }}</Label>
          <span class="text-xs text-muted-foreground">
            {{ t('personalCenter.affiliate.transfer.available', { amount: centsToAmount(available), currency }) }}
          </span>
        </div>
        <div class="relative">
          <Input id="affiliate-transfer" v-model="amount" type="text" inputmode="decimal" autocomplete="off"
            placeholder="0.00" maxlength="18" class="h-11 pr-20 tabular-nums" :disabled="!!pending || busy"
            :aria-invalid="!!validation" aria-describedby="affiliate-transfer-hint" />
          <Button variant="ghost" type="button" class="absolute inset-y-1 right-1 text-primary"
            :disabled="!!pending || busy || available < minimum" @click="amount = centsToAmount(available)">
            {{ t('personalCenter.affiliate.transfer.all') }}
          </Button>
        </div>
        <p id="affiliate-transfer-hint" class="mt-2 text-xs" :class="validation ? 'text-destructive' : 'text-muted-foreground'">
          {{ validation || t('personalCenter.affiliate.transfer.minimum', { amount: centsToAmount(minimum), currency }) }}
        </p>
      </div>
      <div class="space-y-2 rounded-xl bg-muted/60 p-4 tabular-nums" aria-live="polite">
        <div class="flex flex-wrap justify-between gap-1 text-muted-foreground">
          <span>{{ t('personalCenter.affiliate.transfer.bonus', { rate: dashboard.wallet_transfer_bonus_percent }) }}</span>
          <strong class="text-primary">+{{ preview?.bonus ?? '0.00' }} {{ currency }}</strong>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-1 font-semibold">
          <span>{{ t('personalCenter.affiliate.transfer.total') }}</span>
          <strong class="text-lg">{{ preview?.credited ?? '0.00' }} {{ currency }}</strong>
        </div>
        <p v-if="rate" class="text-xs text-muted-foreground">{{ t('personalCenter.affiliate.transfer.rounding') }}</p>
      </div>
    </div>
    <p v-if="error" role="alert" class="text-destructive">{{ error }}</p>
    <div v-if="receipt" role="status" class="flex flex-wrap items-center gap-2 rounded-xl border border-success/30 bg-success/5 p-3">
      <CircleCheck class="size-5 text-success" aria-hidden="true" />
      <div class="flex-1">
        <p class="font-semibold">{{ t('personalCenter.affiliate.transfer.success', { amount: receipt.credited_amount, bonus: receipt.bonus_amount, currency }) }}</p>
        <p v-if="balance" class="text-xs text-muted-foreground">{{ t('personalCenter.wallet.balanceLabel') }} {{ balance }} {{ currency }}</p>
      </div>
      <RouterLink to="/me/wallet" class="inline-flex items-center gap-1 font-semibold text-primary">
        {{ t('personalCenter.wallet.title') }} <ArrowRight class="size-4" aria-hidden="true" />
      </RouterLink>
    </div>
    <div class="flex justify-end">
      <Button type="submit" class="min-h-11 w-full px-6 font-semibold sm:w-auto" :disabled="busy || (!pending && !preview)">
        {{ t(busy ? 'personalCenter.affiliate.transfer.busy' : pending ? 'personalCenter.affiliate.transfer.retry' : 'personalCenter.affiliate.transfer.confirm') }}
      </Button>
    </div>
  </form>
</template>
