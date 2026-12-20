<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Boxes, ClipboardList, Coins, Plus, RefreshCw, Settings2 } from 'lucide-vue-next'
import { points, type Campaign, type PointSettings, type RecordTab } from '@/api/points'
import { useAdminAuthStore } from '@/stores/auth'
import { confirmAction } from '@/utils/confirm'
import { getLocalizedText } from '@/utils/format'
import { notifyError, notifySuccess } from '@/utils/notify'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import CampaignEditor from './points/CampaignEditor.vue'
import Inventory from './points/Inventory.vue'
import Backfill from './points/Backfill.vue'
import Records from './points/Records.vue'
import { campaignDraft, validNumber } from './points/form'

const { t } = useI18n()
const auth = useAdminAuthStore()
const can = (path: string, method = 'GET') => auth.hasPermission(method + ':/admin/points/' + path)
const tabIcons = { settings: Settings2, batches: Boxes, redemptions: ClipboardList, ledger: Coins }
type Tab = 'settings' | RecordTab
const tabs = computed(() => (Object.keys(tabIcons) as Tab[]).filter(tab => can(tab)))
const active = ref<Tab>('settings')
const loading = ref(false)
const busy = ref(false)
const settings = ref<PointSettings>()
const rewards = ref({ registration_enabled: false, registration_points: 100 })
const rewardChanged = computed(() => settings.value && (settings.value.registration_enabled !== rewards.value.registration_enabled ||
  settings.value.registration_points !== rewards.value.registration_points))
const campaigns = ref<Campaign[]>([])
const selected = ref(0)
const campaign = computed(() => campaigns.value.find(row => row.id === selected.value))
const draft = ref(campaignDraft())
const campaignChanged = computed(() => {
  const original = campaignDraft(campaign.value)
  return JSON.stringify(draft.value) !== JSON.stringify(original)
})
const editable = computed(() => can('settings', 'PUT'))
const canCreate = computed(() => can('campaigns', 'POST'))
const stockVersion = ref(0)

function resetSettings(row: PointSettings) {
  settings.value = row
  rewards.value = { registration_enabled: row.registration_enabled, registration_points: row.registration_points }
}

function edit(row?: Campaign) {
  selected.value = row?.id ?? 0
  draft.value = campaignDraft(row)
}

async function choose(id: number) {
  if (id === selected.value || busy.value) return
  if (campaignChanged.value && !await confirmAction(t('points.discard'))) return
  edit(campaigns.value.find(row => row.id === id))
  if (!id) active.value = 'settings'
}

async function load() {
  if (loading.value || busy.value) return
  if (settings.value && (rewardChanged.value || campaignChanged.value) && !await confirmAction(t('points.discard'))) return
  loading.value = true
  try {
    const [config, rows] = await Promise.all([
      points.settings(),
      can('campaigns') ? points.campaigns() : Promise.resolve([]),
    ])
    resetSettings(config)
    campaigns.value = rows
    edit(rows.find(row => row.id === selected.value) ?? rows[0])
  } catch {
    settings.value = undefined
  } finally {
    loading.value = false
  }
}

async function saveSettings(toggle?: boolean) {
  if (busy.value || !settings.value || !editable.value) return
  const next = toggle === undefined ? { ...settings.value, ...rewards.value } : { ...settings.value, enabled: toggle }
  if (!validNumber(next.registration_points)) return notifyError(t('points.numberHint'))
  busy.value = true
  try {
    if (toggle !== undefined && !await confirmAction(t(toggle ? 'points.enableHint' : 'points.disableHint'))) return
    const saved = await points.saveSettings(next)
    if (toggle === undefined) resetSettings(saved)
    else settings.value = saved
    notifySuccess(t('points.saved'))
  } catch {
    // Leave the user's draft in place. The API client reports write conflicts.
  } finally {
    busy.value = false
  }
}

function upsert(row: Campaign) {
  const index = campaigns.value.findIndex(item => item.id === row.id)
  if (index < 0) campaigns.value.unshift(row)
  else campaigns.value[index] = row
  edit(row)
}

async function imported() {
  const row = campaign.value
  if (!row) return
  stockVersion.value++
  // Other admins and members may be adding or claiming stock at the same time.
  // Update only counters and status, preserving the operator's draft and version.
  try {
    const updated = (await points.campaigns()).find(item => item.id === row.id)
    if (!updated) return
    row.remaining_stock = updated.remaining_stock
    row.total_stock = updated.total_stock
    row.issued_count = updated.issued_count
    row.status = updated.status
  } catch {
    // The import already succeeded. The API client reports a failed refresh.
  }
}

onMounted(load)
</script>

