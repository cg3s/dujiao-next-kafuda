<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSiteBrandStore } from '@/stores/siteBrand'

const props = defineProps<{ collapsed?: boolean }>()
const { t } = useI18n()
const site = useSiteBrandStore()
const title = computed(() => site.name || t('admin.brand'))
const subtitle = computed(() => site.description || t('admin.layout.controlRoom', { name: title.value }))
const initial = computed(() => Array.from(site.name)[0]?.toUpperCase() || t('admin.layout.collapsedBrand'))
const logoFailed = ref(false)
watch(() => site.logo, () => { logoFailed.value = false })
const hasLogo = computed(() => !!site.logo && !logoFailed.value)
const showName = computed(() => !props.collapsed && (!hasLogo.value || site.showSiteName))
</script>

<template>
  <div class="min-w-0 py-6" :class="collapsed ? 'px-2' : 'px-6'">
    <div class="flex items-center gap-2.5 font-semibold tracking-tight" :class="collapsed ? 'justify-center text-lg' : 'text-xl'" :title="title">
      <img v-if="hasLogo" :key="site.logo" :src="site.logo" :alt="showName ? '' : title"
        class="h-8 shrink-0 object-contain"
        :class="[collapsed || showName ? 'w-8' : 'max-w-full object-left', { 'site-logo-adaptive': site.adaptLogoDark }]"
        @error="logoFailed = true" />
      <span v-if="showName" class="truncate">{{ title }}</span>
      <span v-else-if="!hasLogo" :aria-label="title">{{ initial }}</span>
    </div>
    <div v-if="!collapsed" class="mt-1 line-clamp-3 break-words text-xs text-muted-foreground" :title="subtitle">{{ subtitle }}</div>
  </div>
</template>
