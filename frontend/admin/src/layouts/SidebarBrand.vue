<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSiteBrandStore } from '@/stores/siteBrand'

defineProps<{ collapsed?: boolean }>()
const { t } = useI18n()
const site = useSiteBrandStore()
const title = computed(() => site.name || t('admin.brand'))
const subtitle = computed(() => site.description || t('admin.layout.controlRoom', { name: title.value }))
const initial = computed(() => Array.from(site.name)[0]?.toUpperCase() || t('admin.layout.collapsedBrand'))
const logoFailed = ref(false)
watch(() => site.logo, () => { logoFailed.value = false })
</script>

<template>
  <div class="min-w-0 py-6" :class="collapsed ? 'px-2' : 'px-6'">
    <div class="flex items-center gap-2.5 font-semibold tracking-tight" :class="collapsed ? 'justify-center text-lg' : 'text-xl'" :title="title">
      <img v-if="site.logo && !logoFailed" :key="site.logo" :src="site.logo" :alt="collapsed ? title : ''"
        class="size-8 shrink-0 object-contain" @error="logoFailed = true" />
      <span v-if="!collapsed" class="truncate">{{ title }}</span>
      <span v-else-if="!site.logo || logoFailed" :aria-label="title">{{ initial }}</span>
    </div>
    <div v-if="!collapsed" class="mt-1 line-clamp-3 break-words text-xs text-muted-foreground" :title="subtitle">{{ subtitle }}</div>
  </div>
</template>
