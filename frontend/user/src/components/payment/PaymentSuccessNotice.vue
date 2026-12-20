<template>
  <div role="status" class="flex items-center gap-3 rounded-2xl border bg-card p-5 text-sm font-medium text-foreground">
    <CircleCheck class="size-6 shrink-0 text-emerald-600 dark:text-emerald-400" aria-hidden="true" />
    {{ t(team ? 'payment.teamRedirect' : 'payment.redirecting') }}
  </div>
</template>

<script setup lang="ts">
import { CircleCheck } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'

defineProps<{ team: boolean }>()
const { t } = useI18n()
</script>
