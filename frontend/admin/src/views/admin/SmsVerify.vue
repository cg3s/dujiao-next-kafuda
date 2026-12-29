<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, ChevronDown, Eye, EyeOff, Search, Sparkles, X } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useSiteBrandStore } from '@/stores/siteBrand'
import { notifyError, notifySuccess } from '@/utils/notify'
import SmsServiceIcon from '@/components/sms/SmsServiceIcon.vue'
import SmsCountryFlag from '@/components/sms/SmsCountryFlag.vue'
import { DEFAULT_SMS_PATH, normalizeSmsPath } from '../../../../shared/smsRoute'

interface AvailableServiceOption {
  service_code: string
  service_name: string
  featured_key?: string
  min_cost: string
  upstream_currency: string
  min_sale: string
  currency: string
  total_stock: number
  country_count: number
  selected: boolean
}

interface AvailableCountryOption {
  country_code: string
  country_name: string
  total_stock: number
}

interface FeaturedPresetDef {
  key: 'openai' | 'google' | 'claude'
  title: string
  subtitle: string
}

const FEATURED_PRESETS: FeaturedPresetDef[] = [
  { key: 'openai', title: 'OpenAI / ChatGPT', subtitle: 'ChatGPT · Codex · OpenAI API' },
  { key: 'google', title: 'Google / Gmail', subtitle: 'Google · Gmail · YouTube' },
  { key: 'claude', title: 'Claude / Anthropic', subtitle: 'Claude · Anthropic Console' },
]

const { t } = useI18n()
const site = useSiteBrandStore()

const activeTab = ref('config')
const configReady = ref(false)
const saving = ref(false)
const testing = ref(false)
const syncing = ref(false)
const ordersLoading = ref(false)
const refundingId = ref<number | null>(null)
const showApiKey = ref(false)

const supportsTextSecurity =
  typeof CSS !== 'undefined' &&
  typeof CSS.supports === 'function' &&
  CSS.supports('-webkit-text-security', 'disc')

const apiKeyInputType = computed(() => {
  if (showApiKey.value || supportsTextSecurity) return 'text'
  return form.api_key.length > 0 ? 'password' : 'text'
})

const apiKeyMaskedClass = computed(() =>
  !showApiKey.value && supportsTextSecurity ? 'sms-secret-masked' : '',
)

const form = reactive({
  enabled: false,
  storefront_path: DEFAULT_SMS_PATH,
  provider: 'smsman',
  api_base_url: '',
  api_key: '',
  has_api_key: false,
  upstream_currency: 'USD',
  exchange_rate: '7.30',
  currency: 'CNY',
  markup_mode: 'percent' as 'percent' | 'fixed',
  markup_percent: '30.00',
  markup_amount: '0.00',
  min_price: '1.00',
  cancel_min_seconds: 120,
  expire_seconds: 900,
  catalog_refresh_interval_seconds: 300,
  country_allowlist_text: '',
})

const storefrontPath = computed(() => normalizeSmsPath(form.storefront_path))
const storefrontOrigin = computed(() => {
  const url = site.brand?.site_url
  if (url) {
    try {
      const parsed = new URL(url)
      if (parsed.protocol === 'https:' || parsed.protocol === 'http:') return parsed.origin
    } catch {
      // An unset or invalid site URL falls back to the current host.
    }
  }
  return window.location.origin
})

const SERVICE_PAGE_SIZE = 60
const CATALOG_PAGE_SIZE = 60

const selectedServiceCodes = ref<string[]>(['openai', 'google', 'claude'])
const serviceSearch = ref('')
const onlySelectedFilter = ref(false)
const serviceDisplayLimit = ref(SERVICE_PAGE_SIZE)
const catalogDisplayLimit = ref(CATALOG_PAGE_SIZE)

const catalogItems = shallowRef<any[]>([])
const availableServices = shallowRef<AvailableServiceOption[]>([])
const availableCountries = shallowRef<AvailableCountryOption[]>([])
const catalogSyncedAt = ref<string>('')
const orders = shallowRef<any[]>([])
const ordersTotal = ref(0)
const orderStatusFilter = ref('all')

const selectedServiceSet = computed(() => new Set(selectedServiceCodes.value))

watch([serviceSearch, onlySelectedFilter], () => {
  serviceDisplayLimit.value = SERVICE_PAGE_SIZE
})

const splitCSV = (raw: string): string[] =>
  raw
    .split(/[\s,，]+/)
    .map((v) => v.trim().toLowerCase())
    .filter(Boolean)

const defaultEndpointPlaceholder = computed(() => {
  if (form.provider === 'smsman') return 'https://api.sms-man.com/control'
  if (form.provider === 'smsactivate') return 'https://api.sms-activate.ae/stubs/handler_api.php'
  return ''
})

const pricingPreview = computed(() => {
  const rate = Number(form.exchange_rate)
  const markup = Number(form.markup_percent)
  const markupAmt = Number(form.markup_amount)
  const minPrice = Number(form.min_price)
  const safeRate = Number.isFinite(rate) && rate > 0 ? rate : 1
  const safeMarkup = Number.isFinite(markup) && markup >= 0 ? markup : 0
  const safeMarkupAmt = Number.isFinite(markupAmt) && markupAmt >= 0 ? markupAmt : 0
  const safeMin = Number.isFinite(minPrice) && minPrice >= 0 ? minPrice : 0
  const currency = (form.currency || 'CNY').toUpperCase()
  if (form.markup_mode === 'fixed') {
    const computedSale = Math.max(0.5 * safeRate + safeMarkupAmt, safeMin)
    return t('admin.smsVerify.pricingPreviewFixed', {
      upstream: form.upstream_currency || 'USD',
      rate: safeRate.toFixed(2),
      amount: safeMarkupAmt.toFixed(2),
      sale: computedSale.toFixed(2),
      min: safeMin.toFixed(2),
      currency,
    })
  }
  const computedSale = Math.max(0.5 * safeRate * (1 + safeMarkup / 100), safeMin)
  return t('admin.smsVerify.pricingPreview', {
    upstream: form.upstream_currency || 'USD',
    rate: safeRate.toFixed(2),
    markup: safeMarkup.toFixed(0),
    sale: computedSale.toFixed(2),
    min: safeMin.toFixed(2),
    currency,
  })
})

