<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Download, Link2, Share, X } from 'lucide-vue-next'
import {
  DialogClose, DialogContent, DialogDescription, DialogOverlay, DialogPortal,
  DialogRoot, DialogTitle, DialogTrigger,
} from 'reka-ui'
import { copyText } from '@/utils/clipboard'

defineOptions({ inheritAttrs: false })
const props = defineProps<{
  label: string
  url: string
  title: string
  filename: string
  hint: string
  largePreview?: boolean
  generate: () => Promise<string>
}>()
const { t } = useI18n()
const open = ref(false)
const copying = ref<'idle' | 'copied' | 'manual'>('idle')
const image = ref('')
const failed = ref(false)
const retry = ref(0)
let revision = 0

watch([open, () => props.url, () => props.generate, retry], async ([visible, url, generate], _, cleanup) => {
  image.value = ''
  failed.value = false
  copying.value = 'idle'
  if (!url) open.value = false
  if (!visible || !url) return

  // Ignore both image and clipboard completions from an earlier dialog or poster.
  const current = revision
  cleanup(() => { revision++ })
  try {
    const png = await generate()
    if (current === revision) image.value = png
  } catch {
    if (current === revision) failed.value = true
  }
})

async function copy() {
  const current = revision
  try {
    await copyText(props.url)
    if (current === revision) copying.value = 'copied'
  } catch {
    if (current === revision) copying.value = 'manual'
  }
}
</script>

<template>
  <DialogRoot v-if="url" v-model:open="open">
    <DialogTrigger v-bind="$attrs" type="button">
      <slot><Share aria-hidden="true" class="size-4" />{{ label }}</slot>
    </DialogTrigger>
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-[10000] bg-black/50 backdrop-blur-sm" />
      <DialogContent class="fixed left-1/2 top-1/2 z-[10001] max-h-[92dvh] w-[calc(100%-1.5rem)] max-w-[424px] -translate-x-1/2 -translate-y-1/2 overflow-y-auto overscroll-contain rounded-3xl bg-card px-4 pt-2 pb-5 text-card-foreground shadow-xl sm:px-6 sm:pt-3 sm:pb-6">
        <div class="mb-2 flex items-center justify-between gap-2">
          <DialogTitle class="text-lg font-bold">{{ label }}</DialogTitle>
          <DialogClose class="-mr-2 grid size-11 place-items-center rounded-full hover:bg-secondary" :aria-label="t('common.close')">
            <X class="size-5" aria-hidden="true" />
          </DialogClose>
        </div>
        <img v-if="image" :src="image" :alt="t('plazaShare.alt', { name: title })"
          class="mx-auto max-w-full rounded-2xl object-contain [-webkit-touch-callout:default]"
          :class="largePreview ? 'max-h-[clamp(280px,calc(92dvh-216px),60dvh)]' : 'max-h-[49dvh]'" />
        <div v-else-if="failed" role="alert" class="rounded-2xl bg-secondary p-4 text-center text-sm">
          <p>{{ t('plazaShare.failed') }}</p>
          <button type="button" class="min-h-11 font-medium underline" @click="retry++">{{ t('errorBoundary.retry') }}</button>
        </div>
        <div v-else role="status" class="grid h-48 place-items-center rounded-2xl bg-secondary text-sm motion-safe:animate-pulse">
          {{ t('common.loading') }}
        </div>
        <DialogDescription class="mt-3 text-[13px] leading-relaxed text-muted-foreground">
          {{ hint }}
        </DialogDescription>
        <div v-if="copying === 'manual'" class="mt-3">
          <p role="status" class="mb-1 text-xs">{{ t('plazaShare.manual') }}</p>
          <input readonly :value="url" :aria-label="t('plazaShare.copy')" class="min-h-11 w-full rounded-xl border bg-background p-2 text-sm"
            @focus="($event.target as HTMLInputElement).select()" @click="($event.target as HTMLInputElement).select()" />
        </div>
        <div class="mt-4 flex flex-wrap gap-2 text-sm font-semibold">
          <button type="button" class="inline-flex min-h-11 grow items-center justify-center gap-2 rounded-full bg-emerald-600 px-3 text-white hover:bg-emerald-700" aria-live="polite" @click="copy">
            <Check v-if="copying === 'copied'" class="size-4" aria-hidden="true" />
            <Link2 v-else class="size-4" aria-hidden="true" />
            {{ t(copying === 'copied' ? 'common.copied' : 'plazaShare.copy') }}
          </button>
          <a v-if="image" :href="image" :download="filename"
            class="inline-flex min-h-11 grow items-center justify-center gap-2 rounded-full border px-3 hover:bg-secondary">
            <Download class="size-4" aria-hidden="true" />{{ t('plazaShare.save') }}
          </a>
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
