<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Clock3 } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'

defineEmits<{ refresh: [] }>()
const { t } = useI18n()
</script>

<template>
  <section class="rounded-2xl border border-border bg-card px-5 py-8 text-center text-foreground" role="status">
    <Clock3 class="mx-auto mb-3 size-8 text-muted-foreground" aria-hidden="true" />
    <h2 class="text-lg font-bold">{{ t('payment.reviewPending') }}</h2>
    <p class="mt-2 text-sm text-muted-foreground">{{ t('payment.reviewHint') }}</p>
    <Button variant="secondary" class="mt-5 rounded-full" @click="$emit('refresh')">
      {{ t('payment.refreshStatus') }}
    </Button>
  </section>
</template>
