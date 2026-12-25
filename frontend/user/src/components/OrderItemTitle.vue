<template>
  <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
    <span class="min-w-0 wrap-anywhere">{{ title }}</span>
    <span v-if="region"
      class="inline-flex max-w-full flex-wrap items-center gap-x-1 rounded-lg bg-emerald-50 px-2 py-0.5 text-[11px] font-medium leading-4 tracking-normal text-emerald-700 dark:bg-emerald-400/15 dark:text-emerald-200 sm:gap-x-1.5 sm:px-2.5 sm:py-1 sm:text-xs">
      <span class="inline-flex items-center gap-1 sm:gap-1.5">
        <MapPin aria-hidden="true" class="size-3 shrink-0 sm:size-3.5" />
        {{ t('orderDetail.rechargeRegion') }}
      </span>
      <strong class="min-w-0 font-semibold wrap-anywhere">{{ region }}</strong>
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { MapPin } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { orderRechargeRegion, type OrderDisplayItem } from '../utils/orderPresentation'

const props = defineProps<{ item: OrderDisplayItem; title: string }>()
const { t, locale } = useI18n()
const region = computed(() => orderRechargeRegion(props.item, locale.value))
</script>
