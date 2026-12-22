<script setup lang="ts">
import { computed, watch } from 'vue'
import { ArrowRight, Gift } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useLotteryEntry } from '../../../composables/useLotteryEntry'
import { toast } from '../../../composables/useToast'

const props = defineProps<{ orderNo: string; adminAssist?: boolean; assistChances?: number }>()
const { t } = useI18n()
const lottery = useLotteryEntry()
const chances = computed(() => props.adminAssist ? (props.assistChances ?? 0) : (lottery?.orderChances.value ?? 0))

watch([() => props.orderNo, () => props.adminAssist], ([number, assist], _, onCleanup) => {
  if (!lottery || assist) return
  lottery.orderNo.value = number
  onCleanup(() => {
    if (lottery.orderNo.value === number) lottery.orderNo.value = ''
  })
}, { immediate: true })

function notifyReadOnly() {
  toast.info(t('orderDetail.adminAssistReadOnly'))
}
</script>

<template>
  <button
    v-if="chances > 0 && adminAssist" type="button"
    class="group flex w-full flex-wrap items-center gap-3 rounded-[22px] border border-[var(--sp-line)] bg-[var(--sp-accent-soft)] p-4 text-left transition-colors hover:border-[var(--sp-accent)] sm:gap-4 sm:px-6 sm:py-5"
    @click="notifyReadOnly"
  >
    <span class="grid size-10 shrink-0 place-items-center rounded-2xl bg-card text-[var(--sp-accent)] shadow-sm">
      <Gift aria-hidden="true" class="size-5" />
    </span>
    <span class="min-w-0 flex-1 basis-40 text-sm font-semibold sm:text-base">
      {{ t('lottery.orderReward', { count: chances }, chances) }}
    </span>
    <span class="ml-auto inline-flex items-center gap-1.5 rounded-full bg-foreground px-4 py-2 text-sm font-semibold text-background">
      {{ t('lottery.drawButton') }}
      <ArrowRight aria-hidden="true" class="size-4 motion-safe:transition-transform motion-safe:group-hover:translate-x-0.5" />
    </span>
  </button>
  <RouterLink
    v-else-if="chances > 0" to="/lottery"
    class="group flex flex-wrap items-center gap-3 rounded-[22px] border border-[var(--sp-line)] bg-[var(--sp-accent-soft)] p-4 transition-colors hover:border-[var(--sp-accent)] sm:gap-4 sm:px-6 sm:py-5"
  >
    <span class="grid size-10 shrink-0 place-items-center rounded-2xl bg-card text-[var(--sp-accent)] shadow-sm">
      <Gift aria-hidden="true" class="size-5" />
    </span>
    <span class="min-w-0 flex-1 basis-40 text-sm font-semibold sm:text-base">
      {{ t('lottery.orderReward', { count: chances }, chances) }}
    </span>
    <span class="ml-auto inline-flex items-center gap-1.5 rounded-full bg-foreground px-4 py-2 text-sm font-semibold text-background">
      {{ t('lottery.drawButton') }}
      <ArrowRight aria-hidden="true" class="size-4 motion-safe:transition-transform motion-safe:group-hover:translate-x-0.5" />
    </span>
  </RouterLink>
</template>
