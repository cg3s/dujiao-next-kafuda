<script setup lang="ts">
import { queryPagination, queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ArrowLeft,
  Building2,
  Globe,
  Plus,
  Send,
  ShieldAlert,
  Tag,
  Ticket,
  Trash2,
  Upload,
  Edit3,
  RefreshCw,
} from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import type {
  AdminEnterprise,
  AdminEnterpriseCouponGrant,
  AdminEnterpriseCouponRule,
  AdminEnterpriseDomain,
  AdminEnterpriseProductPrice,
  AdminEnterpriseVerification,
  AdminProduct,
} from '@/api/types'
import { useAdminAuthStore } from '@/stores/auth'
import IdCell from '@/components/IdCell.vue'
import ListPagination from '@/components/ListPagination.vue'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Dialog, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDate, getLocalizedText } from '@/utils/format'
import { getImageUrl } from '@/utils/image'
import { notifyError, notifySuccess } from '@/utils/notify'
import { confirmAction } from '@/utils/confirm'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const authStore = useAdminAuthStore()

const enterpriseId = computed(() => Number(route.params.id))
const supportedLocales = ['zh-CN', 'zh-TW', 'en-US'] as const

const canViewVerifications = computed(() => authStore.hasPermission('GET:/admin/enterprise-verifications'))
const canRevokeVerifications = computed(() => authStore.hasPermission('POST:/admin/enterprise-verifications/:id/revoke'))

type DetailTab = 'domains' | 'prices' | 'coupons' | 'audit'
const activeTab = ref<DetailTab>('domains')
const loading = ref(true)
const enterprise = ref<AdminEnterprise | null>(null)
const domains = ref<AdminEnterpriseDomain[]>([])
const prices = ref<AdminEnterpriseProductPrice[]>([])
const couponRules = ref<AdminEnterpriseCouponRule[]>([])
const verifications = ref<AdminEnterpriseVerification[]>([])
const verificationsPage = ref({ page: 1, page_size: 20, total: 0, total_page: 1 })
const grants = ref<AdminEnterpriseCouponGrant[]>([])
const grantsPage = ref({ page: 1, page_size: 20, total: 0, total_page: 1 })

// Domain forms
const singleDomain = reactive({
  domain: '',
  match_mode: 'exact' as 'exact' | 'include_subdomains',
  note: '',
})
const addingDomain = ref(false)
const showBatchDomainModal = ref(false)
const batchDomainForm = reactive({
  raw_text: '',
  match_mode: 'exact' as 'exact' | 'include_subdomains',
  note: '',
})
const batchImporting = ref(false)
const batchResult = ref<{ created: AdminEnterpriseDomain[]; failed: Array<{ raw: string; domain: string; reason: string }> } | null>(null)

// Price Modal
const showPriceModal = ref(false)
const savingPrice = ref(false)
const productOptions = ref<AdminProduct[]>([])
const priceForm = reactive({
  product_id: '',
  sku_id: '0',
  mode: 'fixed' as 'fixed' | 'rate',
  price_amount: 0,
  discount_rate: 90,
  starts_at: '',
  ends_at: '',
  is_active: true,
})

const selectedProductSKUs = computed(() => {
  const pid = Number(priceForm.product_id)
  if (!pid) return []
  const found = productOptions.value.find((p) => p.id === pid)
  return found?.skus || []
})

// Coupon Rule Modal
const showRuleModal = ref(false)
const savingRule = ref(false)
const editingRuleId = ref<number | null>(null)
const grantingRuleId = ref<number | null>(null)
const ruleForm = reactive({
  name: {} as Record<string, string>,
  type: 'fixed' as 'fixed' | 'percent',
  value: 10,
  min_amount: 0,
  max_discount: 0,
  disabled_wholesale_price: false,
  per_item_discount: false,
  scope_type: 'all' as 'all' | 'product',
  scope_ref_ids_text: '',
  monthly_quantity: 1,
  grant_day: 1,
  validity_mode: 'month_end' as 'month_end' | 'fixed_days',
  validity_days: 30,
  grant_on_first_verify: true,
  is_active: true,
})

// --- Data Loaders ---

const fetchDetail = async () => {
  if (!enterpriseId.value) return
  loading.value = true
  try {
    const res = await adminAPI.getEnterprise(enterpriseId.value)
    enterprise.value = res.data?.data || null
    domains.value = enterprise.value?.domains || []
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.fetchFailed'))
  } finally {
    loading.value = false
  }
}

const fetchPrices = async () => {
  try {
    const res = await adminAPI.getEnterprisePrices(enterpriseId.value)
    prices.value = res.data?.data || []
  } catch {
    prices.value = []
  }
}

const fetchCouponRules = async () => {
  try {
    const res = await adminAPI.getEnterpriseCouponRules(enterpriseId.value)
    couponRules.value = res.data?.data || []
  } catch {
    couponRules.value = []
  }
}

const fetchVerifications = async (page = 1) => {
  if (!canViewVerifications.value) return
  try {
    const res = await adminAPI.getEnterpriseVerifications({
      enterprise_id: enterpriseId.value,
      page,
      page_size: verificationsPage.value.page_size,
    })
    verifications.value = res.data?.data || []
    if (res.data?.pagination) verificationsPage.value = res.data.pagination
  } catch {
    verifications.value = []
  }
}

const fetchGrants = async (page = 1) => {
  try {
    const res = await adminAPI.getEnterpriseCouponGrants({
      enterprise_id: enterpriseId.value,
      page,
      page_size: grantsPage.value.page_size,
    })
    grants.value = res.data?.data || []
    if (res.data?.pagination) grantsPage.value = res.data.pagination
  } catch {
    grants.value = []
  }
}

