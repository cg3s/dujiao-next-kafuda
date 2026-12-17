<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ImagePlus, MessageSquareText, X } from 'lucide-vue-next'
import type { QuickReply } from '@/api/tickets'
import { ticketImageTypes, ticketImageLimit, validateImages } from '@/utils/tickets'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

const props = defineProps<{
  upload: boolean
  disabled: boolean
  replies?: QuickReply[]
  draft: string
}>()
const images = defineModel<File[]>('images', { required: true })
const emit = defineEmits<{ insert: [body: string] }>()
const { t } = useI18n()
const picker = ref<HTMLInputElement>()
const error = ref('')
const thumbnails = ref<string[]>([])
const menu = ref(false)
const query = ref('')
const available = computed(() => (props.replies ?? []).filter(item =>
  (item.title + ' ' + item.body).toLowerCase().includes(query.value.trim().toLowerCase())))
const full = (reply: QuickReply) => props.draft.length + reply.body.length + (props.draft ? 1 : 0) > 2000

watch(images, (files, _, onCleanup) => {
  const next = files.map(file => URL.createObjectURL(file))
  thumbnails.value = next
  onCleanup(() => next.forEach(url => URL.revokeObjectURL(url)))
}, { immediate: true })

function select() {
  if (!picker.value || !props.upload || props.disabled) return
  const added = Array.from(picker.value.files ?? [])
  picker.value.value = ''
  error.value = validateImages(added, images.value.length)
  if (!error.value && added.length) images.value = [...images.value, ...added]
}

function remove(index: number) {
  images.value = images.value.filter((_, i) => index !== i)
  error.value = ''
}
</script>

<template>
  <div v-if="upload || images.length || replies?.length" class="space-y-1.5">
    <div class="flex flex-wrap items-center gap-1.5">
      <Popover v-if="replies?.length" v-model:open="menu" @update:open="query = ''">
        <PopoverTrigger as-child>
          <Button type="button" size="sm" variant="outline" :disabled="disabled">
            <MessageSquareText />{{ t('tickets.quick.title') }}
          </Button>
        </PopoverTrigger>
        <PopoverContent align="start" side="top" class="w-[min(23rem,90vw)] p-2">
          <input v-model="query" type="search" :placeholder="t('tickets.quick.search')" :aria-label="t('tickets.quick.search')"
            class="mb-1 h-9 w-full rounded-md border bg-background px-3 text-sm" />
          <div class="max-h-[min(17rem,44dvh)] overflow-y-auto">
            <button v-for="(item, i) in available" :key="i" type="button"
              :disabled="disabled || full(item)" class="block w-full rounded-md p-2 text-left text-sm hover:bg-muted disabled:opacity-60"
              @click="emit('insert', item.body); menu = false">
              <span class="block truncate font-medium">{{ item.title }}</span>
              <span class="line-clamp-2 text-xs text-muted-foreground [overflow-wrap:anywhere]">{{ item.body }}</span>
              <span v-if="full(item)" class="text-xs text-destructive">{{ t('tickets.quick.full') }}</span>
            </button>
            <p v-if="!available.length" class="p-3 text-xs text-muted-foreground">{{ t('tickets.quick.noMatch') }}</p>
          </div>
        </PopoverContent>
      </Popover>
      <template v-if="upload">
        <input ref="picker" type="file" hidden :accept="ticketImageTypes.join(',')" multiple @change="select" />
        <Button type="button" size="sm" variant="ghost" :disabled="disabled || images.length >= ticketImageLimit" @click="picker?.click()">
          <ImagePlus />{{ t('tickets.images.add') }}
        </Button>
        <span class="text-xs text-muted-foreground">{{ t('tickets.images.limit') }}</span>
      </template>
    </div>
    <div v-if="images.length" class="flex flex-wrap items-center gap-2">
      <div v-for="(url, i) in thumbnails" :key="url" class="relative">
        <img :src="url" class="size-14 rounded-lg border object-contain" :alt="t('tickets.images.number', { n: i + 1 })" />
        <button type="button" class="absolute -right-1 -top-1 rounded-full border bg-background p-1 shadow-sm"
          :disabled="disabled" :aria-label="t('tickets.images.remove', { n: i + 1 })" @click="remove(i)">
          <X class="size-3" />
        </button>
      </div>
      <p class="min-w-32 flex-1 text-xs" :class="upload ? 'text-muted-foreground' : 'text-destructive'">
        {{ t(upload ? 'tickets.images.privacy' : 'tickets.images.off') }}
      </p>
    </div>
    <p v-if="error" role="alert" class="text-xs text-destructive">{{ t('tickets.images.' + error) }}</p>
  </div>
</template>
