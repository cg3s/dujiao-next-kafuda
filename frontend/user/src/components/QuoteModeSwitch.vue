<script setup lang="ts">
import { Building2, UserRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'

const business = defineModel<boolean>({ required: true })
const { t } = useI18n()
const modes = [
  { value: false, label: 'quote.personal', icon: UserRound },
  { value: true, label: 'quote.business', icon: Building2 },
]
</script>

<template>
  <div role="group" :aria-label="t('quote.mode')" class="grid grid-cols-2 gap-1 rounded-xl bg-secondary p-1">
    <button
      v-for="mode in modes"
      :key="mode.label"
      type="button"
      :aria-pressed="business === mode.value"
      class="inline-flex min-h-10 items-center justify-center gap-1.5 rounded-lg border px-1.5 py-2 text-[13px] font-semibold leading-tight transition-colors focus-visible:ring-2 focus-visible:ring-ring"
      :class="business === mode.value
        ? 'border-border/70 bg-card text-[var(--ui-accent,var(--primary))] shadow-sm'
        : 'border-transparent text-muted-foreground hover:text-foreground'"
      @click="business = mode.value"
    >
      <component :is="mode.icon" class="size-4 shrink-0" aria-hidden="true" />
      {{ t(mode.label) }}
    </button>
  </div>
</template>