const handleUpstreamCurrencyChange = (nextCurrency: unknown) => {
  const curr = String(nextCurrency || 'USD').toUpperCase()
  form.upstream_currency = curr
  const settle = (form.currency || 'CNY').trim().toUpperCase()
  if (curr === settle) {
    form.exchange_rate = '1.00'
  } else if (curr === 'USD' && settle === 'CNY') {
    form.exchange_rate = '7.30'
  } else if (curr === 'EUR' && settle === 'CNY') {
    form.exchange_rate = '7.90'
  } else if (curr === 'RUB' && settle === 'CNY') {
    form.exchange_rate = '0.08'
  }
}

const featuredServiceMap = computed(() => {
  const map = new Map<string, AvailableServiceOption[]>()
  for (const svc of availableServices.value) {
    if (svc.featured_key) {
      const list = map.get(svc.featured_key) || []
      list.push(svc)
      map.set(svc.featured_key, list)
    }
  }
  return map
})

const featuredCards = computed(() =>
  FEATURED_PRESETS.map((preset) => {
    const matched = featuredServiceMap.value.get(preset.key) || []
    const primary = matched[0] || null
    const codes = matched.length > 0 ? matched.map((m) => m.service_code.toLowerCase()) : [preset.key]
    const totalStock = matched.reduce((sum, item) => sum + Number(item.total_stock || 0), 0)
    const isSelected =
      selectedServiceSet.value.has(preset.key) ||
      codes.some((code) => selectedServiceSet.value.has(code))
    return {
      ...preset,
      matched,
      primary,
      codes,
      totalStock,
      isSelected,
    }
  }),
)

const isServiceChecked = (svc: AvailableServiceOption): boolean => {
  const code = svc.service_code.toLowerCase()
  if (selectedServiceSet.value.has(code)) return true
  if (svc.featured_key && selectedServiceSet.value.has(svc.featured_key)) return true
  return false
}

const toggleFeaturedCard = (key: 'openai' | 'google' | 'claude') => {
  const card = featuredCards.value.find((c) => c.key === key)
  if (!card) return
  const next = new Set(selectedServiceCodes.value.map((c) => c.toLowerCase()))
  if (card.isSelected) {
    next.delete(key)
    card.codes.forEach((code) => next.delete(code))
  } else {
    if (card.matched.length > 0) {
      card.codes.forEach((code) => next.add(code))
      next.delete(key)
    } else {
      next.add(key)
    }
  }
  selectedServiceCodes.value = Array.from(next)
}

const toggleServiceCode = (svc: AvailableServiceOption) => {
  const code = svc.service_code.toLowerCase()
  const next = new Set(selectedServiceCodes.value.map((c) => c.toLowerCase()))
  if (isServiceChecked(svc)) {
    next.delete(code)
    if (svc.featured_key) {
      next.delete(svc.featured_key)
    }
  } else {
    next.add(code)
  }
  selectedServiceCodes.value = Array.from(next)
}

const selectFeaturedOnly = () => {
  const next = new Set<string>()
  for (const card of featuredCards.value) {
    if (card.matched.length > 0) {
      card.codes.forEach((c) => next.add(c))
    } else {
      next.add(card.key)
    }
  }
  selectedServiceCodes.value = Array.from(next)
}

const allowAllServices = () => {
  selectedServiceCodes.value = []
}

const indexedOtherServices = computed(() => {
  const list: Array<{ raw: AvailableServiceOption; codeLower: string; nameLower: string }> = []
  for (const svc of availableServices.value) {
    if (svc.featured_key) continue
    list.push({
      raw: svc,
      codeLower: svc.service_code.toLowerCase(),
      nameLower: svc.service_name.toLowerCase(),
    })
  }
  return list
})

const otherAvailableServices = computed(() => {
  const keyword = serviceSearch.value.trim().toLowerCase()
  const onlySelected = onlySelectedFilter.value
  const selectedSet = selectedServiceSet.value
  const result: AvailableServiceOption[] = []
  for (const entry of indexedOtherServices.value) {
    if (onlySelected && !selectedSet.has(entry.codeLower)) continue
    if (keyword && !entry.nameLower.includes(keyword) && !entry.codeLower.includes(keyword)) continue
    result.push(entry.raw)
  }
  return result
})

const visibleOtherServices = computed(() =>
  otherAvailableServices.value.slice(0, serviceDisplayLimit.value),
)

const hasMoreOtherServices = computed(
  () => otherAvailableServices.value.length > visibleOtherServices.value.length,
)

const loadMoreOtherServices = () => {
  serviceDisplayLimit.value += SERVICE_PAGE_SIZE
}

const visibleCatalogItems = computed(() =>
  catalogItems.value.slice(0, catalogDisplayLimit.value),
)

const hasMoreCatalogItems = computed(
  () => catalogItems.value.length > visibleCatalogItems.value.length,
)

const loadMoreCatalogItems = () => {
  catalogDisplayLimit.value += CATALOG_PAGE_SIZE
}

const countryDropdownOpen = ref(false)
const countrySearch = ref('')

const selectedCountryCodes = computed(() => splitCSV(form.country_allowlist_text))
const selectedCountrySet = computed(() => new Set(selectedCountryCodes.value))

const sortedAvailableCountries = computed(() =>
  [...availableCountries.value].sort((a, b) => {
    const cmp = a.country_name.localeCompare(b.country_name, 'en', { sensitivity: 'base', numeric: true })
    if (cmp !== 0) return cmp
    return a.country_code.localeCompare(b.country_code, 'en', { numeric: true })
  }),
)

const countryLookupMap = computed(() => {
  const map = new Map<string, AvailableCountryOption>()
  for (const c of availableCountries.value) {
    map.set(c.country_code.trim().toLowerCase(), c)
  }
  return map
})

