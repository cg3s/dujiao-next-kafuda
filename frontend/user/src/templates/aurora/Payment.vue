<script setup lang="ts">
import { ExternalLink } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import PaymentView from '@/views/Payment.vue'

const { t } = useI18n()
</script>

<template>
  <PaymentView class="au-container au-transaction au-payment">
    <template #open-payment="{ open }">
      <button type="button" class="au-btn-gradient inline-flex min-h-11 items-center justify-center gap-2 rounded-xl px-5 text-sm font-bold" @click="open">
        <ExternalLink class="size-4 shrink-0" aria-hidden="true" />
        {{ t('payment.openPayLink') }}
      </button>
    </template>
  </PaymentView>
</template>
