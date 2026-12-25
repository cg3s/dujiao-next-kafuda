<template>
  <div class="@container" :class="mode === 'order' ? 'border-t pt-4' : ''">
    <div
      class="grid grid-cols-[auto_1fr] items-start gap-3"
      :class="mode === 'order' ? '@lg:grid-cols-[auto_1fr_auto]' : ''"
    >
      <div class="rounded-xl bg-emerald-500/10 p-2.5 text-emerald-700 dark:text-emerald-400">
        <ReceiptText class="size-5" aria-hidden="true" />
      </div>
      <div>
        <h3 class="text-sm font-semibold">
          {{ t(mode === 'checkout' ? 'chatgptBilling.checkoutTitle' : 'chatgptBilling.title') }}
        </h3>
        <p class="mt-1 text-sm leading-relaxed text-muted-foreground">
          {{ t(mode === 'checkout' ? 'chatgptBilling.checkoutDescription' : 'chatgptBilling.description') }}
        </p>
        <details class="mt-1 text-sm">
          <summary class="w-fit cursor-pointer py-1 text-emerald-700 hover:underline dark:text-emerald-400">
            {{ t('chatgptBilling.help') }}
          </summary>
          <p class="leading-relaxed text-muted-foreground">
            {{ t(mode === 'checkout' ? 'chatgptBilling.checkoutHint' : 'chatgptBilling.hint') }}
          </p>
        </details>
      </div>
      <Button v-if="mode === 'order'" as-child variant="outline" class="col-span-2 h-11 rounded-full @lg:col-span-1">
        <a href="https://chatgpt.com/settings/billing" target="_blank" rel="noopener noreferrer">
          {{ t('chatgptBilling.open') }}
          <ArrowUpRight aria-hidden="true" />
        </a>
      </Button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ArrowUpRight, ReceiptText } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'

withDefaults(defineProps<{
  mode?: 'order' | 'checkout'
}>(), {
  mode: 'order',
})

const { t } = useI18n()
</script>
