<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useAppStore } from '../stores/app'
import { getImageUrl } from '../utils/image'

const props = defineProps<{
  name: string
  imageClass: string
  logoOnly?: boolean
}>()

const app = useAppStore()
const brand = computed(() => app.config?.brand)
const logo = computed(() => getImageUrl(String(brand.value?.site_logo || '').trim()))
const failed = ref(false)
watch(logo, () => { failed.value = false })
const hasLogo = computed(() => !!logo.value && !failed.value)
const showName = computed(() => !hasLogo.value || (!props.logoOnly && brand.value?.show_site_name !== false))
</script>

<template>
  <img
    v-if="hasLogo"
    :key="logo"
    :src="logo"
    :alt="showName ? '' : name"
    :class="[imageClass, { 'site-logo-adaptive': brand?.logo_adapt_dark === true }]"
    @error="failed = true"
  />
  <slot v-else name="fallback" />
  <slot v-if="showName" />
</template>
