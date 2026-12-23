<template>
  <div class="space-y-6">
    <!-- Main Enterprise Verification Card -->
    <div class="rounded-2xl border bg-card p-6 md:p-7 shadow-sm">
      <PanelHeading
        :title="t('personalCenter.enterprise.title')"
        :description="t('personalCenter.enterprise.subtitle')"
        :icon="Building2"
      >
        <template #actions>
          <Badge v-if="isVerified" variant="success" size="sm">
            {{ t('personalCenter.enterprise.status.verified') }}
          </Badge>
          <Badge v-else-if="statusValue === 'expired'" variant="warning" size="sm">
            {{ t('personalCenter.enterprise.status.expired') }}
          </Badge>
          <Badge v-else variant="accent" size="sm">
            {{ t('personalCenter.enterprise.status.unverified') }}
          </Badge>
        </template>
      </PanelHeading>

      <Alert
        v-if="alertMsg"
        class="mb-5"
        :variant="pageAlertVariant(alertMsg.level)"
        :class="pageAlertToneClass(alertMsg.level)"
      >
        <AlertDescription>{{ alertMsg.message }}</AlertDescription>
      </Alert>

      <div v-if="loading && !status" class="space-y-3 py-4">
        <div class="theme-skeleton h-20 rounded-xl"></div>
        <div class="theme-skeleton h-12 rounded-xl"></div>
      </div>

      <div v-else-if="status && !status.feature_enabled" class="rounded-xl border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
        {{ t('personalCenter.enterprise.featureDisabled') }}
      </div>

      <!-- STATE B: Verified Member Card -->
      <template v-else-if="isVerified && status?.enterprise">
        <div class="rounded-2xl border border-emerald-500/25 bg-gradient-to-br from-emerald-500/8 via-background to-primary/5 p-5">
          <div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
            <div class="flex items-center gap-3.5">
              <img
                v-if="status.enterprise.logo_url"
                :src="getImageUrl(status.enterprise.logo_url)"
                alt=""
                class="h-12 w-12 rounded-xl border bg-background object-contain p-1.5"
              />
              <div v-else class="flex h-12 w-12 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-600 dark:text-emerald-400">
                <Building2 class="h-6 w-6" />
              </div>
              <div>
                <div class="flex flex-wrap items-center gap-2">
                  <h3 class="text-lg font-bold text-foreground">{{ localizedEnterpriseName }}</h3>
                  <span
                    v-if="localizedBadgeText"
                    class="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-xs font-semibold text-emerald-700 dark:text-emerald-300"
                  >
                    <BadgeCheck class="h-3.5 w-3.5" />
                    {{ localizedBadgeText }}
                  </span>
                </div>
                <div class="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                  <span class="font-mono">{{ status.work_email_masked }}</span>
                  <span v-if="status.verified_at">
                    {{ t('personalCenter.enterprise.verifiedAt') }}: {{ formatDate(status.verified_at) }}
                  </span>
                  <span v-if="status.expires_at">
                    {{ t('personalCenter.enterprise.expiresAt') }}: {{ formatDate(status.expires_at) }}
                  </span>
                </div>
              </div>
            </div>
            <div class="flex items-center gap-2">
              <Button
                v-if="!confirmingUnbind"
                variant="outline"
                size="sm"
                @click="confirmingUnbind = true"
              >
                {{ t('personalCenter.enterprise.unbindButton') }}
              </Button>
              <div v-else class="flex items-center gap-2">
                <Button variant="destructive" size="sm" :disabled="unbinding" @click="handleUnbind">
                  {{ unbinding ? t('common.loading') : t('personalCenter.enterprise.unbindConfirmBtn') }}
                </Button>
                <Button variant="ghost" size="sm" :disabled="unbinding" @click="confirmingUnbind = false">
                  {{ t('common.cancel') }}
                </Button>
              </div>
            </div>
          </div>

          <p v-if="localizedEnterpriseDesc" class="mt-3 text-xs text-muted-foreground">
            {{ localizedEnterpriseDesc }}
          </p>

          <!-- Perks Summary Pills -->
          <div class="mt-4 grid gap-3 sm:grid-cols-3">
            <div class="rounded-xl border bg-background/80 px-3.5 py-3">
              <div class="text-[11px] text-muted-foreground">{{ t('personalCenter.enterprise.perks.siteDiscount') }}</div>
              <div class="mt-1 text-base font-bold text-foreground">
                {{ enterpriseDiscountLabel }}
              </div>
              <div class="mt-0.5 text-[11px] text-muted-foreground">
                {{ status.enterprise.price_stack_mode === 'stack_after_promo'
                  ? t('personalCenter.enterprise.perks.stackModeAfterPromo')
                  : t('personalCenter.enterprise.perks.stackModeBestOf') }}
              </div>
            </div>
            <div class="rounded-xl border bg-background/80 px-3.5 py-3">
              <div class="text-[11px] text-muted-foreground">{{ t('personalCenter.enterprise.perks.exclusiveProducts') }}</div>
              <div class="mt-1 text-base font-bold font-mono text-foreground">
                {{ exclusivePrices.length }}
              </div>
              <div class="mt-0.5 text-[11px] text-muted-foreground">
                {{ t('personalCenter.enterprise.perks.autoAppliedHint') }}
              </div>
            </div>
            <div class="rounded-xl border bg-background/80 px-3.5 py-3">
              <div class="text-[11px] text-muted-foreground">{{ t('personalCenter.enterprise.perks.monthlyCoupons') }}</div>
              <div class="mt-1 text-base font-bold font-mono text-foreground">
                {{ monthlyRules.length }}
              </div>
              <div class="mt-0.5 text-[11px] text-muted-foreground">
                {{ t('personalCenter.enterprise.perks.personalLockedHint') }}
              </div>
            </div>
          </div>
        </div>

        <!-- Privacy Isolation Notice -->
        <div class="mt-4 flex items-start gap-2.5 rounded-xl border border-border/70 bg-muted/30 px-4 py-3 text-xs text-muted-foreground">
          <Lock class="mt-0.5 h-4 w-4 shrink-0 text-primary" />
          <span>{{ t('personalCenter.enterprise.privacyPledge') }}</span>
        </div>

        <!-- Exclusive Product Prices -->
        <div v-if="exclusivePrices.length > 0" class="mt-6">
          <h4 class="mb-3 flex items-center gap-2 text-sm font-bold text-foreground">
            <Tag class="h-4 w-4 text-primary" />
            {{ t('personalCenter.enterprise.exclusivePricesTitle') }}
          </h4>
          <div class="divide-y rounded-xl border bg-background">
            <div
              v-for="item in exclusivePrices"
              :key="`${item.product_id}-${item.sku_id}`"
              class="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
            >
              <div class="min-w-0">
                <router-link
                  v-if="item.product_active && item.product_slug"
                  :to="`/products/${item.product_slug}`"
                  class="block truncate text-sm font-semibold text-foreground hover:text-primary hover:underline"
                >
                  {{ resolveLocalized(item.product_title) || `#${item.product_id}` }}
                </router-link>
                <span v-else class="block truncate text-sm font-semibold text-muted-foreground">
                  {{ resolveLocalized(item.product_title) || `#${item.product_id}` }}
                </span>
                <div v-if="item.sku_id > 0" class="mt-0.5 text-xs text-muted-foreground">
                  {{ formatSkuText(item) }}
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-2">
                <span
                  v-if="itemOriginalPrice(item)"
                  class="text-xs text-muted-foreground line-through tabular-nums"
                >
                  {{ formatPrice(itemOriginalPrice(item), siteCurrency) }}
                </span>
                <span class="text-base font-bold text-primary tabular-nums">
                  {{ formatEnterprisePriceRule(item) }}
                </span>
              </div>
            </div>
          </div>
        </div>
      </template>

      <!-- STATE A: Unverified / Expired / Unbound / Revoked -->
      <template v-else>
        <!-- Status Notices -->
        <div
          v-if="statusValue === 'expired'"
          class="mb-5 rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-xs text-amber-700 dark:text-amber-300"
        >
          {{ t('personalCenter.enterprise.expiredNotice') }}
        </div>
        <div
          v-else-if="statusValue === 'revoked'"
          class="mb-5 rounded-xl border border-destructive/30 bg-destructive/10 px-4 py-3 text-xs text-destructive"
        >
          {{ t('personalCenter.enterprise.revokedNotice') }}
          <span v-if="status?.revoke_reason">（{{ status.revoke_reason }}）</span>
        </div>
        <div
          v-if="cooldownActive"
          class="mb-5 rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-xs text-amber-700 dark:text-amber-300"
        >
          {{ t('personalCenter.enterprise.cooldownNotice', { until: formatDate(status?.cooldown_until || '') }) }}
        </div>

        <!-- Privacy Pledge Banner -->
        <div class="mb-6 rounded-xl border border-primary/20 bg-primary/5 p-4">
          <div class="flex items-start gap-3">
            <ShieldCheck class="mt-0.5 h-5 w-5 shrink-0 text-primary" />
            <div class="space-y-1 text-xs">
              <div class="font-semibold text-foreground">{{ t('personalCenter.enterprise.privacyTitle') }}</div>
              <p class="text-muted-foreground leading-relaxed">{{ t('personalCenter.enterprise.privacyPledge') }}</p>
            </div>
          </div>
        </div>

        <!-- 2-Step Corporate Email OTP Form -->
        <form class="space-y-4" @submit.prevent="handleConfirm">
          <div>
            <Label class="mb-2 block">{{ t('personalCenter.enterprise.workEmailLabel') }}</Label>
            <div class="flex flex-col gap-2 sm:flex-row">
              <Input
                v-model="workEmail"
                type="email"
                :disabled="cooldownActive || confirming"
                :placeholder="t('personalCenter.enterprise.workEmailPlaceholder')"
                class="h-11 flex-1"
              />
              <Button
                type="button"
                variant="outline"
                class="h-11 shrink-0"
                :disabled="cooldownActive || sendingCode || countdown > 0 || !workEmail.trim()"
                @click="handleSendCode"
              >
                <Mail class="mr-1.5 h-4 w-4" />
                {{ countdown > 0
                  ? t('personalCenter.enterprise.resendIn', { seconds: countdown })
                  : (sendingCode ? t('common.loading') : t('personalCenter.enterprise.sendCodeButton')) }}
              </Button>
            </div>
            <p class="mt-1.5 text-xs text-muted-foreground">
              {{ t('personalCenter.enterprise.workEmailHint') }}
            </p>
          </div>

          <div>
            <Label class="mb-2 block">{{ t('personalCenter.enterprise.codeLabel') }}</Label>
            <Input
              v-model="otpCode"
              inputmode="numeric"
              maxlength="6"
              :disabled="cooldownActive || confirming"
              :placeholder="t('personalCenter.enterprise.codePlaceholder')"
              class="h-11 max-w-xs font-mono tracking-[0.25em]"
            />
          </div>

          <div class="pt-2">
            <Button
              type="submit"
              class="h-11 px-6"
              :disabled="cooldownActive || confirming || !workEmail.trim() || otpCode.trim().length !== 6"
            >
              <CheckCircle2 class="mr-1.5 h-4 w-4" />
              {{ confirming ? t('common.loading') : t('personalCenter.enterprise.confirmButton') }}
            </Button>
          </div>
        </form>
      </template>
    </div>

    <!-- My Personal Coupons Card (Enterprise Monthly Grants only when verified) -->
    <div v-if="isVerified" class="rounded-2xl border bg-card p-6 md:p-7 shadow-sm">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h3 class="flex items-center gap-2 text-base font-bold text-foreground">
            <Ticket class="h-4.5 w-4.5 text-primary" />
            {{ t('personalCenter.enterprise.myCoupons.title') }}
          </h3>
          <p class="mt-0.5 text-xs text-muted-foreground">
            {{ t('personalCenter.enterprise.myCoupons.subtitle') }}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-1.5">
          <Button
            v-for="tab in couponStatusTabs"
            :key="tab.value"
            size="sm"
            :variant="couponStatusFilter === tab.value ? 'default' : 'outline'"
            class="h-8 rounded-full px-3 text-xs"
            @click="switchCouponFilter(tab.value)"
          >
            {{ tab.label }}
          </Button>
          <Button as-child size="sm" variant="ghost" class="h-8 rounded-full px-3 text-xs text-primary">
            <router-link to="/me/coupons">{{ t('personalCenter.enterprise.myCoupons.viewAllCoupons') }}</router-link>
          </Button>
        </div>
      </div>

      <div v-if="userProfileStore.loadingMyCoupons" class="space-y-3">
        <div v-for="n in 2" :key="n" class="theme-skeleton h-20 rounded-xl"></div>
      </div>

      <div
        v-else-if="userProfileStore.myCoupons.length === 0"
        class="rounded-xl border border-dashed px-4 py-8 text-center text-sm text-muted-foreground"
      >
        {{ t('personalCenter.enterprise.myCoupons.empty') }}
      </div>

      <div v-else class="grid gap-3 md:grid-cols-2">
        <div
          v-for="coupon in userProfileStore.myCoupons"
          :key="coupon.id"
          class="flex flex-col justify-between rounded-xl border p-4 transition-colors"
          :class="coupon.status === 'available' ? 'border-primary/25 bg-primary/[0.03]' : 'bg-muted/30 opacity-75'"
        >
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <span class="text-lg font-bold text-primary tabular-nums">
                  {{ coupon.type === 'percent' ? `-${coupon.value}%` : `-${formatPrice(coupon.value, siteCurrency)}` }}
                </span>
                <Badge
                  :variant="coupon.status === 'available' ? 'success' : 'secondary'"
                  size="sm"
                >
                  {{ t(`personalCenter.enterprise.myCoupons.status.${coupon.status}`) }}
                </Badge>
              </div>
              <div class="mt-1 truncate text-sm font-semibold text-foreground">
                {{ resolveLocalized(coupon.rule_name) || t('personalCenter.enterprise.myCoupons.defaultTitle') }}
              </div>
              <div class="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-[11px] text-muted-foreground">
                <span v-if="Number(coupon.min_amount) > 0">
                  {{ t('personalCenter.enterprise.myCoupons.minSpend', { amount: formatPrice(coupon.min_amount, siteCurrency) }) }}
                </span>
                <span v-else>{{ t('personalCenter.enterprise.myCoupons.noThreshold') }}</span>
                <span>{{ coupon.scope_type === 'all' ? t('personalCenter.enterprise.myCoupons.scopeAll') : t('personalCenter.enterprise.myCoupons.scopeProduct') }}</span>
              </div>
            </div>
          </div>

          <div class="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-border/60 pt-3">
            <div class="text-[11px] text-muted-foreground">
              <div v-if="coupon.code" class="font-mono font-semibold text-foreground">{{ coupon.code }}</div>
              <div v-if="coupon.ends_at">{{ t('personalCenter.enterprise.myCoupons.validUntil', { date: formatDate(coupon.ends_at) }) }}</div>
            </div>
            <div class="flex items-center gap-1.5">
              <Button v-if="coupon.code" size="sm" variant="outline" class="h-7 px-2.5 text-xs" @click="copyCouponCode(coupon.code)">
                <Copy class="mr-1 h-3 w-3" />
                {{ copiedCode === coupon.code ? t('personalCenter.enterprise.myCoupons.copied') : t('personalCenter.enterprise.myCoupons.copy') }}
              </Button>
              <Button v-if="coupon.status === 'available'" as-child size="sm" class="h-7 px-2.5 text-xs">
                <router-link to="/products">{{ t('personalCenter.enterprise.myCoupons.useNow') }}</router-link>
              </Button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Unverified hint if user holds other personal coupons (e.g. lottery rewards) -->
    <div
      v-else-if="!loading && userProfileStore.availableCouponsCount > 0"
      class="flex flex-wrap items-center justify-between gap-3 rounded-2xl border bg-card p-5 shadow-sm"
    >
      <div class="flex items-center gap-3 min-w-0">
        <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
          <Ticket class="h-5 w-5" />
        </div>
        <div class="min-w-0">
          <p class="text-sm font-semibold text-foreground">
            {{ t('personalCenter.enterprise.otherCouponsHint', { count: userProfileStore.availableCouponsCount }) }}
          </p>
        </div>
      </div>
      <Button as-child size="sm" variant="outline" class="rounded-full shrink-0">
        <router-link to="/me/coupons">{{ t('personalCenter.enterprise.goToMyCoupons') }}</router-link>
      </Button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { isMemberView } from '../../utils/memberView'