const fetchProductOptions = async () => {
  if (productOptions.value.length > 0) return
  try {
    const res = await adminAPI.getProducts({ page: 1, page_size: 200 })
    productOptions.value = res.data?.data || []
  } catch {
    productOptions.value = []
  }
}

const refreshAll = async () => {
  await Promise.all([
    fetchDetail(),
    fetchPrices(),
    fetchCouponRules(),
    fetchVerifications(verificationsPage.value.page),
    fetchGrants(grantsPage.value.page),
  ])
}

// --- Domain Handlers ---

const handleAddSingleDomain = async () => {
  if (!singleDomain.domain.trim()) return
  addingDomain.value = true
  try {
    await adminAPI.addEnterpriseDomain(enterpriseId.value, {
      domain: singleDomain.domain.trim(),
      match_mode: singleDomain.match_mode,
      note: singleDomain.note.trim(),
      is_active: true,
    })
    singleDomain.domain = ''
    singleDomain.note = ''
    notifySuccess(t('admin.enterprises.domains.addSuccess'))
    await fetchDetail()
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.saveFailed'))
  } finally {
    addingDomain.value = false
  }
}

const handleToggleDomainActive = async (dom: AdminEnterpriseDomain, nextActive: boolean) => {
  try {
    await adminAPI.updateEnterpriseDomain(enterpriseId.value, dom.id, {
      match_mode: dom.match_mode,
      note: dom.note,
      is_active: nextActive,
    })
    dom.is_active = nextActive
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.saveFailed'))
  }
}

const handleDeleteDomain = async (dom: AdminEnterpriseDomain) => {
  const ok = await confirmAction({
    description: t('admin.enterprises.domains.deleteConfirm', { domain: dom.domain }),
    confirmText: t('admin.common.delete'),
    variant: 'destructive',
  })
  if (!ok) return
  try {
    await adminAPI.deleteEnterpriseDomain(enterpriseId.value, dom.id)
    notifySuccess(t('admin.enterprises.deleteSuccess'))
    await fetchDetail()
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.deleteFailed'))
  }
}

const openBatchDomainModal = () => {
  batchResult.value = null
  batchDomainForm.raw_text = ''
  batchDomainForm.match_mode = 'exact'
  batchDomainForm.note = ''
  showBatchDomainModal.value = true
}

const handleBatchImportDomains = async () => {
  if (!batchDomainForm.raw_text.trim()) return
  batchImporting.value = true
  try {
    const res = await adminAPI.batchAddEnterpriseDomains(enterpriseId.value, {
      raw_text: batchDomainForm.raw_text,
      match_mode: batchDomainForm.match_mode,
      note: batchDomainForm.note.trim(),
    })
    batchResult.value = res.data?.data || { created: [], failed: [] }
    notifySuccess(t('admin.enterprises.domains.batchDone', { count: batchResult.value?.created.length || 0 }))
    await fetchDetail()
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.saveFailed'))
  } finally {
    batchImporting.value = false
  }
}

// --- Exclusive Price Handlers ---

const openPriceModal = async (existing?: AdminEnterpriseProductPrice) => {
  await fetchProductOptions()
  if (existing) {
    priceForm.product_id = String(existing.product_id)
    priceForm.sku_id = String(existing.sku_id || 0)
    const hasFixed = Number(existing.price_amount) > 0
    priceForm.mode = hasFixed ? 'fixed' : 'rate'
    priceForm.price_amount = hasFixed ? Number(existing.price_amount) : 0
    priceForm.discount_rate = !hasFixed ? Number(existing.discount_rate) : 90
    priceForm.starts_at = existing.starts_at ? existing.starts_at.slice(0, 16) : ''
    priceForm.ends_at = existing.ends_at ? existing.ends_at.slice(0, 16) : ''
    priceForm.is_active = Boolean(existing.is_active)
  } else {
    priceForm.product_id = ''
    priceForm.sku_id = '0'
    priceForm.mode = 'fixed'
    priceForm.price_amount = 0
    priceForm.discount_rate = 90
    priceForm.starts_at = ''
    priceForm.ends_at = ''
    priceForm.is_active = true
  }
  showPriceModal.value = true
}

const toRFC3339OrEmpty = (val: string) => {
  if (!val.trim()) return ''
  const d = new Date(val)
  if (Number.isNaN(d.getTime())) return ''
  return d.toISOString()
}

const handleSavePrice = async () => {
  const productId = Number(priceForm.product_id)
  if (!productId) {
    notifyError(t('admin.enterprises.prices.selectProductRequired'))
    return
  }
  savingPrice.value = true
  try {
    await adminAPI.batchUpsertEnterprisePrices(enterpriseId.value, {
      prices: [
        {
          product_id: productId,
          sku_id: Number(priceForm.sku_id) || 0,
          price_amount: priceForm.mode === 'fixed' ? Number(priceForm.price_amount) : 0,
          discount_rate: priceForm.mode === 'rate' ? Number(priceForm.discount_rate) : 0,
          starts_at: toRFC3339OrEmpty(priceForm.starts_at),
          ends_at: toRFC3339OrEmpty(priceForm.ends_at),
          is_active: priceForm.is_active,
        },
      ],
    })
    notifySuccess(t('admin.enterprises.saveSuccess'))
    showPriceModal.value = false
    await Promise.all([fetchPrices(), fetchDetail()])
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.saveFailed'))
  } finally {
    savingPrice.value = false
  }
}

const handleDeletePrice = async (item: AdminEnterpriseProductPrice) => {
  const ok = await confirmAction({
    description: t('admin.enterprises.prices.deleteConfirm'),
    confirmText: t('admin.common.delete'),
    variant: 'destructive',
  })
  if (!ok) return
  try {
    await adminAPI.deleteEnterprisePrice(enterpriseId.value, item.id)
    notifySuccess(t('admin.enterprises.deleteSuccess'))
    await Promise.all([fetchPrices(), fetchDetail()])
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.deleteFailed'))
  }
}

