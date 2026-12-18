<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, Check, CircleAlert, Clock3, Link2, RefreshCw, Send, Unlink } from 'lucide-vue-next'
import { staffAPI, staffEvents, type StaffLink, type StaffPreferences, type StaffStatus } from '@/api/telegramAssistant'
import { useAdminAuthStore } from '@/stores/auth'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { confirmAction } from '@/utils/confirm'
import { notifySuccess } from '@/utils/notify'
import { formatDate } from '@/utils/format'

const { t } = useI18n()
const auth = useAdminAuthStore()
const status = ref<StaffStatus>()
const link = ref<StaffLink>()
const events = ref<StaffPreferences>({ created: false, reply: false, overdue: false })
const busy = ref(false)
const failed = ref(false)
const now = ref(Date.now())
const binding = computed(() => status.value?.binding)
const pending = computed(() => status.value?.pending)
const canCancel = computed(() => auth.hasPermission('DELETE:/admin/telegram-staff'))
const dirty = computed(() => staffEvents.some(key => binding.value?.[key] !== events.value[key]))
const seconds = computed(() => {
  const deadline = Date.parse(pending.value?.expires_at ?? '')
  return Number.isFinite(deadline) ? Math.max(0, Math.ceil((deadline - now.value) / 1000)) : 0
})
const remaining = computed(() => Math.floor(seconds.value / 60) + ':' + String(seconds.value % 60).padStart(2, '0'))
const privateURL = computed(() => {
  const bot = status.value?.bot_username
  const current = link.value
  if (!current || !bot || !/^[a-zA-Z0-9_]{1,32}$/.test(bot) || current.id !== pending.value?.id ||
    pending.value.telegram_id || !seconds.value || !status.value?.enabled || !status.value.can_bind) return ''
  const prefix = 'https://t.me/' + bot + '?start=staff_'
  return current.url.startsWith(prefix) && /^[\w-]{32}$/.test(current.url.slice(prefix.length)) ? current.url : ''
})

// The one-time URL exists only on the page that requested it. The status
// endpoint never sends another browser the secret contained in that link.
async function refresh() {
  const next = await staffAPI.status()
  status.value = next
  now.value = Date.now()
  if (next.binding || next.pending?.id !== link.value?.id || next.pending?.telegram_id) link.value = undefined
  if (next.binding) {
    const { created, reply, overdue } = next.binding
    events.value = { created, reply, overdue }
  }
  failed.value = false
}

async function run(action?: () => Promise<unknown>, message = 'admin.common.operationSuccess') {
  if (busy.value) return
  busy.value = true
  try {
    if (action) {
      await action()
      link.value = undefined
      status.value = undefined
      notifySuccess(t(message))
    }
    await refresh()
  } catch {
    // API errors are already reported by the client. Stop polling until retry.
    failed.value = true
  } finally {
    busy.value = false
  }
}

