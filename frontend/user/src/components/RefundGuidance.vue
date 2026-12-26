<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, CircleDollarSign, X } from 'lucide-vue-next'
import {
  DialogClose, DialogContent, DialogDescription, DialogOverlay, DialogPortal,
  DialogRoot, DialogTitle, DialogTrigger,
} from 'reka-ui'
import { useAppStore } from '@/stores/app'
import { productRefundPolicy, type RefundPolicy, type RefundProduct } from '@/utils/refundGuidance'

const props = defineProps<{ product?: RefundProduct; policy?: RefundPolicy }>()
const { t } = useI18n()
const app = useAppStore()
const policy = computed(() => props.product
  ? productRefundPolicy(props.product, app.config?.payment_channels, app.config?.wallet_only_payment)
  : props.policy ?? 'unknown')
</script>

<template>
  <div>
    <DialogRoot>
      <DialogTrigger type="button" class="flex min-h-10 w-full items-center gap-2 rounded-lg text-left text-xs leading-relaxed hover:text-emerald-700 sm:text-[13px] dark:hover:text-emerald-300">
        <CircleDollarSign class="size-4 shrink-0 text-emerald-700 dark:text-emerald-400" aria-hidden="true" />
        <span class="sr-only">{{ t('refundGuidance.title') }}</span>
        <span aria-live="polite" aria-atomic="true">{{ t(`refundGuidance.${policy}.label`) }}</span>
        <ChevronRight class="ml-auto size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
      </DialogTrigger>
      <DialogPortal>
        <DialogOverlay class="fixed inset-0 z-[10002] bg-black/40 backdrop-blur-sm" />
        <DialogContent class="fixed inset-x-0 bottom-0 z-[10003] mx-auto max-h-[90dvh] max-w-md overflow-y-auto rounded-t-3xl bg-card px-5 pt-4 pb-[max(1.25rem,env(safe-area-inset-bottom))] text-card-foreground shadow-xl sm:top-1/2 sm:bottom-auto sm:-translate-y-1/2 sm:rounded-3xl">
          <div class="flex items-center justify-between gap-2">
            <DialogTitle class="text-lg font-semibold">{{ t('refundGuidance.title') }}</DialogTitle>
            <DialogClose type="button" class="grid size-10 place-items-center rounded-full hover:bg-secondary" :aria-label="t('common.close')">
              <X class="size-4" aria-hidden="true" />
            </DialogClose>
          </div>
          <DialogDescription class="mt-3 text-sm leading-relaxed">{{ t(`refundGuidance.${policy === 'split' ? 'online' : policy}.detail`) }}</DialogDescription>
          <p v-if="policy === 'split'" class="mt-3 text-sm leading-relaxed">{{ t('refundGuidance.balance.detail') }}</p>
          <DialogClose type="button" class="mt-5 min-h-11 w-full rounded-xl bg-foreground px-4 text-sm font-semibold text-background">
            {{ t('common.close') }}
          </DialogClose>
        </DialogContent>
      </DialogPortal>
    </DialogRoot>
  </div>
</template>
