<template>
  <div class="min-w-0">
    <p class="text-[15px] font-bold leading-snug">
      {{ multi ? t('groupBuy.rewardTitleRange', { min: minSize, max: maxSize }) : t('groupBuy.rewardTitle', { count: minTier.size }) }}
    </p>
    <div class="mt-1 flex flex-wrap items-baseline gap-x-4 gap-y-1 text-[13px] tabular-nums">
      <span v-if="multi">
        {{ t('groupBuy.leaderUpTo') }} <strong class="text-lg font-extrabold">¥{{ bestLeader }}</strong>
        <span class="ml-1 text-xs font-normal opacity-80">({{ t('groupBuy.leaderFrom', { count: minTier.size, amount: minTier.leader_reward }) }})</span>
      </span>
      <span v-else>{{ t('groupBuy.leader') }} <strong class="text-lg font-extrabold">¥{{ minTier.leader_reward }}</strong></span>
      <span v-if="multi">{{ t('groupBuy.memberUpTo') }} <strong class="text-base font-bold">¥{{ bestMember }}</strong></span>
      <span v-else>{{ t('groupBuy.perMember') }} <strong class="text-base font-bold">¥{{ minTier.member_reward }}</strong></span>
    </div>
    <p class="mt-1 text-xs leading-5 text-emerald-700/90 dark:text-emerald-200/90">
      {{ t('groupBuy.walletUsageHint') }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { maxReward, rewardTiers, teamSize, type Offer } from '@/utils/groupBuy'

const props = defineProps<{ offer: Offer }>()
const { t } = useI18n()
const tiers = computed(() => rewardTiers(props.offer))
const minTier = computed(() => tiers.value[0] ?? { size: 2, leader_reward: props.offer.leader_reward, member_reward: props.offer.member_reward })
const multi = computed(() => tiers.value.length > 1)
const minSize = computed(() => Math.min(...tiers.value.map(tier => tier.size)))
const maxSize = computed(() => teamSize(props.offer))
const bestLeader = computed(() => maxReward(props.offer, 'leader'))
const bestMember = computed(() => maxReward(props.offer, 'member'))
</script>
