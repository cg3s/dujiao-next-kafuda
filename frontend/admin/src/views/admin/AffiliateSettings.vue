<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI, type AdminAffiliateSetting } from '@/api/admin'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { Switch } from '@/components/ui/switch'
import { Label } from '@/components/ui/label'
import { formatCents, parseCents } from '@/utils/money'
import { notifyError, notifySuccess } from '@/utils/notify'

const { t } = useI18n()
const loading = ref(false)

const form = reactive({
  enabled: false,
  commission_rate: 0,
  confirm_days: 0,
  min_withdraw_amount: 0,
  withdraw_channels_text: '',
  wallet_transfer_enabled: true,
  min_wallet_transfer_amount: 0.01,
  wallet_transfer_bonus_percent: 0,
})

const transferMinimum = computed(() => {
  const cents = parseCents(form.min_wallet_transfer_amount)
  return cents !== null && cents > 0n && cents <= BigInt(Number.MAX_SAFE_INTEGER) ? cents : null
})
const bonusBasisPoints = computed(() => {
  const points = parseCents(form.wallet_transfer_bonus_percent)
  return points !== null && points <= 10000n ? points : null
})
const transferExample = computed(() => {
  if (transferMinimum.value === null || bonusBasisPoints.value === null) return null
  const principal = transferMinimum.value > 10000n ? transferMinimum.value : 10000n
  const bonus = principal * bonusBasisPoints.value / 10000n
  return {
    principal: formatCents(principal),
    bonus: formatCents(bonus),
    total: formatCents(principal + bonus),
  }
})

const normalizeNumber = (value: unknown, fallback: number) => {
  if (value === null || value === undefined || value === '') return fallback
  const parsed = Number(value)
  if (Number.isNaN(parsed)) return fallback
  return parsed
}

const clampNumber = (value: unknown, min: number, max: number, fallback: number) => {
  const parsed = normalizeNumber(value, fallback)
  if (parsed < min) return min
  if (parsed > max) return max
  return parsed
}

const splitChannels = (raw: string) => {
  return raw
    .split(/\r?\n|,/)
    .map((item) => item.trim())
    .filter((item) => item !== '')
}

const joinChannels = (items: unknown) => {
  if (!Array.isArray(items)) return ''
  return items
    .map((item) => String(item || '').trim())
    .filter((item) => item !== '')
    .join('\n')
}

const applySettings = (data: AdminAffiliateSetting) => {
  form.enabled = Boolean(data.enabled)
  form.commission_rate = clampNumber(data.commission_rate, 0, 100, form.commission_rate)
  form.confirm_days = clampNumber(data.confirm_days, 0, 3650, form.confirm_days)
  form.min_withdraw_amount = Math.max(normalizeNumber(data.min_withdraw_amount, form.min_withdraw_amount), 0)
  form.withdraw_channels_text = joinChannels(data.withdraw_channels)
  form.wallet_transfer_enabled = data.wallet_transfer_enabled ?? form.wallet_transfer_enabled
  form.min_wallet_transfer_amount = data.min_wallet_transfer_amount ?? form.min_wallet_transfer_amount
  form.wallet_transfer_bonus_percent = data.wallet_transfer_bonus_percent ?? form.wallet_transfer_bonus_percent
}

const fetchSettings = async () => {
  loading.value = true
  try {
    const res = await adminAPI.getAffiliateSettings()
    if (res.data?.data) applySettings(res.data.data)
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.alerts.loadFailed'))
  } finally {
    loading.value = false
  }
}

const saveSettings = async () => {
  if (loading.value || !transferExample.value) return
  loading.value = true
  try {
    const payload = {
      enabled: form.enabled,
      commission_rate: clampNumber(form.commission_rate, 0, 100, 0),
      confirm_days: clampNumber(form.confirm_days, 0, 3650, 0),
      min_withdraw_amount: Math.max(normalizeNumber(form.min_withdraw_amount, 0), 0),
      withdraw_channels: splitChannels(form.withdraw_channels_text),
      wallet_transfer_enabled: form.wallet_transfer_enabled,
      min_wallet_transfer_amount: Number(form.min_wallet_transfer_amount),
      wallet_transfer_bonus_percent: Number(form.wallet_transfer_bonus_percent),
    }
    const response = await adminAPI.updateAffiliateSettings(payload)
    const data = response.data?.data as AdminAffiliateSetting | undefined
    if (data) applySettings(data)
    notifySuccess(t('admin.settings.alerts.saveSuccess'))
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.alerts.saveFailed'))
  } finally {
    loading.value = false
  }
}

