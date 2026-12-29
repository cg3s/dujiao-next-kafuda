<script setup lang="ts">
import { queryFilters, useListQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Building2, Globe, Inbox, Plus, RefreshCw, Settings2, ShieldCheck, Ticket, Trash2, Edit3, ArrowRight, X } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import type {
  AdminEnterprise,
  AdminEnterpriseDomain,
  AdminEnterpriseDomainRequest,
  AdminEnterpriseOverview,
  AdminEnterpriseSettings,
} from '@/api/types'
import { useAdminAuthStore } from '@/stores/auth'
import IdCell from '@/components/IdCell.vue'
import MediaPicker from '@/components/admin/MediaPicker.vue'
import TableSkeleton from '@/components/TableSkeleton.vue'
import ListPagination from '@/components/ListPagination.vue'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Dialog, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useListRefresh, type ListFetchOptions } from '@/composables/useListRefresh'
import { formatDate, getLocalizedText } from '@/utils/format'
import { getImageUrl } from '@/utils/image'
import { notifyError, notifySuccess } from '@/utils/notify'
import { confirmAction } from '@/utils/confirm'

const { t } = useI18n()
const router = useRouter()
const authStore = useAdminAuthStore()

const supportedLocales = ['zh-CN', 'zh-TW', 'en-US'] as const

const canManageSettings = computed(() => authStore.hasPermission('GET:/admin/enterprise-settings'))

const loading = ref(true)
const { refreshing, refreshList } = useListRefresh()
const overview = ref<AdminEnterpriseOverview>({
  active_enterprise_count: 0,
  active_domain_count: 0,
  current_month_grants: 0,
  pending_domain_requests: 0,
})
const enterprises = ref<AdminEnterprise[]>([])
const pagination = ref({ page: 1, page_size: 20, total: 0, total_page: 1 })
const filters = reactive({
  search: '',
  is_active: '__all__',
})

// Create / Edit Enterprise Modal
const showFormModal = ref(false)
const submitting = ref(false)
const formError = ref('')
const editingId = ref<number | null>(null)
const editingDomains = ref<AdminEnterpriseDomain[]>([])
const form = reactive({
  slug: '',
  name: {} as Record<string, string>,
  badge_text: {} as Record<string, string>,
  description: {} as Record<string, string>,
  logo_url: '',
  discount_rate: 95,
  price_stack_mode: 'best_of' as 'best_of' | 'stack_after_promo',
  auto_approve: true,
  reverify_interval_days: 0,
  unbind_cooldown_days: 30,
  sort_order: 0,
  is_active: true,
  domains_text: '',
  domain_match_mode: 'exact' as 'exact' | 'include_subdomains',
})

// Global Security & Blacklist Settings Modal
const showSettingsModal = ref(false)
const settingsLoading = ref(false)
const settingsSaving = ref(false)
const settingsForm = reactive<AdminEnterpriseSettings>({
  enabled: true,
  auto_verify_on_register: true,
  default_unbind_cooldown_days: 30,
  send_interval_seconds: 60,
  hourly_send_limit: 5,
  code_expire_minutes: 10,
  max_verify_attempts: 5,
  track_unlisted_domains: true,
  show_storefront_guide: true,
  extra_blocked_domains: [],
  builtin_blocked_domains: [],
})
const extraBlockedText = ref('')

// Anonymous Unlisted Domain Demand Board Modal
const showRequestsModal = ref(false)
const requestsLoading = ref(false)
const domainRequests = ref<AdminEnterpriseDomainRequest[]>([])
const requestsPagination = ref({ page: 1, page_size: 20, total: 0, total_page: 1 })
const bindTargetMap = reactive<Record<string, string>>({})
const bindingDomain = ref('')

const resetForm = () => {
  editingId.value = null
  editingDomains.value = []
  formError.value = ''
  form.slug = ''
  form.name = {}
  form.badge_text = {}
  form.description = {}
  form.logo_url = ''
  form.discount_rate = 95
  form.price_stack_mode = 'best_of'
  form.auto_approve = true
  form.reverify_interval_days = 0
  form.unbind_cooldown_days = 30
  form.sort_order = 0
  form.is_active = true
  form.domains_text = ''
  form.domain_match_mode = 'exact'
}

const fetchOverview = async () => {
  try {
    const res = await adminAPI.getEnterpriseOverview()
    if (res.data?.data) {
      overview.value = res.data.data
    }
  } catch {
    // ignore non-critical KPI error
  }
}

