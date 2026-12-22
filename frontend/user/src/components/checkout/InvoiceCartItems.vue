<template>
  <section v-for="item in cart.drafts" :key="item.orderNo" class="mb-5 flex flex-wrap items-center gap-4 rounded-2xl border bg-card p-5">
    <ReceiptText class="size-10 rounded-xl bg-primary/10 p-2 text-primary" />
    <div class="min-w-0 flex-1 basis-48">
      <h2 class="text-sm font-semibold">{{ t('invoice.reissue.label') }} · {{ item.product || item.orderNo }}</h2>
      <p class="mt-1 text-xs break-all text-muted-foreground">{{ item.orderNo }} · {{ t('invoice.reissue.separate') }}</p>
    </div>
    <strong class="tabular-nums">{{ formatPrice(item.fee, item.currency) }}</strong>
    <button class="text-sm text-muted-foreground hover:text-destructive" @click="cart.remove(item.orderNo)">{{ t('cart.remove') }}</button>
    <Button as-child>
      <RouterLink :to="invoiceCartRoute(item.orderNo, item.guest)">{{ t('invoice.reissue.checkout') }}</RouterLink>
    </Button>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ReceiptText } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { useLocalized } from '@/composables/useProduct'
import { useInvoiceCart } from '@/stores/invoiceCart'
import { invoiceCartRoute } from '@/utils/invoiceReissue'

const { t } = useI18n()
const { formatPrice } = useLocalized()
const cart = useInvoiceCart()
cart.checkGuest()
</script>
