<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileImage, LoaderCircle } from 'lucide-vue-next'
import { ticketAPI, type TicketImage } from '@/api/tickets'
import { ticketImageTypes } from '@/utils/tickets'
import { useAdminAuthStore } from '@/stores/auth'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'

const props = defineProps<{ id: number; images: TicketImage[] }>()
const auth = useAdminAuthStore()
const { t } = useI18n()
const selected = ref<TicketImage>()
const source = ref('')
const failed = ref(false)
let revision = 0

function clear() {
  revision++
  if (source.value) URL.revokeObjectURL(source.value)
  source.value = ''
  failed.value = false
  selected.value = undefined
}

async function open(image: TicketImage) {
  clear()
  selected.value = image
  const request = revision
  try {
    const blob = await ticketAPI.image(props.id, image.id)
    if (revision !== request) return
    if (!ticketImageTypes.includes(blob.type) || !blob.size) throw new Error()
    source.value = URL.createObjectURL(blob)
  } catch {
    if (request === revision) failed.value = true
  }
}

onUnmounted(clear)
</script>

<template>
  <div v-if="auth.hasPermission('GET:/admin/tickets/:id/attachments/:attachment_id')" class="flex flex-wrap gap-1.5">
    <button v-for="(image, index) in images" :key="image.id" type="button"
      class="inline-flex items-center gap-1.5 rounded-lg border bg-card px-2.5 py-1.5 text-xs text-primary hover:bg-muted"
      @click="open(image)">
      <FileImage class="size-4" />{{ t('tickets.images.number', { n: index + 1 }) }}
      <span class="text-muted-foreground">{{ image.width }}×{{ image.height }}</span>
    </button>
  </div>
  <Dialog :open="!!selected" @update:open="value => { if (!value) clear() }">
    <DialogContent v-if="selected" class="max-h-[94dvh] max-w-[min(96vw,70rem)] gap-2 overflow-auto rounded-xl p-4">
      <DialogTitle class="text-sm">{{ t('tickets.images.preview') }}</DialogTitle>
      <DialogDescription class="text-xs">
        {{ selected.width }}×{{ selected.height }} · {{ t('tickets.images.privacy') }}
      </DialogDescription>
      <p v-if="failed" role="alert" class="py-8 text-center text-sm text-destructive">{{ t('tickets.images.missing') }}</p>
      <template v-else-if="source">
        <img :src="source" :alt="t('tickets.images.preview')" class="mx-auto max-h-[70dvh] rounded-lg object-contain" @error="failed = true" />
        <a class="justify-self-center text-sm text-primary hover:underline" :href="source"
          :download="'ticket-' + selected.id + (selected.mime === 'image/png' ? '.png' : '.jpg')">
          {{ t('tickets.images.download') }}
        </a>
      </template>
      <LoaderCircle v-else class="mx-auto my-8 size-5 animate-spin" />
    </DialogContent>
  </Dialog>
</template>
