<template>
  <div class="space-y-2 text-[13px] leading-relaxed text-foreground">
    <div v-for="tier in tiers" :key="tier.size"
      class="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-xl px-3 py-2"
      :class="isTopTier(tier.size) ? 'border border-emerald-500/30 bg-emerald-500/10' : 'bg-background/75'">
      <span class="mr-auto flex items-center gap-2 font-semibold">
        {{ t('groupBuy.size', { count: tier.size }) }}
        <span v-if="isTopTier(tier.size)" class="rounded-full bg-emerald-600 px-2 py-0.5 text-[11px] font-semibold text-white">
          {{ t('groupBuy.topTierBadge') }}
        </span>
      </span>
      <span>{{ t('groupBuy.leader') }} <b class="tabular-nums">¥{{ tier.leader_reward }}</b></span>
      <span>{{ t('groupBuy.member') }} <b class="tabular-nums">¥{{ tier.member_reward }}</b></span>
    </div>
    <p class="font-medium text-emerald-700 dark:text-emerald-300">{{ t(joinRuleKey(offer)) }}</p>
    <p>{{ t('groupBuy.terms', { hours: offer.confirm_hours }) }}</p>
    <p v-if="tiers.length > 1">{{ t('groupBuy.tierNote') }}</p>
    <p v-if="getLocalizedText(offer.terms)" class="whitespace-pre-line break-words text-muted-foreground">{{ getLocalizedText(offer.terms) }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useLocalized } from '@/composables/useProduct'
import { joinRuleKey, rewardTiers, teamSize, type Offer } from '@/utils/groupBuy'
const props = defineProps<{ offer: Offer }>()
const { getLocalizedText } = useLocalized()
const { t } = useI18n()
const tiers = computed(() => rewardTiers(props.offer))
const maxSize = computed(() => teamSize(props.offer))
const isTopTier = (size: number) => tiers.value.length > 1 && size === maxSize.value
</script>
