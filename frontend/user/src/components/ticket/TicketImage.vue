<script setup lang="ts">
import { ref, shallowRef, onScopeDispose } from 'vue'
import { useObjectUrl } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { Download, ImageIcon, LoaderCircle, Maximize2, Minimize2, X } from 'lucide-vue-next'
import { DialogClose, DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle, DialogTrigger } from 'reka-ui'
import { ticketImageError } from '../../utils/ticket'

const props = defineProps<{ index: number; file?: File; fetchImage?: () => Promise<Blob> }>()
const { t } = useI18n()
const remote = shallowRef<Blob>()
const url = useObjectUrl(() => props.file ?? remote.value)
const failed = ref(false)
const zoom = ref(false)
let request = 0
onScopeDispose(() => { request++ })

// Fetch only after the buyer opens a sent image. Each subsequent opening
// must pass order authentication again, including in a closed ticket.
async function open(show: boolean) {
  const id = ++request
  remote.value = undefined
  failed.value = zoom.value = false
  if (!show || !props.fetchImage) return
  try {
    const file = await props.fetchImage()
    if (id !== request) return
    // The API may return a JSON business error with HTTP status 200.
    if (ticketImageError(file)) failed.value = true
    else remote.value = file
  } catch {
    if (id === request) failed.value = true
  }
}
</script>

<template>
  <DialogRoot @update:open="open">
    <DialogTrigger type="button" :aria-label="t('tickets.images.view', { n: index + 1 })"
      class="flex cursor-pointer items-center gap-1.5 overflow-hidden rounded-xl border bg-card text-xs font-medium hover:border-primary focus-visible:ring-2 focus-visible:ring-primary"
      :class="file ? 'size-16' : 'px-3 py-2 text-primary'">
      <img v-if="file" :src="url" alt="" class="size-full object-cover" />
      <template v-else><ImageIcon class="size-4" />{{ t('tickets.images.label', { n: index + 1 }) }}</template>
    </DialogTrigger>
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-[10004] bg-black/85 backdrop-blur-sm" />
      <DialogContent class="fixed inset-x-2 top-[2dvh] z-[10005] flex h-[96dvh] flex-col overflow-hidden rounded-2xl bg-black/80 text-white sm:inset-x-8">
        <div class="flex shrink-0 items-center gap-3 p-3">
          <DialogTitle class="ml-2 mr-auto font-medium">{{ t('tickets.images.label', { n: index + 1 }) }}</DialogTitle>
          <DialogDescription class="sr-only">{{ t('tickets.images.view', { n: index + 1 }) }}</DialogDescription>
          <template v-if="url && !failed">
            <a v-if="remote" :href="url" :download="'ticket-' + (index + 1) + (remote.type === 'image/png' ? '.png' : '.jpg')"
              class="rounded-full p-2 hover:bg-white/20" :aria-label="t('tickets.images.download')"><Download class="size-5" /></a>
            <button type="button" class="rounded-full p-2 hover:bg-white/20" :aria-label="t(zoom ? 'tickets.images.fit' : 'tickets.images.zoom')"
              @click="zoom = !zoom"><Minimize2 v-if="zoom" class="size-5" /><Maximize2 v-else class="size-5" /></button>
          </template>
          <DialogClose type="button" class="rounded-full bg-white/15 p-2.5" :aria-label="t('common.close')"><X class="size-5" /></DialogClose>
        </div>
        <div class="flex min-h-0 flex-1 overflow-auto overscroll-contain">
          <p v-if="failed" role="alert" class="m-auto p-5 text-sm">{{ t('tickets.images.unavailable') }}</p>
          <img v-else-if="url" :src="url" :alt="t('tickets.images.label', { n: index + 1 })"
            class="m-auto shrink-0" :class="zoom ? 'max-w-none' : 'max-h-full max-w-full object-contain'" @error="failed = true" />
          <span v-else role="status" class="m-auto flex items-center gap-2 text-sm"><LoaderCircle class="size-5 animate-spin" />{{ t('common.loading') }}</span>
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
