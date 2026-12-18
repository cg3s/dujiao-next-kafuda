<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  adminAPI,
  type CatalogFeeConfig,
  type CatalogFeePatch,
  type AvanfinityDirectCardProduct,
  type AvanfinityDirectCatalogData,
  type AvanfinityDirectConfigData,
  type AvanfinityDirectConfigUpdatePayload,
} from '@/api/admin'
import { useAdminAuthStore } from '@/stores/auth'
import { catalogFeesSaved } from '@/utils/catalogFees'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Switch } from '@/components/ui/switch'
import { Badge } from '@/components/ui/badge'
import { Checkbox } from '@/components/ui/checkbox'
import KafudaCatalogSnapshot from './KafudaCatalogSnapshot.vue'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { notifyError, notifySuccess } from '@/utils/notify'
import { formatDate } from '@/utils/format'
import { ChevronDown, ChevronRight, Eye, EyeOff, RefreshCw, ShieldAlert, CheckCircle2 } from 'lucide-vue-next'

const { t, te } = useI18n()
const authStore = useAdminAuthStore()

const loading = ref(false)
const saving = ref(false)
const feeSettings = ref<CatalogFeeConfig>({})
const testing = ref(false)
const syncing = ref(false)
const showAppSecret = ref(false)
const showAdvanced = ref(false)

const status = reactive({
  config_source: 'default',
  version: 0,
  updated_at: '',
  has_credentials: false,
  app_id_suffix: '',
  key_ready: true,
  configured: false,
  gateway_config_invalid: false,
  worker_ready: false,
  sales_block_reason: '',
  catalog_enabled: false,
  catalog_stale: true,
  catalog_synced_at: '',
  catalog_expires_at: '',
  catalog_options_count: 0,
})

const cards = ref<AvanfinityDirectCardProduct[]>([])
const catalog = ref<AvanfinityDirectCatalogData | null>(null)
const catalogLoading = ref(false)
const catalogError = ref('')

const form = reactive({
  api_base_url: 'https://www.avanfinity.com',
  app_id: '',
  app_secret: '',
  clear_credentials: false,
  product_code: '',
  open_fee_shares: 3,
  max_cost_cents: 0,
  sales_enabled: false,
  catalog_ttl_seconds: 3600,
  catalog_refresh_interval_seconds: 0,
  poll_review_after_seconds: 86400,
  poll_interval_seconds: 10,
})

const canUpdate = computed(() => authStore.hasPermission('PUT:/admin/avanfinity/direct/config'))
const canTest = computed(() => authStore.hasPermission('POST:/admin/avanfinity/direct/config/test'))
const canReadCatalog = computed(() => authStore.hasPermission('GET:/admin/avanfinity/direct/catalog'))
const canSync = computed(() => authStore.hasPermission('POST:/admin/avanfinity/direct/catalog/sync'))

const maxCostUSD = computed(() => {
  const cents = Number(form.max_cost_cents)
  if (Number.isNaN(cents) || cents <= 0) return '0.00'
  return (cents / 100).toFixed(2)
})

const sourceBadgeText = computed(() => {
  if (status.config_source === 'database') return t('avanfinity.direct.sourceDatabase')
  if (status.config_source === 'error') return t('avanfinity.direct.sourceError')
  return t('avanfinity.direct.sourceDefault')
})

const salesBlockMessage = computed(() => {
  if (!status.sales_block_reason) return ''
  const key = `avanfinity.direct.salesBlockReasons.${status.sales_block_reason}`
  return te(key) ? t(key) : status.sales_block_reason
})

const credentialsBadgeText = computed(() => {
  if (!status.has_credentials) return t('avanfinity.direct.connection.credentialsBadgeEmpty')
  if (status.app_id_suffix) {
    return t('avanfinity.direct.connection.credentialsBadgeConfigured', { suffix: status.app_id_suffix })
  }
  return t('avanfinity.direct.connection.credentialsBadgeConfiguredNoSuffix')
})

const formatUSD = (raw?: string) => {
  const trimmed = raw?.trim()
  if (!trimmed) return '-'
  return `$${trimmed}`
}

const formatRate = (raw?: string) => {
  const num = Number(raw)
  if (!raw?.trim() || Number.isNaN(num)) return '-'
  return `${(num * 100).toFixed(2)}%`
}