const filteredCountries = computed(() => {
  const keyword = countrySearch.value.trim().toLowerCase()
  if (!keyword) return sortedAvailableCountries.value
  return sortedAvailableCountries.value.filter(
    (c) =>
      c.country_name.toLowerCase().includes(keyword) ||
      c.country_code.toLowerCase().includes(keyword),
  )
})

const selectedCountryBadges = computed(() =>
  selectedCountryCodes.value
    .map((code) => {
      const matched = countryLookupMap.value.get(code)
      return {
        code,
        countryName: matched?.country_name || '',
        label: matched ? `${matched.country_name} (${matched.country_code})` : `ID: ${code}`,
        sortKey: matched ? matched.country_name : code,
      }
    })
    .sort((a, b) => a.sortKey.localeCompare(b.sortKey, 'en', { sensitivity: 'base', numeric: true })),
)

const toggleCountryChip = (code: string) => {
  const normalized = code.trim().toLowerCase()
  if (!normalized) return
  const set = new Set(splitCSV(form.country_allowlist_text))
  if (set.has(normalized)) {
    set.delete(normalized)
  } else {
    set.add(normalized)
  }
  form.country_allowlist_text = Array.from(set).join(', ')
}

const clearCountryAllowlist = () => {
  form.country_allowlist_text = ''
}

const loadConfig = async () => {
  try {
    const res = await adminAPI.getSmsVerifyConfig()
    const d = (res.data?.data || {}) as Record<string, any>
    form.enabled = d.enabled === true
    form.storefront_path = String(d.storefront_path || DEFAULT_SMS_PATH)
    form.provider = String(d.provider || 'smsman')
    form.api_base_url = String(d.api_base_url || '')
    form.api_key = ''
    form.has_api_key = d.has_api_key === true
    form.upstream_currency = String(d.upstream_currency || 'USD').toUpperCase()
    form.exchange_rate = String(d.exchange_rate ?? '7.30')
    form.currency = String(d.currency || 'CNY').toUpperCase()
    form.markup_mode = String(d.markup_mode || '').toLowerCase() === 'fixed' ? 'fixed' : 'percent'
    form.markup_percent = String(d.markup_percent ?? '30.00')
    form.markup_amount = String(d.markup_amount ?? '0.00')
    form.min_price = String(d.min_price ?? '1.00')
    form.cancel_min_seconds = Number(d.cancel_min_seconds || 120)
    form.expire_seconds = Number(d.expire_seconds || 900)
    form.catalog_refresh_interval_seconds =
      d.catalog_refresh_interval_seconds === undefined || d.catalog_refresh_interval_seconds === null
        ? 300
        : Number(d.catalog_refresh_interval_seconds)
    selectedServiceCodes.value = Array.isArray(d.service_allowlist)
      ? d.service_allowlist.map((v: unknown) => String(v).trim().toLowerCase()).filter(Boolean)
      : []
    form.country_allowlist_text = Array.isArray(d.country_allowlist) ? d.country_allowlist.join(', ') : ''
    configReady.value = true
  } catch (err: any) {
    notifyError(err?.message || t('admin.common.operationFailed'))
  }
}

const loadCatalog = async () => {
  try {
    const res = await adminAPI.getSmsVerifyCatalog()
    const d = (res.data?.data || {}) as Record<string, any>
    catalogItems.value = Array.isArray(d.items) ? d.items : []
    availableServices.value = Array.isArray(d.available_services) ? d.available_services : []
    availableCountries.value = Array.isArray(d.available_countries) ? d.available_countries : []
    catalogSyncedAt.value = d.synced_at ? String(d.synced_at) : ''
  } catch {
    catalogItems.value = []
    availableServices.value = []
    availableCountries.value = []
  }
}

const loadOrders = async () => {
  ordersLoading.value = true
  try {
    const params: Record<string, unknown> = { page: 1, page_size: 50 }
    if (orderStatusFilter.value !== 'all') {
      params.status = orderStatusFilter.value
    }
    const res = await adminAPI.getSmsVerifyOrders(params)
    const d = (res.data?.data || {}) as Record<string, any>
    orders.value = Array.isArray(d.items) ? d.items : []
    ordersTotal.value = Number(d.total || 0)
  } catch (err: any) {
    notifyError(err?.message || t('admin.common.operationFailed'))
  } finally {
    ordersLoading.value = false
  }
}

const saveConfig = async () => {
  if (!configReady.value || saving.value) return
  const path = storefrontPath.value
  if (!path) {
    activeTab.value = 'config'
    notifyError(t('admin.smsVerify.storefrontPathInvalid'))
    return
  }
  saving.value = true
  try {
    const payload: Record<string, unknown> = {
      enabled: form.enabled,
      storefront_path: path,
      provider: form.provider,
      api_base_url: form.api_base_url.trim(),
      upstream_currency: form.upstream_currency.trim().toUpperCase() || 'USD',
      exchange_rate: String(form.exchange_rate || '7.30').trim(),
      currency: form.currency.trim().toUpperCase() || 'CNY',
      markup_mode: form.markup_mode,
      markup_percent: String(form.markup_percent || '30').trim(),
      markup_amount: String(form.markup_amount || '0').trim(),
      min_price: String(form.min_price || '1.00').trim(),
      cancel_min_seconds: Number(form.cancel_min_seconds || 120),
      expire_seconds: Number(form.expire_seconds || 900),
      catalog_refresh_interval_seconds: Number.isFinite(Number(form.catalog_refresh_interval_seconds))
        ? Math.trunc(Number(form.catalog_refresh_interval_seconds))
        : 300,
      service_allowlist: selectedServiceCodes.value,
      country_allowlist: splitCSV(form.country_allowlist_text),
    }
    if (form.api_key.trim() !== '') {
      payload.api_key = form.api_key.trim()
    }
    const res = await adminAPI.updateSmsVerifyConfig(payload)
    const d = (res.data?.data || {}) as Record<string, any>
    form.storefront_path = String(d.storefront_path || path)
    form.api_key = ''
    form.has_api_key = d.has_api_key === true
    notifySuccess(t('admin.smsVerify.configSaved'))
    await loadCatalog()
  } catch (err: any) {
    notifyError(err?.message || t('admin.common.operationFailed'))
  } finally {
    saving.value = false
  }
}

