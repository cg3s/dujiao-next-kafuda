<template>
  <component
    :is="isInternal ? 'RouterLink' : 'a'"
    v-if="visible"
    :to="isInternal ? href : undefined"
    :href="!isInternal ? href : undefined"
    :target="!isInternal ? '_blank' : undefined"
    :rel="!isInternal ? 'noopener noreferrer' : undefined"
    class="fixed right-0 top-1/2 z-30 hidden -translate-y-1/2 items-center gap-2 rounded-l-xl border border-r-0 border-amber-400/30 bg-[#111827] px-2.5 py-3.5 text-xs font-semibold text-amber-200 shadow-lg transition-transform hover:-translate-x-0.5 lg:flex"
    style="writing-mode: vertical-rl;"
  >
    <span class="h-2 w-2 rounded-full bg-amber-400 animate-pulse" />
    <span>{{ label }}</span>
  </component>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useAppStore } from '../../../stores/app'
import { isSafeAuroraHref, readAuroraConfig, resolveAuroraLocalized } from '../utils/auroraConfig'

const appStore = useAppStore()
const cfg = computed(() => readAuroraConfig(appStore.config).edge_promo_tab)
const label = computed(() => resolveAuroraLocalized(cfg.value?.label, appStore.locale, ''))
const href = computed(() => {
  const raw = String(cfg.value?.href || '').trim()
  return isSafeAuroraHref(raw) ? raw : ''
})
const isInternal = computed(() => href.value.startsWith('/'))
const visible = computed(() => Boolean(cfg.value?.enabled && label.value && href.value))
</script>
