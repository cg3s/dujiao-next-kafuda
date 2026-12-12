<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Copy, MessagesSquare, QrCode, X } from 'lucide-vue-next'
import {
  DialogClose, DialogContent, DialogDescription, DialogOverlay, DialogPortal,
  DialogRoot, DialogTitle, DialogTrigger,
} from 'reka-ui'
import { copyText } from '../utils/clipboard'
import { getImageUrl } from '../utils/image'
import { resolveWeChatContact, type SiteContact } from '../utils/siteContact'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ contact?: SiteContact | null }>()
const { t } = useI18n()
const wechat = computed(() => resolveWeChatContact(props.contact))
const label = computed(() => wechat.value?.id ? t('footer.wechat') : t('footer.wechatGroup'))
const copyStatus = ref<'idle' | 'copied' | 'failed'>('idle')
const qrFailed = ref(false)

function resetFeedback() {
  copyStatus.value = 'idle'
  qrFailed.value = false
}

async function copyId() {
  if (!wechat.value?.id) return
  try {
    await copyText(wechat.value.id)
    copyStatus.value = 'copied'
  } catch {
    copyStatus.value = 'failed'
  }
}
</script>

<template>
  <DialogRoot v-if="wechat" @update:open="resetFeedback">
    <DialogTrigger v-bind="$attrs" class="cursor-pointer">
      <MessagesSquare v-if="wechat.id" class="size-[1.2em] shrink-0" />
      <QrCode v-else class="size-[1.2em] shrink-0" />
      <span>{{ label }}</span>
    </DialogTrigger>
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-[10000] bg-black/50 backdrop-blur-sm" />
      <DialogContent
        class="fixed left-1/2 top-1/2 z-[10001] max-h-[90dvh] w-[calc(100%-2rem)] max-w-sm -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-3xl border bg-card p-6 text-card-foreground shadow-xl"
      >
        <DialogTitle class="pr-9 text-lg font-bold">{{ label }}</DialogTitle>
        <DialogClose
          class="absolute right-4 top-4 rounded-full p-2 text-muted-foreground hover:bg-secondary hover:text-foreground"
          :aria-label="t('common.close')"
        >
          <X class="size-5" />
        </DialogClose>
        <div v-if="wechat.id" class="mt-5">
          <p class="text-sm text-muted-foreground">{{ t('footer.wechatId') }}</p>
          <div class="mt-2 flex items-center justify-between gap-3 rounded-xl bg-secondary/60 py-2 pl-4 pr-2">
            <span class="select-all break-all font-mono text-sm font-semibold">{{ wechat.id }}</span>
            <button
              type="button"
              class="inline-flex shrink-0 items-center gap-1.5 rounded-lg border bg-card px-3 py-2 text-xs font-semibold hover:text-primary"
              aria-live="polite"
              @click="copyId"
            >
              <Check v-if="copyStatus === 'copied'" class="size-4 text-emerald-500" />
              <Copy v-else class="size-4" />
              {{ copyStatus === 'copied' ? t('common.copied') : t('common.copy') }}
            </button>
          </div>
          <p v-if="copyStatus === 'failed'" role="alert" class="mt-2 text-xs text-destructive">{{ t('footer.wechatCopyFailed') }}</p>
        </div>
        <div v-if="wechat.qr" class="mt-5">
          <p class="mb-2 text-sm text-muted-foreground">{{ t('footer.wechatGroupQr') }}</p>
          <p v-if="qrFailed" role="alert" class="text-sm text-destructive">{{ t('footer.wechatQrFailed') }}</p>
          <img
            v-else
            :src="getImageUrl(wechat.qr)"
            :alt="t('footer.wechatGroupQr')"
            class="mx-auto max-h-[48dvh] w-full max-w-72 rounded-xl bg-white p-3 object-contain"
            referrerpolicy="no-referrer"
            @error="qrFailed = true"
          />
        </div>
        <DialogDescription class="mt-3 text-sm leading-relaxed text-muted-foreground">
          {{ wechat.qr && !qrFailed ? t('footer.wechatGroupHint') : wechat.id ? t('footer.wechatIdHint') : '' }}
        </DialogDescription>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
