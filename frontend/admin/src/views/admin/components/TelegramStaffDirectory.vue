<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronLeft, ChevronRight, History, RefreshCw, Unlink, Users } from 'lucide-vue-next'
import { staffAPI, staffEvents, type StaffActivity, type StaffBinding } from '@/api/telegramAssistant'
import { useAdminAuthStore } from '@/stores/auth'
import { Button } from '@/components/ui/button'
import { confirmAction } from '@/utils/confirm'
import { notifySuccess } from '@/utils/notify'
import { formatDate } from '@/utils/format'

const { t, te } = useI18n()
const auth = useAdminAuthStore()
const canRevoke = computed(() => auth.hasPermission('DELETE:/admin/settings/telegram-assistant/staff/:id'))
const page = ref(1)
const size = 20
const data = ref<StaffActivity>()
const pages = computed(() => Math.max(1, Math.ceil((data.value?.total ?? 0) / size)))
const busy = ref(false)
const failed = ref(false)
const name = (row: { admin_id: number; admin_name: string }) => row.admin_name || t('telegramStaff.admin', { id: row.admin_id })
const alerts = (row: StaffBinding) => staffEvents.filter(key => row[key]).map(key => t('tickets.service.events.' + key)).join(' · ') || t('telegramStaff.noAlerts')
const action = (value: string) => {
  const key = 'telegramStaff.action.' + value
  return /^[a-z_]+$/.test(value) && te(key) ? t(key) : t('telegramStaff.other')
}

async function load(target = page.value) {
  if (busy.value) return
  busy.value = true
  try {
    data.value = await staffAPI.activity(target, size)
    page.value = target
    failed.value = false
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}

async function revoke(row: StaffBinding) {
  if (!canRevoke.value || busy.value) return
  const ok = await confirmAction({
    title: t('telegramStaff.revoke'),
    description: t('telegramStaff.revokePrompt', { name: name(row), id: row.telegram_id }),
    variant: 'destructive',
  })
  if (!ok || busy.value || !canRevoke.value) return
  busy.value = true
  try {
    await staffAPI.revoke(row.id)
    notifySuccess(t('telegramStaff.revoked'))
    data.value = undefined
  } catch {
    // API client already displays errors. Refresh in case the row is stale.
  } finally {
    busy.value = false
  }
  await load(1)
}

useAdminQuery({ staff_page: queryValue(page, 'page') }, () => load())

onMounted(() => load())
</script>

<template>
  <section class="min-w-0 rounded-xl border bg-card p-4 shadow-sm sm:p-5">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="flex items-center gap-2 font-semibold">
        <Users class="size-4" />{{ t('telegramStaff.directory') }}
        <span v-if="data" class="rounded-full bg-muted px-2 py-0.5 text-xs tabular-nums">{{ data.bindings?.length || 0 }}</span>
      </h2>
      <Button size="sm" variant="outline" :disabled="busy" @click="load()">
        <RefreshCw :class="{ 'animate-spin': busy }" />{{ t('admin.common.refresh') }}
      </Button>
    </div>
    <p v-if="failed" role="alert" class="mt-3 text-sm text-destructive">{{ t('telegramAssistant.loadFailed') }}</p>
    <p v-else-if="!data" role="status" class="mt-3 text-sm text-muted-foreground">{{ t('admin.common.loading') }}</p>
    <template v-else>
      <p v-if="!data.bindings?.length" class="py-6 text-center text-sm text-muted-foreground">{{ t('telegramStaff.empty') }}</p>
      <ul v-else class="my-4 grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        <li v-for="row in data.bindings" :key="row.id" class="min-w-0 space-y-2 rounded-xl border p-3.5 text-sm">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <bdi class="break-all font-semibold">{{ name(row) }}</bdi>
            <Button v-if="canRevoke" size="xs" variant="ghost" class="text-destructive" :disabled="busy" @click="revoke(row)">
              <Unlink />{{ t('telegramStaff.revoke') }}
            </Button>
          </div>
          <div class="flex flex-wrap gap-x-2 gap-y-1 text-xs">
            <bdi v-if="row.telegram_username" class="break-all text-sky-700 dark:text-sky-300">@{{ row.telegram_username }}</bdi>
            <bdi class="break-all font-mono">{{ t('telegramStaff.telegramID', { id: row.telegram_id }) }}</bdi>
          </div>
          <p class="text-xs text-muted-foreground">{{ t('telegramStaff.boundTime', { time: formatDate(row.created_at) }) }}</p>
          <p class="border-t pt-2 text-xs leading-5">{{ alerts(row) }}</p>
        </li>
      </ul>

      <h2 class="mb-2 flex items-center gap-2 border-t pt-5 font-semibold"><History class="size-4" />{{ t('telegramStaff.history') }}</h2>
      <p v-if="!data.logs?.length" class="py-6 text-center text-sm text-muted-foreground">{{ t('telegramStaff.noLogs') }}</p>
      <ul v-else class="divide-y text-sm">
        <li v-for="row in data.logs" :key="row.id" class="grid items-baseline gap-x-4 gap-y-1 py-3 sm:grid-cols-[1fr_1fr_1.5fr_auto]">
          <bdi class="break-all font-medium">{{ name(row) }}</bdi>
          <span>{{ action(row.action) }}<span v-if="row.target_admin_id"> → {{ t('telegramStaff.admin', { id: row.target_admin_id }) }}</span></span>
          <bdi class="break-all font-mono text-xs">{{ row.ticket_no }}</bdi>
          <time class="text-xs tabular-nums text-muted-foreground">{{ formatDate(row.created_at) }}</time>
        </li>
      </ul>
      <div v-if="pages > 1" class="flex flex-wrap items-center justify-between gap-3 border-t pt-4 text-xs">
        <p class="text-muted-foreground">{{ t('admin.common.pageInfo', { total: data.total, page, totalPage: pages }) }}</p>
        <div class="flex gap-2">
          <Button size="sm" variant="outline" :disabled="busy || page <= 1" @click="load(page - 1)">
            <ChevronLeft />{{ t('admin.common.prevPage') }}
          </Button>
          <Button size="sm" variant="outline" :disabled="busy || page >= pages" @click="load(page + 1)">
            {{ t('admin.common.nextPage') }}<ChevronRight />
          </Button>
        </div>
      </div>
    </template>
  </section>
</template>