onMounted(fetchSettings)
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <h1 class="text-2xl font-semibold">{{ t('admin.settings.affiliate.title') }}</h1>
    </div>

    <div class="rounded-xl border border-border bg-card">
      <div class="border-b border-border bg-muted/40 px-6 py-4">
        <p class="text-sm text-muted-foreground">{{ t('admin.settings.affiliate.subtitle') }}</p>
      </div>
      <div class="space-y-6 p-6">
        <div class="flex flex-col gap-3 rounded-lg border border-border bg-muted/20 px-4 py-3 sm:flex-row sm:items-center">
          <Switch id="affiliate-enabled" v-model="form.enabled" />
          <Label for="affiliate-enabled" class="text-sm font-medium">{{ t('admin.settings.affiliate.enabled') }}</Label>
        </div>

        <div class="grid grid-cols-1 gap-6 md:grid-cols-3">
          <div class="space-y-2">
            <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.affiliate.commissionRate') }}</label>
            <Input v-model.number="form.commission_rate" type="number" min="0" max="100" step="0.01" />
            <p class="text-xs text-muted-foreground">{{ t('admin.settings.affiliate.commissionRateHint') }}</p>
          </div>
          <div class="space-y-2">
            <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.affiliate.confirmDays') }}</label>
            <Input v-model.number="form.confirm_days" type="number" min="0" max="3650" step="1" />
            <p class="text-xs text-muted-foreground">{{ t('admin.settings.affiliate.confirmDaysHint') }}</p>
          </div>
          <div class="space-y-2">
            <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.affiliate.minWithdrawAmount') }}</label>
            <Input v-model.number="form.min_withdraw_amount" type="number" min="0" step="0.01" />
            <p class="text-xs text-muted-foreground">{{ t('admin.settings.affiliate.minWithdrawAmountHint') }}</p>
          </div>
        </div>

        <div class="space-y-2">
          <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.affiliate.withdrawChannels') }}</label>
          <Textarea
            v-model="form.withdraw_channels_text"
            rows="5"
            :placeholder="t('admin.settings.affiliate.withdrawChannelsPlaceholder')"
          />
          <p class="text-xs text-muted-foreground">{{ t('admin.settings.affiliate.withdrawChannelsHint') }}</p>
        </div>

        <section class="space-y-4 rounded-lg border border-border p-4">
          <div class="flex items-start justify-between gap-4">
            <div class="space-y-1">
              <Label for="affiliate-wallet-transfer" class="text-sm font-medium">
                {{ t('admin.settings.affiliate.walletTransfer') }}
              </Label>
              <p class="text-xs text-muted-foreground">{{ t('admin.settings.affiliate.walletTransferHint') }}</p>
            </div>
            <Switch id="affiliate-wallet-transfer" v-model="form.wallet_transfer_enabled" />
          </div>
          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div class="space-y-2">
              <Label for="affiliate-transfer-min" class="text-xs font-medium text-muted-foreground">
                {{ t('admin.settings.affiliate.transferMinimum') }}
              </Label>
              <Input id="affiliate-transfer-min" v-model.number="form.min_wallet_transfer_amount" type="number"
                min="0.01" step="0.01" :aria-invalid="transferMinimum === null" />
              <p v-if="transferMinimum === null" class="text-xs text-destructive" role="alert">
                {{ t('admin.settings.affiliate.transferMinimumError') }}
              </p>
            </div>
            <div class="space-y-2">
              <Label for="affiliate-transfer-bonus" class="text-xs font-medium text-muted-foreground">
                {{ t('admin.settings.affiliate.transferBonus') }}
              </Label>
              <Input id="affiliate-transfer-bonus" v-model.number="form.wallet_transfer_bonus_percent" type="number"
                min="0" max="100" step="0.01" :aria-invalid="bonusBasisPoints === null" />
              <p v-if="bonusBasisPoints === null" class="text-xs text-destructive" role="alert">
                {{ t('admin.settings.affiliate.transferBonusError') }}
              </p>
            </div>
          </div>
          <div v-if="transferExample && form.wallet_transfer_enabled"
            class="flex flex-wrap items-center justify-between gap-2 rounded-md bg-muted/50 px-3 py-2 text-sm tabular-nums"
            aria-live="polite">
            <span>{{ t('admin.settings.affiliate.transferExample', transferExample) }}</span>
            <strong>{{ t('admin.settings.affiliate.transferTotal', transferExample) }}</strong>
          </div>
        </section>

        <div class="flex justify-end pt-2">
          <Button class="w-full sm:w-auto" @click="saveSettings" :disabled="loading || !transferExample">
            {{ t('admin.settings.actions.save') }}
          </Button>
        </div>
      </div>
    </div>
  </div>
</template>