import { toast } from '../../composables/useToast'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { BadgeCheck, Building2, CheckCircle2, Copy, Lock, Mail, ShieldCheck, Tag, Ticket } from 'lucide-vue-next'
import { enterpriseAPI, type EnterpriseExclusivePriceData } from '../../api'
import { useUserProfileStore } from '../../stores/userProfile'
import { useLocalized } from '../../composables/useProduct'
import { formatSkuSpecValues } from '../../utils/sku'
import { COUPON_SOURCE_ENTERPRISE_MONTHLY } from '../../utils/personalCoupon'
import { getImageUrl } from '../../utils/image'
import { pageAlertToneClass, pageAlertVariant, type PageAlert } from '../../utils/alerts'
import PanelHeading from '../../components/shared/PanelHeading.vue'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

const { t, locale } = useI18n()
const userProfileStore = useUserProfileStore()
const { formatPrice, siteCurrency } = useLocalized()

const workEmail = ref('')
const otpCode = ref('')
const sendingCode = ref(false)
const confirming = ref(false)
const unbinding = ref(false)
const confirmingUnbind = ref(false)
const countdown = ref(0)
let countdownTimer: ReturnType<typeof setInterval> | null = null
const alertMsg = ref<PageAlert | null>(null)

const couponStatusFilter = ref<'available' | 'used' | 'expired' | ''>('available')
const copiedCode = ref('')

