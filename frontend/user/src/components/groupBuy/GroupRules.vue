<template>
  <div class="space-y-2 text-[13px] leading-relaxed text-foreground">
    <div v-for="tier in tiers" :key="tier.size" class="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-xl bg-background/75 px-3 py-2">
      <span class="mr-auto font-semibold">{{ t('groupBuy.size', { count: tier.size }) }}</span>
      <span>{{ t('groupBuy.leader') }} <b class="tabular-nums">¥{{ tier.leader_reward }}</b></span>
      <span>{{ t('groupBuy.member') }} <b class="tabular-nums">¥{{ tier.member_reward }}</b></span>
    </div>
    <p>{{ t('groupBuy.terms', { hours: offer.confirm_hours }) }}</p>
    <p v-if="tiers.length > 1">{{ t('groupBuy.tierNote') }}</p>
    <p v-if="getLocalizedText(offer.terms)" class="whitespace-pre-line break-words text-muted-foreground">{{ getLocalizedText(offer.terms) }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useLocalized } from '@/composables/useProduct'
import type { Offer } from '@/utils/groupBuy'
const props = defineProps<{ offer: Offer }>()
const { getLocalizedText } = useLocalized()
const { t } = useI18n()
const tiers = computed(() => props.offer.tiers?.length ? props.offer.tiers : [{ ...props.offer, size: 2 }])
</script>
