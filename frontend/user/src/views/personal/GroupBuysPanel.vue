<template>
  <div class="space-y-4">
    <div class="space-y-4 rounded-[22px] border bg-card p-4 sm:p-6">
      <header class="flex flex-wrap items-center justify-between gap-2">
        <h1 class="text-xl font-semibold">{{ t('groupBuy.mine') }}</h1>
        <button type="button" class="inline-flex min-h-11 items-center gap-2 text-sm font-medium" :disabled="loading" @click="load">
          <RefreshCw class="size-4" />{{ t('groupBuy.refresh') }}
        </button>
      </header>
      <div class="grid gap-2 text-sm sm:grid-cols-2">
        <select v-model="role" class="min-h-11 rounded-xl border bg-background px-3" :aria-label="t('groupBuy.roles')" @change="page = 1">
          <option value="">{{ t('groupBuy.roles') }}</option>
          <option value="leader">{{ t('groupBuy.leader') }}</option>
          <option value="member">{{ t('groupBuy.member') }}</option>
        </select>
        <select v-model="status" class="min-h-11 rounded-xl border bg-background px-3" :aria-label="t('groupBuy.statuses')" @change="page = 1">
          <option value="">{{ t('groupBuy.statuses') }}</option>
          <option v-for="item in groupStatuses" :key="item" :value="item">{{ t('groupBuy.status.' + item) }}</option>
        </select>
      </div>
      <div v-if="preferences" class="flex flex-wrap gap-x-4 text-sm">
        <label v-for="field in fields" :key="field" class="flex min-h-11 cursor-pointer items-center gap-2">
          <input type="checkbox" class="size-4 accent-emerald-600" :disabled="saving" :checked="preferences[field]" @change="toggle(field, $event)" />
          {{ t('groupBuy.' + field) }}
        </label>
      </div>
      <p v-if="preferences" class="text-xs leading-relaxed text-muted-foreground">
        {{ t('groupBuy.telegramSetup') }}
        <RouterLink to="/me/security" class="font-semibold underline">{{ t('personalCenter.tabs.security') }}</RouterLink>
      </p>
      <p v-if="saveError" role="alert" class="text-sm text-destructive">{{ t('groupBuy.failed') }}</p>
    </div>
    <div v-if="loading" role="status" class="h-40 rounded-2xl bg-secondary motion-safe:animate-pulse"><span class="sr-only">{{ t('common.loading') }}</span></div>
    <div v-else-if="error || !items.length" class="py-12 text-center text-sm text-muted-foreground">
      <p>{{ t(error ? 'groupBuy.failed' : 'groupBuy.empty') }}</p>
      <RouterLink v-if="!error && !role && !status" to="/me/orders"
        class="mt-2 inline-flex min-h-11 items-center gap-1 font-semibold text-emerald-700 hover:underline dark:text-emerald-300">
        {{ t('groupBuy.checkOrders') }}<ArrowRight class="size-4" aria-hidden="true" />
      </RouterLink>
    </div>
    <GroupProgress v-for="(group, i) in items" v-else :key="group.id" :group="group" @update="items[i] = $event" />
    <nav v-if="page > 1 || page * pageSize < total" class="flex items-center justify-center gap-6">
      <button type="button" :disabled="loading || page <= 1" class="min-h-11 disabled:opacity-40" @click="page--">{{ t('groupBuy.prev') }}</button>
      {{ page }}
      <button type="button" :disabled="loading || page * pageSize >= total" class="min-h-11 disabled:opacity-40" @click="page++">{{ t('groupBuy.next') }}</button>
    </nav>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, RefreshCw } from 'lucide-vue-next'
import { groupBuyAPI, type Preferences } from '@/api/groupBuy'
import { groupStatuses, type Group } from '@/utils/groupBuy'
import { isMemberView } from '@/utils/memberView'
import { toast } from '@/composables/useToast'
import { queryChoice, queryPage, usePageState } from '@/composables/usePageQuery'
import GroupProgress from '@/components/groupBuy/GroupProgress.vue'
import { useUserAuthStore } from '@/stores/userAuth'

const auth = useUserAuthStore()
const readOnly = isMemberView()
const { t } = useI18n()
const items = ref<Group[]>([])
const role = ref('')
const status = ref('')
const page = ref(1)
const total = ref(0)
const pageSize = 8
const fields = ['reminder', 'telegram'] as const
const preferences = ref<Preferences>()
const saving = ref(false)
const saveError = ref(false)
const loading = ref(false)
const error = ref(false)
let seq = 0

async function load() {
  const request = ++seq
  loading.value = true
  error.value = false
  items.value = []
  try {
    const result = await groupBuyAPI.list({ page: page.value, page_size: pageSize, role: role.value || undefined, status: status.value || undefined })
    if (request !== seq) return
    items.value = result.items || []
    total.value = result.total
  } catch { if (request === seq) error.value = true }
  finally { if (request === seq) loading.value = false }
}

async function toggle(field: keyof Preferences, event: Event) {
  const current = preferences.value
  if (readOnly) {
    ;(event.target as HTMLInputElement).checked = Boolean(current?.[field])
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  if (!current || saving.value) return
  saveError.value = false
  saving.value = true
  preferences.value = { ...current, [field]: !current[field] }
  try {
    await groupBuyAPI.savePreferences(preferences.value)
  } catch {
    preferences.value = current
    saveError.value = true
  } finally { saving.value = false }
}

usePageState({
  role: queryChoice(role, ['', 'leader', 'member']),
  status: queryChoice(status, ['', ...groupStatuses]),
  page: queryPage(page),
})
watch([page, role, status, () => auth.token], load, { immediate: true })
watch(() => auth.token, async token => {
  preferences.value = undefined
  try {
    const result = await groupBuyAPI.preferences()
    if (token === auth.token) preferences.value = result
  } catch { /* History stays available if reminders are unavailable. */ }
}, { immediate: true })
</script>
