<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSiteBrandStore } from '@/stores/siteBrand'

defineProps<{ collapsed?: boolean }>()
const { t } = useI18n()
const site = useSiteBrandStore()
const title = computed(() => site.name || t('admin.brand'))
const subtitle = computed(() => site.description || t('admin.layout.controlRoom', { name: title.value }))
const initial = computed(() => Array.from(site.name)[0]?.toUpperCase() || t('admin.layout.collapsedBrand'))
</script>

<template>
  <div v-if="collapsed" class="py-6 px-2 text-center text-lg font-semibold tracking-tight" :title="title" :aria-label="title">
    {{ initial }}
  </div>
  <div v-else class="min-w-0 px-6 py-6">
    <div class="truncate text-xl font-semibold tracking-tight" :title="title">{{ title }}</div>
    <div class="mt-1 line-clamp-3 break-words text-xs text-muted-foreground" :title="subtitle">{{ subtitle }}</div>
  </div>
</template>