const fetchEnterprises = async (options: ListFetchOptions = {}) => {
  if (!options.preserveRows) loading.value = true
  try {
    const params: Record<string, unknown> = {
      page: pagination.value.page,
      page_size: pagination.value.page_size,
    }
    if (filters.search.trim()) params.search = filters.search.trim()
    if (filters.is_active !== '__all__') params.is_active = filters.is_active === 'true'
    const res = await adminAPI.getEnterprises(params)
    enterprises.value = res.data?.data || []
    if (res.data?.pagination) {
      pagination.value = res.data.pagination
    }
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.fetchFailed'))
    if (!options.preserveRows) enterprises.value = []
  } finally {
    if (!options.preserveRows) loading.value = false
  }
}

const handleRefresh = () => {
  refreshList(async () => {
    await Promise.all([fetchOverview(), fetchEnterprises({ preserveRows: true })])
  })
}

const handleSearch = () => {
  pagination.value.page = 1
  fetchEnterprises()
}

const handlePageChange = (page: number) => {
  pagination.value.page = page
  fetchEnterprises()
}

const openCreateModal = () => {
  resetForm()
  showFormModal.value = true
}

const openEditModal = (ent: AdminEnterprise) => {
  resetForm()
  editingId.value = ent.id
  editingDomains.value = [...(ent.domains || [])]
  form.slug = ent.slug || ''
  form.name = { ...(ent.name || {}) }
  form.badge_text = { ...(ent.badge_text || {}) }
  form.description = { ...(ent.description || {}) }
  form.logo_url = ent.logo_url || ''
  form.discount_rate = Number(ent.discount_rate) || 100
  form.price_stack_mode = ent.price_stack_mode || 'best_of'
  form.auto_approve = Boolean(ent.auto_approve)
  form.reverify_interval_days = Number(ent.reverify_interval_days) || 0
  form.unbind_cooldown_days = Number(ent.unbind_cooldown_days) ?? 30
  form.sort_order = Number(ent.sort_order) || 0
  form.is_active = Boolean(ent.is_active)
  showFormModal.value = true
}

const handleRemoveEditingDomain = async (dom: AdminEnterpriseDomain) => {
  if (!editingId.value) return
  const ok = await confirmAction({
    description: t('admin.enterprises.domains.deleteConfirm', { domain: dom.domain }),
    confirmText: t('admin.common.delete'),
    variant: 'destructive',
  })
  if (!ok) return
  try {
    await adminAPI.deleteEnterpriseDomain(editingId.value, dom.id)
    editingDomains.value = editingDomains.value.filter((item) => item.id !== dom.id)
    notifySuccess(t('admin.enterprises.deleteSuccess'))
    await Promise.all([fetchOverview(), fetchEnterprises({ preserveRows: true })])
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.deleteFailed'))
  }
}

const handleSubmitEnterprise = async () => {
  formError.value = ''
  if (!form.slug.trim()) {
    formError.value = t('admin.enterprises.form.slugRequired')
    return
  }
  const hasName = supportedLocales.some((loc) => Boolean(form.name[loc]?.trim()))
  if (!hasName) {
    formError.value = t('admin.enterprises.form.nameRequired')
    return
  }
  submitting.value = true
  try {
    const payload = {
      slug: form.slug.trim().toLowerCase(),
      name: form.name,
      badge_text: form.badge_text,
      description: form.description,
      logo_url: form.logo_url.trim(),
      discount_rate: Number(form.discount_rate) || 100,
      price_stack_mode: form.price_stack_mode,
      auto_approve: form.auto_approve,
      reverify_interval_days: Number(form.reverify_interval_days) || 0,
      unbind_cooldown_days: Number(form.unbind_cooldown_days) || 0,
      sort_order: Number(form.sort_order) || 0,
      is_active: form.is_active,
    }
    let targetId = editingId.value || 0
    const isEdit = Boolean(editingId.value)
    if (isEdit) {
      await adminAPI.updateEnterprise(targetId, payload)
    } else {
      const res = await adminAPI.createEnterprise(payload)
      targetId = Number(res.data?.data?.id || 0)
    }

    let boundCount = 0
    const failedReasons: string[] = []
    if (targetId && form.domains_text.trim()) {
      try {
        const batchRes = await adminAPI.batchAddEnterpriseDomains(targetId, {
          raw_text: form.domains_text,
          match_mode: form.domain_match_mode,
        })
        const batchData = batchRes.data?.data as
          | { created?: AdminEnterpriseDomain[]; failed?: Array<{ raw?: string; domain?: string; reason?: string }> }
          | undefined
        boundCount = batchData?.created?.length || 0
        if (Array.isArray(batchData?.failed)) {
          batchData.failed.forEach((f) => {
            failedReasons.push(`${f.raw || f.domain || ''}: ${f.reason || ''}`.trim())
          })
        }
      } catch (domainErr: any) {
        failedReasons.push(domainErr?.message || t('admin.enterprises.saveFailed'))
      }
    }

    const baseMsg = isEdit ? t('admin.enterprises.saveSuccess') : t('admin.enterprises.createSuccess')
    if (boundCount > 0) {
      notifySuccess(`${baseMsg}，${t('admin.enterprises.form.domainsBoundSuccess', { count: boundCount })}`)
    } else {
      notifySuccess(baseMsg)
    }
    if (failedReasons.length > 0) {
      notifyError(t('admin.enterprises.form.domainsPartialFailed', { reasons: failedReasons.join('；') }))
    }

    showFormModal.value = false
    await Promise.all([fetchOverview(), fetchEnterprises({ preserveRows: true })])
  } catch (err: any) {
    formError.value = err?.message || t('admin.enterprises.saveFailed')
  } finally {
    submitting.value = false
  }
}

