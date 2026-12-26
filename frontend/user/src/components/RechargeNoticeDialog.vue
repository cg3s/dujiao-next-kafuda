<script setup lang="ts">
import type { Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, X } from 'lucide-vue-next'
import {
  DialogClose, DialogContent, DialogDescription, DialogOverlay, DialogPortal,
  DialogRoot, DialogTitle, DialogTrigger,
} from 'reka-ui'

defineProps<{ icon: Component; title: string; summary: string }>()
const { t } = useI18n()
</script>

<template>
  <div class="min-w-0 @container">
    <DialogRoot>
      <DialogTrigger
        type="button"
        class="flex min-h-11 w-full items-center gap-2 rounded-lg py-1.5 text-left text-xs leading-relaxed text-foreground hover:text-emerald-700 sm:text-[13px] dark:hover:text-emerald-300"
      >
        <component :is="icon" class="size-4 shrink-0 text-emerald-700 dark:text-emerald-400" aria-hidden="true" />
        <span class="flex min-w-0 flex-1 flex-col gap-x-2 gap-y-0.5 [overflow-wrap:anywhere] @[22rem]:flex-row @[22rem]:flex-wrap @[22rem]:items-baseline">
          <strong class="font-semibold">{{ title }}</strong>
          <span class="min-w-0 text-foreground/75" aria-live="polite" aria-atomic="true">{{ summary }}</span>
        </span>
        <ChevronRight class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
      </DialogTrigger>
      <DialogPortal>
        <DialogOverlay class="fixed inset-0 z-[10003] bg-black/40 backdrop-blur-sm" />
        <DialogContent class="fixed inset-x-0 bottom-0 z-[10004] mx-auto max-h-[90dvh] max-w-md overflow-y-auto overscroll-contain rounded-t-3xl bg-card px-5 pt-4 pb-[max(1.25rem,env(safe-area-inset-bottom))] text-card-foreground shadow-xl sm:top-1/2 sm:bottom-auto sm:-translate-y-1/2 sm:rounded-3xl">
          <div class="flex items-center justify-between gap-2">
            <DialogTitle class="text-lg font-semibold">{{ title }}</DialogTitle>
            <DialogClose type="button" class="grid size-11 shrink-0 place-items-center rounded-full hover:bg-secondary" :aria-label="t('common.close')">
              <X class="size-4" aria-hidden="true" />
            </DialogClose>
          </div>
          <DialogDescription as="div" class="mt-3 space-y-3 text-sm leading-relaxed [overflow-wrap:anywhere]">
            <slot />
          </DialogDescription>
          <DialogClose type="button" class="mt-5 min-h-11 w-full rounded-xl bg-foreground px-4 text-sm font-semibold text-background">
            {{ t('common.close') }}
          </DialogClose>
        </DialogContent>
      </DialogPortal>
    </DialogRoot>
  </div>
</template>