const loading = computed(() => userProfileStore.loadingEnterprise)
const status = computed(() => userProfileStore.enterpriseStatus)
const statusValue = computed(() => status.value?.status || 'unverified')
const isVerified = computed(() => Boolean(status.value?.verified && status.value?.enterprise))
const exclusivePrices = computed(() => status.value?.exclusive_prices || [])
const monthlyRules = computed(() => status.value?.monthly_coupon_rules || [])

const cooldownActive = computed(() => {
  const until = status.value?.cooldown_until
  if (!until) return false
  const ts = new Date(until).getTime()
  return Number.isFinite(ts) && ts > Date.now()
})

const resolveLocalized = (map?: Record<string, string> | null): string => {
  if (!map) return ''
  const loc = String(locale.value || 'zh-CN')
  return map[loc] || map['zh-CN'] || map['en-US'] || map['zh-TW'] || Object.values(map)[0] || ''
}

const localizedEnterpriseName = computed(() =>
  resolveLocalized(status.value?.enterprise?.name) || status.value?.enterprise?.slug || '',
)
const localizedBadgeText = computed(() => resolveLocalized(status.value?.enterprise?.badge_text))
const localizedEnterpriseDesc = computed(() => resolveLocalized(status.value?.enterprise?.description))

const enterpriseDiscountLabel = computed(() => {
  const rate = Number(status.value?.enterprise?.discount_rate ?? 100)
  if (!Number.isFinite(rate) || rate >= 100 || rate <= 0) {
    return t('personalCenter.enterprise.perks.skuPricingOnly')
  }
  return t('personalCenter.exclusivePrice.discountOff', {
    n: Number((rate / 10).toFixed(1)),
    off: Number((100 - rate).toFixed(1)),
  })
})

