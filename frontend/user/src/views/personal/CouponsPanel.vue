<template>
  <div class="space-y-6">
    <div class="rounded-2xl border bg-card p-6 md:p-7 shadow-sm">
      <PanelHeading
        :title="t('personalCenter.coupons.title')"
        :description="t('personalCenter.coupons.subtitle')"
        :icon="Ticket"
      >
        <template #actions>
          <Badge v-if="userProfileStore.availableCouponsCount > 0" variant="success" size="sm">
            {{ t('personalCenter.coupons.availableCount', { count: userProfileStore.availableCouponsCount }) }}
          </Badge>
        </template>
      </PanelHeading>

      <div class="mt-4 flex flex-col gap-3 border-b border-border/70 pb-4 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex flex-wrap gap-1.5" role="group" :aria-label="t('personalCenter.coupons.filterStatusLabel')">
          <Button
            v-for="tab in statusTabs"
            :key="tab.value || 'all'"
            size="sm"
            :variant="statusFilter === tab.value ? 'default' : 'outline'"
            class="h-8 rounded-full px-3 text-xs"
            @click="selectStatus(tab.value)"
          >
            {{ tab.label }}
          </Button>
        </div>

        <div class="flex flex-wrap gap-1.5" role="group" :aria-label="t('personalCenter.coupons.filterSourceLabel')">
          <Button
            v-for="tab in sourceTabs"
            :key="tab.value || 'all'"
            size="sm"
            :variant="sourceFilter === tab.value ? 'secondary' : 'ghost'"
            class="h-8 rounded-lg px-2.5 text-xs"
            @click="selectSource(tab.value)"
          >
            {{ tab.label }}
          </Button>
        </div>
      </div>

      <div v-if="userProfileStore.loadingMyCoupons" class="mt-5 grid gap-3 md:grid-cols-2">
        <div v-for="n in 4" :key="n" class="theme-skeleton h-32 rounded-xl"></div>
      </div>

      <div
        v-else-if="userProfileStore.myCoupons.length === 0"
        class="mt-5 rounded-xl border border-dashed px-4 py-10 text-center text-sm text-muted-foreground"
      >
        <p>{{ t('personalCenter.coupons.empty') }}</p>
        <Button as-child variant="outline" size="sm" class="mt-4 rounded-full">
          <router-link to="/products">{{ t('personalCenter.enterprise.myCoupons.useNow') }}</router-link>
        </Button>
      </div>

      <div v-else class="mt-5 grid gap-3.5 md:grid-cols-2">
        <div
          v-for="coupon in userProfileStore.myCoupons"
          :key="coupon.id"
          class="flex flex-col justify-between rounded-xl border p-4 transition-colors"
          :class="coupon.status === 'available' ? 'border-primary/25 bg-primary/[0.03]' : 'bg-muted/30 opacity-75'"
        >
          <div class="space-y-1.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex flex-wrap items-center gap-2">
                <span class="text-lg font-bold text-primary tabular-nums">
                  {{ coupon.type === 'percent' ? `-${coupon.value}%` : `-${formatPrice(coupon.value, siteCurrency)}` }}
                </span>
                <Badge :variant="coupon.status === 'available' ? 'success' : 'secondary'" size="sm">
                  {{ t(`personalCenter.enterprise.myCoupons.status.${coupon.status}`) }}
                </Badge>
              </div>
              <Badge :variant="sourceBadgeVariant(coupon.source_type)" size="sm">
                {{ t(couponSourceLabelKey(coupon.source_type)) }}
              </Badge>
            </div>

            <div class="truncate text-sm font-semibold text-foreground">
              {{ resolveCouponTitle(coupon, String(locale), t) }}
            </div>

            <div class="flex flex-wrap gap-x-3 gap-y-0.5 text-[11px] text-muted-foreground">
              <span v-if="Number(coupon.min_amount) > 0">
                {{ t('personalCenter.enterprise.myCoupons.minSpend', { amount: formatPrice(coupon.min_amount, siteCurrency) }) }}
              </span>
              <span v-else>{{ t('personalCenter.enterprise.myCoupons.noThreshold') }}</span>
              <span>
                {{ coupon.scope_type === 'all' ? t('personalCenter.enterprise.myCoupons.scopeAll') : t('personalCenter.enterprise.myCoupons.scopeProduct') }}
              </span>
            </div>

            <div v-if="provenanceText(coupon)" class="truncate text-[11px] text-muted-foreground">
              {{ provenanceText(coupon) }}
            </div>
          </div>

          <div class="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-border/60 pt-3">
            <div class="text-[11px] text-muted-foreground">
              <div v-if="coupon.code" class="font-mono font-semibold text-foreground">{{ coupon.code }}</div>
              <div v-if="coupon.ends_at">
                {{ t('personalCenter.enterprise.myCoupons.validUntil', { date: formatDate(coupon.ends_at) }) }}
              </div>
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
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Copy, Ticket } from 'lucide-vue-next'
import type { UserPersonalCouponData } from '../../api'
import { useUserProfileStore } from '../../stores/userProfile'
import { useLocalized } from '../../composables/useProduct'
import { queryChoice, usePageState } from '../../composables/usePageQuery'
import { copyText } from '../../utils/clipboard'
import {
  COUPON_SOURCE_ENTERPRISE_MONTHLY,
  COUPON_SOURCE_LOTTERY_REWARD,
  couponSourceKind,
  couponSourceLabelKey,
  resolveCouponTitle,
  resolveLocalizedCouponMap,
} from '../../utils/personalCoupon'
import PanelHeading from '../../components/shared/PanelHeading.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

