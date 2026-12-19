<script setup lang="ts">
import { routerKey } from 'vue-router'
import { computed, inject, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowUpRight, Bell, Bot, CheckCircle2, CircleAlert, ExternalLink, Headset, KeyRound,
  Loader2, LockKeyhole, MessageCircle, Paperclip, RefreshCw, Save, Send,
} from 'lucide-vue-next'
import {
  assistantLocales, staffDefaults, staffEvents, telegramAssistantAPI, type AssistantCheck, type AssistantLocale, type AssistantSettings,
} from '@/api/telegramAssistant'
import { useAdminAuthStore } from '@/stores/auth'
import { useSiteBrandStore } from '@/stores/siteBrand'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { formatDate, toRFC3339 } from '@/utils/format'
import { notifySuccess } from '@/utils/notify'
import TelegramStaffDirectory from './components/TelegramStaffDirectory.vue'

const { t, locale } = useI18n()
const auth = useAdminAuthStore()
const site = useSiteBrandStore()
const canEdit = computed(() => auth.hasPermission('PUT:/admin/settings/telegram-assistant'))
const canTest = computed(() => auth.hasPermission('POST:/admin/settings/telegram-assistant/test'))
const saved = ref<AssistantSettings>()
const props = defineProps<{ staffPanel?: boolean }>()
const router = inject(routerKey, null)
const staffMode = ref(props.staffPanel)
watch(() => props.staffPanel, value => { staffMode.value = value })
function switchPanel(staff: boolean) {
  staffMode.value = staff
  void router?.push(staff ? '/telegram-bot/staff' : '/telegram-bot/assistant')
}
const staffKeys = Object.keys(staffDefaults) as (keyof typeof staffDefaults)[]
const staffCommands = ['admin', 'pending', 'mine', 'overdue', 'stats', 'quick']
const draft = ref({
  ...staffDefaults,
  enabled: false, site_url: '', notifications_enabled: false,
  welcome: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
})
// The token is write-only and is never copied into the saved form or preview.
const token = ref('')
const check = ref<AssistantCheck>()
const loading = ref(false)
const testing = ref(false)
const saving = ref(false)
const busy = computed(() => loading.value || testing.value || saving.value)
const locked = computed(() => busy.value || !canEdit.value)
const language = ref<AssistantLocale>(assistantLocales.find(key => key === locale.value) ?? 'zh-CN')
const languageLabels = { 'zh-CN': 'zhCN', 'zh-TW': 'zhTW', 'en-US': 'enUS' }
const commands = ['start', 'products', 'balance', 'orders', 'tickets', 'support', 'reply', 'affiliate', 'notify', 'stop', 'help']
const errors = ['token_invalid', 'webhook_active', 'conflict', 'network', 'storage']
const status = computed(() => {
  const value = saved.value?.status
  return value && ['disabled', 'starting', 'running', 'error'].includes(value) ? value : 'unknown'
})
const errorCode = computed(() => {
  const code = saved.value?.last_error
  return code && errors.includes(code) ? code : 'unknown'
})
const lastSeen = computed(() => formatDate(toRFC3339(saved.value?.last_seen_at)))
const handle = (name?: string) => name && /^[a-zA-Z0-9_]{1,32}$/.test(name) ? name : ''
const username = computed(() => handle(saved.value?.bot_username))
const hasToken = computed(() => !!token.value.trim() || saved.value?.bot_token_configured === true)
const dirty = computed(() => {
  const data = saved.value
  return !!data && (!!token.value.trim() || draft.value.enabled !== data.enabled ||
    draft.value.notifications_enabled !== data.notifications_enabled || draft.value.site_url.trim() !== data.site_url ||
    staffKeys.some(key => draft.value[key] !== (data[key] ?? staffDefaults[key])) ||
    assistantLocales.some(key => draft.value.welcome[key] !== (data.welcome?.[key] ?? '')))
})

