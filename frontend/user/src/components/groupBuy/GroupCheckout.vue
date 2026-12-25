<template>
  <fieldset class="my-4 space-y-2 text-sm" :disabled="busy">
    <legend class="mb-2 font-semibold">{{ t('groupBuy.choose') }}</legend>
    <template v-if="quote && quoteValid(quote, now)">
      <label v-for="mode in modes" :key="mode" class="flex min-h-11 cursor-pointer items-start gap-2 rounded-2xl border p-3"
        :class="{ 'border-emerald-500 bg-emerald-500/5': confirmed && mode === 'team' }">
        <input type="radio" name="group-purchase" class="mt-0.5 size-4 shrink-0 accent-emerald-600"
          :checked="confirmed && mode === 'team'" @change="emit('choose', mode)" />
        <span class="min-w-0 flex-1">
          <span class="flex flex-wrap items-center justify-between gap-1 font-semibold">
            <span class="inline-flex flex-wrap items-center gap-1.5">
              <span>{{ t(mode === 'team' ? 'groupBuy.team' : 'groupBuy.ordinary') }}</span>
              <GroupOrderBadge v-if="mode === 'team'" role="member" />
            </span>
            <span class="tabular-nums">{{ quote[mode].online }} {{ quote.currency }}</span>
          </span>
          <span class="mt-1 block text-xs text-muted-foreground">{{ t('payment.walletDeductLabel') }} {{ quote[mode].wallet }} {{ quote.currency }}</span>
          <span v-if="mode === 'team'" class="mt-1 block text-xs font-semibold text-emerald-700 dark:text-emerald-300">
            {{ t('groupBuy.memberReward', { reward: quote.team.reward }) }}
          </span>
        </span>
      </label>
      <p class="text-xs leading-relaxed text-muted-foreground">{{ t('groupBuy.quoteHint', { left: countdown(quote.expires_at) }) }}</p>
    </template>
    <p v-else-if="loading" role="status">{{ t('checkout.previewLoading') }}</p>
    <div v-else class="space-y-1">
      <p class="text-xs leading-relaxed text-muted-foreground">{{ t(quote?.eligible ? 'groupBuy.requote' : 'groupBuy.quoteFailed') }}</p>
      <div class="flex flex-wrap gap-x-4 font-medium">
        <button type="button" class="min-h-11 hover:underline" @click="emit('choose', 'refresh')">{{ t('groupBuy.refresh') }}</button>
        <button type="button" class="min-h-11 hover:underline" @click="emit('choose', 'ordinary')">{{ t('groupBuy.ordinary') }}</button>
      </div>
    </div>
  </fieldset>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { type GroupQuote, quoteValid } from '@/utils/groupBuy'
import { useGroupTime } from '@/composables/useGroupTime'
import GroupOrderBadge from './GroupOrderBadge.vue'
defineProps<{ quote: GroupQuote | null; confirmed: boolean; busy: boolean; loading: boolean }>()
const emit = defineEmits<{ choose: [mode: 'team' | 'ordinary' | 'refresh'] }>()
const modes = ['ordinary', 'team'] as const
const { t } = useI18n()
const { countdown, now } = useGroupTime()
</script>