const handleDeleteEnterprise = async (ent: AdminEnterprise) => {
  const name = getLocalizedText(ent.name) || ent.slug
  const ok = await confirmAction({
    description: t('admin.enterprises.deleteConfirm', { name }),
    confirmText: t('admin.common.delete'),
    variant: 'destructive',
  })
  if (!ok) return
  try {
    await adminAPI.deleteEnterprise(ent.id)
    notifySuccess(t('admin.enterprises.deleteSuccess'))
    await Promise.all([fetchOverview(), fetchEnterprises({ preserveRows: true })])
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.deleteFailed'))
  }
}

const goToDetail = (ent: AdminEnterprise, tab?: 'domains' | 'prices' | 'coupons' | 'audit') => {
  if (tab) {
    router.push({ path: `/enterprises/${ent.id}`, query: { tab } })
    return
  }
  router.push(`/enterprises/${ent.id}`)
}

const goToEditingDetailDomains = () => {
  if (!editingId.value) return
  const target = editingId.value
  showFormModal.value = false
  router.push({ path: `/enterprises/${target}`, query: { tab: 'domains' } })
}

// --- Settings Modal ---

const openSettingsModal = async () => {
  showSettingsModal.value = true
  settingsLoading.value = true
  try {
    const res = await adminAPI.getEnterpriseSettings()
    const data = res.data?.data as AdminEnterpriseSettings | undefined
    if (data) {
      Object.assign(settingsForm, data)
      extraBlockedText.value = (data.extra_blocked_domains || []).join('\n')
    }
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.settings.fetchFailed'))
  } finally {
    settingsLoading.value = false
  }
}

const handleSaveSettings = async () => {
  settingsSaving.value = true
  try {
    const extraDomains = extraBlockedText.value
      .split(/[\s,;]+/)
      .map((s) => s.trim().toLowerCase())
      .filter(Boolean)
    await adminAPI.updateEnterpriseSettings({
      enabled: settingsForm.enabled,
      auto_verify_on_register: settingsForm.auto_verify_on_register,
      default_unbind_cooldown_days: Number(settingsForm.default_unbind_cooldown_days) || 0,
      send_interval_seconds: Number(settingsForm.send_interval_seconds) || 60,
      hourly_send_limit: Number(settingsForm.hourly_send_limit) || 5,
      code_expire_minutes: Number(settingsForm.code_expire_minutes) || 10,
      max_verify_attempts: Number(settingsForm.max_verify_attempts) || 5,
      track_unlisted_domains: settingsForm.track_unlisted_domains,
      show_storefront_guide: settingsForm.show_storefront_guide,
      extra_blocked_domains: extraDomains,
    })
    notifySuccess(t('admin.enterprises.settings.saveSuccess'))
    showSettingsModal.value = false
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.settings.saveFailed'))
  } finally {
    settingsSaving.value = false
  }
}

// --- Unlisted Domain Requests Modal ---

const fetchDomainRequests = async (page = 1) => {
  requestsLoading.value = true
  try {
    const res = await adminAPI.getEnterpriseDomainRequests({
      page,
      page_size: requestsPagination.value.page_size,
    })
    domainRequests.value = res.data?.data || []
    if (res.data?.pagination) {
      requestsPagination.value = res.data.pagination
    }
  } catch {
    domainRequests.value = []
  } finally {
    requestsLoading.value = false
  }
}

const openRequestsModal = async () => {
  showRequestsModal.value = true
  await fetchDomainRequests(1)
}

const handleBindRequestedDomain = async (req: AdminEnterpriseDomainRequest) => {
  const entId = Number(bindTargetMap[req.domain] || 0)
  if (!entId) {
    notifyError(t('admin.enterprises.requests.selectEnterpriseFirst'))
    return
  }
  bindingDomain.value = req.domain
  try {
    await adminAPI.addEnterpriseDomain(entId, {
      domain: req.domain,
      match_mode: 'exact',
      is_active: true,
    })
    notifySuccess(t('admin.enterprises.requests.bindSuccess', { domain: req.domain }))
    await Promise.all([fetchDomainRequests(requestsPagination.value.page), fetchOverview(), fetchEnterprises({ preserveRows: true })])
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.saveFailed'))
  } finally {
    bindingDomain.value = ''
  }
}

