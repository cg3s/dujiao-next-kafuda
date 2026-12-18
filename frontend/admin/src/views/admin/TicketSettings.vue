<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, CirclePause, Gift, Headset, LockKeyhole, MessagesSquare, MessageSquareText, Package, Save, Share2, Wallet } from 'lucide-vue-next'
import { ticketAPI, ticketBusinesses, ticketCategories, type TicketSettings } from '@/api/tickets'
import { useAdminAuthStore } from '@/stores/auth'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { notifySuccess } from '@/utils/notify'
import { serviceSettingsError } from '@/utils/tickets'
import TicketServiceSettings from './components/TicketServiceSettings.vue'

const { t } = useI18n()
const auth = useAdminAuthStore()
const canEdit = computed(() => auth.hasPermission('PUT:/admin/settings/tickets'))
const businessIcons = { order: Package, consult: Headset, wallet: Wallet, sms: MessageSquareText, lottery: Gift, affiliate: Share2 }
const modes = [
  { id: 'off', icon: LockKeyhole },
  { id: 'paused', icon: CirclePause },
  { id: 'open', icon: MessagesSquare },
] as const
const form = ref<TicketSettings>()
const saved = ref('')
const loading = ref(false)
const saving = ref(false)
const hours = ref(0)
const closeEnabled = ref(false)
const users = ref('')
const orders = ref('')
const parseList = (value: string) => [...new Set(value.split(/[\s,，]+/u).filter(Boolean))]
const userIds = computed(() => parseList(users.value))
const orderNos = computed(() => parseList(orders.value))
const validation = computed(() => {
  const value = form.value
  if (!value) return ''
  if (value.mode === 'open') {
    if (value.businesses?.order !== false) {
      if ((!value.member_enabled && !value.guest_enabled) || !value.categories.length) return 'audienceError'
    } else if (!value.member_enabled || !Object.values(value.businesses).some(Boolean)) return 'businessError'
  }
  if (closeEnabled.value && (!Number.isInteger(hours.value) || hours.value < 1 || hours.value > 8760)) return 'hoursError'
  if (value.gray && !userIds.value.length && !orderNos.value.length) return 'pilotError'
  if (userIds.value.some(id => !/^[1-9]\d*$/.test(id) || !Number.isSafeInteger(Number(id)))) return 'userError'
  if (orderNos.value.some(no => !/^[A-Za-z0-9_-]{1,128}$/.test(no))) return 'orderError'
  if (userIds.value.length > 200 || orderNos.value.length > 200) return 'limitError'
  if (value.hours) return serviceSettingsError(value)
  return ''
})
const payload = computed(() => form.value && {
  ...form.value,
  auto_close_hours: closeEnabled.value ? hours.value : 0,
  user_ids: userIds.value.map(Number),
  order_nos: orderNos.value,
})
const dirty = computed(() => JSON.stringify(payload.value) !== saved.value)

function apply(data: TicketSettings) {
  form.value = { ...data, categories: data.categories ?? [] }
  if (data.hours) {
    form.value.hours = { ...data.hours, weekdays: data.hours.weekdays ?? [] }
    form.value.ops_events = data.ops_events ?? []
    form.value.quick_replies = data.quick_replies ?? []
  }
  closeEnabled.value = data.auto_close_hours > 0
  hours.value = data.auto_close_hours || 72
  users.value = (data.user_ids ?? []).join(', ')
  orders.value = (data.order_nos ?? []).join(', ')
  saved.value = JSON.stringify(payload.value)
}

async function load() {
  loading.value = true
  try {
    apply(await ticketAPI.settings())
  } catch {
    form.value = undefined
  } finally {
    loading.value = false
  }
}