const testConnection = async () => {
  testing.value = true
  try {
    const res = await adminAPI.testSmsVerifyConnection()
    const d = (res.data?.data || {}) as Record<string, any>
    const balance = d.balance ?? '-'
    const currency = d.upstream_currency || form.upstream_currency || 'USD'
    notifySuccess(t('admin.smsVerify.testSuccess', { balance, currency }))
  } catch (err: any) {
    notifyError(err?.message || t('admin.smsVerify.testFailed'))
  } finally {
    testing.value = false
  }
}

const syncCatalog = async () => {
  syncing.value = true
  try {
    const res = await adminAPI.syncSmsVerifyCatalog()
    const d = (res.data?.data || {}) as Record<string, any>
    const count = Number(d.count ?? 0)
    const total = Array.isArray(d.available_services) ? d.available_services.length : count
    notifySuccess(t('admin.smsVerify.syncSuccess', { count, total }))
    await loadCatalog()
  } catch (err: any) {
    notifyError(err?.message || t('admin.common.operationFailed'))
  } finally {
    syncing.value = false
  }
}

const manualRefund = async (orderId: number) => {
  refundingId.value = orderId
  try {
    await adminAPI.refundSmsVerifyOrder(orderId, { remark: 'admin_manual_refund' })
    notifySuccess(t('admin.smsVerify.refundSuccess'))
    await loadOrders()
  } catch (err: any) {
    notifyError(err?.message || t('admin.common.operationFailed'))
  } finally {
    refundingId.value = null
  }
}

useAdminQuery({
  tab: queryValue(activeTab, ['config', 'catalog', 'orders']), selected_only: queryValue(onlySelectedFilter, ['1'])
})
useAdminQuery({
  order_status: queryValue(orderStatusFilter, ['waiting_code', 'received', 'refunded', 'cancelled'])
}, loadOrders)

