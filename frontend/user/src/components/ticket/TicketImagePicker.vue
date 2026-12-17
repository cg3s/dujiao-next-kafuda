<script setup lang="ts">
import { onScopeDispose, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ImagePlus, LoaderCircle, X } from 'lucide-vue-next'
import TicketImage from './TicketImage.vue'
import { ticketImageLimit, ticketImageError, ticketImageDimensionsValid } from '../../utils/ticket'

defineProps<{ disabled: boolean }>()
const files = defineModel<File[]>({ required: true })
const checking = defineModel<boolean>('checking', { required: true })
const { t } = useI18n()
const input = ref<HTMLInputElement>()
const error = ref('')
let disposed = false
onScopeDispose(() => {
  disposed = true
  checking.value = false
})

async function check(file: File) {
  const issue = ticketImageError(file)
  if (issue) return issue
  const image = new Image()
  const url = URL.createObjectURL(file)
  try {
    image.src = url
    await image.decode()
    return ticketImageDimensionsValid(image.naturalWidth, image.naturalHeight) ? '' : 'dimensions'
  } catch {
    return 'format'
  } finally {
    URL.revokeObjectURL(url)
  }
}

async function select(e: Event) {
  const el = e.target as HTMLInputElement
  const picked = Array.from(el.files || [])
  el.value = ''
  if (!picked.length || checking.value) return
  if (files.value.length + picked.length > ticketImageLimit) {
    error.value = 'limit'
    return
  }
  error.value = ''
  checking.value = true
  try {
    for (const file of picked) {
      const issue = await check(file)
      if (disposed) return
      if (issue) {
        error.value = issue
        return
      }
    }
    files.value = [...files.value, ...picked]
  } finally {
    if (!disposed) checking.value = false
  }
}

function remove(index: number) {
  files.value = files.value.filter((_, i) => i !== index)
  error.value = ''
}
</script>

<template>
  <div class="space-y-2">
    <input ref="input" class="hidden" type="file" accept="image/png,image/jpeg" multiple :disabled="disabled || checking" @change="select" />
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1.5">
      <button type="button" :disabled="disabled || checking || files.length >= ticketImageLimit"
        class="inline-flex min-h-9 items-center gap-1.5 rounded-full border border-dashed bg-muted/30 px-3 text-xs font-medium hover:border-primary hover:text-primary disabled:opacity-60"
        @click="input?.click()">
        <LoaderCircle v-if="checking" class="size-4 animate-spin" /><ImagePlus v-else class="size-4" />
        {{ t('tickets.images.add') }} <span class="tabular-nums text-muted-foreground">{{ files.length }}/{{ ticketImageLimit }}</span>
      </button>
      <span class="text-xs text-muted-foreground">{{ t('tickets.images.hint') }}</span>
    </div>
    <ul v-if="files.length" class="flex gap-4 pt-1">
      <li v-for="(file, index) in files" :key="index" class="relative">
        <TicketImage :file="file" :index="index" />
        <button type="button" :disabled="disabled || checking" :aria-label="t('tickets.images.remove', { n: index + 1 })"
          class="absolute -right-2 -top-2 rounded-full border-2 border-card bg-foreground p-1.5 text-background shadow-sm"
          @click="remove(index)"><X class="size-3.5" /></button>
      </li>
    </ul>
    <p v-if="error" role="alert" class="text-xs text-destructive">{{ t('tickets.images.' + error) }}</p>
  </div>
</template>
