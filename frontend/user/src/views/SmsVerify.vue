<template>
  <div class="pb-16">
    <!-- Hero -->
    <section class="relative overflow-hidden border-b border-border bg-secondary/40">
      <div class="mx-auto max-w-[1240px] px-4 py-10 sm:px-6">
        <div class="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
          <div class="max-w-2xl space-y-2.5">
            <span class="inline-flex items-center gap-1.5 rounded-full border border-primary/25 bg-primary/10 px-3 py-1 text-xs font-semibold text-primary">
              <MessageSquare class="h-3.5 w-3.5" />
              <span>{{ t('smsVerify.badge') }}</span>
            </span>
            <h1 class="text-2xl font-extrabold tracking-tight text-foreground sm:text-4xl">
              {{ t('smsVerify.title') }}
            </h1>
            <p class="text-sm leading-relaxed text-muted-foreground">
              {{ t('smsVerify.subtitle') }}
            </p>
          </div>
          <div class="rounded-2xl border border-border bg-card px-5 py-4 text-xs space-y-1.5 shadow-xs">
            <div class="font-bold text-foreground">{{ t('smsVerify.guaranteeTitle') }}</div>
            <p class="text-muted-foreground">{{ t('smsVerify.guaranteeDesc') }}</p>
          </div>
        </div>
      </div>
    </section>

    <div class="mx-auto max-w-[1240px] px-4 pt-8 sm:px-6 space-y-8">
      <!-- Disabled / Empty State -->
      <EmptyState
        v-if="!loading && disabled"
        icon="inbox"
        :title="t('smsVerify.disabledTitle')"
        :description="t('smsVerify.disabledDesc')"
        :action-label="t('smsVerify.backToStore')"
        action-to="/products"
      />

      <template v-else>
        <!-- Active Order Live Card -->
        <section
          v-if="activeOrder"
          class="rounded-2xl border-2 p-6 shadow-sm space-y-4"
          :class="activeOrder.status === 'received' ? 'border-emerald-500/40 bg-emerald-500/5' : (activeOrder.status === 'refunded' ? 'border-border bg-secondary/30' : 'border-primary/40 bg-primary/5')"
        >
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div class="flex items-center gap-3">
              <SmsServiceIcon
                :service-name="activeOrder.service_name"
                :service-code="activeOrder.service_code"
                size="md"
              />
              <div>
                <div class="text-xs text-muted-foreground font-mono">{{ activeOrder.order_no }}</div>
                <h2 class="flex flex-wrap items-center gap-2 text-base font-bold text-foreground">
                  <span>{{ activeOrder.service_name }}</span>
                  <span class="text-muted-foreground">·</span>
                  <span class="inline-flex items-center gap-1.5">
                    <SmsCountryFlag
                      :country-name="activeOrder.country_name"
                      :country-code="activeOrder.country_code"
                      size="sm"
                    />
                    <span>{{ activeOrder.country_name }}</span>
                  </span>
                </h2>
              </div>
            </div>
            <span
              class="rounded-full px-3 py-1 text-xs font-bold"
              :class="statusBadgeClass(activeOrder.status)"
            >
              {{ t(`smsVerify.status.${activeOrder.status}`) }}
            </span>
          </div>

          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <!-- Phone number -->
            <div class="rounded-xl border border-border bg-card p-4 space-y-2">
              <div class="text-xs font-medium text-muted-foreground">{{ t('smsVerify.phoneLabel') }}</div>
              <div class="flex items-center justify-between gap-2">
                <span class="font-mono text-xl font-extrabold text-foreground select-all">{{ activeOrder.phone_number || '-' }}</span>
                <Button v-if="activeOrder.phone_number" size="sm" variant="outline" @click="copyText(activeOrder.phone_number, 'phone')">
                  <Check v-if="copiedField === 'phone'" class="h-3.5 w-3.5 text-emerald-500" />
                  <Copy v-else class="h-3.5 w-3.5" />
                  <span class="ml-1">{{ copiedField === 'phone' ? t('common.copied') : t('common.copy') }}</span>
                </Button>
              </div>
            </div>

            <!-- SMS Code -->
            <div class="rounded-xl border border-border bg-card p-4 space-y-2">
              <div class="text-xs font-medium text-muted-foreground">{{ t('smsVerify.codeLabel') }}</div>
              <div class="flex items-center justify-between gap-2">
                <span v-if="activeOrder.sms_code" class="font-mono text-2xl font-extrabold text-emerald-600 dark:text-emerald-400 select-all">
                  {{ activeOrder.sms_code }}
                </span>
                <span v-else class="text-sm text-muted-foreground">
                  {{ activeOrder.status === 'waiting_code' ? t('smsVerify.waitingCode') : '-' }}
                </span>
                <Button v-if="activeOrder.sms_code" size="sm" variant="default" @click="copyText(activeOrder.sms_code, 'code')">
                  <Check v-if="copiedField === 'code'" class="h-3.5 w-3.5" />
                  <Copy v-else class="h-3.5 w-3.5" />
                  <span class="ml-1">{{ copiedField === 'code' ? t('common.copied') : t('common.copy') }}</span>
                </Button>
              </div>
            </div>
          </div>

          <div v-if="activeOrder.status === 'waiting_code'" class="flex flex-wrap items-center justify-between gap-3 pt-1 text-xs">
            <div class="text-muted-foreground space-x-4">
              <span>{{ t('smsVerify.expiresIn', { time: formatCountdown(expiresRemainingSec) }) }}</span>
              <span v-if="cancelRemainingSec > 0">{{ t('smsVerify.cancelUnlockIn', { time: formatCountdown(cancelRemainingSec) }) }}</span>
            </div>
            <div class="flex items-center gap-2">
              <Button size="sm" variant="outline" :disabled="refreshingOrder" @click="refreshActiveOrder">
                {{ t('smsVerify.refreshStatus') }}
              </Button>
              <Button
                size="sm"
                variant="destructive"
                :disabled="cancelRemainingSec > 0 || cancelling"
                @click="handleCancelOrder"
              >
                {{ cancelling ? t('common.loading') : t('smsVerify.cancelAndRefund') }}
              </Button>
            </div>
          </div>
        </section>

        <!-- 3-Step Flow -->
        <div class="grid grid-cols-1 items-start gap-6 lg:grid-cols-12">
          <!-- Step 1: Select Service -->
          <section class="rounded-2xl border border-border bg-card p-5 space-y-4 lg:col-span-4">
            <div class="flex items-center gap-2 border-b border-border pb-3">
              <span class="inline-flex h-6 w-6 items-center justify-center rounded-full bg-primary text-xs font-extrabold text-primary-foreground">1</span>
              <h2 class="text-sm font-bold text-foreground">{{ t('smsVerify.step1Title') }}</h2>
            </div>
            <Input v-model="serviceSearch" :placeholder="t('smsVerify.searchService')" />
            <div v-if="loading" class="space-y-2">
              <div v-for="i in 5" :key="i" class="h-12 rounded-xl bg-secondary/60 animate-pulse" />
            </div>
            <div v-else-if="filteredServices.length === 0" class="py-8 text-center text-xs text-muted-foreground">
              {{ t('smsVerify.noServices') }}
            </div>
            <div v-else class="max-h-[440px] space-y-2 overflow-y-auto pr-1">
              <button
                v-for="svc in filteredServices"
                :key="svc.service_code"
                type="button"
                class="flex w-full items-center justify-between rounded-xl border p-3 text-left transition-all"
                :class="selectedService?.service_code === svc.service_code ? 'border-primary bg-primary/8 ring-1 ring-primary/30' : 'border-border hover:border-primary/40'"
                @click="selectService(svc)"
              >
                <div class="flex min-w-0 items-center gap-3">
                  <SmsServiceIcon
                    :service-name="svc.service_name"
                    :service-code="svc.service_code"
                    :featured-key="svc.featured_key"
                    size="md"
                  />
                  <div class="min-w-0">
                    <div class="truncate text-sm font-semibold text-foreground">{{ svc.service_name }}</div>
                    <div class="text-[11px] text-muted-foreground">{{ t('smsVerify.stockCount', { count: svc.total_stock }) }}</div>
                  </div>
                </div>
                <div class="shrink-0 text-right font-mono">
                  <div class="text-xs font-bold text-primary">{{ formatPrice(svc.min_price, svc.currency) }}+</div>
                </div>
              </button>
            </div>
          </section>

          <!-- Step 2: Select Country -->
          <section class="rounded-2xl border border-border bg-card p-5 space-y-4 lg:col-span-4">
            <div class="flex items-center gap-2 border-b border-border pb-3">
              <span class="inline-flex h-6 w-6 items-center justify-center rounded-full bg-primary text-xs font-extrabold text-primary-foreground">2</span>
              <h2 class="text-sm font-bold text-foreground">{{ t('smsVerify.step2Title') }}</h2>
            </div>
            <Input v-model="countrySearch" :placeholder="t('smsVerify.searchCountry')" :disabled="!selectedService" />
            <div v-if="!selectedService" class="py-12 text-center text-xs text-muted-foreground">
              {{ t('smsVerify.selectServiceFirst') }}
            </div>
            <div v-else-if="countriesLoading" class="space-y-2">
              <div v-for="i in 4" :key="i" class="h-12 rounded-xl bg-secondary/60 animate-pulse" />
            </div>
            <div v-else-if="filteredCountries.length === 0" class="py-8 text-center text-xs text-muted-foreground">
              {{ t('smsVerify.noCountries') }}
            </div>
            <div v-else class="max-h-[440px] space-y-2 overflow-y-auto pr-1">
              <button
                v-for="country in filteredCountries"
                :key="country.country_code"
                type="button"
                class="flex w-full items-center justify-between rounded-xl border p-3 text-left transition-all"
                :class="selectedCountry?.country_code === country.country_code ? 'border-primary bg-primary/8 ring-1 ring-primary/30' : 'border-border hover:border-primary/40'"
                @click="selectedCountry = country"
              >
                <div class="flex min-w-0 items-center gap-3">
                  <SmsCountryFlag
                    :country-name="country.country_name"
                    :country-code="country.country_code"
                    size="md"
                  />
                  <div class="min-w-0">
                    <div class="truncate text-sm font-semibold text-foreground">{{ country.country_name }}</div>
                    <div class="text-[11px] text-muted-foreground">{{ t('smsVerify.stockCount', { count: country.stock }) }}</div>
                  </div>
                </div>
                <div class="shrink-0 font-mono text-sm font-bold text-primary">
                  {{ formatPrice(country.sale_amount, country.currency) }}
                </div>
              </button>
            </div>
          </section>

          <!-- Step 3: Confirm & Pay -->
          <aside class="rounded-2xl border border-border bg-card p-5 space-y-4 lg:sticky lg:top-24 lg:col-span-4">
            <div class="flex items-center gap-2 border-b border-border pb-3">
              <span class="inline-flex h-6 w-6 items-center justify-center rounded-full bg-primary text-xs font-extrabold text-primary-foreground">3</span>
              <h2 class="text-sm font-bold text-foreground">{{ t('smsVerify.step3Title') }}</h2>
            </div>

            <div class="space-y-2.5 text-xs">
              <div class="flex items-center justify-between gap-2">
                <span class="text-muted-foreground">{{ t('smsVerify.summaryService') }}</span>
                <span class="inline-flex min-w-0 items-center gap-1.5 font-semibold text-foreground">
                  <SmsServiceIcon
                    v-if="selectedService"
                    :service-name="selectedService.service_name"
                    :service-code="selectedService.service_code"
                    :featured-key="selectedService.featured_key"
                    size="xs"
                  />
                  <span class="truncate">{{ selectedService?.service_name || '-' }}</span>
                </span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span class="text-muted-foreground">{{ t('smsVerify.summaryCountry') }}</span>
                <span class="inline-flex min-w-0 items-center gap-1.5 font-semibold text-foreground">
                  <SmsCountryFlag
                    v-if="selectedCountry"
                    :country-name="selectedCountry.country_name"
                    :country-code="selectedCountry.country_code"
                    size="xs"
                  />
                  <span class="truncate">{{ selectedCountry?.country_name || '-' }}</span>
                </span>
              </div>
              <div class="flex justify-between">
                <span class="text-muted-foreground">{{ t('smsVerify.summaryPayMethod') }}</span>
                <span class="font-semibold text-foreground">{{ t('smsVerify.walletBalancePay') }}</span>
              </div>
              <div v-if="userAuthStore.isAuthenticated" class="flex justify-between">
                <span class="text-muted-foreground">{{ t('smsVerify.yourBalance') }}</span>
                <span class="font-mono font-semibold text-foreground">{{ formatPrice(walletBalance, currency) }}</span>
              </div>
              <div class="flex items-baseline justify-between border-t border-border pt-3">
                <span class="text-sm font-bold text-foreground">{{ t('smsVerify.totalPayable') }}</span>
                <span class="font-mono text-2xl font-extrabold text-primary">
                  {{ selectedCountry ? formatPrice(selectedCountry.sale_amount, selectedCountry.currency) : '-' }}
                </span>
              </div>
            </div>

            <div v-if="actionError" class="rounded-xl border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {{ actionError }}
            </div>

            <template v-if="!userAuthStore.isAuthenticated">
              <Button as-child class="w-full">
                <RouterLink to="/auth/login?redirect=/sms">{{ t('smsVerify.loginToPurchase') }}</RouterLink>
              </Button>
            </template>
            <template v-else>
              <Button
                class="w-full"
                :disabled="!selectedService || !selectedCountry || submitting"
                @click="handleAcquireNumber"
              >
                {{ submitting ? t('common.loading') : t('smsVerify.acquireButton') }}
              </Button>
            </template>

            <p class="text-[11px] leading-relaxed text-muted-foreground">
              {{ t('smsVerify.policyFootnote') }}
            </p>
          </aside>
        </div>

        <!-- Recent History -->
        <section v-if="userAuthStore.isAuthenticated && history.length > 0" class="rounded-2xl border border-border bg-card p-6 space-y-4">
          <h2 class="text-base font-bold text-foreground">{{ t('smsVerify.historyTitle') }}</h2>
          <div class="overflow-x-auto">
            <table class="w-full min-w-[600px] border-collapse text-left text-xs">
              <thead>
                <tr class="border-b border-border text-muted-foreground">
                  <th class="py-2 pr-3 font-semibold">{{ t('smsVerify.colOrderNo') }}</th>
                  <th class="py-2 px-3 font-semibold">{{ t('smsVerify.summaryService') }}</th>
                  <th class="py-2 px-3 font-semibold">{{ t('smsVerify.phoneLabel') }}</th>
                  <th class="py-2 px-3 font-semibold">{{ t('smsVerify.codeLabel') }}</th>
                  <th class="py-2 px-3 font-semibold">{{ t('smsVerify.colAmount') }}</th>
                  <th class="py-2 pl-3 font-semibold text-right">{{ t('smsVerify.colStatus') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-border">
                <tr
                  v-for="row in history"
                  :key="row.order_no"
                  class="cursor-pointer hover:bg-secondary/35"
                  @click="activeOrder = row"
                >
                  <td class="py-2.5 pr-3 font-mono">{{ row.order_no }}</td>
                  <td class="py-2.5 px-3">
                    <div class="flex items-center gap-1.5">
                      <SmsServiceIcon
                        :service-name="row.service_name"
                        :service-code="row.service_code"
                        size="xs"
                      />
                      <span>{{ row.service_name }}</span>
                      <span class="text-muted-foreground">·</span>
                      <SmsCountryFlag
                        :country-name="row.country_name"
                        :country-code="row.country_code"
                        size="xs"
                      />
                      <span>{{ row.country_name }}</span>
                    </div>
                  </td>
                  <td class="py-2.5 px-3 font-mono">{{ row.phone_number || '-' }}</td>
                  <td class="py-2.5 px-3 font-mono font-bold text-emerald-600 dark:text-emerald-400">{{ row.sms_code || '-' }}</td>
                  <td class="py-2.5 px-3 font-mono">{{ formatPrice(row.sale_amount, row.currency) }}</td>
                  <td class="py-2.5 pl-3 text-right">
                    <span class="rounded-full px-2 py-0.5 text-[11px] font-semibold" :class="statusBadgeClass(row.status)">
                      {{ t(`smsVerify.status.${row.status}`) }}
                    </span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Copy, MessageSquare } from 'lucide-vue-next'
import { smsVerifyAPI, walletAPI } from '../api'
import { useUserAuthStore } from '../stores/userAuth'
import { useLocalized } from '../composables/useProduct'
import EmptyState from '../components/EmptyState.vue'
import SmsServiceIcon from '../components/sms/SmsServiceIcon.vue'
import SmsCountryFlag from '../components/sms/SmsCountryFlag.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

const { t } = useI18n()
const userAuthStore = useUserAuthStore()
const { formatPrice, siteCurrency } = useLocalized()

interface SmsServiceItem {
  service_code: string
  service_name: string
  featured_key?: string
  min_price: string
  currency: string
  total_stock: number
}

interface SmsCountryOffer {
  country_code: string
  country_name: string
  sale_amount: string
  currency: string
  stock: number
}

interface SmsOrder {
  order_no: string
  service_code: string
  service_name: string
  country_code: string
  country_name: string
  phone_number: string
  sms_code: string
  sale_amount: string
  currency: string
  status: string
  cancel_after_at: string
  expires_at: string
  created_at: string
}

const loading = ref(true)
const disabled = ref(false)
const currency = ref(siteCurrency.value || 'CNY')
const services = ref<SmsServiceItem[]>([])
const countries = ref<SmsCountryOffer[]>([])
const countriesLoading = ref(false)
const serviceSearch = ref('')
const countrySearch = ref('')
const selectedService = ref<SmsServiceItem | null>(null)
const selectedCountry = ref<SmsCountryOffer | null>(null)
const walletBalance = ref('0.00')
const submitting = ref(false)
const cancelling = ref(false)
const refreshingOrder = ref(false)
const actionError = ref('')
const activeOrder = ref<SmsOrder | null>(null)
const history = ref<SmsOrder[]>([])
const copiedField = ref('')
const nowMs = ref(Date.now())

let pollTimer: number | null = null
let tickTimer: number | null = null

const filteredServices = computed(() => {
  const q = serviceSearch.value.trim().toLowerCase()
  if (!q) return services.value
  return services.value.filter(
    (s) => s.service_name.toLowerCase().includes(q) || s.service_code.toLowerCase().includes(q),
  )
})

const filteredCountries = computed(() => {
  const q = countrySearch.value.trim().toLowerCase()
  if (!q) return countries.value
  return countries.value.filter(
    (c) => c.country_name.toLowerCase().includes(q) || c.country_code.toLowerCase().includes(q),
  )
})

const cancelRemainingSec = computed(() => {
  if (!activeOrder.value?.cancel_after_at) return 0
  return Math.max(0, Math.ceil((new Date(activeOrder.value.cancel_after_at).getTime() - nowMs.value) / 1000))
})

const expiresRemainingSec = computed(() => {
  if (!activeOrder.value?.expires_at) return 0
  return Math.max(0, Math.ceil((new Date(activeOrder.value.expires_at).getTime() - nowMs.value) / 1000))
})

const formatCountdown = (seconds: number): string => {
  const s = Math.max(0, Math.floor(seconds))
  const m = Math.floor(s / 60)
  const rem = s % 60
  return `${String(m).padStart(2, '0')}:${String(rem).padStart(2, '0')}`
}

const statusBadgeClass = (status: string) => {
  if (status === 'received') return 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
  if (status === 'waiting_code' || status === 'acquiring') return 'bg-primary/15 text-primary'
  return 'bg-muted text-muted-foreground'
}

const copyText = async (val: string, field: string) => {
  try {
    await navigator.clipboard.writeText(val)
    copiedField.value = field
    window.setTimeout(() => {
      if (copiedField.value === field) copiedField.value = ''
    }, 1800)
  } catch {
    // ignore
  }
}

const loadServices = async () => {
  loading.value = true
  try {
    const res = await smsVerifyAPI.listServices()
    const d = res.data?.data
    currency.value = String(d?.currency || siteCurrency.value || 'CNY')
    services.value = Array.isArray(d?.items) ? d.items : []
    disabled.value = false
    if (services.value.length > 0 && !selectedService.value) {
      await selectService(services.value[0]!)
    }
  } catch {
    disabled.value = true
  } finally {
    loading.value = false
  }
}

const selectService = async (svc: SmsServiceItem) => {
  selectedService.value = svc
  selectedCountry.value = null
  countriesLoading.value = true
  try {
    const res = await smsVerifyAPI.listCountries(svc.service_code)
    countries.value = Array.isArray(res.data?.data?.items) ? res.data.data.items : []
    if (countries.value.length > 0) {
      selectedCountry.value = countries.value[0] || null
    }
  } catch {
    countries.value = []
  } finally {
    countriesLoading.value = false
  }
}

const loadWalletAndHistory = async () => {
  if (!userAuthStore.isAuthenticated) return
  try {
    const [wRes, hRes] = await Promise.all([
      walletAPI.account(),
      smsVerifyAPI.listOrders({ page: 1, page_size: 20 }),
    ])
    walletBalance.value = String(wRes.data?.data?.balance ?? '0.00')
    history.value = Array.isArray(hRes.data?.data?.items) ? hRes.data.data.items : []
    if (!activeOrder.value) {
      const waiting = history.value.find((item) => item.status === 'waiting_code')
      if (waiting) activeOrder.value = waiting
    }
  } catch {
    // non-fatal
  }
}

const handleAcquireNumber = async () => {
  if (!selectedService.value || !selectedCountry.value || submitting.value) return
  actionError.value = ''
  submitting.value = true
  try {
    const res = await smsVerifyAPI.createOrder({
      service_code: selectedService.value.service_code,
      country_code: selectedCountry.value.country_code,
    })
    const created = res.data?.data as SmsOrder | undefined
    if (created) {
      activeOrder.value = created
      await loadWalletAndHistory()
    }
  } catch (err: any) {
    actionError.value = err?.message || t('smsVerify.acquireFailed')
  } finally {
    submitting.value = false
  }
}

const refreshActiveOrder = async () => {
  if (!activeOrder.value?.order_no || refreshingOrder.value) return
  refreshingOrder.value = true
  try {
    const res = await smsVerifyAPI.getOrder(activeOrder.value.order_no)
    const fresh = res.data?.data as SmsOrder | undefined
    if (fresh) {
      activeOrder.value = fresh
      if (fresh.status !== 'waiting_code') {
        await loadWalletAndHistory()
      }
    }
  } catch {
    // ignore transient poll failures
  } finally {
    refreshingOrder.value = false
  }
}

const handleCancelOrder = async () => {
  if (!activeOrder.value?.order_no || cancelling.value) return
  actionError.value = ''
  cancelling.value = true
  try {
    const res = await smsVerifyAPI.cancelOrder(activeOrder.value.order_no)
    if (res.data?.data) {
      activeOrder.value = res.data.data
    }
    await loadWalletAndHistory()
  } catch (err: any) {
    actionError.value = err?.message || t('smsVerify.cancelFailed')
  } finally {
    cancelling.value = false
  }
}

onMounted(async () => {
  await loadServices()
  await loadWalletAndHistory()
  tickTimer = window.setInterval(() => {
    nowMs.value = Date.now()
  }, 1000)
  pollTimer = window.setInterval(() => {
    if (activeOrder.value?.status === 'waiting_code' && document.visibilityState === 'visible') {
      void refreshActiveOrder()
    }
  }, 5000)
})

onUnmounted(() => {
  if (tickTimer !== null) clearInterval(tickTimer)
  if (pollTimer !== null) clearInterval(pollTimer)
})
</script>