onMounted(() => {
  loadConfig()
  loadCatalog()
  loadOrders()
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <div>
        <h1 class="text-2xl font-semibold">{{ t('admin.smsVerify.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('admin.smsVerify.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button variant="outline" size="sm" :disabled="testing" @click="testConnection">
          {{ testing ? t('admin.common.loading') : t('admin.smsVerify.testConnection') }}
        </Button>
        <Button variant="outline" size="sm" :disabled="syncing" @click="syncCatalog">
          {{ syncing ? t('admin.common.loading') : t('admin.smsVerify.syncCatalog') }}
        </Button>
        <Button size="sm" :disabled="!configReady || saving" @click="saveConfig">
          {{ saving ? t('admin.common.loading') : t('admin.smsVerify.saveConfig') }}
        </Button>
      </div>
    </div>

    <Tabs v-model="activeTab" class="space-y-4">
      <TabsList>
        <TabsTrigger value="config">{{ t('admin.smsVerify.tabs.config') }}</TabsTrigger>
        <TabsTrigger value="catalog">{{ t('admin.smsVerify.tabs.catalog') }} ({{ catalogItems.length }})</TabsTrigger>
        <TabsTrigger value="orders">{{ t('admin.smsVerify.tabs.orders') }} ({{ ordersTotal }})</TabsTrigger>
      </TabsList>

      <TabsContent value="config" class="space-y-5">
        <!-- Provider & Pricing Card -->
        <div class="rounded-xl border border-border bg-card p-6 space-y-5">
          <div class="flex items-center gap-3 rounded-lg border border-border bg-muted/20 px-4 py-3">
            <Switch id="sms-enabled" v-model="form.enabled" />
            <div>
              <Label for="sms-enabled" class="text-sm font-medium">{{ t('admin.smsVerify.enabled') }}</Label>
              <p class="text-xs text-muted-foreground">{{ t('admin.smsVerify.enabledDesc') }}</p>
            </div>
          </div>

          <div class="space-y-2">
            <Label for="sms-storefront-path">{{ t('admin.smsVerify.storefrontPath') }}</Label>
            <div class="flex items-center gap-2">
              <Input
                id="sms-storefront-path"
                v-model="form.storefront_path"
                class="max-w-md font-mono"
                :placeholder="DEFAULT_SMS_PATH"
                autocomplete="off"
                autocapitalize="none"
                :spellcheck="false"
                :disabled="!configReady || saving"
                :aria-invalid="!storefrontPath"
                aria-describedby="sms-path-feedback sms-path-tip"
              />
              <Button
                type="button" variant="outline" class="shrink-0"
                :disabled="!configReady || saving || form.storefront_path === DEFAULT_SMS_PATH"
                @click="form.storefront_path = DEFAULT_SMS_PATH"
              >{{ t('admin.smsVerify.resetStorefrontPath') }}</Button>
            </div>
            <div id="sms-path-feedback" class="text-xs leading-5" aria-live="polite">
              <p v-if="!storefrontPath" class="text-destructive">{{ t('admin.smsVerify.storefrontPathInvalid') }}</p>
              <p v-else-if="configReady" class="flex flex-wrap gap-x-2">
                <span class="text-muted-foreground">{{ t('admin.smsVerify.storefrontPreview') }}</span>
                <code class="break-all select-all">{{ storefrontOrigin }}{{ storefrontPath }}</code>
              </p>
            </div>
            <p id="sms-path-tip" class="text-xs leading-5 text-muted-foreground">{{ t('admin.smsVerify.storefrontPathTip') }}</p>
          </div>

          <div class="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.provider') }}</Label>
              <Select v-model="form.provider">
                <SelectTrigger><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="smsman">{{ t('admin.smsVerify.providerSmsMan') }}</SelectItem>
                  <SelectItem value="smsactivate">{{ t('admin.smsVerify.providerSmsActivate') }}</SelectItem>
                  <SelectItem value="mock">{{ t('admin.smsVerify.providerMock') }}</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.apiBaseUrl') }}</Label>
              <Input
                v-model="form.api_base_url"
                type="text"
                name="sms_verify_api_endpoint"
                data-sms-endpoint-input
                autocomplete="off"
                autocapitalize="off"
                autocorrect="off"
                spellcheck="false"
                data-1p-ignore="true"
                data-lpignore="true"
                data-bwignore="true"
                data-form-type="other"
                :placeholder="defaultEndpointPlaceholder"
              />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.apiKey') }}</Label>
              <div class="relative">
                <Input
                  v-model="form.api_key"
                  :type="apiKeyInputType"
                  name="sms_verify_api_secret_token"
                  data-sms-apikey-input
                  :autocomplete="apiKeyInputType === 'password' ? 'new-password' : 'off'"
                  autocapitalize="off"
                  autocorrect="off"
                  spellcheck="false"
                  data-1p-ignore="true"
                  data-lpignore="true"
                  data-bwignore="true"
                  data-form-type="other"
                  :class="['pr-9 font-mono', apiKeyMaskedClass]"
                  :placeholder="form.has_api_key ? t('admin.smsVerify.apiKeyKeep') : t('admin.smsVerify.apiKeyPlaceholder')"
                />
                <button
                  type="button"
                  tabindex="-1"
                  class="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
                  @click="showApiKey = !showApiKey"
                >
                  <EyeOff v-if="showApiKey" class="h-4 w-4" />
                  <Eye v-else class="h-4 w-4" />
                </button>
              </div>
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.upstreamCurrency') }}</Label>
              <Select :model-value="form.upstream_currency" @update:model-value="handleUpstreamCurrencyChange">
                <SelectTrigger><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="USD">USD ($)</SelectItem>
                  <SelectItem value="RUB">RUB (₽)</SelectItem>
                  <SelectItem value="EUR">EUR (€)</SelectItem>
                  <SelectItem value="CNY">CNY (¥)</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.exchangeRate') }}</Label>
              <Input v-model="form.exchange_rate" placeholder="7.30" class="font-mono" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.currency') }}</Label>
              <Input v-model="form.currency" placeholder="CNY" />
            </div>
            <div class="space-y-1.5">
              <div class="flex items-center justify-between gap-2">
                <Label class="text-xs text-muted-foreground">
                  {{
                    form.markup_mode === 'fixed'
                      ? t('admin.smsVerify.markupAmount', { currency: (form.currency || 'CNY').toUpperCase() })
                      : t('admin.smsVerify.markupPercent')
                  }}
                </Label>
                <div class="inline-flex shrink-0 rounded-md border border-border bg-muted/40 p-0.5 text-[11px]">
                  <button
                    type="button"
                    data-markup-mode="percent"
                    class="rounded-sm px-2 py-0.5 transition-colors"
                    :class="form.markup_mode === 'percent' ? 'bg-background font-medium text-foreground shadow-xs' : 'text-muted-foreground hover:text-foreground'"
                    @click="form.markup_mode = 'percent'"
                  >
                    {{ t('admin.smsVerify.markupModePercent') }}
                  </button>
                  <button
                    type="button"
                    data-markup-mode="fixed"
                    class="rounded-sm px-2 py-0.5 transition-colors"
                    :class="form.markup_mode === 'fixed' ? 'bg-background font-medium text-foreground shadow-xs' : 'text-muted-foreground hover:text-foreground'"
                    @click="form.markup_mode = 'fixed'"
                  >
                    {{ t('admin.smsVerify.markupModeFixed') }}
                  </button>
                </div>
              </div>
              <Input
                v-if="form.markup_mode === 'fixed'"
                v-model="form.markup_amount"
                data-markup-amount-input
                placeholder="2.00"
                class="font-mono"
              />
              <Input
                v-else
                v-model="form.markup_percent"
                data-markup-percent-input
                placeholder="30.00"
                class="font-mono"
              />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.minPrice') }}</Label>
              <Input v-model="form.min_price" placeholder="1.00" class="font-mono" />
            </div>
            <div class="grid grid-cols-3 gap-3">
              <div class="space-y-1.5">
                <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.cancelMinSeconds') }}</Label>
                <Input v-model.number="form.cancel_min_seconds" type="number" min="30" max="600" />
              </div>
              <div class="space-y-1.5">
                <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.expireSeconds') }}</Label>
                <Input v-model.number="form.expire_seconds" type="number" min="180" max="3600" />
              </div>
              <div class="space-y-1.5">
                <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.catalogRefreshIntervalSeconds') }}</Label>
                <Input
                  v-model.number="form.catalog_refresh_interval_seconds"
                  type="number"
                  min="-1"
                  max="86400"
                  :title="t('admin.smsVerify.catalogRefreshIntervalHint')"
                />
              </div>
            </div>
          </div>

          <div class="rounded-lg border border-primary/20 bg-primary/5 px-4 py-2.5 text-xs font-mono text-foreground">
            {{ pricingPreview }}
          </div>
        </div>

        <!-- Visual Service Checkbox Selector Card -->
        <div class="rounded-xl border border-border bg-card p-6 space-y-5">
          <div class="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
            <div>
              <div class="flex items-center gap-2">
                <h2 class="text-base font-semibold">{{ t('admin.smsVerify.servicePickerTitle') }}</h2>
                <span class="rounded-full border border-border bg-muted/50 px-2.5 py-0.5 text-xs font-medium text-foreground">
                  {{
                    selectedServiceCodes.length > 0
                      ? t('admin.smsVerify.servicePickerSelectedCount', { count: selectedServiceCodes.length })
                      : t('admin.smsVerify.servicePickerAllOpen')
                  }}
                </span>
              </div>
              <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.smsVerify.servicePickerSubtitle') }}</p>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <Button type="button" size="sm" variant="secondary" @click="selectFeaturedOnly">
                <Sparkles class="mr-1.5 h-3.5 w-3.5 text-primary" />
                {{ t('admin.smsVerify.servicePickerPresetFeatured') }}
              </Button>
              <Button type="button" size="sm" variant="outline" @click="allowAllServices">
                {{ t('admin.smsVerify.servicePickerAllowAll') }}
              </Button>
            </div>
          </div>

          <!-- Featured Core Services: OpenAI, Google, Claude -->
          <div class="space-y-2.5">
            <div class="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
              {{ t('admin.smsVerify.servicePickerFeaturedTitle') }}
            </div>
            <div class="grid grid-cols-1 gap-3 md:grid-cols-3">
              <div
                v-for="card in featuredCards"
                :key="card.key"
                role="button"
                tabindex="0"
                class="flex cursor-pointer items-start gap-3 rounded-xl border p-4 transition-colors"
                :class="card.isSelected ? 'border-primary bg-primary/5' : 'border-border bg-background hover:border-primary/40'"
                @click="toggleFeaturedCard(card.key)"
                @keydown.enter.prevent="toggleFeaturedCard(card.key)"
                @keydown.space.prevent="toggleFeaturedCard(card.key)"
              >
                <Checkbox
                  :model-value="card.isSelected"
                  class="mt-1.5"
                  @click.stop
                  @update:model-value="() => toggleFeaturedCard(card.key)"
                />
                <SmsServiceIcon
                  :service-name="card.title"
                  :service-code="card.primary?.service_code || card.key"
                  :featured-key="card.key"
                  size="md"
                  class="mt-0.5"
                />
                <div class="min-w-0 flex-1 space-y-1">
                  <div class="flex items-center justify-between gap-2">
                    <span class="truncate text-sm font-semibold text-foreground">{{ card.title }}</span>
                    <span class="shrink-0 rounded-full bg-primary/10 px-2 py-0.5 text-[10px] font-semibold text-primary">
                      {{ t('admin.smsVerify.featuredBadge') }}
                    </span>
                  </div>
                  <div class="text-xs text-muted-foreground">{{ card.subtitle }}</div>
                  <div v-if="card.primary" class="flex flex-wrap items-center gap-x-3 gap-y-0.5 pt-1 text-[11px] font-mono">
                    <span class="text-foreground">{{ card.primary.min_sale }} {{ card.primary.currency }}+</span>
                    <span class="text-muted-foreground">({{ card.primary.min_cost }} {{ card.primary.upstream_currency }})</span>
                    <span class="text-muted-foreground">{{ t('admin.smsVerify.stockLabel', { count: card.totalStock }) }}</span>
                  </div>
                  <div v-else class="pt-1 text-[11px] text-muted-foreground">
                    {{ t('admin.smsVerify.servicePickerPresetPending') }}
                  </div>
                </div>
              </div>
            </div>
          </div>

          <!-- Other Upstream Services (Checkboxes) -->
          <div class="space-y-3 border-t border-border pt-4">
            <div class="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
              <div class="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
                {{ t('admin.smsVerify.servicePickerOtherTitle') }}
                <span v-if="availableServices.length > 0" class="ml-1 font-mono">({{ otherAvailableServices.length }})</span>
              </div>
              <div v-if="availableServices.length > 0" class="flex flex-wrap items-center gap-3">
                <div class="relative w-full sm:w-64">
                  <Search class="pointer-events-none absolute left-2.5 top-2.5 h-3.5 w-3.5 text-muted-foreground" />
                  <Input
                    v-model="serviceSearch"
                    class="h-8 pl-8 text-xs"
                    :placeholder="t('admin.smsVerify.servicePickerSearch')"
                  />
                </div>
                <label class="flex items-center gap-1.5 text-xs text-muted-foreground cursor-pointer select-none">
                  <Checkbox v-model="onlySelectedFilter" />
                  <span>{{ t('admin.smsVerify.servicePickerOnlySelected') }}</span>
                </label>
              </div>
            </div>

            <div
              v-if="availableServices.length === 0"
              class="rounded-lg border border-dashed border-border bg-muted/20 px-4 py-6 text-center text-xs text-muted-foreground"
            >
              {{ t('admin.smsVerify.servicePickerNeedSync') }}
            </div>
            <div
              v-else-if="otherAvailableServices.length === 0"
              class="rounded-lg border border-dashed border-border px-4 py-6 text-center text-xs text-muted-foreground"
            >
              {{ t('admin.smsVerify.servicePickerNoMatch') }}
            </div>
            <div v-else class="space-y-3">
              <div class="grid max-h-[360px] grid-cols-1 gap-2 overflow-y-auto pr-1 sm:grid-cols-2 lg:grid-cols-3">
                <button
                  v-for="svc in visibleOtherServices"
                  :key="svc.service_code"
                  type="button"
                  role="checkbox"
                  :aria-checked="isServiceChecked(svc)"
                  data-service-option
                  class="flex cursor-pointer items-center gap-2.5 rounded-lg border px-3 py-2.5 text-left transition-colors"
                  :class="isServiceChecked(svc) ? 'border-primary bg-primary/5' : 'border-border bg-background hover:border-primary/40'"
                  @click="toggleServiceCode(svc)"
                >
                  <span
                    class="flex h-4 w-4 shrink-0 items-center justify-center rounded-sm border transition-colors"
                    :class="isServiceChecked(svc) ? 'border-primary bg-primary text-primary-foreground' : 'border-input bg-background'"
                  >
                    <Check v-if="isServiceChecked(svc)" class="h-3 w-3" />
                  </span>
                  <SmsServiceIcon
                    :service-name="svc.service_name"
                    :service-code="svc.service_code"
                    :featured-key="svc.featured_key"
                    size="sm"
                  />
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center justify-between gap-2">
                      <span class="truncate text-xs font-medium text-foreground">{{ svc.service_name }}</span>
                      <span class="shrink-0 font-mono text-[11px] font-semibold text-primary">{{ svc.min_sale }} {{ svc.currency }}</span>
                    </div>
                    <div class="flex items-center justify-between gap-2 text-[11px] text-muted-foreground font-mono">
                      <span class="truncate">ID: {{ svc.service_code }}</span>
                      <span class="shrink-0">{{ t('admin.smsVerify.stockLabel', { count: svc.total_stock }) }}</span>
                    </div>
                  </div>
                </button>
              </div>
              <div v-if="hasMoreOtherServices" class="flex justify-center">
                <Button type="button" size="sm" variant="outline" data-load-more-services @click="loadMoreOtherServices">
                  {{ t('admin.smsVerify.servicePickerLoadMore', { shown: visibleOtherServices.length, total: otherAvailableServices.length }) }}
                </Button>
              </div>
            </div>
          </div>

          <!-- Country Allowlist (A-Z Searchable Dropdown + Synced ID Input) -->
          <div class="space-y-2.5 border-t border-border pt-4">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.countryAllowlist') }}</Label>
                <span class="rounded-full border border-border bg-muted/50 px-2 py-0.5 text-[11px] font-medium text-foreground">
                  {{
                    selectedCountryCodes.length > 0
                      ? t('admin.smsVerify.countryPickerSelectedCount', { count: selectedCountryCodes.length })
                      : t('admin.smsVerify.countryPickerAllOpen')
                  }}
                </span>
              </div>
              <Button
                v-if="selectedCountryCodes.length > 0"
                type="button"
                size="sm"
                variant="ghost"
                class="h-7 px-2 text-xs text-muted-foreground hover:text-foreground"
                @click="clearCountryAllowlist"
              >
                {{ t('admin.smsVerify.countryPickerClear') }}
              </Button>
            </div>

            <div class="grid grid-cols-1 gap-2.5 lg:grid-cols-[1fr_260px]">
              <Popover v-model:open="countryDropdownOpen">
                <PopoverTrigger as-child>
                  <button
                    type="button"
                    role="combobox"
                    data-country-picker-trigger
                    :aria-expanded="countryDropdownOpen"
                    class="flex min-h-9 w-full items-center justify-between gap-2 rounded-md border border-input bg-background px-3 py-1.5 text-left text-xs shadow-xs transition-colors hover:border-primary/40 focus:outline-none focus:ring-1 focus:ring-ring"
                  >
                    <div class="flex min-w-0 flex-1 flex-wrap items-center gap-1.5">
                      <template v-if="selectedCountryBadges.length > 0">
                        <Badge
                          v-for="item in selectedCountryBadges"
                          :key="item.code"
                          variant="secondary"
                          class="h-5 gap-1 rounded-sm px-1.5 text-[11px] font-normal"
                        >
                          <SmsCountryFlag
                            :country-name="item.countryName"
                            :country-code="item.code"
                            size="xs"
                          />
                          <span class="max-w-[160px] truncate">{{ item.label }}</span>
                          <span
                            role="button"
                            tabindex="0"
                            class="inline-flex cursor-pointer items-center rounded-full hover:text-destructive"
                            @click.stop="toggleCountryChip(item.code)"
                            @keydown.enter.stop.prevent="toggleCountryChip(item.code)"
                          >
                            <X class="h-3 w-3" />
                          </span>
                        </Badge>
                      </template>
                      <span v-else class="truncate text-muted-foreground">
                        {{ t('admin.smsVerify.countryPickerPlaceholder') }}
                      </span>
                    </div>
                    <ChevronDown class="h-4 w-4 shrink-0 opacity-60 transition-transform" :class="{ 'rotate-180': countryDropdownOpen }" />
                  </button>
                </PopoverTrigger>
                <PopoverContent class="w-[--reka-popover-trigger-width] min-w-[300px] p-0" align="start">
                  <div class="flex items-center gap-2 border-b border-border px-2.5 py-2">
                    <Search class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                    <input
                      v-model="countrySearch"
                      type="text"
                      class="w-full bg-transparent text-xs text-foreground placeholder:text-muted-foreground focus:outline-none"
                      :placeholder="t('admin.smsVerify.countryPickerSearch')"
                    />
                    <span v-if="availableCountries.length > 0" class="shrink-0 font-mono text-[11px] text-muted-foreground">
                      {{ t('admin.smsVerify.countryPickerTotal', { shown: filteredCountries.length, total: availableCountries.length }) }}
                    </span>
                  </div>
                  <div class="max-h-72 overflow-y-auto p-1">
                    <div
                      v-if="availableCountries.length === 0"
                      class="px-3 py-6 text-center text-xs text-muted-foreground"
                    >
                      {{ t('admin.smsVerify.countryPickerNeedSync') }}
                    </div>
                    <div
                      v-else-if="filteredCountries.length === 0"
                      class="px-3 py-6 text-center text-xs text-muted-foreground"
                    >
                      {{ t('admin.smsVerify.countryPickerNoMatch') }}
                    </div>
                    <button
                      v-for="country in filteredCountries"
                      :key="country.country_code"
                      type="button"
                      data-country-option
                      class="flex w-full items-center justify-between gap-2 rounded-sm px-2 py-1.5 text-left text-xs transition-colors hover:bg-accent hover:text-accent-foreground"
                      :class="selectedCountrySet.has(country.country_code.toLowerCase()) ? 'bg-primary/10 font-medium text-primary' : 'text-foreground'"
                      @click="toggleCountryChip(country.country_code)"
                    >
                      <span class="flex min-w-0 items-center gap-2">
                        <span class="flex h-3.5 w-3.5 shrink-0 items-center justify-center">
                          <Check v-if="selectedCountrySet.has(country.country_code.toLowerCase())" class="h-3.5 w-3.5 text-primary" />
                        </span>
                        <SmsCountryFlag
                          :country-name="country.country_name"
                          :country-code="country.country_code"
                          size="sm"
                        />
                        <span class="truncate">{{ country.country_name }}</span>
                        <span class="shrink-0 font-mono text-[11px] text-muted-foreground">({{ country.country_code }})</span>
                      </span>
                      <span class="shrink-0 font-mono text-[11px] text-muted-foreground">
                        {{ t('admin.smsVerify.stockLabel', { count: country.total_stock }) }}
                      </span>
                    </button>
                  </div>
                </PopoverContent>
              </Popover>

              <Input
                v-model="form.country_allowlist_text"
                :placeholder="t('admin.smsVerify.countryPickerManualPlaceholder')"
                class="font-mono text-xs"
              />
            </div>
          </div>
        </div>
      </TabsContent>

      <TabsContent value="catalog">
        <div class="rounded-xl border border-border bg-card p-6 space-y-4">
          <div class="flex items-center justify-between text-xs text-muted-foreground">
            <span>{{ t('admin.smsVerify.catalogHint') }}</span>
            <span v-if="catalogSyncedAt">{{ catalogSyncedAt }}</span>
          </div>
          <div v-if="catalogItems.length === 0" class="py-10 text-center text-xs text-muted-foreground">
            {{ t('admin.smsVerify.catalogEmpty') }}
          </div>
          <Table v-else>
            <TableHeader>
              <TableRow>
                <TableHead>{{ t('admin.smsVerify.colService') }}</TableHead>
                <TableHead>{{ t('admin.smsVerify.colCountries') }}</TableHead>
                <TableHead>{{ t('admin.smsVerify.colMinCost') }}</TableHead>
                <TableHead>{{ t('admin.smsVerify.colMinPrice') }}</TableHead>
                <TableHead>{{ t('admin.smsVerify.colStock') }}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="svc in visibleCatalogItems" :key="svc.service_code">
                <TableCell class="font-medium">
                  <span class="inline-flex items-center gap-2">
                    <SmsServiceIcon
                      :service-name="svc.service_name"
                      :service-code="svc.service_code"
                      :featured-key="svc.featured_key"
                      size="sm"
                    />
                    <span>{{ svc.service_name }}</span>
                    <span v-if="svc.featured_key" class="rounded-full bg-primary/10 px-1.5 py-0.5 text-[10px] font-semibold text-primary">
                      {{ t('admin.smsVerify.featuredBadge') }}
                    </span>
                    <span class="text-xs font-mono text-muted-foreground">({{ svc.service_code }})</span>
                  </span>
                </TableCell>
                <TableCell>{{ svc.country_count ?? svc.countries?.length ?? 0 }}</TableCell>
                <TableCell class="font-mono text-xs text-muted-foreground">
                  <template v-if="svc.min_cost || svc.countries?.[0]?.cost_amount">
                    {{ svc.min_cost || svc.countries?.[0]?.cost_amount }} {{ svc.upstream_currency || svc.countries?.[0]?.upstream_currency || form.upstream_currency }}
                  </template>
                  <template v-else>-</template>
                </TableCell>
                <TableCell class="font-mono font-semibold text-primary">{{ svc.min_price }} {{ svc.currency }}</TableCell>
                <TableCell class="font-mono">{{ svc.total_stock }}</TableCell>
              </TableRow>
            </TableBody>
          </Table>
          <div v-if="hasMoreCatalogItems" class="flex justify-center pt-2">
            <Button type="button" size="sm" variant="outline" @click="loadMoreCatalogItems">
              {{ t('admin.smsVerify.catalogLoadMore', { shown: visibleCatalogItems.length, total: catalogItems.length }) }}
            </Button>
          </div>
        </div>
      </TabsContent>

      <TabsContent value="orders">
        <div class="rounded-xl border border-border bg-card p-6 space-y-4">
          <div class="flex items-center justify-between gap-2">
            <Select v-model="orderStatusFilter" @update:model-value="loadOrders">
              <SelectTrigger class="w-48"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="all">{{ t('admin.common.all') }}</SelectItem>
                <SelectItem value="waiting_code">waiting_code</SelectItem>
                <SelectItem value="received">received</SelectItem>
                <SelectItem value="refunded">refunded</SelectItem>
                <SelectItem value="cancelled">cancelled</SelectItem>
              </SelectContent>
            </Select>
            <Button variant="outline" size="sm" :disabled="ordersLoading" @click="loadOrders">
              {{ t('admin.common.refresh') }}
            </Button>
          </div>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Order No</TableHead>
                <TableHead>User</TableHead>
                <TableHead>{{ t('admin.smsVerify.colService') }}</TableHead>
                <TableHead>{{ t('admin.smsVerify.colPhone') }}</TableHead>
                <TableHead>{{ t('admin.smsVerify.colCode') }}</TableHead>
                <TableHead>{{ t('admin.smsVerify.colPrice') }}</TableHead>
                <TableHead>{{ t('admin.smsVerify.colStatus') }}</TableHead>
                <TableHead class="text-right">{{ t('admin.common.actions') }}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="ord in orders" :key="ord.id">
                <TableCell class="font-mono text-xs">{{ ord.order_no }}</TableCell>
                <TableCell class="font-mono text-xs">#{{ ord.user_id }}</TableCell>
                <TableCell class="text-xs">
                  <div class="flex items-center gap-1.5">
                    <SmsServiceIcon
                      :service-name="ord.service_name"
                      :service-code="ord.service_code"
                      size="xs"
                    />
                    <span>{{ ord.service_name }}</span>
                    <span class="text-muted-foreground">/</span>
                    <SmsCountryFlag
                      :country-name="ord.country_name"
                      :country-code="ord.country_code"
                      size="xs"
                    />
                    <span>{{ ord.country_name }}</span>
                  </div>
                </TableCell>
                <TableCell class="font-mono text-xs">{{ ord.phone_number || '-' }}</TableCell>
                <TableCell class="font-mono text-xs font-semibold text-emerald-600">{{ ord.sms_code || '-' }}</TableCell>
                <TableCell class="font-mono text-xs">
                  <div>{{ ord.sale_amount }} {{ ord.currency }}</div>
                  <div
                    v-if="ord.coupon_code && Number(ord.coupon_discount || 0) > 0"
                    class="mt-0.5 flex flex-wrap items-center gap-1 text-[11px] text-emerald-600 dark:text-emerald-400"
                  >
                    <span>{{ ord.coupon_code }} (-{{ ord.coupon_discount }})</span>
                    <span v-if="ord.original_amount" class="text-muted-foreground line-through">
                      {{ ord.original_amount }}
                    </span>
                  </div>
                </TableCell>
                <TableCell class="text-xs">{{ ord.status }}</TableCell>
                <TableCell class="text-right">
                  <Button
                    v-if="ord.status !== 'refunded' && ord.status !== 'received'"
                    size="sm"
                    variant="outline"
                    :disabled="refundingId === ord.id"
                    @click="manualRefund(ord.id)"
                  >
                    {{ t('admin.smsVerify.manualRefund') }}
                  </Button>
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </div>
      </TabsContent>
    </Tabs>
  </div>
</template>

<style scoped>
.sms-secret-masked {
  -webkit-text-security: disc;
}
</style>