const couponStatusTabs = computed(() => [
  { value: 'available' as const, label: t('personalCenter.enterprise.myCoupons.status.available') },
  { value: 'used' as const, label: t('personalCenter.enterprise.myCoupons.status.used') },
  { value: 'expired' as const, label: t('personalCenter.enterprise.myCoupons.status.expired') },
  { value: '' as const, label: t('personalCenter.enterprise.myCoupons.status.all') },
])

const formatDate = (raw?: string | null) => {
  if (!raw) return '-'
  const d = new Date(raw)
  return Number.isNaN(d.getTime()) ? raw : d.toLocaleString()
}

const formatSkuText = (item: EnterpriseExclusivePriceData) => {
  return formatSkuSpecValues(item.sku_spec_values, String(locale.value)) || item.sku_code || `SKU #${item.sku_id}`
}

const itemOriginalPrice = (item: EnterpriseExclusivePriceData) => {
  if (item.sku_id > 0 && item.sku_price_amount && Number(item.sku_price_amount) > 0) {
    return item.sku_price_amount
  }
  return item.product_price_amount && Number(item.product_price_amount) > 0 ? item.product_price_amount : null
}

const formatEnterprisePriceRule = (item: EnterpriseExclusivePriceData) => {
  const fixed = Number(item.price_amount || 0)
  if (Number.isFinite(fixed) && fixed > 0) {
    return formatPrice(fixed, siteCurrency.value)
  }
  const rate = Number(item.discount_rate || 0)
  if (Number.isFinite(rate) && rate > 0 && rate < 100) {
    return t('personalCenter.exclusivePrice.discountOff', {
      n: Number((rate / 10).toFixed(1)),
      off: Number((100 - rate).toFixed(1)),
    })
  }
  return '-'
}

