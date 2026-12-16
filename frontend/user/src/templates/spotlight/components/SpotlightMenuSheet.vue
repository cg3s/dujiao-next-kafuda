<script setup lang="ts">
import { X } from 'lucide-vue-next'
import { DialogClose, DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle, DialogTrigger } from 'reka-ui'
import { useI18n } from 'vue-i18n'

defineProps<{ title: string }>()
const { t } = useI18n()
</script>

<template>
  <DialogRoot>
    <DialogTrigger as-child>
      <slot name="trigger" />
    </DialogTrigger>
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-[10002] bg-black/30" />
      <DialogContent
        class="sp-menu-sheet fixed right-0 bottom-0 z-[10003] max-h-[90dvh] overflow-y-auto overscroll-contain bg-card shadow-2xl"
        aria-modal="true" :aria-describedby="undefined"
      >
        <div class="mb-2 flex items-center justify-between">
          <DialogTitle class="truncate text-base font-semibold">{{ title }}</DialogTitle>
          <DialogClose class="grid size-11 shrink-0 place-items-center" :aria-label="t('common.close')">
            <X class="size-5" />
          </DialogClose>
        </div>
        <slot />
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
.sp-menu-sheet {
  width: min(350px, 92vw);
  border-radius: 22px 0 0 0 !important;
  padding: 10px 20px max(18px, env(safe-area-inset-bottom));
  color: var(--sp-ink);
  font-family: var(--sp-font-sans);
}
</style>
