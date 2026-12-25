<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Zap } from 'lucide-vue-next'
import { usePointsSummary } from '@/composables/usePointsSummary'

const { t } = useI18n()
const { bonus, methods } = usePointsSummary(() => true)
</script>

<template>
  <p v-if="bonus && methods.includes('email')" class="mt-3 flex items-center gap-2 rounded-xl bg-emerald-500/10 px-3 py-2.5 text-sm leading-relaxed text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">
    <Zap class="size-4 shrink-0" aria-hidden="true" />
    {{ t('points.signup', { n: bonus, methods: t('points.methods.email') }) }}
  </p>
</template>