const startCountdown = (seconds: number) => {
  if (countdownTimer) clearInterval(countdownTimer)
  countdown.value = Math.max(1, Math.floor(seconds))
  countdownTimer = setInterval(() => {
    countdown.value -= 1
    if (countdown.value <= 0 && countdownTimer) {
      clearInterval(countdownTimer)
      countdownTimer = null
    }
  }, 1000)
}

const handleSendCode = async () => {
  if (isMemberView()) {
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  alertMsg.value = null
  const email = workEmail.value.trim()
  if (!email) return
  sendingCode.value = true
  try {
    const res = await enterpriseAPI.sendVerifyCode(email)
    const data = res.data?.data
    startCountdown(Number(data?.cooldown_seconds || 60))
    alertMsg.value = {
      level: 'success',
      message: t('personalCenter.enterprise.codeSentSuccess', { email: data?.work_email_masked || email }),
    }
  } catch (err: any) {
    alertMsg.value = {
      level: 'error',
      message: err?.message || t('personalCenter.enterprise.codeSendFailed'),
    }
  } finally {
    sendingCode.value = false
  }
}

const handleConfirm = async () => {
  if (isMemberView()) {
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  alertMsg.value = null
  const email = workEmail.value.trim()
  const code = otpCode.value.trim()
  if (!email || code.length !== 6) return
  confirming.value = true
  try {
    await enterpriseAPI.confirmVerify(email, code)
    otpCode.value = ''
    await Promise.all([
      userProfileStore.loadEnterpriseStatus(true),
      userProfileStore.loadMyCoupons(couponStatusFilter.value, COUPON_SOURCE_ENTERPRISE_MONTHLY),
      userProfileStore.loadAvailableCouponsCount(),
    ])
    alertMsg.value = {
      level: 'success',
      message: t('personalCenter.enterprise.verifySuccess'),
    }
  } catch (err: any) {
    alertMsg.value = {
      level: 'error',
      message: err?.message || t('personalCenter.enterprise.verifyFailed'),
    }
  } finally {
    confirming.value = false
  }
}

const handleUnbind = async () => {
  if (isMemberView()) {
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  alertMsg.value = null
  unbinding.value = true
  try {
    await enterpriseAPI.unbind()
    confirmingUnbind.value = false
    await userProfileStore.loadEnterpriseStatus(true)
    alertMsg.value = {
      level: 'success',
      message: t('personalCenter.enterprise.unbindSuccess'),
    }
  } catch (err: any) {
    alertMsg.value = {
      level: 'error',
      message: err?.message || t('personalCenter.enterprise.unbindFailed'),
    }
  } finally {
    unbinding.value = false
  }
}

const switchCouponFilter = async (val: 'available' | 'used' | 'expired' | '') => {
  couponStatusFilter.value = val
  await userProfileStore.loadMyCoupons(val, COUPON_SOURCE_ENTERPRISE_MONTHLY)
}

const copyCouponCode = async (code: string) => {
  try {
    await navigator.clipboard.writeText(code)
    copiedCode.value = code
    setTimeout(() => {
      if (copiedCode.value === code) copiedCode.value = ''
    }, 2000)
  } catch {
    // ignore clipboard permission fallback
  }
}

onMounted(async () => {
  await Promise.all([
    userProfileStore.loadEnterpriseStatus(true),
    userProfileStore.loadAvailableCouponsCount(),
  ])
  if (isVerified.value) {
    await userProfileStore.loadMyCoupons(couponStatusFilter.value, COUPON_SOURCE_ENTERPRISE_MONTHLY)
  }
})

onBeforeUnmount(() => {
  if (countdownTimer) clearInterval(countdownTimer)
})
</script>