const handleDismissDomainRequest = async (domain: string) => {
  try {
    await adminAPI.deleteEnterpriseDomainRequest(domain)
    notifySuccess(t('admin.enterprises.requests.dismissSuccess'))
    await Promise.all([fetchDomainRequests(requestsPagination.value.page), fetchOverview()])
  } catch (err: any) {
    notifyError(err?.message || t('admin.enterprises.deleteFailed'))
  }
}

useListQuery(pagination, () => fetchEnterprises(), queryFilters(filters, { is_active: ['true', 'false'] }))

onMounted(async () => {
  await Promise.all([fetchOverview(), fetchEnterprises()])
})
</script>

<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div>
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('admin.enterprises.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('admin.enterprises.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button variant="outline" size="sm" @click="openRequestsModal">
          <Inbox class="mr-1.5 h-4 w-4" />
          {{ t('admin.enterprises.requests.button') }}
          <span
            v-if="overview.pending_domain_requests > 0"
            class="ml-1.5 rounded-full bg-amber-500/15 px-1.5 py-0.5 text-xs font-medium text-amber-600 dark:text-amber-400"
          >
            {{ overview.pending_domain_requests }}
          </span>
        </Button>
        <Button v-if="canManageSettings" variant="outline" size="sm" @click="openSettingsModal">
          <Settings2 class="mr-1.5 h-4 w-4" />
          {{ t('admin.enterprises.settings.button') }}
        </Button>
        <Button variant="outline" size="sm" :disabled="refreshing" @click="handleRefresh">
          <RefreshCw class="mr-1.5 h-4 w-4" :class="{ 'animate-spin': refreshing }" />
          {{ t('admin.common.refresh') }}
        </Button>
        <Button size="sm" @click="openCreateModal">
          <Plus class="mr-1.5 h-4 w-4" />
          {{ t('admin.enterprises.createButton') }}
        </Button>
      </div>
    </div>

    <!-- KPI Cards -->
    <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
      <Card>
        <CardContent class="flex items-center justify-between p-4">
          <div>
            <div class="text-xs text-muted-foreground">{{ t('admin.enterprises.kpi.activeEnterprises') }}</div>
            <div class="mt-1 text-2xl font-semibold font-mono">{{ overview.active_enterprise_count }}</div>
          </div>
          <div class="flex h-10 w-10 items-center justify-center rounded-lg bg-primary/10 text-primary">
            <Building2 class="h-5 w-5" />
          </div>
        </CardContent>
      </Card>
      <Card>
        <CardContent class="flex items-center justify-between p-4">
          <div>
            <div class="text-xs text-muted-foreground">{{ t('admin.enterprises.kpi.activeDomains') }}</div>
            <div class="mt-1 text-2xl font-semibold font-mono">{{ overview.active_domain_count }}</div>
          </div>
          <div class="flex h-10 w-10 items-center justify-center rounded-lg bg-sky-500/10 text-sky-600 dark:text-sky-400">
            <Globe class="h-5 w-5" />
          </div>
        </CardContent>
      </Card>
      <Card>
        <CardContent class="flex items-center justify-between p-4">
          <div>
            <div class="text-xs text-muted-foreground">{{ t('admin.enterprises.kpi.monthGrants') }}</div>
            <div class="mt-1 text-2xl font-semibold font-mono">{{ overview.current_month_grants }}</div>
          </div>
          <div class="flex h-10 w-10 items-center justify-center rounded-lg bg-emerald-500/10 text-emerald-600 dark:text-emerald-400">
            <Ticket class="h-5 w-5" />
          </div>
        </CardContent>
      </Card>
      <Card class="cursor-pointer transition-colors hover:border-primary/40" @click="openRequestsModal">
        <CardContent class="flex items-center justify-between p-4">
          <div>
            <div class="text-xs text-muted-foreground">{{ t('admin.enterprises.kpi.unlistedDomains') }}</div>
            <div class="mt-1 text-2xl font-semibold font-mono">{{ overview.pending_domain_requests }}</div>
          </div>
          <div class="flex h-10 w-10 items-center justify-center rounded-lg bg-amber-500/10 text-amber-600 dark:text-amber-400">
            <Inbox class="h-5 w-5" />
          </div>
        </CardContent>
      </Card>
    </div>

    <!-- Filters -->
    <div class="flex flex-wrap items-center gap-3">
      <Input
        v-model="filters.search"
        :placeholder="t('admin.enterprises.searchPlaceholder')"
        class="w-full sm:w-72"
        @keyup.enter="handleSearch"
      />
      <Select v-model="filters.is_active" @update:model-value="handleSearch">
        <SelectTrigger class="w-40">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="__all__">{{ t('admin.common.all') }}</SelectItem>
          <SelectItem value="true">{{ t('admin.common.enabled') }}</SelectItem>
          <SelectItem value="false">{{ t('admin.common.disabled') }}</SelectItem>
        </SelectContent>
      </Select>
      <Button variant="secondary" size="sm" @click="handleSearch">
        {{ t('admin.common.search') }}
      </Button>
    </div>

    <!-- Enterprise Table -->
    <div class="rounded-lg border border-border bg-card">
      <TableSkeleton v-if="loading" :rows="5" :columns="7" />
      <Table v-else>
        <TableHeader>
          <TableRow>
            <TableHead class="w-16">ID</TableHead>
            <TableHead>{{ t('admin.enterprises.columns.enterprise') }}</TableHead>
            <TableHead>{{ t('admin.enterprises.columns.domains') }}</TableHead>
            <TableHead>{{ t('admin.enterprises.columns.discount') }}</TableHead>
            <TableHead>{{ t('admin.enterprises.columns.metrics') }}</TableHead>
            <TableHead>{{ t('admin.enterprises.columns.status') }}</TableHead>
            <TableHead class="text-right">{{ t('admin.common.actions') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-if="enterprises.length === 0">
            <TableCell colspan="7" class="py-12 text-center text-sm text-muted-foreground">
              {{ t('admin.enterprises.empty') }}
            </TableCell>
          </TableRow>
          <TableRow v-for="ent in enterprises" :key="ent.id">
            <TableCell><IdCell :value="ent.id" /></TableCell>
            <TableCell>
              <div class="flex items-center gap-3">
                <img
                  v-if="ent.logo_url"
                  :src="getImageUrl(ent.logo_url)"
                  alt=""
                  class="h-9 w-9 rounded-lg border border-border object-contain bg-muted/40 p-1"
                />
                <div v-else class="flex h-9 w-9 items-center justify-center rounded-lg bg-primary/10 text-primary">
                  <Building2 class="h-4 w-4" />
                </div>
                <div class="min-w-0">
                  <div class="flex items-center gap-2">
                    <button
                      type="button"
                      class="truncate font-medium text-foreground hover:text-primary hover:underline"
                      @click="goToDetail(ent)"
                    >
                      {{ getLocalizedText(ent.name) || ent.slug }}
                    </button>
                    <span
                      v-if="getLocalizedText(ent.badge_text)"
                      class="rounded-full bg-primary/10 px-2 py-0.5 text-[11px] font-medium text-primary"
                    >
                      {{ getLocalizedText(ent.badge_text) }}
                    </span>
                  </div>
                  <div class="text-xs font-mono text-muted-foreground">{{ ent.slug }}</div>
                </div>
              </div>
            </TableCell>
            <TableCell>
              <div class="flex flex-wrap items-center gap-1 max-w-xs">
                <span
                  v-for="dom in (ent.domains || []).slice(0, 3)"
                  :key="dom.id"
                  class="inline-flex items-center rounded-md border px-1.5 py-0.5 text-xs font-mono"
                  :class="dom.is_active ? 'border-border bg-muted/50 text-foreground' : 'border-dashed text-muted-foreground line-through'"
                >
                  @{{ dom.domain }}<span v-if="dom.match_mode === 'include_subdomains'" class="ml-0.5 text-primary">*</span>
                </span>
                <span v-if="(ent.domains || []).length > 3" class="text-xs text-muted-foreground self-center">
                  +{{ (ent.domains || []).length - 3 }}
                </span>
                <button
                  type="button"
                  class="inline-flex items-center gap-0.5 rounded-md border border-dashed border-primary/50 px-1.5 py-0.5 text-[11px] font-medium text-primary transition-colors hover:bg-primary/10"
                  @click="goToDetail(ent, 'domains')"
                >
                  <Plus class="h-3 w-3" />
                  <span>{{ t('admin.enterprises.domains.bindAction') }}</span>
                </button>
              </div>
            </TableCell>
            <TableCell>
              <div class="space-y-1">
                <div class="text-sm font-medium font-mono">
                  {{ Number(ent.discount_rate) < 100 ? `${ent.discount_rate}%` : t('admin.enterprises.noGlobalDiscount') }}
                </div>
                <div class="text-[11px] text-muted-foreground">
                  {{ ent.price_stack_mode === 'stack_after_promo' ? t('admin.enterprises.stackModes.stackAfterPromo') : t('admin.enterprises.stackModes.bestOf') }}
                </div>
              </div>
            </TableCell>
            <TableCell>
              <div class="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
                <span>{{ t('admin.enterprises.metrics.members') }}: <strong class="text-foreground">{{ ent.stats?.verified_member_count ?? 0 }}</strong></span>
                <span>{{ t('admin.enterprises.metrics.prices') }}: <strong class="text-foreground">{{ ent.stats?.price_rule_count ?? 0 }}</strong></span>
                <span>{{ t('admin.enterprises.metrics.couponRules') }}: <strong class="text-foreground">{{ ent.stats?.coupon_rule_count ?? 0 }}</strong></span>
                <span>{{ t('admin.enterprises.metrics.monthGrants') }}: <strong class="text-foreground">{{ ent.stats?.current_month_grants ?? 0 }}</strong></span>
              </div>
            </TableCell>
            <TableCell>
              <span
                class="inline-flex rounded-full border px-2 py-0.5 text-xs font-medium"
                :class="ent.is_active ? 'theme-badge-success' : 'theme-badge-warning'"
              >
                {{ ent.is_active ? t('admin.common.enabled') : t('admin.common.disabled') }}
              </span>
            </TableCell>
            <TableCell class="text-right">
              <div class="inline-flex items-center gap-1">
                <Button size="sm" variant="default" @click="goToDetail(ent)">
                  {{ t('admin.enterprises.manageButton') }}
                  <ArrowRight class="ml-1 h-3.5 w-3.5" />
                </Button>
                <Button size="sm" variant="ghost" @click="openEditModal(ent)">
                  <Edit3 class="h-4 w-4" />
                </Button>
                <Button size="sm" variant="ghost" class="text-destructive hover:text-destructive" @click="handleDeleteEnterprise(ent)">
                  <Trash2 class="h-4 w-4" />
                </Button>
              </div>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>

    <ListPagination
      v-if="pagination.total_page > 1"
      :page="pagination.page"
      :page-size="pagination.page_size"
      :total="pagination.total"
      :total-page="pagination.total_page"
      @change-page="handlePageChange"
    />

    <!-- Create / Edit Enterprise Dialog -->
    <Dialog v-model:open="showFormModal">
      <DialogScrollContent class="max-w-2xl">
        <DialogHeader>
          <DialogTitle>
            {{ editingId ? t('admin.enterprises.editTitle') : t('admin.enterprises.createTitle') }}
          </DialogTitle>
        </DialogHeader>
        <form class="space-y-4 pt-2" @submit.prevent="handleSubmitEnterprise">
          <div v-if="formError" class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
            {{ formError }}
          </div>

          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.form.slug') }} *</label>
              <Input v-model="form.slug" placeholder="e.g. bytedance" class="font-mono" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.form.sortOrder') }}</label>
              <Input v-model.number="form.sort_order" type="number" />
            </div>
          </div>

          <!-- Localized Name -->
          <div>
            <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.form.name') }} *</label>
            <div class="grid gap-2 sm:grid-cols-3">
              <div v-for="loc in supportedLocales" :key="loc">
                <Input v-model="form.name[loc]" :placeholder="loc" />
              </div>
            </div>
          </div>

          <!-- Localized Badge Text -->
          <div>
            <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.form.badgeText') }}</label>
            <div class="grid gap-2 sm:grid-cols-3">
              <div v-for="loc in supportedLocales" :key="loc">
                <Input v-model="form.badge_text[loc]" :placeholder="loc" />
              </div>
            </div>
          </div>

          <!-- Corporate Email Domains Binding -->
          <div class="space-y-3 rounded-lg border border-border bg-muted/20 p-3.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-1.5 text-xs font-medium text-foreground">
                <Globe class="h-3.5 w-3.5 text-primary" />
                <span>{{ editingId ? t('admin.enterprises.form.domainsAddMore') : t('admin.enterprises.form.domainsLabel') }}</span>
              </div>
              <button
                v-if="editingId"
                type="button"
                class="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
                @click="goToEditingDetailDomains"
              >
                <span>{{ t('admin.enterprises.form.domainsManageDetail') }}</span>
                <ArrowRight class="h-3 w-3" />
              </button>
            </div>

            <div v-if="editingId && editingDomains.length > 0" class="space-y-1.5">
              <div class="text-[11px] text-muted-foreground">{{ t('admin.enterprises.form.domainsBoundCurrent') }}</div>
              <div class="flex flex-wrap gap-1.5">
                <span
                  v-for="dom in editingDomains"
                  :key="dom.id"
                  class="inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-xs font-mono"
                  :class="dom.is_active ? 'border-border bg-background text-foreground' : 'border-dashed text-muted-foreground line-through'"
                >
                  <span>@{{ dom.domain }}<span v-if="dom.match_mode === 'include_subdomains'" class="ml-0.5 text-primary">*</span></span>
                  <button
                    type="button"
                    class="rounded p-0.5 text-muted-foreground transition-colors hover:bg-destructive/10 hover:text-destructive"
                    :aria-label="t('admin.common.delete')"
                    @click="handleRemoveEditingDomain(dom)"
                  >
                    <X class="h-3 w-3" />
                  </button>
                </span>
              </div>
            </div>

            <div class="grid gap-2.5 sm:grid-cols-12">
              <div class="sm:col-span-7">
                <Textarea
                  v-model="form.domains_text"
                  rows="3"
                  class="font-mono text-xs bg-background"
                  :placeholder="t('admin.enterprises.form.domainsPlaceholder')"
                />
              </div>
              <div class="sm:col-span-5 space-y-1.5">
                <label class="block text-[11px] font-medium text-muted-foreground">{{ t('admin.enterprises.domains.columnMode') }}</label>
                <Select v-model="form.domain_match_mode">
                  <SelectTrigger class="bg-background">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="exact">{{ t('admin.enterprises.domains.matchExact') }}</SelectItem>
                    <SelectItem value="include_subdomains">{{ t('admin.enterprises.domains.matchSubdomains') }}</SelectItem>
                  </SelectContent>
                </Select>
                <p class="text-[11px] leading-relaxed text-muted-foreground">{{ t('admin.enterprises.form.domainsHint') }}</p>
              </div>
            </div>
          </div>

          <!-- Logo -->
          <div>
            <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.form.logoUrl') }}</label>
            <MediaPicker v-model="form.logo_url" />
          </div>

          <!-- Discount & Stack Mode -->
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.form.discountRate') }}</label>
              <Input v-model.number="form.discount_rate" type="number" min="1" max="100" step="0.01" />
              <p class="mt-1 text-[11px] text-muted-foreground">{{ t('admin.enterprises.form.discountRateHint') }}</p>
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.form.priceStackMode') }}</label>
              <Select v-model="form.price_stack_mode">
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="best_of">{{ t('admin.enterprises.stackModes.bestOf') }}</SelectItem>
                  <SelectItem value="stack_after_promo">{{ t('admin.enterprises.stackModes.stackAfterPromo') }}</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>

          <!-- Lifecycle Policies -->
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.form.reverifyDays') }}</label>
              <Input v-model.number="form.reverify_interval_days" type="number" min="0" max="3650" />
              <p class="mt-1 text-[11px] text-muted-foreground">{{ t('admin.enterprises.form.reverifyDaysHint') }}</p>
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.form.unbindCooldownDays') }}</label>
              <Input v-model.number="form.unbind_cooldown_days" type="number" min="0" max="365" />
            </div>
          </div>

          <!-- Localized Description -->
          <div>
            <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.form.description') }}</label>
            <div class="grid gap-2 sm:grid-cols-3">
              <div v-for="loc in supportedLocales" :key="loc">
                <Input v-model="form.description[loc]" :placeholder="loc" />
              </div>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-6 pt-1">
            <label class="flex items-center gap-2 text-sm">
              <Switch v-model="form.is_active" />
              <span>{{ t('admin.common.enabled') }}</span>
            </label>
            <label class="flex items-center gap-2 text-sm">
              <Switch v-model="form.auto_approve" />
              <span>{{ t('admin.enterprises.form.autoApprove') }}</span>
            </label>
          </div>

          <div class="flex justify-end gap-2 border-t border-border pt-4">
            <Button type="button" variant="outline" @click="showFormModal = false">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" :disabled="submitting">
              {{ submitting ? t('admin.common.submitting') : t('admin.common.save') }}
            </Button>
          </div>
        </form>
      </DialogScrollContent>
    </Dialog>

    <!-- Global Security & Blacklist Settings Dialog -->
    <Dialog v-model:open="showSettingsModal">
      <DialogScrollContent class="max-w-2xl">
        <DialogHeader>
          <DialogTitle class="flex items-center gap-2">
            <ShieldCheck class="h-5 w-5 text-primary" />
            {{ t('admin.enterprises.settings.title') }}
          </DialogTitle>
        </DialogHeader>
        <div v-if="settingsLoading" class="py-10 text-center text-sm text-muted-foreground">{{ t('admin.common.loading') }}</div>
        <form v-else class="space-y-4 pt-2" @submit.prevent="handleSaveSettings">
          <div class="flex flex-wrap gap-6">
            <label class="flex items-center gap-2 text-sm">
              <Switch v-model="settingsForm.enabled" />
              <span>{{ t('admin.enterprises.settings.enabled') }}</span>
            </label>
            <label class="flex items-center gap-2 text-sm">
              <Switch v-model="settingsForm.auto_verify_on_register" />
              <span>{{ t('admin.enterprises.settings.autoVerifyOnRegister') }}</span>
            </label>
            <label class="flex items-center gap-2 text-sm">
              <Switch v-model="settingsForm.track_unlisted_domains" />
              <span>{{ t('admin.enterprises.settings.trackUnlisted') }}</span>
            </label>
            <label class="flex items-center gap-2 text-sm">
              <Switch v-model="settingsForm.show_storefront_guide" />
              <span>{{ t('admin.enterprises.settings.showGuide') }}</span>
            </label>
          </div>

          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.settings.sendInterval') }}</label>
              <Input v-model.number="settingsForm.send_interval_seconds" type="number" min="10" max="600" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.settings.hourlyLimit') }}</label>
              <Input v-model.number="settingsForm.hourly_send_limit" type="number" min="1" max="50" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.settings.codeExpire') }}</label>
              <Input v-model.number="settingsForm.code_expire_minutes" type="number" min="1" max="60" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.settings.maxAttempts') }}</label>
              <Input v-model.number="settingsForm.max_verify_attempts" type="number" min="1" max="20" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.settings.defaultCooldown') }}</label>
              <Input v-model.number="settingsForm.default_unbind_cooldown_days" type="number" min="0" max="365" />
            </div>
          </div>

          <div>
            <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.settings.extraBlocked') }}</label>
            <Textarea v-model="extraBlockedText" rows="3" placeholder="example-free.com&#10;temp-mail.org" class="font-mono text-xs" />
          </div>

          <div>
            <div class="mb-1.5 text-xs font-medium text-muted-foreground">{{ t('admin.enterprises.settings.builtinBlocked') }}</div>
            <div class="flex max-h-28 flex-wrap gap-1 overflow-y-auto rounded-md border border-border bg-muted/30 p-2">
              <span
                v-for="dom in settingsForm.builtin_blocked_domains || []"
                :key="dom"
                class="rounded bg-background px-1.5 py-0.5 text-[11px] font-mono text-muted-foreground border border-border/60"
              >
                {{ dom }}
              </span>
            </div>
          </div>

          <div class="flex justify-end gap-2 border-t border-border pt-4">
            <Button type="button" variant="outline" @click="showSettingsModal = false">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" :disabled="settingsSaving">
              {{ settingsSaving ? t('admin.common.submitting') : t('admin.common.save') }}
            </Button>
          </div>
        </form>
      </DialogScrollContent>
    </Dialog>

    <!-- Anonymous Unlisted Domain Demand Board Dialog -->
    <Dialog v-model:open="showRequestsModal">
      <DialogScrollContent class="max-w-3xl">
        <DialogHeader>
          <DialogTitle>{{ t('admin.enterprises.requests.title') }}</DialogTitle>
        </DialogHeader>
        <p class="text-xs text-muted-foreground">{{ t('admin.enterprises.requests.privacyNotice') }}</p>
        <div v-if="requestsLoading" class="py-8 text-center text-sm text-muted-foreground">{{ t('admin.common.loading') }}</div>
        <div v-else-if="domainRequests.length === 0" class="py-10 text-center text-sm text-muted-foreground">
          {{ t('admin.enterprises.requests.empty') }}
        </div>
        <div v-else class="rounded-lg border border-border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{{ t('admin.enterprises.requests.domain') }}</TableHead>
                <TableHead>{{ t('admin.enterprises.requests.count') }}</TableHead>
                <TableHead>{{ t('admin.enterprises.requests.lastAt') }}</TableHead>
                <TableHead class="text-right">{{ t('admin.enterprises.requests.quickBind') }}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="req in domainRequests" :key="req.domain">
                <TableCell class="font-mono text-sm">@{{ req.domain }}</TableCell>
                <TableCell class="font-mono font-medium">{{ req.request_count }}</TableCell>
                <TableCell class="text-xs text-muted-foreground">{{ formatDate(req.last_requested_at) }}</TableCell>
                <TableCell class="text-right">
                  <div class="inline-flex items-center gap-2">
                    <Select v-model="bindTargetMap[req.domain]">
                      <SelectTrigger class="h-8 w-40">
                        <SelectValue :placeholder="t('admin.enterprises.requests.chooseEnterprise')" />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem v-for="ent in enterprises" :key="ent.id" :value="String(ent.id)">
                          {{ getLocalizedText(ent.name) || ent.slug }}
                        </SelectItem>
                      </SelectContent>
                    </Select>
                    <Button
                      size="sm"
                      :disabled="bindingDomain === req.domain"
                      @click="handleBindRequestedDomain(req)"
                    >
                      {{ t('admin.enterprises.requests.bind') }}
                    </Button>
                    <Button size="sm" variant="ghost" class="text-muted-foreground" @click="handleDismissDomainRequest(req.domain)">
                      <Trash2 class="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </div>
      </DialogScrollContent>
    </Dialog>
  </div>
</template>
