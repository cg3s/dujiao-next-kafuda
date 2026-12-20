<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Zap } from 'lucide-vue-next'
import { usePointsSummary } from '@/composables/usePointsSummary'

const { t } = useI18n()
const { bonus, methods } = usePointsSummary(() => true)
</script>

<template>
  <p v-if="bonus && methods.includes('email')" class="mt-3 flex items-center gap-2 rounded-xl bg-[#edf1ff] px-3 py-2.5 text-sm leading-relaxed text-[#3954cc] dark:bg-[#263451] dark:text-[#c5d1ff]">
    <Zap class="size-4 shrink-0" aria-hidden="true" />
    {{ t('points.signup', { n: bonus, methods: t('points.methods.email') }) }}
  </p>
</template>