const formatRange = (card: AvanfinityDirectCardProduct) => {
  const min = card.min_amount?.trim()
  const max = card.max_amount?.trim()
  if (!min && !max) return '-'
  return `${min ? `$${min}` : '-'} ~ ${max ? `$${max}` : '-'}`
}

const applyConfigData = (data: AvanfinityDirectConfigData, updateForm = true) => {
  status.config_source = data.config_source || 'default'
  feeSettings.value = status.config_source === 'error' ? {} : {
    service_fee_cents: data.service_fee_cents,
    open_fee_cents: data.open_fee_cents,
    funding_fee_rate_bps: data.funding_fee_rate_bps,
    payment_fee_rate_bps: data.payment_fee_rate_bps,
  }
  status.version = Number(data.version || 0)
  status.updated_at = data.updated_at || ''
  status.has_credentials = Boolean(data.has_credentials)
  status.app_id_suffix = data.app_id_suffix || ''
  status.key_ready = data.key_ready !== false
  status.configured = Boolean(data.configured)
  status.gateway_config_invalid = Boolean(data.gateway_config_invalid)
  status.worker_ready = Boolean(data.worker_ready)
  status.sales_block_reason = data.sales_block_reason || ''
  status.catalog_enabled = Boolean(data.catalog_enabled)
  status.catalog_stale = Boolean(data.catalog_stale)
  status.catalog_synced_at = data.catalog_synced_at || ''
  status.catalog_expires_at = data.catalog_expires_at || ''
  status.catalog_options_count = Number(data.catalog_options_count || 0)
  if (!updateForm) return
  cards.value = Array.isArray(data.cards) ? data.cards : []

  form.api_base_url = data.api_base_url || 'https://www.avanfinity.com'
  form.app_id = ''
  form.app_secret = ''
  form.clear_credentials = false
  form.product_code = data.product_code || ''
  form.open_fee_shares = data.open_fee_shares === 1 || data.open_fee_shares === 2 ? data.open_fee_shares : 3
  form.max_cost_cents = Number(data.max_cost_cents || 0)
  form.sales_enabled = Boolean(data.sales_enabled)
  form.catalog_ttl_seconds = Number(data.catalog_ttl_seconds || 3600)
  form.catalog_refresh_interval_seconds = Number(data.catalog_refresh_interval_seconds ?? 0)
  form.poll_review_after_seconds = Number(data.poll_review_after_seconds || 86400)
  form.poll_interval_seconds = Number(data.poll_interval_seconds || 10)
}

const loadConfig = async () => {
  loading.value = true
  try {
    const res = await adminAPI.getAvanfinityDirectConfig()
    const data = res.data?.data as AvanfinityDirectConfigData | undefined
    if (data) {
      applyConfigData(data)
    } else {
      feeSettings.value = {}
    }
  } catch (err) {
    feeSettings.value = {}
    const known = err as Error & { __notified?: boolean }
    if (!known?.__notified) {
      notifyError(known?.message || t('avanfinity.direct.alerts.loadFailed'))
    }
  } finally {
    loading.value = false
  }
}

const loadCatalog = async () => {
  if (!canReadCatalog.value || catalogLoading.value || syncing.value) return
  catalogLoading.value = true
  catalogError.value = ''
  try {
    const res = await adminAPI.getAvanfinityDirectCatalog()
    catalog.value = res.data?.data ?? null
  } catch (err) {
    catalogError.value = err instanceof Error && err.message ? err.message : t('kafuda.failed')
  } finally {
    catalogLoading.value = false
  }
}

const reload = () => Promise.all([loadConfig(), loadCatalog()])

const buildPayload = (): AvanfinityDirectConfigUpdatePayload => {
  const payload: AvanfinityDirectConfigUpdatePayload = {
    api_base_url: form.api_base_url.trim(),
    product_code: form.product_code.trim(),
    open_fee_shares: form.open_fee_shares,
    max_cost_cents: Math.max(0, Math.trunc(Number(form.max_cost_cents) || 0)),
    sales_enabled: form.sales_enabled,
    catalog_ttl_seconds: Math.trunc(Number(form.catalog_ttl_seconds) || 3600),
    catalog_refresh_interval_seconds: Math.trunc(Number(form.catalog_refresh_interval_seconds) || 0),
    poll_review_after_seconds: Math.trunc(Number(form.poll_review_after_seconds) || 86400),
    poll_interval_seconds: Math.trunc(Number(form.poll_interval_seconds) || 10),
  }
  if (form.clear_credentials) {
    payload.clear_credentials = true
  } else if (form.app_id.trim() || form.app_secret.trim()) {
    payload.app_id = form.app_id.trim()
    payload.app_secret = form.app_secret.trim()
  }
  return payload
}

