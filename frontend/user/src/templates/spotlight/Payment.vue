<template>
  <PaymentView class="sp-container sp-transaction sp-payment">
    <template #open-payment="{ open }">
      <button
        type="button"
        class="sp-btn-primary inline-flex min-h-11 items-center justify-center gap-2 px-6 text-sm font-semibold"
        @click="open"
      >
        <ExternalLink class="h-4 w-4" aria-hidden="true" />
        {{ t('payment.openPayLink') }}
      </button>
    </template>
  </PaymentView>
</template>

<script setup lang="ts">
import { ExternalLink } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import PaymentView from '../../views/Payment.vue'

const { t } = useI18n()
</script>
