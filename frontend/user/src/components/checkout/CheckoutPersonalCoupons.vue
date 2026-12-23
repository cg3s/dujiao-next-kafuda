<template>
  <div v-if="coupons.length > 0" class="mt-3 space-y-2">
    <div class="text-xs font-medium text-muted-foreground">
      {{ t('checkout.personalCouponsTitle') }}
    </div>
    <div class="flex flex-wrap gap-2">
      <button
        v-for="coupon in coupons"
        :key="coupon.id"
        type="button"
        class="inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-left text-xs transition-colors"
        :class="
          isSelected(coupon.code)
            ? 'border-primary bg-primary/10 text-primary font-semibold'
            : 'border-border bg-background/70 text-foreground hover:border-primary/50 hover:bg-primary/5'
        "
        @click="$emit('select', coupon.code)"
      >
        <Ticket class="h-3.5 w-3.5 shrink-0" />
        <span class="font-bold tabular-nums">
          {{ coupon.type === 'percent' ? `-${coupon.value}%` : `-${formatPrice(coupon.value, currency)}` }}
        </span>
        <span class="rounded bg-secondary px-1.5 py-0.5 text-[10px] font-semibold text-muted-foreground">
          {{ t(couponSourceShortKey(coupon.source_type)) }}
        </span>
        <span class="max-w-[140px] truncate text-muted-foreground">
          {{ resolveCouponTitle(coupon, String(locale), t) }}
        </span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Ticket } from 'lucide-vue-next'
import type { UserPersonalCouponData } from '../../api'
import { useLocalized } from '../../composables/useProduct'
import { couponSourceShortKey, resolveCouponTitle } from '../../utils/personalCoupon'

const props = defineProps<{
  coupons: UserPersonalCouponData[]
  selectedCode: string
  currency?: string
}>()

defineEmits<{
  (e: 'select', code: string): void
}>()

const { t, locale } = useI18n()
const { formatPrice } = useLocalized()

const isSelected = (code: string) =>
  props.selectedCode.trim().toUpperCase() === code.trim().toUpperCase()
</script>