function siteOrigin(raw: string) {
  if (!/^https:\/\/[^/?#\\@\s]+\/?$/i.test(raw)) return ''
  try {
    const origin = new URL(raw).origin
    return origin.length <= 512 ? origin : ''
  } catch {
    return ''
  }
}

const suggestedSite = computed(() => siteOrigin(site.brand?.site_url?.trim() ?? ''))
const welcomeLimit = 600
const tooLong = computed(() => assistantLocales.find(key => Array.from(draft.value.welcome[key]).length > welcomeLimit))
const unsafeWelcome = computed(() => assistantLocales.find(key => /[1-9]\d{0,18}:[a-zA-Z0-9_-]{20,}/.test(draft.value.welcome[key])))
const validation = computed(() => {
  if (unsafeWelcome.value) return t('telegramAssistant.unsafeWelcome', { language: t('admin.common.lang.' + languageLabels[unsafeWelcome.value]) })
  if (draft.value.enabled && !hasToken.value) return t('telegramAssistant.needToken')
  if (draft.value.enabled && check.value?.webhook_active) return t('telegramAssistant.changeBot')
  const url = draft.value.site_url.trim()
  if ((draft.value.enabled || url) && !siteOrigin(url)) return t('telegramAssistant.needSite')
  if (tooLong.value) return t('telegramAssistant.longWelcome', {
    language: t('admin.common.lang.' + languageLabels[tooLong.value]),
    limit: welcomeLimit,
  })
  return ''
})

function apply(data: AssistantSettings) {
  saved.value = data
  token.value = ''
  check.value = undefined
  draft.value = {
    ...staffDefaults,
    enabled: data.enabled,
    site_url: data.site_url,
    notifications_enabled: data.notifications_enabled,
    welcome: {
      'zh-CN': data.welcome?.['zh-CN'] ?? '',
      'zh-TW': data.welcome?.['zh-TW'] ?? '',
      'en-US': data.welcome?.['en-US'] ?? '',
    },
  }
  for (const key of staffKeys) draft.value[key] = data[key] ?? staffDefaults[key]
}

async function load() {
  if (busy.value) return
  loading.value = true
  try {
    const data = await telegramAssistantAPI.get()
    if (dirty.value) saved.value = data
    else apply(data)
  } catch {
    // The API client displays failures. Keep existing edits for retry.
  } finally {
    loading.value = false
  }
}

async function test() {
  if (!canTest.value || busy.value || !hasToken.value) return
  testing.value = true
  check.value = undefined
  try {
    check.value = await telegramAssistantAPI.test(token.value.trim())
  } catch {
    // Only a successful probe can display a verified identity.
  } finally {
    testing.value = false
  }
}

async function save() {
  if (locked.value || !dirty.value || validation.value) return
  saving.value = true
  try {
    apply(await telegramAssistantAPI.save({
      ...draft.value,
      site_url: siteOrigin(draft.value.site_url.trim()),
      bot_token: token.value.trim(),
    }))
    notifySuccess(t('telegramAssistant.saved'))
  } catch {
    // Preserve the draft on transport or validation errors.
  } finally {
    saving.value = false
  }
}

watch(token, () => { check.value = undefined })
onMounted(load)
</script>

<template>
  <div class="mx-auto max-w-6xl space-y-5">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold tracking-tight">{{ t(staffMode ? 'telegramAssistant.staffNav' : 'telegramAssistant.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t(staffMode ? 'telegramAssistant.staffIntro' : 'telegramAssistant.subtitle') }}</p>
      </div>
      <Button variant="outline" size="sm" :disabled="busy" @click="load">
        <RefreshCw :class="{ 'animate-spin': loading }" />{{ t('telegramAssistant.refresh') }}
      </Button>
    </header>

    <div v-if="!saved" role="status" class="rounded-xl border bg-card p-8 text-center text-sm text-muted-foreground">
      {{ loading ? t('admin.common.loading') : t('telegramAssistant.loadFailed') }}
    </div>
    <template v-else>
      <section class="flex flex-wrap items-center gap-4 rounded-xl border bg-gradient-to-r from-sky-50 to-card p-4 dark:from-sky-950/40">
        <span class="grid size-12 shrink-0 place-items-center rounded-2xl bg-sky-600 text-white shadow-sm">
          <Bot class="size-7" />
        </span>
        <div class="min-w-0 flex-1 basis-52">
          <div class="flex flex-wrap items-center gap-2">
            <span class="break-all font-semibold">{{ username ? '@' + username : t('telegramAssistant.identity') }}</span>
            <span class="inline-flex items-center gap-1.5 rounded-full bg-background/80 px-2 py-1 text-xs font-medium ring-1 ring-border">
              <span class="size-2 rounded-full"
                :class="{ running: 'bg-emerald-500', starting: 'bg-amber-500', disabled: 'bg-muted-foreground', error: 'bg-destructive', unknown: 'bg-muted-foreground' }[status]" />
              {{ t('telegramAssistant.status.' + status) }}
            </span>
          </div>
          <p class="mt-1 text-xs leading-5 text-muted-foreground">
            {{ lastSeen ? t('telegramAssistant.seen', { time: lastSeen }) : t('telegramAssistant.polling') }}
          </p>
          <p v-if="status === 'error'" role="alert" class="mt-2 text-sm text-destructive">{{ t('telegramAssistant.errors.' + errorCode) }}</p>
        </div>
        <Button v-if="username && status === 'running'" variant="outline" size="sm" as-child>
          <a :href="'https://t.me/' + username" target="_blank" rel="noopener noreferrer">
            {{ t('telegramAssistant.openBot') }}<ArrowUpRight />
          </a>
        </Button>
      </section>

      <div class="inline-flex max-w-full flex-wrap gap-1 rounded-lg bg-muted p-1">
        <Button v-for="isStaff in [false, true]" :key="String(isStaff)" size="sm"
          :variant="staffMode === isStaff ? 'outline' : 'ghost'" :aria-pressed="staffMode === isStaff" @click="switchPanel(isStaff)">
          <component :is="isStaff ? Headset : Bot" />{{ t(isStaff ? 'telegramAssistant.staffNav' : 'telegramAssistant.nav') }}
          <span v-if="isStaff && saved.staff_enabled" class="size-1.5 rounded-full bg-emerald-500" />
        </Button>
      </div>

      <div class="grid items-start gap-5 lg:grid-cols-[minmax(0,1.45fr)_minmax(0,1fr)]">
        <form class="min-w-0 space-y-4" autocomplete="off" @submit.prevent="save">
          <section v-if="staffMode" class="space-y-5 rounded-xl border bg-card p-4 shadow-sm sm:p-5">
            <div class="flex items-start justify-between gap-4">
              <div>
                <h2 class="flex items-center gap-2 font-semibold"><Headset class="size-4" />{{ t('telegramStaff.enable') }}</h2>
                <p class="mt-1.5 text-xs leading-5 text-muted-foreground">{{ t('telegramStaff.scope') }}</p>
                <p v-if="!draft.enabled" class="mt-1 text-xs text-amber-700 dark:text-amber-300">{{ t('telegramStaff.needBot') }}</p>
              </div>
              <Switch v-model="draft.staff_enabled" :aria-label="t('telegramStaff.enable')" :disabled="locked || (!draft.enabled && !draft.staff_enabled)" />
            </div>
            <div class="space-y-3 border-t pt-4">
              <div>
                <h3 class="flex items-center gap-2 text-sm font-semibold"><Bell class="size-4" />{{ t('telegramStaff.alerts') }}</h3>
                <p class="mt-1 text-xs leading-5 text-muted-foreground">{{ t('telegramStaff.alertsHint') }}</p>
              </div>
              <label v-for="key in staffEvents" :key="key" class="flex items-center justify-between gap-2 text-sm">
                {{ t('tickets.service.events.' + key) }}
                <Switch v-model="draft[`staff_${key}`]" :aria-label="t('tickets.service.events.' + key)" :disabled="locked || !draft.staff_enabled" />
              </label>
            </div>
            <div class="flex items-start justify-between gap-4 border-t pt-4">
              <div>
                <h3 class="flex items-center gap-2 text-sm font-semibold"><Paperclip class="size-4" />{{ t('telegramStaff.attachments') }}</h3>
                <p class="mt-1 text-xs leading-5 text-muted-foreground">{{ t('telegramStaff.attachmentsHint') }}</p>
              </div>
              <Switch v-model="draft.staff_attachments" :aria-label="t('telegramStaff.attachments')" :disabled="locked || !draft.staff_enabled" />
            </div>
          </section>
          <section v-else class="space-y-4 rounded-xl border bg-card p-4 shadow-sm sm:p-5">
            <div class="flex items-start justify-between gap-4">
              <div>
                <h2 class="flex items-center gap-2 font-semibold"><KeyRound class="size-4" />{{ t('telegramAssistant.enable') }}</h2>
                <p class="mt-1.5 text-xs leading-5 text-muted-foreground">{{ t('telegramAssistant.setup') }}</p>
              </div>
              <Switch v-model="draft.enabled" :aria-label="t('telegramAssistant.enable')" :disabled="locked" />
            </div>
            <div class="space-y-2 border-t pt-4">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <label class="text-sm font-medium" for="assistant-token">{{ t('telegramAssistant.token') }}</label>
                <a class="inline-flex items-center gap-1 text-xs font-medium text-sky-700 hover:underline dark:text-sky-300"
                  href="https://t.me/BotFather" target="_blank" rel="noopener noreferrer">
                  {{ t('telegramAssistant.botFather') }}<ExternalLink class="size-3.5" />
                </a>
              </div>
              <div class="flex flex-col gap-2 sm:flex-row">
                <Input id="assistant-token" v-model="token" type="password" class="min-w-0 sm:flex-1"
                  autocomplete="new-password" autocapitalize="off" spellcheck="false" :disabled="locked"
                  :placeholder="t(saved.bot_token_configured ? 'telegramAssistant.keep' : 'telegramAssistant.paste')" />
                <Button v-if="canTest" type="button" variant="outline" :disabled="busy || !hasToken" @click="test">
                  <Loader2 v-if="testing" class="animate-spin" /><Send v-else />{{ t('telegramAssistant.test') }}
                </Button>
              </div>
              <p class="text-xs leading-5 text-muted-foreground">{{ t('telegramAssistant.tokenHint') }}</p>
              <p v-if="check" role="status" class="flex items-start gap-2 rounded-lg px-3 py-2 text-sm"
                :class="check.webhook_active ? 'bg-amber-500/10 text-amber-800 dark:text-amber-300' : 'bg-emerald-500/10 text-emerald-800 dark:text-emerald-300'">
                <component :is="check.webhook_active ? CircleAlert : CheckCircle2" class="mt-0.5 size-4 shrink-0" />
                <span class="break-all">{{ handle(check.bot_username) ? '@' + handle(check.bot_username) : '' }}
                  {{ t(check.webhook_active ? 'telegramAssistant.errors.webhook_active' : 'telegramAssistant.tested') }}</span>
              </p>
            </div>
            <div class="space-y-2">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <label class="text-sm font-medium" for="assistant-site">{{ t('telegramAssistant.site') }}</label>
                <button v-if="canEdit && suggestedSite && suggestedSite !== draft.site_url" type="button"
                  class="text-xs font-medium text-sky-700 hover:underline dark:text-sky-300" :disabled="busy" @click="draft.site_url = suggestedSite">
                  {{ t('telegramAssistant.useSite') }}
                </button>
              </div>
              <Input id="assistant-site" v-model="draft.site_url" type="url" inputmode="url" autocapitalize="off"
                :placeholder="t('telegramAssistant.sitePlaceholder')" :disabled="locked" />
              <p class="text-xs leading-5 text-muted-foreground">{{ t('telegramAssistant.siteHint') }}</p>
            </div>
          </section>

          <section v-if="!staffMode" class="space-y-4 rounded-xl border bg-card p-4 shadow-sm sm:p-5">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <label class="flex items-center gap-2 font-semibold" for="assistant-welcome">
                <MessageCircle class="size-4" />{{ t('telegramAssistant.welcome') }}
              </label>
              <div class="inline-flex flex-wrap gap-1 rounded-lg bg-muted p-1">
                <button v-for="key in assistantLocales" :key="key" type="button"
                  :aria-pressed="key === language" class="rounded-md px-2 py-1 text-xs font-medium"
                  :class="key === language ? 'bg-background shadow-xs' : 'text-muted-foreground hover:text-foreground'" @click="language = key">
                  {{ t('admin.common.lang.' + languageLabels[key]) }}
                </button>
              </div>
            </div>
            <div>
              <Textarea id="assistant-welcome" v-model="draft.welcome[language]" rows="3" :disabled="locked"
                :placeholder="t('telegramAssistant.welcomeHint')" />
              <div class="mt-1 text-right text-xs tabular-nums" :class="tooLong === language ? 'text-destructive' : 'text-muted-foreground'">
                {{ Array.from(draft.welcome[language]).length }} / {{ welcomeLimit }}
              </div>
            </div>
            <div class="flex items-start justify-between gap-4 border-t pt-4">
              <div>
                <h3 class="flex items-center gap-2 text-sm font-semibold"><Bell class="size-4" />{{ t('telegramAssistant.notifications') }}</h3>
                <p class="mt-1.5 text-xs leading-5 text-muted-foreground">{{ t('telegramAssistant.notificationHint') }}</p>
              </div>
              <Switch v-model="draft.notifications_enabled" :aria-label="t('telegramAssistant.notifications')" :disabled="locked" />
            </div>
          </section>

          <div v-if="canEdit" class="flex flex-wrap items-center justify-end gap-3">
            <span v-if="validation" role="alert" class="mr-auto text-sm text-destructive">{{ validation }}</span>
            <Button v-if="dirty" type="button" variant="outline" :disabled="busy" @click="apply(saved)">{{ t('admin.common.reset') }}</Button>
            <Button type="submit" :disabled="busy || !!validation || !dirty">
              <Loader2 v-if="saving" class="animate-spin" /><Save v-else />{{ t('telegramAssistant.save') }}
            </Button>
          </div>
          <p v-else class="text-sm text-muted-foreground">{{ t('telegramAssistant.readOnly') }}</p>
        </form>

        <aside v-if="staffMode" class="min-w-0 overflow-hidden rounded-xl border bg-card shadow-sm">
          <div class="space-y-2 bg-sky-50 p-4 dark:bg-sky-950/40 sm:p-5">
            <p class="text-sm leading-6 text-sky-900 dark:text-sky-200">{{ t('telegramStaff.tip') }}</p>
            <Button v-if="auth.hasPermission('GET:/admin/telegram-staff')" as-child size="sm" variant="outline">
              <router-link to="/security"><Send />{{ t('telegramStaff.personal') }}</router-link>
            </Button>
          </div>
          <div class="p-4 sm:p-5">
            <h3 class="mb-2 font-semibold">{{ t('telegramStaff.commandTitle') }}</h3>
            <dl class="divide-y text-sm">
              <div v-for="command in staffCommands" :key="command" class="flex items-baseline gap-3 py-2">
                <dt class="w-24 shrink-0 font-mono text-sky-700 dark:text-sky-300">/{{ command }}</dt>
                <dd>{{ t('telegramStaff.command.' + command) }}</dd>
              </div>
            </dl>
          </div>
        </aside>
        <aside v-else class="min-w-0 overflow-hidden rounded-xl border bg-card shadow-sm">
          <div class="bg-sky-50 p-4 dark:bg-sky-950/40 sm:p-5">
            <h2 class="mb-3 flex items-center gap-2 text-sm font-medium text-sky-900 dark:text-sky-200">
              <Send class="size-4" />{{ t('telegramAssistant.preview') }}
            </h2>
            <div class="ml-auto w-fit rounded-xl rounded-br-sm bg-sky-600 px-3 py-1.5 font-mono text-sm text-white">/start</div>
            <p class="mt-2 w-fit max-w-full whitespace-pre-wrap rounded-xl rounded-bl-sm bg-card px-3 py-2 text-sm leading-6 shadow-xs [overflow-wrap:anywhere]">
              {{ unsafeWelcome ? validation : draft.welcome[language].trim() || t('telegramAssistant.defaultWelcome') }}
            </p>
          </div>
          <div class="p-4 sm:p-5">
            <h3 class="mb-2 font-semibold">{{ t('telegramAssistant.commands') }}</h3>
            <dl class="divide-y text-sm">
              <div v-for="command in commands" :key="command" class="flex items-baseline gap-3 py-2">
                <dt class="w-24 shrink-0 font-mono text-sky-700 dark:text-sky-300">/{{ command }}</dt>
                <dd>{{ t('telegramAssistant.command.' + command) }}</dd>
              </div>
            </dl>
            <p class="mt-3 flex items-start gap-2 rounded-lg bg-muted p-3 text-xs leading-5 text-muted-foreground">
              <LockKeyhole class="mt-0.5 size-4 shrink-0" />{{ t('telegramAssistant.bind') }}
            </p>
          </div>
        </aside>
      </div>
      <TelegramStaffDirectory v-if="staffMode && auth.hasPermission('GET:/admin/settings/telegram-assistant/staff')" />
    </template>
  </div>
</template>
