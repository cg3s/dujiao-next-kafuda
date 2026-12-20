<template>
  <div class="min-w-0">
    <p class="text-[15px] font-semibold leading-snug">{{ t('groupBuy.rewardTitle', { count: tier.size }) }}</p>
    <div class="mt-1 flex flex-wrap items-baseline gap-x-4 gap-y-1 text-[13px] tabular-nums">
      <span>{{ t('groupBuy.leader') }} <strong class="text-base">¥{{ tier.leader_reward }}</strong></span>
      <span>{{ t('groupBuy.perMember') }} <strong class="text-base">¥{{ tier.member_reward }}</strong></span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Offer } from '@/utils/groupBuy'

const props = defineProps<{ offer: Offer }>()
const { t } = useI18n()
const tier = computed(() => props.offer.tiers?.[0] ?? { ...props.offer, size: 2 })
</script>