async function save() {
  if (saving.value || !canEdit.value || validation.value || !dirty.value || !payload.value) return
  saving.value = true
  try {
    const data = payload.value
    apply(await ticketAPI.saveSettings(data) ?? data)
    notifySuccess(t('admin.common.operationSuccess'))
  } catch {
    // The shared API client reports errors. Preserve unsaved edits.
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="mx-auto max-w-5xl space-y-5">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold tracking-tight">{{ t('tickets.settings') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('tickets.config.intro') }}</p>
      </div>
      <Button v-if="auth.hasPermission('GET:/admin/tickets')" variant="outline" as-child>
        <router-link to="/tickets"><MessagesSquare />{{ t('tickets.title') }}</router-link>
      </Button>
    </header>
    <div v-if="loading" class="h-40 animate-pulse rounded-xl bg-muted" />
    <Button v-else-if="!form" variant="outline" @click="load">{{ t('admin.common.refresh') }}</Button>
    <form v-else class="space-y-4" @submit.prevent="save">
      <fieldset class="min-w-0 space-y-4" :disabled="saving || !canEdit">
        <section class="rounded-xl border bg-card p-5 shadow-sm">
          <h2 class="mb-3 font-semibold">{{ t('tickets.config.mode') }}</h2>
          <div class="grid gap-3 sm:grid-cols-3">
            <button v-for="mode in modes" :key="mode.id" type="button" :aria-pressed="form.mode === mode.id"
              class="rounded-lg border p-4 text-left transition-colors hover:bg-muted/60 aria-pressed:border-primary aria-pressed:bg-primary/5"
              @click="form.mode = mode.id">
              <span class="flex items-center gap-2 text-sm font-semibold">
                <component :is="mode.icon" class="size-4" />{{ t('tickets.mode.' + mode.id) }}
                <Check v-if="form.mode === mode.id" class="ml-auto size-4" />
              </span>
              <span class="mt-2 block text-xs leading-5 text-muted-foreground">{{ t('tickets.config.' + mode.id) }}</span>
            </button>
          </div>
        </section>
        <section v-if="form.businesses" class="space-y-3 rounded-xl border bg-card p-5 shadow-sm">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="font-semibold">{{ t('tickets.config.businesses') }}</h2>
            <span class="text-xs text-muted-foreground">{{ t('tickets.config.businessHint') }}</span>
          </div>
          <div class="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
            <label v-for="key in ticketBusinesses" :key="key"
              class="flex items-center gap-2.5 rounded-lg border p-3 text-sm transition-colors"
              :class="form.businesses[key] ? 'border-primary/25 bg-primary/5' : 'bg-card'">
              <span class="grid size-8 shrink-0 place-items-center rounded-lg"
                :class="form.businesses[key] ? 'bg-primary/10 text-primary' : 'bg-muted text-muted-foreground'">
                <component :is="businessIcons[key]" class="size-4" />
              </span>
              <span class="min-w-0 flex-1 font-medium">{{ t('tickets.business.' + key) }}</span>
              <Switch v-model="form.businesses[key]" :aria-label="t('tickets.business.' + key)" :disabled="saving || !canEdit" />
            </label>
          </div>
          <p v-if="!form.member_enabled && ticketBusinesses.some(key => key !== 'order' && form?.businesses?.[key])"
            class="text-xs leading-5 text-amber-700 dark:text-amber-300">{{ t('tickets.config.needsMember') }}</p>
        </section>
        <div class="grid gap-4 lg:grid-cols-2">
          <section class="space-y-4 rounded-xl border bg-card p-5 shadow-sm">
            <h2 class="font-semibold">{{ t('tickets.config.audience') }}</h2>
            <label v-for="field in (['member_enabled', 'guest_enabled'] as const)" :key="field" class="flex items-center justify-between gap-3 text-sm">
              {{ t('tickets.config.' + field) }}<Switch v-model="form[field]" :aria-label="t('tickets.config.' + field)" :disabled="saving || !canEdit" />
            </label>
            <p class="text-xs leading-5 text-muted-foreground">{{ t('tickets.config.existing') }}</p>
            <h3 v-if="form.businesses?.order !== false" class="border-t pt-4 text-sm font-semibold">{{ t('tickets.config.categories') }}</h3>
            <div v-if="form.businesses?.order !== false" class="grid grid-cols-2 gap-2">
              <label v-for="key in ticketCategories" :key="key"
                class="flex items-center gap-2 rounded-md border px-3 py-2 text-sm has-[:checked]:bg-muted/70">
                <input v-model="form.categories" type="checkbox" :value="key" class="size-4 shrink-0 accent-primary" />
                {{ t('tickets.categories.' + key) }}
              </label>
            </div>
          </section>
          <section class="space-y-4 rounded-xl border bg-card p-5 shadow-sm">
            <h2 class="font-semibold">{{ t('tickets.config.followUp') }}</h2>
            <label class="flex items-center justify-between gap-3 text-sm">
              {{ t('tickets.config.autoClose') }}<Switch v-model="closeEnabled" :disabled="saving || !canEdit" />
            </label>
            <label v-if="closeEnabled" class="flex items-center gap-2 text-sm">
              <input v-model.number="hours" type="number" min="1" max="8760" required
                class="h-9 w-24 rounded-md border bg-background px-3 tabular-nums shadow-sm" />
              {{ t('tickets.config.hours') }}
            </label>
            <p class="text-xs leading-5 text-muted-foreground">{{ t('tickets.config.autoHint') }}</p>
            <label class="flex items-center justify-between gap-3 border-t pt-4 text-sm">
              {{ t('tickets.config.email') }}<Switch v-model="form.email_enabled" :disabled="saving || !canEdit" />
            </label>
            <p class="text-xs leading-5 text-muted-foreground">{{ t('tickets.config.emailHint') }}</p>
          </section>
        </div>
        <section class="space-y-3 rounded-xl border bg-card p-5 shadow-sm">
          <label class="flex items-center justify-between gap-3 font-semibold">
            {{ t('tickets.config.pilot') }}<Switch v-model="form.gray" :disabled="saving || !canEdit" />
          </label>
          <p class="text-xs leading-5 text-muted-foreground">{{ t('tickets.config.pilotHint') }}</p>
          <div v-if="form.gray || ['userError', 'orderError', 'limitError'].includes(validation)" class="grid gap-4 sm:grid-cols-2">
            <label class="space-y-2 text-sm">{{ t('tickets.config.users') }}
              <Textarea v-model="users" rows="3" class="mt-2 font-mono" />
            </label>
            <label class="space-y-2 text-sm">{{ t('tickets.config.orders') }}
              <Textarea v-model="orders" rows="3" class="mt-2 font-mono" />
            </label>
          </div>
        </section>
        <TicketServiceSettings v-if="form.hours" v-model="form" :disabled="!canEdit || saving" />
      </fieldset>
      <div v-if="canEdit" class="sticky bottom-0 flex flex-wrap items-center justify-end gap-3 border-t bg-background/95 py-3 backdrop-blur">
        <p v-if="validation" role="alert" class="mr-auto text-sm text-destructive">{{ t('tickets.config.' + validation) }}</p>
        <Button type="submit" :disabled="saving || !dirty || !!validation">
          <Save />{{ t(saving ? 'admin.common.submitting' : 'admin.common.save') }}
        </Button>
      </div>
    </form>
  </div>
</template>
