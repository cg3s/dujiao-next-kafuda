<script setup lang="ts">
import { computed } from 'vue'
import { KeyRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import RechargeNoticeDialog from '@/components/RechargeNoticeDialog.vue'
import RefundGuidance from '@/components/RefundGuidance.vue'
import { isHostedRechargeType } from '@/utils/directPurchase'
import type { RefundPolicy, RefundProduct } from '@/utils/refundGuidance'

const props = defineProps<{ product?: RefundProduct; fulfillmentType?: string; policy?: RefundPolicy }>()
const { t } = useI18n()
const reminder = computed(() => t(isHostedRechargeType(props.product?.fulfillment_type ?? props.fulfillmentType)
  ? 'spotlight.card.sessionNotice' : 'spotlight.card.authorizationNotice'))
</script>

<template>
  <div class="min-w-0">
    <RechargeNoticeDialog :icon="KeyRound" :title="t('spotlight.card.rechargeReminder')" :summary="reminder">
      <p class="font-medium">{{ reminder }}</p>
      <p>{{ t('spotlight.card.authorizationPrivacy') }}</p>
    </RechargeNoticeDialog>
    <RefundGuidance v-if="product || policy" :product="product" :policy="policy" />
  </div>
</template>
