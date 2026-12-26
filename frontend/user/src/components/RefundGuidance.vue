<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { CircleDollarSign } from 'lucide-vue-next'
import RechargeNoticeDialog from './RechargeNoticeDialog.vue'
import { useAppStore } from '@/stores/app'
import { productRefundPolicy, type RefundPolicy, type RefundProduct } from '@/utils/refundGuidance'

const props = defineProps<{ product?: RefundProduct; policy?: RefundPolicy }>()
const { t } = useI18n()
const app = useAppStore()
const policy = computed(() => props.product
  ? productRefundPolicy(props.product, app.config?.payment_channels, app.config?.wallet_only_payment)
  : props.policy ?? 'unknown')
</script>

<template>
  <RechargeNoticeDialog
    :icon="CircleDollarSign"
    :title="t('refundGuidance.title')"
    :summary="t(`refundGuidance.${policy}.label`)"
  >
    <p>{{ t(`refundGuidance.${policy === 'split' ? 'online' : policy}.detail`) }}</p>
    <p v-if="policy === 'split'">{{ t('refundGuidance.balance.detail') }}</p>
  </RechargeNoticeDialog>
</template>
