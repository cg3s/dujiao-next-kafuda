<template>
  <span
    v-if="normalizedRole"
    :data-group-buy-role="normalizedRole"
    class="inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-xs font-semibold leading-5 whitespace-nowrap"
    :class="normalizedRole === 'leader'
      ? 'border-amber-300/80 bg-amber-50 text-amber-800 dark:border-amber-500/40 dark:bg-amber-500/15 dark:text-amber-200'
      : 'border-indigo-300/80 bg-indigo-50 text-indigo-700 dark:border-indigo-500/40 dark:bg-indigo-500/15 dark:text-indigo-200'"
  >
    <Crown v-if="normalizedRole === 'leader'" class="size-3.5 shrink-0" aria-hidden="true" />
    <UsersRound v-else class="size-3.5 shrink-0" aria-hidden="true" />
    <span>{{ t(`groupBuy.orderRole.${normalizedRole}`) }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Crown, UsersRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ role?: string | null }>()
const { t } = useI18n()
const normalizedRole = computed<'leader' | 'member' | ''>(() => (
  props.role === 'leader' || props.role === 'member' ? props.role : ''
))
</script>