<template>
  <div class="mx-auto max-w-screen-xl space-y-5 text-sm">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-xl font-semibold tracking-tight">{{ t('points.title') }}</h1>
      <div class="flex items-center gap-4">
        <label v-if="settings" class="inline-flex items-center gap-2 font-medium">
          <Switch :model-value="settings.enabled" :disabled="busy || loading || !editable"
            :aria-label="t('points.enabled')" @update:model-value="saveSettings" />
          {{ t('points.enabled') }}
        </label>
        <Button variant="outline" :disabled="loading || busy" @click="load">
          <RefreshCw :class="{ 'animate-spin': loading }" />{{ t('admin.common.refresh') }}
        </Button>
      </div>
    </header>
    <p v-if="loading || !settings" class="rounded-xl border p-8 text-center text-muted-foreground">
      {{ t(loading ? 'admin.common.loading' : 'points.loadFailed') }}
    </p>
    <template v-else>
      <nav class="flex gap-x-1 border-b sm:flex-wrap sm:gap-x-4" :aria-label="t('points.title')">
        <button v-for="tab in tabs" :key="tab" type="button" :aria-pressed="tab === active" :disabled="busy"
          class="-mb-px inline-flex min-w-0 flex-1 flex-col items-center gap-1 border-b-2 py-2 text-xs font-medium transition-colors [overflow-wrap:anywhere] sm:flex-none sm:flex-row sm:gap-2 sm:px-1 sm:py-3 sm:text-sm"
          :class="active === tab ? 'border-primary text-primary' : 'border-transparent text-muted-foreground hover:text-foreground'"
          @click="active = tab">
          <component :is="tabIcons[tab]" class="size-4" />{{ t('points.' + tab) }}
        </button>
      </nav>
      <div v-if="active !== 'ledger' && can('campaigns')" class="flex flex-wrap items-center gap-3">
        <Select v-if="campaigns.length" :model-value="String(selected)" :disabled="busy" @update:model-value="choose(Number($event))">
          <SelectTrigger class="h-10 w-full sm:max-w-sm" :aria-label="t('points.campaign')">
            <SelectValue>{{ campaign ? '#' + campaign.id + ' · ' + getLocalizedText(campaign.name) : t('points.new') }}</SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem v-for="row in campaigns" :key="row.id" :value="String(row.id)">
              #{{ row.id }} · {{ getLocalizedText(row.name) }}
            </SelectItem>
          </SelectContent>
        </Select>
        <span v-if="campaign" class="rounded-md px-2.5 py-1 text-xs font-semibold"
          :class="settings.enabled && campaign.status === 'active' ? 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300' : 'bg-muted text-muted-foreground'">
          {{ t('points.status.' + (settings.enabled ? campaign.status : 'paused')) }}
        </span>
        <Button v-if="canCreate && selected" variant="outline" class="ml-auto" :disabled="busy" @click="choose(0)">
          <Plus />{{ t('points.new') }}
        </Button>
      </div>
      <div v-if="!settings.enabled" class="rounded-xl border bg-muted/40 p-3 text-muted-foreground">{{ t('points.offHint') }}</div>
      <div v-if="active === 'settings'" class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
        <CampaignEditor v-if="can('campaigns') && (campaign || canCreate)" :key="selected" v-model:draft="draft"
          v-model:busy="busy" :current="campaign" :editable="campaign ? can('campaigns/:id', 'PUT') : canCreate"
          :bonus="settings.registration_enabled ? settings.registration_points : 0" @saved="upsert" />
        <p v-else class="rounded-xl border bg-card p-8 text-center text-muted-foreground">{{ t('points.noCampaign') }}</p>
        <div class="grid min-w-0 gap-4">
          <form class="grid gap-4 rounded-2xl border bg-card p-5 shadow-sm" @submit.prevent="saveSettings()">
            <h2 class="font-semibold">{{ t('points.rewards') }}</h2>
            <label class="flex items-center gap-2">
              <Switch v-model="rewards.registration_enabled" :disabled="busy || !editable" :aria-label="t('points.rewardEnabled')" />
              {{ t('points.rewardEnabled') }}
            </label>
            <label class="grid gap-1.5">
              {{ t('points.bonus') }}
              <Input v-model.number="rewards.registration_points" name="registration_points" type="number" min="1" max="999999"
                step="1" required :disabled="busy || !editable" />
            </label>
            <p class="text-xs leading-5 text-muted-foreground">{{ t('points.rewardHint') }}</p>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <Backfill v-if="can('backfill/preview', 'POST') && can('backfill', 'POST')"
                :disabled="busy || !settings.enabled || !!rewardChanged" :amount="settings.registration_points" />
              <Button v-if="editable" type="submit" :disabled="busy || !rewardChanged">{{ t('points.saveRewards') }}</Button>
            </div>
          </form>
          <Inventory v-if="campaign" :campaign="campaign" :disabled="busy" @imported="imported" />
        </div>
      </div>
      <template v-else>
        <Inventory v-if="active === 'batches' && campaign" :campaign="campaign" :disabled="busy" @imported="imported" />
        <Records :key="active + '-' + selected + '-' + stockVersion" :tab="active"
          :campaign-id="active === 'ledger' ? undefined : campaign?.id" />
      </template>
    </template>
  </div>
</template>
