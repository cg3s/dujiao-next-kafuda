<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { BellRing, CalendarClock, ChevronDown, ImagePlus, MessageSquareText, Plus, Trash2 } from 'lucide-vue-next'
import { ticketCategories, ticketEvents, type TicketSettings } from '@/api/tickets'
import { useAdminAuthStore } from '@/stores/auth'
import { invalidTicketHours, unsafeTicketText } from '@/utils/tickets'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'

defineProps<{ disabled: boolean }>()
const form = defineModel<TicketSettings>({ required: true })
const auth = useAdminAuthStore()
const { t } = useI18n()
const days = [1, 2, 3, 4, 5, 6, 7]
const zoneNames = (Intl as typeof Intl & { supportedValuesOf?: (key: 'timeZone') => string[] }).supportedValuesOf
const zones = ['UTC', ...(zoneNames?.('timeZone') ?? ['Asia/Shanghai', 'Asia/Hong_Kong', 'Asia/Taipei'])]
const active = ref(-1)
const remove = ref(-1)
const replies = computed(() => form.value.quick_replies)
function addReply() {
  if (replies.value.length >= 50) return
  replies.value.push({ title: '', body: '', category: '' })
  active.value = replies.value.length - 1
  remove.value = -1
}
function deleteReply() {
  if (remove.value < 0) return
  replies.value.splice(remove.value, 1)
  active.value = remove.value = -1
}
</script>

