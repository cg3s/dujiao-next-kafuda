<script setup lang="ts">
import { onMounted, onScopeDispose, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Copy, Eye, EyeOff, ShieldCheck } from 'lucide-vue-next'
import { pointsAPI } from '@/api/points'
import { useUserAuthStore } from '@/stores/userAuth'
import { currentUserToken, isMemberView } from '@/utils/memberView'
import { copyText } from '@/utils/clipboard'
import { toast } from '@/composables/useToast'

const props = defineProps<{ id: number }>()
const { t } = useI18n()
const auth = useUserAuthStore()
const busy = ref(false)
const code = ref('')
const failed = ref(false)
let revision = 0
let timer: ReturnType<typeof setTimeout> | undefined

function conceal() {
  revision++
  clearTimeout(timer)
  code.value = ''
  busy.value = false
  failed.value = false
}

async function reveal() {
  if (busy.value) return
  if (code.value) return conceal()
  const token = auth.token
  const request = ++revision
  failed.value = false
  busy.value = true
  try {
    const result = await pointsAPI.reveal(token, props.id)
    if (request !== revision || token !== currentUserToken() || document.hidden || isMemberView()) return
    if (!result?.code) throw new Error()
    code.value = result.code
    timer = setTimeout(conceal, 60000)
  } catch {
    if (request === revision) failed.value = true
  } finally {
    if (request === revision) busy.value = false
  }
}

async function copy() {
  if (!code.value || !auth.token || auth.token !== currentUserToken() || isMemberView()) return conceal()
  try {
    await copyText(code.value)
    toast.success(t('points.copied'))
  } catch {
    toast.error(t('points.copyFailed'))
  }
}

watch([() => props.id, () => auth.token], conceal, { flush: 'sync' })
onMounted(() => {
  document.addEventListener('visibilitychange', conceal)
  window.addEventListener('pagehide', conceal)
  window.addEventListener('storage', conceal)
})
onScopeDispose(() => {
  conceal()
  document.removeEventListener('visibilitychange', conceal)
  window.removeEventListener('pagehide', conceal)
  window.removeEventListener('storage', conceal)
})
</script>

<template>
  <div class="space-y-3">
    <p class="text-center text-xs text-ink-secondary">{{ t('points.cardNumber', { id }) }}</p>
    <code class="block select-all rounded-xl bg-secondary p-4 text-center whitespace-pre-wrap [overflow-wrap:anywhere]">{{ code || '•••• •••• ••••' }}</code>
    <p v-if="failed" role="alert" class="text-sm text-destructive">{{ t('points.revealFailed') }}</p>
    <div class="flex flex-wrap justify-between gap-2">
      <button type="button" class="inline-flex min-h-11 items-center gap-2 text-sm" :disabled="busy" @click="reveal">
        <component :is="code ? EyeOff : Eye" class="size-4" aria-hidden="true" />
        {{ t(busy ? 'common.loading' : code ? 'points.hide' : 'points.show') }}
      </button>
      <button v-if="code" type="button" class="inline-flex min-h-11 items-center gap-2 text-sm" @click="copy">
        <Copy class="size-4" aria-hidden="true" />{{ t('points.copy') }}
      </button>
    </div>
    <p class="flex items-start gap-2 text-xs leading-relaxed text-ink-secondary">
      <ShieldCheck class="mt-0.5 size-4 shrink-0" aria-hidden="true" />{{ t('points.privacy') }}
    </p>
  </div>
</template>
