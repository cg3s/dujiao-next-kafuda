<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
const app = useAppStore()
</script>

<template>
  <p v-if="app.autoClaimGuestOrdersEnabled" class="mt-2 text-xs leading-relaxed text-muted-foreground">
    {{ t('guestClaim.autoLinkNotice') }}
  </p>
</template>