<template>
  <div class="space-y-4">
    <div class="grid gap-4 lg:grid-cols-2">
      <section class="min-w-0 space-y-4 rounded-xl border bg-card p-5 shadow-sm">
        <div class="flex items-center justify-between gap-3">
          <h2 class="flex items-center gap-2 font-semibold"><CalendarClock class="size-4" />{{ t('tickets.service.hours') }}</h2>
          <Switch v-model="form.hours.enabled" :aria-label="t('tickets.service.hours')" :disabled="disabled" />
        </div>
        <p class="text-xs leading-5 text-muted-foreground">{{ t(form.hours.enabled ? 'tickets.service.hoursHint' : 'tickets.service.allDay') }}</p>
        <label class="grid gap-2 text-sm">{{ t('tickets.service.zone') }}
          <input v-model.trim="form.hours.timezone" type="text" list="ticket-timezones" required maxlength="64" />
          <datalist id="ticket-timezones"><option v-for="zone in zones" :key="zone" :value="zone" /></datalist>
        </label>
        <template v-if="form.hours.enabled || invalidTicketHours(form.hours)">
          <div class="grid grid-cols-7 gap-1.5">
            <label v-for="day in days" :key="day"
              class="flex h-9 cursor-pointer items-center justify-center rounded-md border text-xs has-[:checked]:border-primary has-[:checked]:bg-primary/5 has-[:checked]:font-medium has-[:checked]:text-primary has-[:focus-visible]:ring-2">
              <input v-model="form.hours.weekdays" type="checkbox" :value="day" class="sr-only" />
              {{ t('tickets.service.days.' + day) }}
            </label>
          </div>
          <div class="grid grid-cols-2 gap-3">
            <label class="grid min-w-0 gap-2 text-sm">{{ t('tickets.service.start') }}
              <input v-model.trim="form.hours.start" class="tabular-nums" type="text" maxlength="5" placeholder="09:00" required />
            </label>
            <label class="grid min-w-0 gap-2 text-sm">{{ t('tickets.service.end') }}
              <input v-model.trim="form.hours.end" class="tabular-nums" type="text" maxlength="5" placeholder="18:00" required />
            </label>
          </div>
        </template>
        <div class="grid grid-cols-2 gap-3 border-t pt-4">
          <label v-for="key in (['response_minutes', 'urgent_minutes'] as const)" :key="key" class="grid min-w-0 gap-2 text-sm">
            {{ t('tickets.service.' + key) }}
            <input v-model.number="form[key]" type="number" min="1" :max="key === 'urgent_minutes' ? form.response_minutes : 10080" required />
          </label>
        </div>
        <p class="text-xs leading-5 text-muted-foreground">{{ t('tickets.service.responseHint') }}</p>
      </section>
      <section class="min-w-0 space-y-4 rounded-xl border bg-card p-5 shadow-sm">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 class="flex items-center gap-2 font-semibold"><BellRing class="size-4" />{{ t('tickets.service.notify') }}</h2>
          <router-link v-if="auth.hasPermission('GET:/admin/settings/notification-center')" to="/settings/notifications"
            class="text-xs font-medium text-primary hover:underline">{{ t('admin.navItems.notificationCenter') }}</router-link>
        </div>
        <div class="flex flex-wrap gap-2">
          <label v-for="event in ticketEvents" :key="event"
            class="inline-flex items-center gap-2 rounded-md border px-3 py-2 text-sm has-[:checked]:bg-muted/70">
            <input v-model="form.ops_events" type="checkbox" :value="event" class="size-4 accent-primary" />
            {{ t('tickets.service.events.' + event) }}
          </label>
        </div>
        <p class="text-xs leading-5 text-muted-foreground">{{ t('tickets.service.notifyHint') }}</p>
        <div class="flex items-center justify-between gap-3 border-t pt-4">
          <h2 class="flex items-center gap-2 font-semibold"><ImagePlus class="size-4" />{{ t('tickets.images.title') }}</h2>
          <Switch v-model="form.attachments_enabled" :aria-label="t('tickets.images.title')" :disabled="disabled" />
        </div>
        <p class="text-xs leading-5 text-muted-foreground">{{ t('tickets.images.settingsHint') }}</p>
        <label class="flex items-center justify-between gap-3 text-sm">{{ t('tickets.images.retention') }}
          <input v-model.number="form.attachment_retention_days" type="number" min="1" max="365" required class="max-w-24" />
        </label>
        <p class="text-xs leading-5 text-muted-foreground">{{ t('tickets.images.retentionHint') }}</p>
      </section>
    </div>
    <section class="min-w-0 space-y-3 rounded-xl border bg-card p-5 shadow-sm">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="flex items-center gap-2 font-semibold"><MessageSquareText class="size-4" />{{ t('tickets.quick.title') }}
          <span class="text-xs font-normal tabular-nums text-muted-foreground">{{ replies.length }}/50</span>
        </h2>
        <Button v-if="!disabled" type="button" size="sm" variant="outline" :disabled="replies.length >= 50" @click="addReply">
          <Plus />{{ t('tickets.quick.add') }}
        </Button>
      </div>
      <p class="text-xs leading-5 text-muted-foreground">{{ t('tickets.quick.hint') }}</p>
      <div v-for="(item, i) in replies" :key="i" class="rounded-lg border">
        <button type="button" class="flex w-full min-w-0 items-center gap-2 p-3 text-left text-sm"
          :aria-expanded="active === i" @click="active = active === i ? -1 : i; remove = -1">
          <span class="max-w-[42%] shrink-0 truncate rounded bg-muted px-2 py-1 text-xs">{{ t(item.category ? 'tickets.categories.' + item.category : 'tickets.quick.common') }}</span>
          <span class="min-w-0 flex-1 truncate" :class="{ 'text-destructive': !item.title.trim() || !item.body.trim() }">{{ item.title || t('tickets.quick.untitled') }}</span>
          <ChevronDown class="size-4 shrink-0" :class="{ 'rotate-180': active === i }" />
        </button>
        <div v-if="active === i || disabled" class="space-y-3 border-t p-3">
          <div class="grid gap-3 sm:grid-cols-[2fr_1fr]">
            <label class="grid min-w-0 gap-1 text-xs">{{ t('tickets.quick.name') }}
              <input v-model="item.title" type="text" maxlength="60" required />
            </label>
            <label class="grid min-w-0 gap-1 text-xs">{{ t('tickets.category') }}
              <select v-model="item.category">
                <option value="">{{ t('tickets.quick.common') }}</option>
                <option v-for="category in ticketCategories" :key="category" :value="category">{{ t('tickets.categories.' + category) }}</option>
              </select>
            </label>
          </div>
          <label class="grid gap-1 text-xs">{{ t('tickets.quick.content') }}
            <Textarea v-model="item.body" rows="3" maxlength="2000" required />
          </label>
          <div class="flex flex-wrap items-center justify-end gap-2">
            <span v-if="unsafeTicketText(item.title) || unsafeTicketText(item.body)" class="mr-auto text-xs text-destructive">{{ t('tickets.sensitive') }}</span>
            <span class="text-xs text-muted-foreground">{{ item.body.length }}/2000</span>
            <template v-if="!disabled">
              <template v-if="remove === i">
                <Button type="button" variant="ghost" size="sm" @click="remove = -1">{{ t('admin.common.cancel') }}</Button>
                <Button type="button" variant="destructive" size="sm" @click="deleteReply">{{ t('tickets.quick.confirmDelete') }}</Button>
              </template>
              <Button v-else type="button" variant="ghost" class="text-destructive" size="sm" @click="remove = i">
                <Trash2 />{{ t('admin.common.delete') }}
              </Button>
            </template>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
select, input:not([type="checkbox"]) {
  min-width: 0;
  height: 2.25rem;
  padding-inline: .75rem;
  border: 1px solid var(--input);
  border-radius: calc(var(--radius) - 2px);
  background: var(--background);
  font-size: .875rem;
}
</style>
