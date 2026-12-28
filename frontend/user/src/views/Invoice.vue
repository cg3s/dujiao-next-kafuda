<template>
  <div class="pb-16">
    <!-- Hero -->
    <section class="relative overflow-hidden border-b border-border bg-secondary/40">
      <div class="mx-auto max-w-[1200px] px-4 py-12 sm:px-6">
        <div class="flex flex-col gap-6 lg:flex-row lg:items-center lg:justify-between">
          <div class="max-w-2xl space-y-3">
            <span class="inline-flex items-center gap-1.5 rounded-full border border-primary/25 bg-primary/10 px-3 py-1 text-xs font-semibold text-primary">
              <FileText class="h-3.5 w-3.5" />
              <span>{{ t('invoice.pageBadge') }}</span>
            </span>
            <h1 class="text-2xl font-extrabold tracking-tight text-foreground sm:text-4xl">
              {{ t('invoice.pageTitle') }}
            </h1>
            <p class="text-sm leading-relaxed text-muted-foreground sm:text-base">
              {{ t('invoice.pageSubtitle') }}
              <span v-if="premiumRate > 0">{{ t('invoice.premiumHint', { rate: premiumRate }) }}</span>
            </p>
          </div>
          <div class="rounded-2xl border border-primary/25 bg-card p-5 shadow-sm sm:min-w-[260px]">
            <div class="text-xs font-medium text-muted-foreground">{{ t('invoice.rateHighlightLabel') }}</div>
            <div class="mt-1 flex items-baseline gap-1 font-mono">
              <span class="text-4xl font-extrabold text-primary">{{ surchargeRate }}%</span>
              <span class="text-xs text-muted-foreground">{{ t('invoice.rateUnit') }}</span>
            </div>
            <div v-if="premiumRate > 0" class="mt-2 text-sm font-semibold tabular-nums">
              {{ t('invoice.premiumLabel', { rate: premiumRate }) }}
            </div>
            <div v-if="specialSurchargeRate !== normalSurchargeRate" class="mt-1 text-[11px] font-mono text-muted-foreground">
              {{ t('invoice.types.normal') }} {{ normalSurchargeRate }}% / {{ t('invoice.types.special') }} {{ specialSurchargeRate }}%
            </div>
            <div class="mt-2 inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11px] font-semibold" :class="invoiceEnabled ? 'bg-emerald-500/12 text-emerald-600 dark:text-emerald-400' : 'bg-muted text-muted-foreground'">
              <span>{{ invoiceEnabled ? t('invoice.statusActive') : t('invoice.statusDisabled') }}</span>
            </div>
          </div>
        </div>
      </div>
    </section>

    <div class="mx-auto max-w-[1200px] space-y-12 px-4 pt-9 sm:px-6">
      <!-- Interactive Calculator -->
      <section :class="cardClass" class="rounded-2xl border border-border bg-card p-6 shadow-sm">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-4">
          <div>
            <h2 class="text-lg font-bold text-foreground">{{ t('invoice.calculator.title') }}</h2>
            <p class="mt-0.5 text-xs text-muted-foreground">{{ t('invoice.calculator.subtitle') }}</p>
          </div>
          <a href="#notes" class="text-xs font-semibold text-primary hover:underline">{{ t('invoice.jumpToNotes') }} ↓</a>
        </div>

        <div class="mt-5 grid grid-cols-1 gap-6 lg:grid-cols-12">
          <!-- Controls -->
          <div class="space-y-4 lg:col-span-6">
            <div class="space-y-2">
              <label class="text-xs font-semibold text-foreground">{{ t('invoice.calculator.typeLabel') }}</label>
              <div class="grid grid-cols-2 gap-2.5">
                <button
                  type="button"
                  class="flex items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-left text-xs font-semibold transition-colors"
                  :class="invoiceType === 'normal' ? 'border-primary bg-primary/10 text-primary' : 'border-border bg-secondary/40 text-foreground hover:border-primary/50'"
                  @click="invoiceType = 'normal'"
                >
                  <span class="truncate">{{ t('invoice.types.normal') }}</span>
                  <span class="shrink-0 font-mono text-[11px]">{{ normalSurchargeRate }}%</span>
                </button>
                <button
                  type="button"
                  class="flex items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-left text-xs font-semibold transition-colors"
                  :class="invoiceType === 'special' ? 'border-primary bg-primary/10 text-primary' : 'border-border bg-secondary/40 text-foreground hover:border-primary/50'"
                  @click="invoiceType = 'special'"
                >
                  <span class="truncate">{{ t('invoice.types.special') }}</span>
                  <span class="shrink-0 font-mono text-[11px]">{{ specialSurchargeRate }}%</span>
                </button>
              </div>
            </div>

            <div class="space-y-2">
              <label for="invoice-calc-amount" class="text-xs font-semibold text-foreground">{{ t('invoice.calculator.amountLabel') }} ({{ currency }})</label>
              <Input
                id="invoice-calc-amount"
                v-model.number="goodsAmount"
                type="number"
                min="0"
                step="1"
                class="h-11 font-mono text-base"
              />
            </div>

            <div :class="railClass" class="flex flex-wrap items-center gap-2">
              <button
                v-for="preset in presets"
                :key="preset"
                type="button"
                class="rounded-full border px-3 py-1 font-mono text-xs font-semibold transition-colors"
                :class="goodsAmount === preset ? 'border-primary bg-primary text-primary-foreground' : 'border-border bg-secondary/40 text-foreground hover:border-primary/50'"
                @click="goodsAmount = preset"
              >
                {{ preset }}
              </button>
            </div>

            <div class="space-y-2">
              <label for="invoice-calc-channel-rate" class="text-xs font-semibold text-foreground">{{ t('invoice.calculator.channelFeeLabel') }}</label>
              <div :class="railClass" class="flex flex-wrap items-center gap-2">
                <button
                  v-for="opt in channelRateOptions"
                  :key="opt.label"
                  type="button"
                  class="rounded-full border px-3 py-1 text-xs font-medium transition-colors"
                  :class="channelFeeRate === opt.rate ? 'border-primary bg-primary/10 text-primary font-semibold' : 'border-border text-muted-foreground hover:border-primary/40'"
                  @click="channelFeeRate = opt.rate"
                >
                  {{ opt.label }} ({{ opt.rate }}%)
                </button>
              </div>
            </div>
          </div>

          <!-- Breakdown -->
          <div class="rounded-xl border border-border bg-secondary/35 p-5 space-y-3 lg:col-span-6">
            <div class="flex items-center justify-between text-sm">
              <span class="text-muted-foreground">{{ t('invoice.calculator.goodsSubtotal') }}</span>
              <span class="font-mono font-semibold text-foreground">{{ formatPrice(calc.goods, currency) }}</span>
            </div>
            <div v-if="premiumRate > 0" class="flex flex-wrap items-center justify-between gap-x-2 text-sm text-primary">
              <span>{{ t('invoice.premiumLabel', { rate: premiumRate }) }}</span>
              <span class="font-mono font-semibold">+{{ formatPrice(calc.premium, currency) }}</span>
            </div>
            <div class="flex flex-wrap items-center justify-between gap-x-2 text-sm text-primary">
              <span>{{ t('invoice.taxLabel', { rate: surchargeRate }) }}</span>
              <span class="font-mono font-semibold">+{{ formatPrice(calc.tax, currency) }}</span>
            </div>
            <div v-if="channelFeeRate > 0" class="flex items-center justify-between text-sm text-amber-600 dark:text-amber-400">
              <span>{{ t('invoice.calculator.estimatedChannelFee', { rate: channelFeeRate }) }}</span>
              <span class="font-mono font-semibold">+{{ formatPrice(calc.channelFee, currency) }}</span>
            </div>
            <div class="flex items-baseline justify-between border-t border-border pt-3">
              <span class="text-sm font-bold text-foreground">{{ t('invoice.calculator.estimatedTotal') }}</span>
              <span class="font-mono text-2xl font-extrabold text-primary">{{ formatPrice(calc.total, currency) }}</span>
            </div>
            <p class="text-[11px] leading-relaxed text-muted-foreground">
              {{ t('invoice.calculator.disclaimer') }}
            </p>
          </div>
        </div>

        <!-- Reference Table -->
        <div class="mt-6 overflow-x-auto">
          <table class="w-full min-w-[480px] border-collapse text-left text-xs">
            <thead>
              <tr class="border-b border-border text-muted-foreground">
                <th class="py-2.5 pr-4 font-semibold">{{ t('invoice.calculator.goodsSubtotal') }}</th>
                <th v-if="premiumRate > 0" class="py-2.5 px-4 font-semibold">{{ t('invoice.premiumLabel', { rate: premiumRate }) }}</th>
                <th class="py-2.5 px-4 font-semibold">{{ t('invoice.taxLabel', { rate: surchargeRate }) }}</th>
                <th class="py-2.5 pl-4 font-semibold text-right">{{ t('invoice.calculator.orderTotal') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border font-mono">
              <tr v-for="row in referenceRows" :key="row.goods" class="hover:bg-secondary/30">
                <td class="py-2.5 pr-4 text-foreground">{{ formatPrice(row.goods, currency) }}</td>
                <td v-if="premiumRate > 0" class="py-2.5 px-4 text-primary">+{{ formatPrice(row.premium, currency) }}</td>
                <td class="py-2.5 px-4 text-primary">+{{ formatPrice(row.tax, currency) }}</td>
                <td class="py-2.5 pl-4 text-right font-bold text-foreground">{{ formatPrice(row.total, currency) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- 6-Card Invoice Rules -->
      <section class="space-y-4">
        <h2 class="text-xl font-bold text-foreground">{{ t('invoice.rules.title') }}</h2>
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <div v-for="rule in rules" :key="rule.key" class="rounded-2xl border border-border bg-card p-5 space-y-2">
            <div class="text-sm font-bold text-foreground">{{ rule.title }}</div>
            <p class="text-xs leading-relaxed text-muted-foreground">{{ rule.desc }}</p>
          </div>
        </div>
      </section>

      <!-- 4-Step Workflow -->
      <section class="space-y-4">
        <h2 class="text-xl font-bold text-foreground">{{ t('invoice.workflow.title') }}</h2>
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div v-for="(step, idx) in workflowSteps" :key="step.key" class="rounded-2xl border border-border bg-card p-5 space-y-2">
            <span class="inline-flex h-7 w-7 items-center justify-center rounded-full bg-primary text-xs font-extrabold text-primary-foreground">
              {{ idx + 1 }}
            </span>
            <div class="text-sm font-bold text-foreground">{{ step.title }}</div>
            <p class="text-xs leading-relaxed text-muted-foreground">{{ step.desc }}</p>
          </div>
        </div>
      </section>

      <!-- #notes Purchase Notes -->
      <section id="notes" :class="cardClass" class="scroll-mt-24 rounded-2xl border border-border bg-card p-6 space-y-4">
        <h2 class="text-lg font-bold text-foreground">{{ t('invoice.notes.title') }}</h2>
        <div v-if="configuredNote" class="whitespace-pre-line rounded-xl border border-border bg-secondary/35 p-4 text-sm leading-relaxed text-foreground">
          {{ configuredNote }}
        </div>
        <ul class="space-y-2 text-xs leading-relaxed text-muted-foreground list-disc pl-5">
          <li>{{ t('invoice.notes.item1') }}</li>
          <li>{{ t('invoice.notes.item2') }}</li>
          <li>{{ t('invoice.notes.item3') }}</li>
          <li>{{ t('invoice.notes.item4') }}</li>
        </ul>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
defineProps<{ cardClass?: string; railClass?: string }>()

import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileText } from 'lucide-vue-next'
import { useAppStore } from '../stores/app'
import { useLocalized } from '../composables/useProduct'
import { calculateInvoiceFee, clampInvoicePremiumRate, clampInvoiceRatePercent } from '../utils/invoiceFee'
import { Input } from '@/components/ui/input'

const { t, locale } = useI18n()
const appStore = useAppStore()
const { formatPrice, siteCurrency } = useLocalized()

const currency = computed(() => siteCurrency.value || 'CNY')
const invoiceCfg = computed(() => (appStore.config as Record<string, any> | null)?.invoice_config || {})
const invoiceEnabled = computed(() => invoiceCfg.value?.enabled === true)
const premiumRate = computed(() => clampInvoicePremiumRate(invoiceCfg.value?.premium_rate_percent))
const invoiceType = ref<'normal' | 'special'>('normal')
const normalSurchargeRate = computed(() =>
  clampInvoiceRatePercent(invoiceCfg.value?.surcharge_rate_percent ?? 10, 10),
)
const specialSurchargeRate = computed(() => {
  const raw = invoiceCfg.value?.special_surcharge_rate_percent
  if (raw === undefined || raw === null) return normalSurchargeRate.value
  return clampInvoiceRatePercent(raw, normalSurchargeRate.value)
})
const surchargeRate = computed(() =>
  invoiceType.value === 'special' ? specialSurchargeRate.value : normalSurchargeRate.value,
)
const minAmount = computed(() => {
  const n = Number(invoiceCfg.value?.min_amount ?? 0)
  return Number.isFinite(n) && n > 0 ? n : 0
})

const configuredNote = computed(() => {
  const notes = invoiceCfg.value?.notes
  if (!notes || typeof notes !== 'object') return ''
  return String(notes[locale.value] || notes['zh-CN'] || notes['en-US'] || '').trim()
})

const presets = [158, 500, 1000, 2000, 5000]
const goodsAmount = ref<number>(158)
const channelFeeRate = ref<number>(0)

const channelRateOptions = computed(() => {
  const opts: Array<{ label: string; rate: number }> = [{ label: t('invoice.calculator.noChannelFee'), rate: 0 }]
  const channels = Array.isArray(appStore.config?.payment_channels) ? appStore.config.payment_channels : []
  const seen = new Set<number>([0])
  for (const ch of channels) {
    if (ch?.fee_policy !== 'customer_surcharge') continue
    const r = Number(ch?.fee_rate ?? 0)
    if (Number.isFinite(r) && r > 0 && !seen.has(r)) {
      seen.add(r)
      opts.push({ label: String(ch?.name || `${r}%`), rate: r })
    }
  }
  return opts
})

const round2 = (v: number) => Math.round(Math.max(0, v) * 100) / 100

const calc = computed(() => {
  const { goods, premium, tax, orderTotal: orderSub } = calculateInvoiceFee(Number(goodsAmount.value) || 0, surchargeRate.value, premiumRate.value)
  const channelFee = round2((orderSub * channelFeeRate.value) / 100)
  const total = round2(orderSub + channelFee)
  return {
    goods: goods.toFixed(2),
    premium: premium.toFixed(2),
    tax: tax.toFixed(2),
    channelFee: channelFee.toFixed(2),
    total: total.toFixed(2),
  }
})

const referenceRows = computed(() =>
  [100, 158, 300, 500, 1000, 2000, 5000].map((amount) => {
    const { goods, premium, tax, orderTotal } = calculateInvoiceFee(amount, surchargeRate.value, premiumRate.value)
    return {
      goods: goods.toFixed(2),
      premium: premium.toFixed(2),
      tax: tax.toFixed(2),
      total: orderTotal.toFixed(2),
    }
  }),
)

const rules = computed(() => [
  { key: 'type', title: t('invoice.rules.typeTitle'), desc: t('invoice.rules.typeDesc') },
  {
    key: 'rate', title: t('invoice.rules.rateTitle'),
    desc: t(premiumRate.value > 0 ? 'invoice.rules.premiumRateDesc' : 'invoice.rules.rateDesc', {
      premium: premiumRate.value, rate: surchargeRate.value,
    }),
  },
  { key: 'delivery', title: t('invoice.rules.deliveryTitle'), desc: t('invoice.rules.deliveryDesc') },
  { key: 'info', title: t('invoice.rules.infoTitle'), desc: t('invoice.rules.infoDesc') },
  { key: 'refund', title: t('invoice.rules.refundTitle'), desc: t('invoice.rules.refundDesc') },
  {
    key: 'threshold',
    title: t('invoice.rules.thresholdTitle'),
    desc: minAmount.value > 0
      ? t('invoice.rules.thresholdMinDesc', { min: formatPrice(minAmount.value.toFixed(2), currency.value) })
      : t('invoice.rules.thresholdAnyDesc'),
  },
])

const workflowSteps = computed(() => [
  { key: 's1', title: t('invoice.workflow.s1Title'), desc: t('invoice.workflow.s1Desc') },
  { key: 's2', title: t('invoice.workflow.s2Title'), desc: t('invoice.workflow.s2Desc') },
  { key: 's3', title: t('invoice.workflow.s3Title'), desc: t('invoice.workflow.s3Desc') },
  { key: 's4', title: t('invoice.workflow.s4Title'), desc: t('invoice.workflow.s4Desc') },
])
</script>