// --- Monthly Coupon Rule Handlers ---

const parseScopeIDsText = (raw?: string): string => {
  if (!raw) return ''
  try {
    const arr = JSON.parse(raw)
    if (Array.isArray(arr)) return arr.join(', ')
  } catch {
    // ignore
  }
  return ''
}

const openRuleModal = (rule?: AdminEnterpriseCouponRule) => {
  if (rule) {
    editingRuleId.value = rule.id
    ruleForm.name = { ...(rule.name || {}) }
    ruleForm.type = rule.type
    ruleForm.value = Number(rule.value) || 0
    ruleForm.min_amount = Number(rule.min_amount) || 0
    ruleForm.max_discount = Number(rule.max_discount) || 0
    ruleForm.disabled_wholesale_price = Boolean(rule.disabled_wholesale_price)
    ruleForm.per_item_discount = Boolean(rule.per_item_discount)
    ruleForm.scope_type = rule.scope_type || 'all'
    ruleForm.scope_ref_ids_text = parseScopeIDsText(rule.scope_ref_ids)
    ruleForm.monthly_quantity = Number(rule.monthly_quantity) || 1
    ruleForm.grant_day = Number(rule.grant_day) || 1
    ruleForm.validity_mode = rule.validity_mode || 'month_end'
    ruleForm.validity_days = Number(rule.validity_days) || 30
    ruleForm.grant_on_first_verify = Boolean(rule.grant_on_first_verify)
    ruleForm.is_active = Boolean(rule.is_active)
  } else {
    editingRuleId.value = null
    ruleForm.name = {}
    ruleForm.type = 'fixed'
    ruleForm.value = 10
    ruleForm.min_amount = 0
    ruleForm.max_discount = 0
    ruleForm.disabled_wholesale_price = false
    ruleForm.per_item_discount = false
    ruleForm.scope_type = 'all'
    ruleForm.scope_ref_ids_text = ''
    ruleForm.monthly_quantity = 1
    ruleForm.grant_day = 1
    ruleForm.validity_mode = 'month_end'
    ruleForm.validity_days = 30
    ruleForm.grant_on_first_verify = true
    ruleForm.is_active = true
  }
  showRuleModal.value = true
}

const handleSaveRule = async () => {
  const scopeRefIds = ruleForm.scope_type === 'product'
    ? ruleForm.scope_ref_ids_text
        .split(/[\s,;]+/)
        .map((n) => Number(n.trim()))
        .filter((n) => Number.isInteger(n) && n > 0)
    : []
  savingRule.value = true
  try {
    const payload = {
      name: ruleForm.name,
      type: ruleForm.type,
      value: Number(ruleForm.value),
      min_amount: Number(ruleForm.min_amount) || 0,
      max_discount: Number(ruleForm.max_discount) || 0,
      disabled_wholesale_price: ruleForm.disabled_wholesale_price,
      per_item_discount: ruleForm.per_item_discount,
      scope_type: ruleForm.scope_type,
      scope_ref_ids: scopeRefIds,
      monthly_quantity: Number(ruleForm.monthly_quantity) || 1,
      grant_day: Number(ruleForm.grant_day) || 1,
      validity_mode: ruleForm.validity_mode,
      validity_days: Number(ruleForm.validity_days) || 30,
      grant_on_first_verify: ruleForm.grant_on_first_verify,
      is_active: ruleForm.is_active,
    }
    if (editingRuleId.value) {
      await adminAPI.updateEnterpriseCouponRule(enterpriseId.value, editingRuleId.value, payload)
    } else {
      await adminAPI.createEnterpriseCouponRule(enterpriseId.value, payload)
    }
    notifySuccess(t('admin.enterprises.saveSuccess'))
    showRuleModal.value = false
    await Promise.all([fetchCouponRules(), fetchDetail()])
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.saveFailed'))
  } finally {
    savingRule.value = false
  }
}

const handleDeleteRule = async (rule: AdminEnterpriseCouponRule) => {
  const ok = await confirmAction({
    description: t('admin.enterprises.coupons.deleteConfirm'),
    confirmText: t('admin.common.delete'),
    variant: 'destructive',
  })
  if (!ok) return
  try {
    await adminAPI.deleteEnterpriseCouponRule(enterpriseId.value, rule.id)
    notifySuccess(t('admin.enterprises.deleteSuccess'))
    await Promise.all([fetchCouponRules(), fetchDetail()])
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.deleteFailed'))
  }
}

const handleGrantNow = async (ruleId = 0) => {
  const ok = await confirmAction({
    description: t('admin.enterprises.coupons.grantNowConfirm'),
    confirmText: t('admin.enterprises.coupons.grantNow'),
  })
  if (!ok) return
  grantingRuleId.value = ruleId
  try {
    const res = await adminAPI.grantEnterpriseCouponsNow(enterpriseId.value, ruleId)
    const summary = res.data?.data as { granted_count?: number; skipped_count?: number } | undefined
    notifySuccess(
      t('admin.enterprises.coupons.grantNowDone', {
        granted: summary?.granted_count ?? 0,
        skipped: summary?.skipped_count ?? 0,
      }),
    )
    await Promise.all([fetchGrants(1), fetchDetail()])
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.saveFailed'))
  } finally {
    grantingRuleId.value = null
  }
}

// --- Audit / Revoke ---

const handleRevokeVerification = async (item: AdminEnterpriseVerification) => {
  const ok = await confirmAction({
    description: t('admin.enterprises.audit.revokeConfirm', { email: item.work_email_masked }),
    confirmText: t('admin.enterprises.audit.revoke'),
    variant: 'destructive',
  })
  if (!ok) return
  try {
    await adminAPI.revokeEnterpriseVerification(item.id, 'Revoked by administrator')
    notifySuccess(t('admin.enterprises.audit.revokeSuccess'))
    await Promise.all([fetchVerifications(verificationsPage.value.page), fetchDetail()])
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.saveFailed'))
  }
}