const handleSave = async (feePatch?: CatalogFeePatch) => {
  if (!canUpdate.value || saving.value || syncing.value || loading.value) return
  saving.value = true
  try {
    const payload = feePatch ?? buildPayload()
    const res = await adminAPI.updateAvanfinityDirectConfig(payload)
    const data = res.data?.data as AvanfinityDirectConfigData | undefined
    if (!data || (feePatch && (data.config_source === 'error' || !catalogFeesSaved(data, feePatch)))) {
      notifyError(t('avanfinity.direct.alerts.saveFailed'))
      return
    }
    // A snapshot-only save must not overwrite unsaved merchant fields.
    applyConfigData(data, !feePatch)
    notifySuccess(t(feePatch ? 'kafuda.config.catalog.feeSaved' : 'avanfinity.direct.alerts.saveSuccess'))
  } catch (err) {
    const known = err as Error & { __notified?: boolean }
    if (!known?.__notified) {
      notifyError(known?.message || t('avanfinity.direct.alerts.saveFailed'))
    }
  } finally {
    saving.value = false
  }
}

const handleTestConnection = async () => {
  if (!canTest.value) return
  testing.value = true
  try {
    const payload: AvanfinityDirectConfigUpdatePayload = {
      api_base_url: form.api_base_url.trim(),
    }
    if (form.clear_credentials) {
      payload.clear_credentials = true
    } else if (form.app_id.trim() || form.app_secret.trim()) {
      payload.app_id = form.app_id.trim()
      payload.app_secret = form.app_secret.trim()
    }
    const res = await adminAPI.testAvanfinityDirectConfig(payload)
    const data = res.data?.data as {
      enabled?: boolean
      options_count?: number
      cards?: AvanfinityDirectCardProduct[]
      balance?: { balance?: string }
    } | undefined
    if (data && Array.isArray(data.cards)) {
      cards.value = data.cards
    }
    notifySuccess(
      t('avanfinity.direct.alerts.testSuccess', {
        balance: data?.balance?.balance ?? '-',
        cards: Array.isArray(data?.cards) ? data.cards.length : 0,
        options: Number(data?.options_count || 0),
      })
    )
  } catch (err) {
    const known = err as Error & { __notified?: boolean }
    if (!known?.__notified) {
      notifyError(known?.message || t('avanfinity.direct.alerts.testFailed'))
    }
  } finally {
    testing.value = false
  }
}

const handleSyncCatalog = async () => {
  if (!canSync.value || catalogLoading.value || syncing.value) return
  syncing.value = true
  try {
    const res = await adminAPI.syncAvanfinityDirectCatalog()
    if (canReadCatalog.value) {
      catalog.value = res.data?.data ?? null
      catalogError.value = ''
    }
    notifySuccess(t('avanfinity.direct.alerts.syncSuccess'))
    await loadConfig()
  } catch (err) {
    const known = err as Error & { __notified?: boolean }
    if (!known?.__notified) {
      notifyError(known?.message || t('avanfinity.direct.alerts.syncFailed'))
    }
  } finally {
    syncing.value = false
  }
}

const selectCard = (code: string) => {
  form.product_code = code
}

onMounted(reload)
</script>