async function begin() {
  if (busy.value || !status.value?.enabled || !status.value.can_bind) return
  busy.value = true
  try {
    const result = await staffAPI.link()
    link.value = result
    now.value = Date.now()
    status.value = {
      ...status.value,
      pending: { id: result.id, expires_at: result.expires_at, telegram_id: '', telegram_username: '' },
    }
    failed.value = false
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}

function confirm() {
  const request = pending.value
  if (!request?.telegram_id || !status.value?.can_bind || !status.value.enabled || Date.parse(request.expires_at) <= Date.now()) return
  void run(() => staffAPI.confirm(request.id, request.telegram_id), 'telegramStaff.linked')
}

async function unlink() {
  const bound = binding.value
  if (!bound || busy.value) return
  const ok = await confirmAction({
    title: t('telegramStaff.unlink'),
    description: t('telegramStaff.unlinkPrompt', { id: bound.telegram_id }),
    variant: 'destructive',
  })
  if (ok && bound.id === binding.value?.id) await run(staffAPI.unlink)
}

let timer: number
let lastPoll = 0
function checkPending() {
  if (!pending.value) return
  now.value = Date.now()
  if (!seconds.value) {
    link.value = undefined
    return
  }
  if (!pending.value.telegram_id && !busy.value && !failed.value && !document.hidden &&
    status.value?.enabled && status.value.can_bind && now.value - lastPoll >= 4000) {
    lastPoll = now.value
    void run()
  }
}
onMounted(() => {
  void run()
  timer = window.setInterval(checkPending, 1000)
  document.addEventListener('visibilitychange', checkPending)
})
onUnmounted(() => {
  clearInterval(timer)
  document.removeEventListener('visibilitychange', checkPending)
  link.value = undefined
})
</script>

<template>
  <section class="overflow-hidden rounded-xl border bg-card">
    <header class="flex flex-wrap items-center gap-3 bg-gradient-to-r from-sky-50 to-card p-4 dark:from-sky-950/40 sm:px-6">
      <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-sky-600 text-white"><Send class="size-5" /></span>
      <div class="min-w-0 flex-1 basis-48">
        <h2 class="font-semibold">{{ t('telegramStaff.title') }}</h2>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('telegramStaff.titleHint') }}</p>
      </div>
      <Button size="sm" variant="outline" :disabled="busy || (!!binding && dirty && !failed)" @click="run()">
        <RefreshCw :class="{ 'animate-spin': busy }" />{{ t('admin.common.refresh') }}
      </Button>
    </header>

    <div class="space-y-4 border-t p-4 text-sm sm:px-6">
      <p v-if="failed" role="alert" class="text-destructive">{{ t('telegramAssistant.loadFailed') }}</p>
      <p v-else-if="!status" role="status" class="text-muted-foreground">{{ t('admin.common.loading') }}</p>
      <template v-else>
        <p v-if="!status.enabled || !status.can_bind" class="flex gap-2 text-muted-foreground">
          <CircleAlert class="mt-0.5 size-4 shrink-0" />{{ t(status.enabled ? 'telegramStaff.noAccess' : 'telegramStaff.unavailable') }}
        </p>
        <template v-if="binding">
          <div class="flex flex-wrap items-center gap-3">
            <div class="min-w-0 flex-1 basis-52 space-y-1">
              <p class="flex flex-wrap items-center gap-2 font-medium">
                <span class="inline-flex items-center gap-1 text-emerald-700 dark:text-emerald-400">
                  <Check class="size-4" />{{ t('telegramStaff.bound') }}
                </span>
                <bdi v-if="binding.telegram_username" class="break-all">@{{ binding.telegram_username }}</bdi>
              </p>
              <p class="break-all font-mono text-xs">{{ t('telegramStaff.telegramID', { id: binding.telegram_id }) }}</p>
              <p class="text-xs text-muted-foreground">{{ t('telegramStaff.boundTime', { time: formatDate(binding.created_at) }) }}</p>
            </div>
            <Button v-if="canCancel" variant="outline" size="sm" class="text-destructive" :disabled="busy" @click="unlink">
              <Unlink />{{ t('telegramStaff.unlink') }}
            </Button>
          </div>
          <div v-if="status.enabled && status.can_bind" class="space-y-3 border-t pt-4">
            <div>
              <h3 class="font-medium">{{ t('telegramStaff.preferences') }}</h3>
              <p class="mt-1 text-xs text-muted-foreground">{{ t('telegramStaff.preferencesHint') }}</p>
            </div>
            <div class="grid gap-2 md:grid-cols-3">
              <label v-for="key in staffEvents" :key="key" class="flex items-center justify-between gap-3 rounded-lg border px-3 py-2.5">
                {{ t('tickets.service.events.' + key) }}
                <Switch v-model="events[key]" :aria-label="t('tickets.service.events.' + key)"
                  :disabled="busy || !auth.hasPermission('PUT:/admin/telegram-staff')" />
              </label>
            </div>
            <div v-if="dirty" class="flex justify-end">
              <Button size="sm" :disabled="busy" @click="run(() => staffAPI.preferences({ ...events }))">
                {{ t('telegramStaff.savePreferences') }}
              </Button>
            </div>
          </div>
        </template>
        <div v-else-if="pending" class="space-y-3">
          <div v-if="!seconds" role="status">{{ t('telegramStaff.expired') }}</div>
          <template v-else-if="status.enabled && status.can_bind">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <p class="font-semibold" role="status">{{ t(pending.telegram_id ? 'telegramStaff.verify' : 'telegramStaff.waiting') }}</p>
              <span class="inline-flex items-center gap-1.5 text-xs tabular-nums text-muted-foreground">
                <Clock3 class="size-3.5" />{{ t('telegramStaff.expires', { time: remaining }) }}
              </span>
            </div>
            <div v-if="pending.telegram_id" class="space-y-2 rounded-lg border border-amber-500/20 bg-amber-500/5 p-3">
              <p class="text-xs leading-5">{{ t('telegramStaff.verifyHint') }}</p>
              <p class="flex flex-wrap gap-2 break-all font-medium">
                <bdi v-if="pending.telegram_username">@{{ pending.telegram_username }}</bdi>
                <bdi class="font-mono">{{ t('telegramStaff.telegramID', { id: pending.telegram_id }) }}</bdi>
              </p>
            </div>
            <p v-else class="text-muted-foreground">
              <bdi v-if="privateURL" class="mr-2 break-all font-semibold text-foreground">@{{ status.bot_username }}</bdi>
              {{ t(privateURL ? 'telegramStaff.waitingHint' : 'telegramStaff.missingLink') }}
            </p>
          </template>
          <div class="flex flex-wrap gap-2">
            <Button v-if="privateURL" as-child>
              <a :href="privateURL" target="_blank" rel="noopener noreferrer"><ArrowUpRight />{{ t('telegramStaff.open') }}</a>
            </Button>
            <Button v-if="pending.telegram_id && seconds && status.enabled && status.can_bind && auth.hasPermission('POST:/admin/telegram-staff/confirm')"
              :disabled="busy" @click="confirm"><Check />{{ t('telegramStaff.confirm') }}</Button>
            <Button v-if="canCancel" variant="outline" :disabled="busy" @click="run(staffAPI.unlink)">
              {{ t('telegramStaff.cancelLink') }}
            </Button>
          </div>
        </div>
        <div v-else-if="status.enabled && status.can_bind && auth.hasPermission('POST:/admin/telegram-staff/link')" class="flex flex-wrap items-center gap-3">
          <Button :disabled="busy" @click="begin"><Link2 />{{ t('telegramStaff.link') }}</Button>
          <p class="text-xs text-muted-foreground">{{ t('telegramStaff.linkHint') }}</p>
        </div>
      </template>
    </div>
  </section>
</template>
