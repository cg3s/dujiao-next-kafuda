<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Clock3 } from 'lucide-vue-next'
import { ticketSchedule, type TicketHours } from '../../utils/ticket'

const props = defineProps<{ hours?: TicketHours }>()
const { t, locale } = useI18n()
const schedule = computed(() => props.hours?.enabled ? ticketSchedule(props.hours, locale.value) : null)
</script>

<template>
  <div v-if="hours && schedule" class="flex gap-2.5 rounded-xl px-3 py-2.5 text-xs leading-relaxed"
    :class="hours.open ? 'bg-emerald-500/10' : 'bg-muted/70'">
    <Clock3 class="mt-0.5 size-4 shrink-0" :class="hours.open ? 'text-emerald-600 dark:text-emerald-400' : 'text-muted-foreground'" />
    <div class="min-w-0">
      <p class="font-medium">{{ t(hours.open ? 'tickets.hours.open' : 'tickets.hours.away') }}</p>
      <p v-if="schedule.nextOpen" class="mt-0.5">{{ t('tickets.hours.next', { date: schedule.nextOpen }) }}</p>
      <p class="mt-0.5 text-muted-foreground wrap-anywhere">{{ schedule.weekdays }} · {{ hours.start }}–{{ hours.end }} · {{ hours.timezone }}</p>
    </div>
  </div>
</template>