<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
      <div class="space-y-1">
        <div class="flex flex-wrap items-center gap-2">
          <h1 class="text-2xl font-semibold tracking-tight">{{ t('avanfinity.direct.title') }}</h1>
          <Badge :variant="status.config_source === 'error' ? 'destructive' : 'secondary'">
            {{ sourceBadgeText }}
          </Badge>
          <Badge v-if="status.version > 0" variant="outline">
            {{ t('avanfinity.direct.versionLabel', { version: status.version }) }}
          </Badge>
        </div>
        <p class="text-sm text-muted-foreground">{{ t('avanfinity.direct.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button type="button" variant="outline" size="sm" :disabled="loading || catalogLoading || syncing || saving" @click="reload">
          <RefreshCw class="mr-1.5 h-4 w-4" :class="{ 'animate-spin': loading || catalogLoading }" />
          {{ t('avanfinity.direct.actions.reload') }}
        </Button>
        <Button
          v-if="canTest"
          type="button"
          variant="outline"
          size="sm"
          :disabled="testing || loading"
          @click="handleTestConnection"
        >
          {{ testing ? t('avanfinity.direct.actions.testing') : t('avanfinity.direct.actions.test') }}
        </Button>
        <Button
          v-if="canSync"
          type="button"
          variant="outline"
          size="sm"
          :disabled="syncing || loading || catalogLoading || saving || !status.configured"
          @click="handleSyncCatalog"
        >
          {{ syncing ? t('avanfinity.direct.actions.syncing') : t('avanfinity.direct.actions.syncCatalog') }}
        </Button>
        <Button
          v-if="canUpdate"
          type="button"
          size="sm"
          :disabled="saving || loading || syncing"
          @click="handleSave()"
        >
          {{ saving ? t('avanfinity.direct.actions.saving') : t('avanfinity.direct.actions.save') }}
        </Button>
      </div>
    </div>

    <!-- Fail-closed / missing encryption key alerts -->
    <div
      v-if="status.config_source === 'error'"
      class="flex items-start gap-3 rounded-lg border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive"
      role="alert"
    >
      <ShieldAlert class="mt-0.5 h-5 w-5 shrink-0" />
      <p>{{ t('avanfinity.direct.status.loadErrorHint') }}</p>
    </div>
    <div
      v-if="!status.key_ready"
      class="flex items-start gap-3 rounded-lg border border-amber-200 bg-amber-50 p-4 text-sm text-amber-800 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-300"
      role="alert"
    >
      <ShieldAlert class="mt-0.5 h-5 w-5 shrink-0" />
      <p>{{ t('avanfinity.direct.keyNotReady') }}</p>
    </div>

    <!-- Runtime readiness cards -->
    <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
      <div class="rounded-lg border bg-card p-4 space-y-1.5">
        <p class="text-xs font-medium text-muted-foreground">{{ t('avanfinity.direct.status.gatewayLabel') }}</p>
        <div class="flex items-center gap-2">
          <Badge :variant="status.configured ? 'default' : status.gateway_config_invalid ? 'destructive' : 'secondary'">
            {{
              status.configured
                ? t('avanfinity.direct.status.gatewayReady')
                : status.gateway_config_invalid
                  ? t('avanfinity.direct.status.gatewayInvalid')
                  : t('avanfinity.direct.status.gatewayUnconfigured')
            }}
          </Badge>
        </div>
      </div>

      <div class="rounded-lg border bg-card p-4 space-y-1.5">
        <p class="text-xs font-medium text-muted-foreground">{{ t('avanfinity.direct.status.workerLabel') }}</p>
        <div class="flex items-center gap-2">
          <Badge :variant="status.worker_ready ? 'default' : 'secondary'">
            {{ status.worker_ready ? t('avanfinity.direct.status.workerReady') : t('avanfinity.direct.status.workerNotReady') }}
          </Badge>
        </div>
      </div>

      <div class="rounded-lg border bg-card p-4 space-y-1.5">
        <p class="text-xs font-medium text-muted-foreground">{{ t('avanfinity.direct.status.catalogLabel') }}</p>
        <div class="flex items-center gap-2">
          <Badge :variant="!status.catalog_stale && status.catalog_enabled ? 'default' : 'secondary'">
            {{
              !status.catalog_stale
                ? t('avanfinity.direct.status.catalogFresh', { count: status.catalog_options_count })
                : t('avanfinity.direct.status.catalogStale')
            }}
          </Badge>
        </div>
        <p v-if="status.catalog_synced_at" class="text-xs text-muted-foreground">
          {{ t('kafuda.lastSync', { time: formatDate(status.catalog_synced_at) }) }}
        </p>
      </div>

      <div class="rounded-lg border bg-card p-4 space-y-1.5">
        <p class="text-xs font-medium text-muted-foreground">{{ t('avanfinity.direct.status.salesLabel') }}</p>
        <div class="flex items-center gap-2">
          <Badge :variant="!status.sales_block_reason ? 'default' : 'secondary'">
            {{ !status.sales_block_reason ? t('avanfinity.direct.status.salesReady') : t('avanfinity.direct.status.salesBlocked') }}
          </Badge>
        </div>
      </div>
    </div>

    <!-- Sales block reason / ready banner -->
    <div
      v-if="salesBlockMessage"
      role="status"
      class="flex items-start gap-2.5 rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-300"
    >
      <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0" />
      <span>{{ salesBlockMessage }}</span>
    </div>
    <div
      v-else-if="!loading"
      role="status"
      class="flex items-center gap-2.5 rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800 dark:border-emerald-900 dark:bg-emerald-950/40 dark:text-emerald-300"
    >
      <CheckCircle2 class="h-4 w-4 shrink-0" />
      <span>{{ t('avanfinity.direct.status.salesReady') }}</span>
    </div>

    <!-- Section 1: Connection & Credentials -->
    <div class="rounded-lg border bg-card p-6 space-y-5">
      <div class="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h2 class="text-base font-semibold">{{ t('avanfinity.direct.connection.title') }}</h2>
          <p class="mt-1 text-xs text-muted-foreground">{{ t('avanfinity.direct.connection.subtitle') }}</p>
        </div>
        <Badge :variant="status.has_credentials ? 'default' : 'secondary'" class="text-[11px]">
          {{ credentialsBadgeText }}
        </Badge>
      </div>

      <div class="grid gap-5 md:grid-cols-3">
        <div class="space-y-1.5">
          <Label for="avanfinity-api-base-url">{{ t('avanfinity.direct.connection.apiBaseUrl') }}</Label>
          <Input
            id="avanfinity-api-base-url"
            v-model="form.api_base_url"
            :disabled="!canUpdate"
            :placeholder="t('avanfinity.direct.connection.apiBaseUrlPlaceholder')"
          />
          <p class="text-xs text-muted-foreground">{{ t('avanfinity.direct.connection.apiBaseUrlHint') }}</p>
        </div>

        <div class="space-y-1.5">
          <Label for="avanfinity-app-id">{{ t('avanfinity.direct.connection.appId') }}</Label>
          <Input
            id="avanfinity-app-id"
            v-model="form.app_id"
            :disabled="!canUpdate || form.clear_credentials"
            autocomplete="off"
            :placeholder="
              status.has_credentials
                ? t('avanfinity.direct.connection.appIdConfiguredPlaceholder')
                : t('avanfinity.direct.connection.appIdPlaceholder')
            "
          />
        </div>

        <div class="space-y-1.5">
          <Label for="avanfinity-app-secret">{{ t('avanfinity.direct.connection.appSecret') }}</Label>
          <div class="relative">
            <Input
              id="avanfinity-app-secret"
              v-model="form.app_secret"
              :type="showAppSecret ? 'text' : 'password'"
              :disabled="!canUpdate || form.clear_credentials"
              autocomplete="new-password"
              class="pr-10"
              :placeholder="
                status.has_credentials
                  ? t('avanfinity.direct.connection.appSecretConfiguredPlaceholder')
                  : t('avanfinity.direct.connection.appSecretPlaceholder')
              "
            />
            <button
              type="button"
              class="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
              @click="showAppSecret = !showAppSecret"
            >
              <EyeOff v-if="showAppSecret" class="h-4 w-4" />
              <Eye v-else class="h-4 w-4" />
            </button>
          </div>
        </div>
      </div>

      <p class="text-xs text-muted-foreground">{{ t('avanfinity.direct.connection.credentialsHint') }}</p>
      <div v-if="status.has_credentials && canUpdate" class="flex items-center gap-2">
        <Checkbox
          id="avanfinity-clear-credentials"
          :model-value="form.clear_credentials"
          @update:model-value="(val) => { form.clear_credentials = Boolean(val); if (form.clear_credentials) { form.app_id = ''; form.app_secret = '' } }"
        />
        <Label for="avanfinity-clear-credentials" class="text-xs font-normal text-muted-foreground cursor-pointer">
          {{ t('avanfinity.direct.connection.clearCredentials') }}
        </Label>
      </div>
    </div>

    <!-- Section 2: Merchant Policy & Sales Switch -->
    <div class="rounded-lg border bg-card p-6 space-y-5">
      <div>
        <h2 class="text-base font-semibold">{{ t('avanfinity.direct.policy.title') }}</h2>
        <p class="mt-1 text-xs text-muted-foreground">{{ t('avanfinity.direct.policy.subtitle') }}</p>
      </div>

      <div class="grid gap-5 md:grid-cols-2">
        <div class="space-y-1.5">
          <Label for="avanfinity-product-code">{{ t('avanfinity.direct.policy.productCode') }}</Label>
          <Input
            id="avanfinity-product-code"
            v-model="form.product_code"
            :disabled="!canUpdate"
            :placeholder="t('avanfinity.direct.policy.productCodePlaceholder')"
          />
          <p class="text-xs text-muted-foreground">{{ t('avanfinity.direct.policy.productCodeHint') }}</p>
        </div>

        <div class="space-y-1.5">
          <Label for="avanfinity-max-cost-cents">{{ t('avanfinity.direct.policy.maxCostCents') }}</Label>
          <Input
            id="avanfinity-max-cost-cents"
            v-model.number="form.max_cost_cents"
            type="number"
            min="0"
            max="100000000"
            :disabled="!canUpdate"
          />
          <p class="text-xs text-muted-foreground">
            {{ t('avanfinity.direct.policy.maxCostHint', { usd: maxCostUSD }) }}
          </p>
        </div>
      </div>

      <div class="flex flex-col gap-3 rounded-md border bg-muted/30 p-4 lg:flex-row lg:items-center lg:justify-between">
        <div class="space-y-1">
          <h3 id="avanfinity-open-fee-shares-label" class="text-sm font-medium">{{ t('kafuda.config.policy.openFeeShares') }}</h3>
          <p id="avanfinity-open-fee-shares-hint" class="text-xs leading-relaxed text-muted-foreground">
            {{ t('avanfinity.direct.policy.openFeeSharesHint') }}
          </p>
        </div>
        <RadioGroup
          id="avanfinity-open-fee-shares"
          v-model="form.open_fee_shares"
          orientation="horizontal"
          aria-labelledby="avanfinity-open-fee-shares-label"
          aria-describedby="avanfinity-open-fee-shares-hint"
          :disabled="!canUpdate || loading || saving"
          class="shrink-0 grid-cols-3 gap-1.5 sm:flex sm:gap-2"
        >
          <Label v-for="count in [1, 2, 3]" :key="count"
            class="flex flex-col items-center gap-2 rounded-md border px-1 py-2 text-center text-xs sm:flex-row sm:px-3"
            :class="[form.open_fee_shares === count ? 'border-primary bg-primary/5 text-primary' : 'bg-background', canUpdate && 'cursor-pointer']">
            <RadioGroupItem :value="count" />
            {{ t('kafuda.config.policy.openFeeSharesChoice', { count }) }}
          </Label>
        </RadioGroup>
      </div>

      <div class="border-t pt-4">
        <div class="flex items-start justify-between gap-4 rounded-md border p-4">
          <div class="space-y-1">
            <Label class="text-sm font-medium">{{ t('avanfinity.direct.policy.salesEnabled') }}</Label>
            <p class="text-xs text-muted-foreground">{{ t('avanfinity.direct.policy.salesEnabledHint') }}</p>
          </div>
          <Switch v-model="form.sales_enabled" :disabled="!canUpdate" />
        </div>
      </div>
    </div>

    <!-- Upstream Cards Table -->
    <div v-if="cards.length > 0" class="rounded-lg border bg-card p-6 space-y-4">
      <div>
        <h2 class="text-base font-semibold">{{ t('avanfinity.direct.cards.title') }}</h2>
        <p class="mt-1 text-xs text-muted-foreground">{{ t('avanfinity.direct.cards.subtitle') }}</p>
      </div>
      <div class="overflow-x-auto rounded-md border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{{ t('avanfinity.direct.cards.code') }}</TableHead>
              <TableHead>{{ t('avanfinity.direct.cards.name') }}</TableHead>
              <TableHead>{{ t('avanfinity.direct.cards.openFee') }}</TableHead>
              <TableHead>{{ t('avanfinity.direct.cards.rechargeRate') }}</TableHead>
              <TableHead>{{ t('avanfinity.direct.cards.minMaxAmount') }}</TableHead>
              <TableHead>{{ t('avanfinity.direct.cards.status') }}</TableHead>
              <TableHead class="text-right">{{ t('avanfinity.direct.cards.action') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="card in cards" :key="card.product_code">
              <TableCell class="font-mono text-xs">{{ card.product_code }}</TableCell>
              <TableCell>{{ card.name || '-' }}</TableCell>
              <TableCell>{{ formatUSD(card.open_fee) }}</TableCell>
              <TableCell>{{ formatRate(card.recharge_rate) }}</TableCell>
              <TableCell class="font-mono text-xs">{{ formatRange(card) }}</TableCell>
              <TableCell>
                <Badge :variant="card.restricted ? 'destructive' : 'default'">
                  {{ card.restricted ? t('avanfinity.direct.cards.restricted') : t('avanfinity.direct.cards.available') }}
                </Badge>
              </TableCell>
              <TableCell class="text-right">
                <Button
                  type="button"
                  size="sm"
                  :variant="form.product_code === card.product_code ? 'default' : 'outline'"
                  :disabled="!canUpdate || card.restricted"
                  @click="selectCard(card.product_code)"
                >
                  {{
                    form.product_code === card.product_code
                      ? t('avanfinity.direct.actions.selectedCard')
                      : t('avanfinity.direct.actions.useCard')
                  }}
                </Button>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </div>

    <KafudaCatalogSnapshot
      v-if="canReadCatalog"
      show-open-fee-shares
      :title="t('avanfinity.direct.catalogTitle')"
      :catalog="catalog"
      :loading="catalogLoading || loading"
      provider="avanfinity"
      :fee-settings="feeSettings"
      :can-edit-fee="canUpdate"
      :saving="saving"
      :syncing="syncing"
      :error="catalogError"
      @retry="loadCatalog"
      @save-fee="handleSave"
    />

    <!-- Section 3: Collapsible Advanced Settings -->
    <div class="rounded-lg border bg-card p-6 space-y-4">
      <div class="flex items-center justify-between gap-4">
        <div>
          <h2 class="text-base font-semibold">{{ t('avanfinity.direct.advanced.title') }}</h2>
          <p class="mt-1 text-xs text-muted-foreground">{{ t('avanfinity.direct.advanced.subtitle') }}</p>
        </div>
        <Button type="button" variant="ghost" size="sm" @click="showAdvanced = !showAdvanced">
          <ChevronDown v-if="showAdvanced" class="mr-1 h-4 w-4" />
          <ChevronRight v-else class="mr-1 h-4 w-4" />
          {{ showAdvanced ? t('avanfinity.direct.advanced.toggleHide') : t('avanfinity.direct.advanced.toggleShow') }}
        </Button>
      </div>

      <div v-if="showAdvanced" class="space-y-4 border-t pt-4">
        <div class="grid gap-5 md:grid-cols-2">
          <div class="space-y-1.5">
            <Label for="avanfinity-catalog-ttl">{{ t('avanfinity.direct.advanced.catalogTtlSeconds') }}</Label>
            <Input
              id="avanfinity-catalog-ttl"
              v-model.number="form.catalog_ttl_seconds"
              type="number"
              min="10"
              max="86400"
              :disabled="!canUpdate"
            />
            <p class="text-xs text-muted-foreground">{{ t('avanfinity.direct.advanced.catalogTtlHint') }}</p>
          </div>

          <div class="space-y-1.5">
            <Label for="avanfinity-catalog-refresh">{{ t('avanfinity.direct.advanced.catalogRefreshIntervalSeconds') }}</Label>
            <Input
              id="avanfinity-catalog-refresh"
              v-model.number="form.catalog_refresh_interval_seconds"
              type="number"
              min="-1"
              max="86400"
              :disabled="!canUpdate"
            />
            <p class="text-xs text-muted-foreground">{{ t('avanfinity.direct.advanced.catalogRefreshHint') }}</p>
          </div>

          <div class="space-y-1.5">
            <Label for="avanfinity-poll-interval">{{ t('avanfinity.direct.advanced.pollIntervalSeconds') }}</Label>
            <Input
              id="avanfinity-poll-interval"
              v-model.number="form.poll_interval_seconds"
              type="number"
              min="5"
              max="900"
              :disabled="!canUpdate"
            />
            <p class="text-xs text-muted-foreground">{{ t('avanfinity.direct.advanced.pollIntervalHint') }}</p>
          </div>

          <div class="space-y-1.5">
            <Label for="avanfinity-poll-review-after">{{ t('avanfinity.direct.advanced.pollReviewAfterSeconds') }}</Label>
            <Input
              id="avanfinity-poll-review-after"
              v-model.number="form.poll_review_after_seconds"
              type="number"
              min="60"
              max="604800"
              :disabled="!canUpdate"
            />
            <p class="text-xs text-muted-foreground">{{ t('avanfinity.direct.advanced.pollReviewAfterHint') }}</p>
          </div>
        </div>

        <div class="rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-700 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-300">
          {{ t('avanfinity.direct.advanced.workerRestartHint') }}
        </div>
      </div>
    </div>
  </div>
</template>