const { t, locale } = useI18n()
const userProfileStore = useUserProfileStore()
const { formatPrice, siteCurrency } = useLocalized()

type SourceFilter = '' | typeof COUPON_SOURCE_LOTTERY_REWARD | typeof COUPON_SOURCE_ENTERPRISE_MONTHLY | 'other'
const statusFilter = ref<'available' | 'used' | 'expired' | ''>('available')
const sourceFilter = ref<SourceFilter>('')
const copiedCode = ref('')

const statusTabs = computed(() => [
  { value: 'available' as const, label: t('personalCenter.enterprise.myCoupons.status.available') },
  { value: 'used' as const, label: t('personalCenter.enterprise.myCoupons.status.used') },
  { value: 'expired' as const, label: t('personalCenter.enterprise.myCoupons.status.expired') },
  { value: '' as const, label: t('personalCenter.enterprise.myCoupons.status.all') },
])

const sourceTabs = computed<Array<{ value: SourceFilter; label: string }>>(() => [
  { value: '', label: t('personalCenter.coupons.sources.all') },
  { value: COUPON_SOURCE_LOTTERY_REWARD, label: t('personalCenter.coupons.sources.lottery_reward') },
  { value: COUPON_SOURCE_ENTERPRISE_MONTHLY, label: t('personalCenter.coupons.sources.enterprise_monthly') },
  { value: 'other', label: t('personalCenter.coupons.sources.other') },
])

const sourceBadgeVariant = (sourceType?: string) => {
  const kind = couponSourceKind(sourceType)
  if (kind === 'lottery_reward') return 'warning'
  if (kind === 'enterprise_monthly') return 'info'
  return 'neutral'
}

const provenanceText = (coupon: UserPersonalCouponData): string => {
  const kind = couponSourceKind(coupon.source_type)
  if (kind === 'lottery_reward' && coupon.source_ref) {
    return t('personalCenter.coupons.provenance.lotteryRef', { ref: coupon.source_ref })
  }
  if (kind === 'enterprise_monthly') {
    const ent = resolveLocalizedCouponMap(coupon.enterprise_name, String(locale.value))
    if (ent) return t('personalCenter.coupons.provenance.enterpriseName', { name: ent })
  }
  return ''
}

const formatDate = (raw?: string | null) => {
  if (!raw) return '-'
  const d = new Date(raw)
  return Number.isNaN(d.getTime()) ? raw : d.toLocaleString()
}

const reload = async () => {
  await userProfileStore.loadMyCoupons(statusFilter.value, sourceFilter.value)
}

usePageState({
  status: queryChoice(statusFilter, statusTabs.value.map(tab => tab.value)),
  source: queryChoice(sourceFilter, sourceTabs.value.map(tab => tab.value)),
}, { onRestore: reload })

const selectStatus = async (val: typeof statusFilter.value) => {
  statusFilter.value = val
  await reload()
}

const selectSource = async (val: typeof sourceFilter.value) => {
  sourceFilter.value = val
  await reload()
}

const copyCouponCode = async (code: string) => {
  try {
    await copyText(code)
    copiedCode.value = code
    setTimeout(() => {
      if (copiedCode.value === code) copiedCode.value = ''
    }, 2000)
  } catch {
    // ignore clipboard fallback
  }
}

onMounted(async () => {
  await Promise.all([
    reload(),
    userProfileStore.loadAvailableCouponsCount(),
  ])
})
</script>
