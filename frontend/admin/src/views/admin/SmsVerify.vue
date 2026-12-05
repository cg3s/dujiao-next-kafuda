<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { notifyError, notifySuccess } from '@/utils/notify'

const { t } = useI18n()

const activeTab = ref('config')
const loading = ref(false)
const saving = ref(false)
const testing = ref(false)
const syncing = ref(false)
const ordersLoading = ref(false)
const refundingId = ref<number | null>(null)

const form = reactive({
  enabled: false,
  provider: 'smsactivate',
  api_base_url: '',
  api_key: '',
  has_api_key: false,
  currency: 'CNY',
  markup_percent: '30.00',
  min_price: '1.00',
  cancel_min_seconds: 120,
  expire_seconds: 900,
  service_allowlist_text: '',
  country_allowlist_text: '',
})

const catalogItems = ref<any[]>([])
const catalogSyncedAt = ref<string>('')
const orders = ref<any[]>([])
const ordersTotal = ref(0)
const orderStatusFilter = ref('all')

const splitCSV = (raw: string): string[] =>
  raw
    .split(/[\s,，]+/)
    .map((v) => v.trim())
    .filter(Boolean)

const loadConfig = async () => {
  loading.value = true
  try {
    const res = await adminAPI.getSmsVerifyConfig()
    const d = (res.data?.data || {}) as Record<string, any>
    form.enabled = d.enabled === true
    form.provider = String(d.provider || 'smsactivate')
    form.api_base_url = String(d.api_base_url || '')
    form.api_key = ''
    form.has_api_key = d.has_api_key === true
    form.currency = String(d.currency || 'CNY')
    form.markup_percent = String(d.markup_percent ?? '30.00')
    form.min_price = String(d.min_price ?? '1.00')
    form.cancel_min_seconds = Number(d.cancel_min_seconds || 120)
    form.expire_seconds = Number(d.expire_seconds || 900)
    form.service_allowlist_text = Array.isArray(d.service_allowlist) ? d.service_allowlist.join(', ') : ''
    form.country_allowlist_text = Array.isArray(d.country_allowlist) ? d.country_allowlist.join(', ') : ''
  } catch (err: any) {
    notifyError(err?.message || t('admin.common.operationFailed'))
  } finally {
    loading.value = false
  }
}

const loadCatalog = async () => {
  try {
    const res = await adminAPI.getSmsVerifyCatalog()
    const d = (res.data?.data || {}) as Record<string, any>
    catalogItems.value = Array.isArray(d.items) ? d.items : []
    catalogSyncedAt.value = d.synced_at ? String(d.synced_at) : ''
  } catch {
    catalogItems.value = []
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
  saving.value = true
  try {
    const payload: Record<string, unknown> = {
      enabled: form.enabled,
      provider: form.provider,
      api_base_url: form.api_base_url.trim(),
      currency: form.currency.trim().toUpperCase() || 'CNY',
      markup_percent: String(form.markup_percent || '30'),
      min_price: String(form.min_price || '1.00'),
      cancel_min_seconds: Number(form.cancel_min_seconds || 120),
      expire_seconds: Number(form.expire_seconds || 900),
      service_allowlist: splitCSV(form.service_allowlist_text),
      country_allowlist: splitCSV(form.country_allowlist_text),
    }
    if (form.api_key.trim() !== '') {
      payload.api_key = form.api_key.trim()
    }
    const res = await adminAPI.updateSmsVerifyConfig(payload)
    const d = (res.data?.data || {}) as Record<string, any>
    form.api_key = ''
    form.has_api_key = d.has_api_key === true
    notifySuccess(t('admin.smsVerify.configSaved'))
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
    const balance = res.data?.data?.balance ?? '-'
    notifySuccess(t('admin.smsVerify.testSuccess', { balance }))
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
    const count = res.data?.data?.count ?? 0
    notifySuccess(t('admin.smsVerify.syncSuccess', { count }))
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
        <Button size="sm" :disabled="saving" @click="saveConfig">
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

      <TabsContent value="config" class="space-y-4">
        <div class="rounded-xl border border-border bg-card p-6 space-y-5">
          <div class="flex items-center gap-3 rounded-lg border border-border bg-muted/20 px-4 py-3">
            <Switch id="sms-enabled" v-model="form.enabled" />
            <div>
              <Label for="sms-enabled" class="text-sm font-medium">{{ t('admin.smsVerify.enabled') }}</Label>
              <p class="text-xs text-muted-foreground">{{ t('admin.smsVerify.enabledDesc') }}</p>
            </div>
          </div>

          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.provider') }}</Label>
              <Select v-model="form.provider">
                <SelectTrigger><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="smsactivate">SMS-Activate Compatible HTTP API</SelectItem>
                  <SelectItem value="mock">Mock / Demo Provider</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.apiBaseUrl') }}</Label>
              <Input v-model="form.api_base_url" placeholder="https://api.sms-activate.ae/stubs/handler_api.php" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.apiKey') }}</Label>
              <Input v-model="form.api_key" type="password" :placeholder="form.has_api_key ? t('admin.smsVerify.apiKeyKeep') : t('admin.smsVerify.apiKeyPlaceholder')" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.currency') }}</Label>
              <Input v-model="form.currency" placeholder="CNY" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.markupPercent') }}</Label>
              <Input v-model="form.markup_percent" placeholder="30.00" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.minPrice') }}</Label>
              <Input v-model="form.min_price" placeholder="1.00" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.cancelMinSeconds') }}</Label>
              <Input v-model.number="form.cancel_min_seconds" type="number" min="30" max="600" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.expireSeconds') }}</Label>
              <Input v-model.number="form.expire_seconds" type="number" min="180" max="3600" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.serviceAllowlist') }}</Label>
              <Input v-model="form.service_allowlist_text" placeholder="dr, tg, go, acl" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.smsVerify.countryAllowlist') }}</Label>
              <Input v-model="form.country_allowlist_text" placeholder="187, 16, 182" />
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
                <TableHead>{{ t('admin.smsVerify.colMinPrice') }}</TableHead>
                <TableHead>{{ t('admin.smsVerify.colStock') }}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="svc in catalogItems" :key="svc.service_code">
                <TableCell class="font-medium">{{ svc.service_name }} <span class="text-xs text-muted-foreground">({{ svc.service_code }})</span></TableCell>
                <TableCell>{{ svc.countries?.length || 0 }}</TableCell>
                <TableCell class="font-mono">{{ svc.min_price }} {{ svc.currency }}</TableCell>
                <TableCell class="font-mono">{{ svc.total_stock }}</TableCell>
              </TableRow>
            </TableBody>
          </Table>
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
                <TableCell class="text-xs">{{ ord.service_name }} / {{ ord.country_name }}</TableCell>
                <TableCell class="font-mono text-xs">{{ ord.phone_number || '-' }}</TableCell>
                <TableCell class="font-mono text-xs font-semibold text-emerald-600">{{ ord.sms_code || '-' }}</TableCell>
                <TableCell class="font-mono text-xs">{{ ord.sale_amount }} {{ ord.currency }}</TableCell>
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
