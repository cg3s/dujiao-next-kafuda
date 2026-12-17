<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, MessagesSquare, X } from 'lucide-vue-next'
import { DialogRoot, DialogPortal, DialogOverlay, DialogContent, DialogTitle, DialogDescription, DialogClose } from 'reka-ui'
import { useEventListener } from '@vueuse/core'

defineProps<{ title: string; description: string; back?: boolean }>()
const emit = defineEmits<{ back: []; dismiss: [] }>()
const { t } = useI18n()
const viewport = window.visualViewport
const height = ref(viewport?.height)
const top = ref(viewport?.offsetTop)
if (viewport) useEventListener(viewport, ['resize', 'scroll'], () => {
  height.value = viewport.height
  top.value = viewport.offsetTop
})
const dimensions = computed(() => ({
  height: height.value ? height.value + 'px' : '100dvh',
  top: (top.value ?? 0) + 'px',
}))
</script>

<template>
  <DialogRoot :open="true" @update:open="!$event && emit('dismiss')">
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-[10002] bg-black/35 backdrop-blur-sm" />
      <DialogContent
        :style="dimensions"
        class="ticket-drawer fixed right-0 z-[10003] flex w-full max-w-xl flex-col overflow-hidden bg-card text-card-foreground shadow-2xl sm:rounded-l-3xl"
      >
        <header class="flex shrink-0 items-center gap-3 border-b px-4 py-4 sm:px-6">
          <button v-if="back" type="button" class="rounded-full bg-muted p-2" :aria-label="t('tickets.back')" @click="emit('back')">
            <ArrowLeft class="size-4" />
          </button>
          <span v-else class="rounded-2xl bg-primary/10 p-2.5 text-primary"><MessagesSquare class="size-5" /></span>
          <div class="min-w-0 flex-1">
            <DialogTitle class="text-lg font-bold">{{ title }}</DialogTitle>
            <DialogDescription class="break-all text-xs text-muted-foreground">{{ description }}</DialogDescription>
          </div>
          <DialogClose class="rounded-full bg-muted p-2" :aria-label="t('common.close')"><X class="size-4" /></DialogClose>
        </header>
        <slot />
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style>
body:has(.ticket-drawer) :is(#tidio-chat, #tidio-chat-iframe, #tidio) { display: none !important; }
.ticket-drawer { padding-bottom: env(safe-area-inset-bottom); }
@media (prefers-reduced-motion: no-preference) {
  .ticket-drawer { animation: ticket-slide .2s ease-out; }
  @keyframes ticket-slide { from { transform: translateX(12%); opacity: .3; } }
}
</style>