const verificationStatusClass = (status: string) => {
  if (status === 'verified') return 'theme-badge-success'
  if (status === 'expired') return 'theme-badge-warning'
  return 'border-border bg-muted text-muted-foreground'
}

useAdminQuery({ tab: queryValue(activeTab, ['domains', 'prices', 'coupons', 'audit']) })
useAdminQuery(queryPagination(verificationsPage, undefined, 'verifications_'), () => fetchVerifications(verificationsPage.value.page))
useAdminQuery(queryPagination(grantsPage, undefined, 'grants_'), () => fetchGrants(grantsPage.value.page))

onMounted(async () => {
  await refreshAll()
})
</script>

<template>
  <div class="space-y-6">
    <!-- Top Header -->
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <Button variant="outline" size="sm" @click="router.push('/enterprises')">
          <ArrowLeft class="mr-1 h-4 w-4" />
          {{ t('admin.enterprises.back') }}
        </Button>
        <img
          v-if="enterprise?.logo_url"
          :src="getImageUrl(enterprise.logo_url)"
          alt=""
          class="h-10 w-10 rounded-lg border border-border object-contain bg-muted/40 p-1"
        />
        <div v-else class="flex h-10 w-10 items-center justify-center rounded-lg bg-primary/10 text-primary">
          <Building2 class="h-5 w-5" />
        </div>
        <div>
          <div class="flex items-center gap-2">
            <h1 class="text-xl font-semibold">{{ enterprise ? (getLocalizedText(enterprise.name) || enterprise.slug) : '...' }}</h1>
            <span
              v-if="enterprise"
              class="inline-flex rounded-full border px-2 py-0.5 text-xs font-medium"
              :class="enterprise.is_active ? 'theme-badge-success' : 'theme-badge-warning'"
            >
              {{ enterprise.is_active ? t('admin.common.enabled') : t('admin.common.disabled') }}
            </span>
          </div>
          <div v-if="enterprise" class="mt-0.5 flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
            <span class="font-mono">{{ enterprise.slug }}</span>
            <span>{{ t('admin.enterprises.columns.discount') }}: <strong class="text-foreground">{{ Number(enterprise.discount_rate) < 100 ? `${enterprise.discount_rate}%` : t('admin.enterprises.noGlobalDiscount') }}</strong></span>
            <span>{{ t('admin.enterprises.metrics.members') }}: <strong class="text-foreground">{{ enterprise.stats?.verified_member_count ?? 0 }}</strong></span>
            <span>{{ t('admin.enterprises.metrics.monthGrants') }}: <strong class="text-foreground">{{ enterprise.stats?.current_month_grants ?? 0 }}</strong></span>
          </div>
        </div>
      </div>
      <Button variant="outline" size="sm" @click="refreshAll">
        <RefreshCw class="mr-1.5 h-4 w-4" />
        {{ t('admin.common.refresh') }}
      </Button>
    </div>

    <!-- Workspace Tabs -->
    <div class="flex flex-wrap gap-2 border-b border-border pb-2">
      <Button
        size="sm"
        :variant="activeTab === 'domains' ? 'default' : 'ghost'"
        @click="activeTab = 'domains'"
      >
        <Globe class="mr-1.5 h-4 w-4" />
        {{ t('admin.enterprises.tabs.domains') }} ({{ domains.length }})
      </Button>
      <Button
        size="sm"
        :variant="activeTab === 'prices' ? 'default' : 'ghost'"
        @click="activeTab = 'prices'"
      >
        <Tag class="mr-1.5 h-4 w-4" />
        {{ t('admin.enterprises.tabs.prices') }} ({{ prices.length }})
      </Button>
      <Button
        size="sm"
        :variant="activeTab === 'coupons' ? 'default' : 'ghost'"
        @click="activeTab = 'coupons'"
      >
        <Ticket class="mr-1.5 h-4 w-4" />
        {{ t('admin.enterprises.tabs.coupons') }} ({{ couponRules.length }})
      </Button>
      <Button
        size="sm"
        :variant="activeTab === 'audit' ? 'default' : 'ghost'"
        @click="activeTab = 'audit'"
      >
        <ShieldAlert class="mr-1.5 h-4 w-4" />
        {{ t('admin.enterprises.tabs.audit') }}
      </Button>
    </div>

    <div v-if="loading" class="py-12 text-center text-sm text-muted-foreground">
      {{ t('admin.common.loading') }}
    </div>

    <!-- Tab 1: Corporate Email Domains -->
    <div v-else-if="activeTab === 'domains'" class="space-y-4">
      <Card>
        <CardContent class="p-4 space-y-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="text-sm font-medium">{{ t('admin.enterprises.domains.addTitle') }}</div>
            <Button size="sm" variant="outline" @click="openBatchDomainModal">
              <Upload class="mr-1.5 h-4 w-4" />
              {{ t('admin.enterprises.domains.batchButton') }}
            </Button>
          </div>
          <div class="grid gap-3 sm:grid-cols-12">
            <Input
              v-model="singleDomain.domain"
              :placeholder="t('admin.enterprises.domains.domainPlaceholder')"
              class="font-mono sm:col-span-4"
              @keyup.enter="handleAddSingleDomain"
            />
            <Select v-model="singleDomain.match_mode">
              <SelectTrigger class="sm:col-span-3">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="exact">{{ t('admin.enterprises.domains.matchExact') }}</SelectItem>
                <SelectItem value="include_subdomains">{{ t('admin.enterprises.domains.matchSubdomains') }}</SelectItem>
              </SelectContent>
            </Select>
            <Input
              v-model="singleDomain.note"
              :placeholder="t('admin.enterprises.domains.notePlaceholder')"
              class="sm:col-span-3"
            />
            <Button class="sm:col-span-2" :disabled="addingDomain" @click="handleAddSingleDomain">
              <Plus class="mr-1 h-4 w-4" />
              {{ t('admin.enterprises.domains.addButton') }}
            </Button>
          </div>
        </CardContent>
      </Card>

      <div class="rounded-lg border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{{ t('admin.enterprises.domains.columnDomain') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.domains.columnMode') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.domains.columnNote') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.columns.status') }}</TableHead>
              <TableHead class="text-right">{{ t('admin.common.actions') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-if="domains.length === 0">
              <TableCell colspan="5" class="py-10 text-center text-sm text-muted-foreground">
                {{ t('admin.enterprises.domains.empty') }}
              </TableCell>
            </TableRow>
            <TableRow v-for="dom in domains" :key="dom.id">
              <TableCell class="font-mono font-medium">@{{ dom.domain }}</TableCell>
              <TableCell class="text-xs">
                <span class="rounded-md border border-border bg-muted/40 px-2 py-0.5">
                  {{ dom.match_mode === 'include_subdomains' ? t('admin.enterprises.domains.matchSubdomains') : t('admin.enterprises.domains.matchExact') }}
                </span>
              </TableCell>
              <TableCell class="text-xs text-muted-foreground">{{ dom.note || '-' }}</TableCell>
              <TableCell>
                <Switch :model-value="dom.is_active" @update:model-value="(val: boolean) => handleToggleDomainActive(dom, Boolean(val))" />
              </TableCell>
              <TableCell class="text-right">
                <Button size="sm" variant="ghost" class="text-destructive" @click="handleDeleteDomain(dom)">
                  <Trash2 class="h-4 w-4" />
                </Button>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </div>

    <!-- Tab 2: Exclusive Product / SKU Prices -->
    <div v-else-if="activeTab === 'prices'" class="space-y-4">
      <div class="flex items-center justify-between">
        <p class="text-xs text-muted-foreground">{{ t('admin.enterprises.prices.hint') }}</p>
        <Button size="sm" @click="openPriceModal()">
          <Plus class="mr-1.5 h-4 w-4" />
          {{ t('admin.enterprises.prices.addButton') }}
        </Button>
      </div>
      <div class="rounded-lg border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{{ t('admin.enterprises.prices.product') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.prices.sku') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.prices.originalPrice') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.prices.enterpriseRule') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.prices.window') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.columns.status') }}</TableHead>
              <TableHead class="text-right">{{ t('admin.common.actions') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-if="prices.length === 0">
              <TableCell colspan="7" class="py-10 text-center text-sm text-muted-foreground">
                {{ t('admin.enterprises.prices.empty') }}
              </TableCell>
            </TableRow>
            <TableRow v-for="item in prices" :key="item.id">
              <TableCell>
                <div class="font-medium">{{ getLocalizedText(item.product_title) || `#${item.product_id}` }}</div>
                <div v-if="item.product_slug" class="text-xs font-mono text-muted-foreground">{{ item.product_slug }}</div>
              </TableCell>
              <TableCell class="text-xs font-mono">
                {{ item.sku_id > 0 ? (item.sku_code || `SKU #${item.sku_id}`) : t('admin.enterprises.prices.allSkus') }}
              </TableCell>
              <TableCell class="font-mono text-sm">
                {{ item.sku_id > 0 && item.sku_price_amount ? item.sku_price_amount : (item.product_price_amount ?? '-') }}
              </TableCell>
              <TableCell class="font-mono font-semibold text-primary">
                <span v-if="Number(item.price_amount) > 0">
                  {{ t('admin.enterprises.prices.fixedLabel') }} {{ item.price_amount }}
                </span>
                <span v-else>
                  {{ t('admin.enterprises.prices.rateLabel') }} {{ item.discount_rate }}%
                </span>
              </TableCell>
              <TableCell class="text-xs text-muted-foreground">
                <span v-if="item.starts_at || item.ends_at">
                  {{ item.starts_at ? formatDate(item.starts_at) : '∞' }} ~ {{ item.ends_at ? formatDate(item.ends_at) : '∞' }}
                </span>
                <span v-else>{{ t('admin.enterprises.prices.alwaysActive') }}</span>
              </TableCell>
              <TableCell>
                <span class="inline-flex rounded-full border px-2 py-0.5 text-xs" :class="item.is_active ? 'theme-badge-success' : 'theme-badge-warning'">
                  {{ item.is_active ? t('admin.common.enabled') : t('admin.common.disabled') }}
                </span>
              </TableCell>
              <TableCell class="text-right">
                <div class="inline-flex items-center gap-1">
                  <Button size="sm" variant="ghost" @click="openPriceModal(item)">
                    <Edit3 class="h-4 w-4" />
                  </Button>
                  <Button size="sm" variant="ghost" class="text-destructive" @click="handleDeletePrice(item)">
                    <Trash2 class="h-4 w-4" />
                  </Button>
                </div>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </div>

    <!-- Tab 3: Monthly Personal Coupon Rules -->
    <div v-else-if="activeTab === 'coupons'" class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-xs text-muted-foreground">{{ t('admin.enterprises.coupons.hint') }}</p>
        <div class="flex items-center gap-2">
          <Button
            v-if="couponRules.length > 0"
            size="sm"
            variant="outline"
            :disabled="grantingRuleId !== null"
            @click="handleGrantNow(0)"
          >
            <Send class="mr-1.5 h-4 w-4" />
            {{ t('admin.enterprises.coupons.grantAllNow') }}
          </Button>
          <Button size="sm" @click="openRuleModal()">
            <Plus class="mr-1.5 h-4 w-4" />
            {{ t('admin.enterprises.coupons.addButton') }}
          </Button>
        </div>
      </div>

      <div class="rounded-lg border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{{ t('admin.enterprises.coupons.name') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.coupons.value') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.coupons.scope') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.coupons.schedule') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.coupons.validity') }}</TableHead>
              <TableHead>{{ t('admin.enterprises.columns.status') }}</TableHead>
              <TableHead class="text-right">{{ t('admin.common.actions') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-if="couponRules.length === 0">
              <TableCell colspan="7" class="py-10 text-center text-sm text-muted-foreground">
                {{ t('admin.enterprises.coupons.empty') }}
              </TableCell>
            </TableRow>
            <TableRow v-for="rule in couponRules" :key="rule.id">
              <TableCell>
                <div class="font-medium">{{ getLocalizedText(rule.name) }}</div>
                <div class="text-xs text-muted-foreground">
                  {{ rule.grant_on_first_verify ? t('admin.enterprises.coupons.grantOnFirstVerify') : '' }}
                </div>
              </TableCell>
              <TableCell class="font-mono text-sm">
                <div class="font-semibold text-primary">
                  {{ rule.type === 'percent' ? `-${rule.value}%` : `-${rule.value}` }}
                </div>
                <div class="text-[11px] text-muted-foreground">
                  {{ t('admin.enterprises.coupons.minAmount') }}: {{ rule.min_amount }}
                </div>
              </TableCell>
              <TableCell class="text-xs">
                {{ rule.scope_type === 'all' ? t('admin.enterprises.coupons.scopeAll') : t('admin.enterprises.coupons.scopeProduct') }}
              </TableCell>
              <TableCell class="text-xs">
                {{ t('admin.enterprises.coupons.scheduleSummary', { day: rule.grant_day, qty: rule.monthly_quantity }) }}
              </TableCell>
              <TableCell class="text-xs text-muted-foreground">
                {{ rule.validity_mode === 'fixed_days'
                  ? t('admin.enterprises.coupons.validityFixedDays', { days: rule.validity_days })
                  : t('admin.enterprises.coupons.validityMonthEnd') }}
              </TableCell>
              <TableCell>
                <span class="inline-flex rounded-full border px-2 py-0.5 text-xs" :class="rule.is_active ? 'theme-badge-success' : 'theme-badge-warning'">
                  {{ rule.is_active ? t('admin.common.enabled') : t('admin.common.disabled') }}
                </span>
              </TableCell>
              <TableCell class="text-right">
                <div class="inline-flex items-center gap-1">
                  <Button
                    size="sm"
                    variant="outline"
                    :disabled="grantingRuleId === rule.id"
                    @click="handleGrantNow(rule.id)"
                  >
                    {{ t('admin.enterprises.coupons.grantNow') }}
                  </Button>
                  <Button size="sm" variant="ghost" @click="openRuleModal(rule)">
                    <Edit3 class="h-4 w-4" />
                  </Button>
                  <Button size="sm" variant="ghost" class="text-destructive" @click="handleDeleteRule(rule)">
                    <Trash2 class="h-4 w-4" />
                  </Button>
                </div>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </div>

    <!-- Tab 4: Privacy-Safe Verifications & Monthly Grant Logs -->
    <div v-else class="space-y-6">
      <div class="rounded-lg border border-sky-500/30 bg-sky-500/5 px-4 py-3 text-xs text-sky-700 dark:text-sky-300">
        {{ t('admin.enterprises.audit.privacyBanner') }}
      </div>

      <div v-if="canViewVerifications" class="space-y-3">
        <h2 class="text-base font-medium">{{ t('admin.enterprises.audit.verificationsTitle') }}</h2>
        <div class="rounded-lg border border-border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>ID</TableHead>
                <TableHead>{{ t('admin.enterprises.audit.userId') }}</TableHead>
                <TableHead>{{ t('admin.enterprises.audit.workEmailMasked') }}</TableHead>
                <TableHead>{{ t('admin.enterprises.audit.matchedDomain') }}</TableHead>
                <TableHead>{{ t('admin.enterprises.columns.status') }}</TableHead>
                <TableHead>{{ t('admin.enterprises.audit.verifiedAt') }}</TableHead>
                <TableHead>{{ t('admin.enterprises.audit.expiresAt') }}</TableHead>
                <TableHead class="text-right">{{ t('admin.common.actions') }}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-if="verifications.length === 0">
                <TableCell colspan="8" class="py-8 text-center text-sm text-muted-foreground">
                  {{ t('admin.enterprises.audit.emptyVerifications') }}
                </TableCell>
              </TableRow>
              <TableRow v-for="v in verifications" :key="v.id">
                <TableCell><IdCell :value="v.id" /></TableCell>
                <TableCell>
                  <button
                    type="button"
                    class="font-mono text-primary hover:underline"
                    @click="router.push(`/users/${v.user_id}`)"
                  >
                    #{{ v.user_id }}
                  </button>
                </TableCell>
                <TableCell class="font-mono text-sm">{{ v.work_email_masked }}</TableCell>
                <TableCell class="font-mono text-xs text-muted-foreground">@{{ v.matched_domain }}</TableCell>
                <TableCell>
                  <span class="inline-flex rounded-full border px-2 py-0.5 text-xs" :class="verificationStatusClass(v.status)">
                    {{ t(`admin.enterprises.verificationStatus.${v.status}`) }}
                  </span>
                </TableCell>
                <TableCell class="text-xs text-muted-foreground">{{ v.verified_at ? formatDate(v.verified_at) : '-' }}</TableCell>
                <TableCell class="text-xs text-muted-foreground">{{ v.expires_at ? formatDate(v.expires_at) : '-' }}</TableCell>
                <TableCell class="text-right">
                  <Button
                    v-if="canRevokeVerifications && v.status === 'verified'"
                    size="sm"
                    variant="destructive"
                    @click="handleRevokeVerification(v)"
                  >
                    {{ t('admin.enterprises.audit.revoke') }}
                  </Button>
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </div>
        <ListPagination
          v-if="verificationsPage.total_page > 1"
          :page="verificationsPage.page"
          :page-size="verificationsPage.page_size"
          :total="verificationsPage.total"
          :total-page="verificationsPage.total_page"
          @change-page="fetchVerifications"
        />
      </div>

      <div class="space-y-3">
        <h2 class="text-base font-medium">{{ t('admin.enterprises.audit.grantsTitle') }}</h2>
        <div class="rounded-lg border border-border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{{ t('admin.enterprises.audit.grantMonth') }}</TableHead>
                <TableHead>{{ t('admin.enterprises.audit.ruleName') }}</TableHead>
                <TableHead>{{ t('admin.enterprises.audit.userId') }}</TableHead>
                <TableHead>{{ t('admin.enterprises.audit.couponCode') }}</TableHead>
                <TableHead>{{ t('admin.enterprises.audit.grantedAt') }}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-if="grants.length === 0">
                <TableCell colspan="5" class="py-8 text-center text-sm text-muted-foreground">
                  {{ t('admin.enterprises.audit.emptyGrants') }}
                </TableCell>
              </TableRow>
              <TableRow v-for="g in grants" :key="g.id">
                <TableCell class="font-mono text-xs">{{ g.grant_month }}</TableCell>
                <TableCell class="text-sm">{{ getLocalizedText(g.rule_name) || `#${g.rule_id}` }}</TableCell>
                <TableCell class="font-mono text-xs">#{{ g.user_id }}</TableCell>
                <TableCell class="font-mono text-xs font-medium">{{ g.coupon_code }}</TableCell>
                <TableCell class="text-xs text-muted-foreground">{{ formatDate(g.granted_at) }}</TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </div>
        <ListPagination
          v-if="grantsPage.total_page > 1"
          :page="grantsPage.page"
          :page-size="grantsPage.page_size"
          :total="grantsPage.total"
          :total-page="grantsPage.total_page"
          @change-page="fetchGrants"
        />
      </div>
    </div>

    <!-- Batch Import Domains Modal -->
    <Dialog v-model:open="showBatchDomainModal">
      <DialogScrollContent class="max-w-xl">
        <DialogHeader>
          <DialogTitle>{{ t('admin.enterprises.domains.batchTitle') }}</DialogTitle>
        </DialogHeader>
        <div class="space-y-4 pt-2">
          <Textarea
            v-model="batchDomainForm.raw_text"
            rows="6"
            class="font-mono text-xs"
            :placeholder="t('admin.enterprises.domains.batchPlaceholder')"
          />
          <div class="grid gap-3 sm:grid-cols-2">
            <Select v-model="batchDomainForm.match_mode">
              <SelectTrigger><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="exact">{{ t('admin.enterprises.domains.matchExact') }}</SelectItem>
                <SelectItem value="include_subdomains">{{ t('admin.enterprises.domains.matchSubdomains') }}</SelectItem>
              </SelectContent>
            </Select>
            <Input v-model="batchDomainForm.note" :placeholder="t('admin.enterprises.domains.notePlaceholder')" />
          </div>
          <div v-if="batchResult" class="space-y-2 rounded-md border border-border bg-muted/30 p-3 text-xs">
            <div class="text-emerald-600 dark:text-emerald-400">
              {{ t('admin.enterprises.domains.batchDone', { count: batchResult.created.length }) }}
            </div>
            <div v-if="batchResult.failed.length > 0" class="space-y-1 text-destructive">
              <div v-for="fail in batchResult.failed" :key="fail.raw" class="font-mono">
                {{ fail.raw }} — {{ fail.reason }}
              </div>
            </div>
          </div>
          <div class="flex justify-end gap-2 border-t border-border pt-3">
            <Button variant="outline" @click="showBatchDomainModal = false">{{ t('admin.common.close') }}</Button>
            <Button :disabled="batchImporting" @click="handleBatchImportDomains">
              {{ batchImporting ? t('admin.common.submitting') : t('admin.enterprises.domains.batchConfirm') }}
            </Button>
          </div>
        </div>
      </DialogScrollContent>
    </Dialog>

    <!-- Exclusive Price Modal -->
    <Dialog v-model:open="showPriceModal">
      <DialogScrollContent class="max-w-lg">
        <DialogHeader>
          <DialogTitle>{{ t('admin.enterprises.prices.modalTitle') }}</DialogTitle>
        </DialogHeader>
        <form class="space-y-4 pt-2" @submit.prevent="handleSavePrice">
          <div>
            <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.prices.product') }} *</label>
            <Select v-model="priceForm.product_id" @update:model-value="() => { priceForm.sku_id = '0' }">
              <SelectTrigger><SelectValue :placeholder="t('admin.enterprises.prices.selectProduct')" /></SelectTrigger>
              <SelectContent>
                <SelectItem v-for="p in productOptions" :key="p.id" :value="String(p.id)">
                  #{{ p.id }} {{ getLocalizedText(p.title) }} ({{ p.price_amount }})
                </SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div>
            <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.prices.sku') }}</label>
            <Select v-model="priceForm.sku_id">
              <SelectTrigger><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="0">{{ t('admin.enterprises.prices.allSkus') }}</SelectItem>
                <SelectItem v-for="sku in selectedProductSKUs" :key="sku.id" :value="String(sku.id)">
                  {{ sku.sku_code }} ({{ sku.price_amount }})
                </SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div class="grid grid-cols-2 gap-2">
            <Button type="button" :variant="priceForm.mode === 'fixed' ? 'default' : 'outline'" size="sm" @click="priceForm.mode = 'fixed'">
              {{ t('admin.enterprises.prices.fixedLabel') }}
            </Button>
            <Button type="button" :variant="priceForm.mode === 'rate' ? 'default' : 'outline'" size="sm" @click="priceForm.mode = 'rate'">
              {{ t('admin.enterprises.prices.rateLabel') }}
            </Button>
          </div>

          <div v-if="priceForm.mode === 'fixed'">
            <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.prices.fixedLabel') }} *</label>
            <Input v-model.number="priceForm.price_amount" type="number" min="0.01" step="0.01" />
          </div>
          <div v-else>
            <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.prices.rateLabel') }} (1-99) *</label>
            <Input v-model.number="priceForm.discount_rate" type="number" min="1" max="99.99" step="0.01" />
          </div>

          <div class="grid gap-3 sm:grid-cols-2">
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.prices.startsAt') }}</label>
              <Input v-model="priceForm.starts_at" type="datetime-local" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.prices.endsAt') }}</label>
              <Input v-model="priceForm.ends_at" type="datetime-local" />
            </div>
          </div>

          <label class="flex items-center gap-2 text-sm">
            <Switch v-model="priceForm.is_active" />
            <span>{{ t('admin.common.enabled') }}</span>
          </label>

          <div class="flex justify-end gap-2 border-t border-border pt-3">
            <Button type="button" variant="outline" @click="showPriceModal = false">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" :disabled="savingPrice">
              {{ savingPrice ? t('admin.common.submitting') : t('admin.common.save') }}
            </Button>
          </div>
        </form>
      </DialogScrollContent>
    </Dialog>

    <!-- Monthly Coupon Rule Modal -->
    <Dialog v-model:open="showRuleModal">
      <DialogScrollContent class="max-w-2xl">
        <DialogHeader>
          <DialogTitle>
            {{ editingRuleId ? t('admin.enterprises.coupons.editTitle') : t('admin.enterprises.coupons.createTitle') }}
          </DialogTitle>
        </DialogHeader>
        <form class="space-y-4 pt-2" @submit.prevent="handleSaveRule">
          <div>
            <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.coupons.name') }} *</label>
            <div class="grid gap-2 sm:grid-cols-3">
              <div v-for="loc in supportedLocales" :key="loc">
                <Input v-model="ruleForm.name[loc]" :placeholder="loc" />
              </div>
            </div>
          </div>

          <div class="grid gap-4 sm:grid-cols-3">
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.coupons.type') }}</label>
              <Select v-model="ruleForm.type">
                <SelectTrigger><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="fixed">{{ t('admin.enterprises.coupons.typeFixed') }}</SelectItem>
                  <SelectItem value="percent">{{ t('admin.enterprises.coupons.typePercent') }}</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.coupons.value') }} *</label>
              <Input v-model.number="ruleForm.value" type="number" min="0.01" step="0.01" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.coupons.minAmount') }}</label>
              <Input v-model.number="ruleForm.min_amount" type="number" min="0" step="0.01" />
            </div>
          </div>

          <div class="grid gap-4 sm:grid-cols-3">
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.coupons.maxDiscount') }}</label>
              <Input v-model.number="ruleForm.max_discount" type="number" min="0" step="0.01" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.coupons.monthlyQuantity') }}</label>
              <Input v-model.number="ruleForm.monthly_quantity" type="number" min="1" max="20" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.coupons.grantDay') }}</label>
              <Input v-model.number="ruleForm.grant_day" type="number" min="1" max="28" />
            </div>
          </div>

          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.coupons.scope') }}</label>
              <Select v-model="ruleForm.scope_type">
                <SelectTrigger><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">{{ t('admin.enterprises.coupons.scopeAll') }}</SelectItem>
                  <SelectItem value="product">{{ t('admin.enterprises.coupons.scopeProduct') }}</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div v-if="ruleForm.scope_type === 'product'">
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.coupons.scopeProductIds') }}</label>
              <Input v-model="ruleForm.scope_ref_ids_text" placeholder="1, 2, 3" class="font-mono" />
            </div>
          </div>

          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.coupons.validity') }}</label>
              <Select v-model="ruleForm.validity_mode">
                <SelectTrigger><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="month_end">{{ t('admin.enterprises.coupons.validityMonthEnd') }}</SelectItem>
                  <SelectItem value="fixed_days">{{ t('admin.enterprises.coupons.validityFixedDaysMode') }}</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div v-if="ruleForm.validity_mode === 'fixed_days'">
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.coupons.validityDays') }}</label>
              <Input v-model.number="ruleForm.validity_days" type="number" min="1" max="365" />
            </div>
          </div>

          <div class="flex flex-wrap gap-6 pt-1">
            <label class="flex items-center gap-2 text-sm">
              <Switch v-model="ruleForm.grant_on_first_verify" />
              <span>{{ t('admin.enterprises.coupons.grantOnFirstVerify') }}</span>
            </label>
            <label class="flex items-center gap-2 text-sm">
              <Switch v-model="ruleForm.disabled_wholesale_price" />
              <span>{{ t('admin.enterprises.coupons.disableWholesale') }}</span>
            </label>
            <label class="flex items-center gap-2 text-sm">
              <Switch v-model="ruleForm.is_active" />
              <span>{{ t('admin.common.enabled') }}</span>
            </label>
          </div>

          <div class="flex justify-end gap-2 border-t border-border pt-3">
            <Button type="button" variant="outline" @click="showRuleModal = false">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" :disabled="savingRule">
              {{ savingRule ? t('admin.common.submitting') : t('admin.common.save') }}
            </Button>
          </div>
        </form>
      </DialogScrollContent>
    </Dialog>
  </div>
</template>
