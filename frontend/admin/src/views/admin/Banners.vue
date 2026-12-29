<script setup lang="ts">
import { queryFilters, useListQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useDebounceFn } from '@vueuse/core'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AdminBanner, LocalizedText } from '@/api/types'
import IdCell from '@/components/IdCell.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Dialog, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import TableSkeleton from '@/components/TableSkeleton.vue'
import ListPagination from '@/components/ListPagination.vue'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import MediaPicker from '@/components/admin/MediaPicker.vue'
import { getImageUrl } from '@/utils/image'
import { notifyError, notifySuccess } from '@/utils/notify'
import { confirmAction } from '@/utils/confirm'
import { useFormValidation, rules } from '@/composables/useFormValidation'

const { t } = useI18n()
const route = useRoute()
const loading = ref(false)
const submitting = ref(false)
const quickUpdatingId = ref<number | null>(null)
const showModal = ref(false)
const isEditing = ref(false)
const currentLang = ref('zh-CN')

type BannerDisplayStyle = 'slim' | 'pill' | 'hero' | 'glass'
type BannerDisplayScope = 'home_only' | 'all_pages'

const languages = computed(() => [
  { code: 'zh-CN', name: t('admin.common.lang.zhCN') },
  { code: 'zh-TW', name: t('admin.common.lang.zhTW') },
  { code: 'en-US', name: t('admin.common.lang.enUS') },
])

const linkTypes = computed(() => [
  { label: t('admin.banners.linkTypes.none'), value: 'none' },
  { label: t('admin.banners.linkTypes.internal'), value: 'internal' },
  { label: t('admin.banners.linkTypes.external'), value: 'external' },
])

const activeFilterOptions = computed(() => [
  { label: t('admin.banners.filters.statusAll'), value: '__all__' },
  { label: t('admin.common.enabled'), value: 'true' },
  { label: t('admin.common.disabled'), value: 'false' },
])

const positionFilterOptions = computed(() => [
  { label: t('admin.banners.positions.all'), value: '__all__' },
  { label: t('admin.banners.positions.homeHero'), value: 'home_hero' },
  { label: t('admin.banners.positions.homeBottom'), value: 'home_bottom' },
])

const positionOptions = computed(() => [
  { label: t('admin.banners.positions.homeHero'), value: 'home_hero' },
  { label: t('admin.banners.positions.homeBottom'), value: 'home_bottom' },
])

const displayStyleOptions = computed<Array<{ value: BannerDisplayStyle; label: string; desc: string }>>(() => [
  { value: 'slim', label: t('admin.banners.styles.slim'), desc: t('admin.banners.styles.slimDesc') },
  { value: 'pill', label: t('admin.banners.styles.pill'), desc: t('admin.banners.styles.pillDesc') },
  { value: 'hero', label: t('admin.banners.styles.hero'), desc: t('admin.banners.styles.heroDesc') },
  { value: 'glass', label: t('admin.banners.styles.glass'), desc: t('admin.banners.styles.glassDesc') },
])

const displayScopeOptions = computed<Array<{ value: BannerDisplayScope; label: string; desc: string }>>(() => [
  { value: 'home_only', label: t('admin.banners.scopes.homeOnly'), desc: t('admin.banners.form.displayScopeHomeHint') },
  { value: 'all_pages', label: t('admin.banners.scopes.allPages'), desc: t('admin.banners.form.displayScopeAllHint') },
])

const autoPlayPresets = [0, 3, 5, 8, 10]

const normalizeStyle = (raw?: string): BannerDisplayStyle => {
  if (raw === 'pill' || raw === 'hero' || raw === 'glass') return raw
  return 'slim'
}

const normalizeScope = (raw?: string): BannerDisplayScope => {
  return raw === 'all_pages' ? 'all_pages' : 'home_only'
}

const normalizeAutoPlay = (raw?: number): number => {
  if (typeof raw !== 'number' || !Number.isFinite(raw)) return 5
  return Math.max(0, Math.min(60, Math.round(raw)))
}

const banners = ref<AdminBanner[]>([])
const pagination = reactive({
  page: 1,
  page_size: 10,
  total: 0,
  total_page: 0,
})
const filters = reactive({
  search: '',
  position: '__all__',
  isActive: '__all__',
})

const form = reactive({
  id: 0,
  name: '',
  position: 'home_hero',
  display_style: 'slim' as BannerDisplayStyle,
  display_scope: 'home_only' as BannerDisplayScope,
  is_sticky: false,
  auto_play_seconds: 5,
  title: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' } as LocalizedText,
  subtitle: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' } as LocalizedText,
  image: '',
  mobile_image: '',
  link_type: 'none',
  link_value: '',
  open_in_new_tab: false,
  is_active: true,
  start_at: '',
  end_at: '',
  sort_order: 0,
})

const { errors, validate, clearErrors } = useFormValidation({
  name: [rules.required('This field is required')],
  position: [rules.required('This field is required')],
  image: [rules.required('This field is required')],
})

const getLocalizedText = (jsonData: LocalizedText | null | undefined) => {
  if (!jsonData) return ''
  return jsonData[currentLang.value] || jsonData['zh-CN'] || jsonData['en-US'] || ''
}

const getCurrentLangName = () => {
  return languages.value.find((item) => item.code === currentLang.value)?.name || t('admin.common.lang.zhCN')
}

const getPositionLabel = (value: string) => {
  return positionOptions.value.find((item) => item.value === value)?.label || value
}

const getDisplayStyleLabel = (value?: string) => {
  const normalized = normalizeStyle(value)
  return displayStyleOptions.value.find((item) => item.value === normalized)?.label || normalized
}

const getDisplayScopeLabel = (value?: string) => {
  const normalized = normalizeScope(value)
  return displayScopeOptions.value.find((item) => item.value === normalized)?.label || normalized
}

const getLinkTypeLabel = (value: string) => {
  return linkTypes.value.find((item) => item.value === value)?.label || value
}

const previewTitle = computed(() => String(form.title[currentLang.value] || form.title['zh-CN'] || '').trim())
const previewSubtitle = computed(() => String(form.subtitle[currentLang.value] || form.subtitle['zh-CN'] || '').trim())
const previewHasCopy = computed(() => previewTitle.value.length > 0 || previewSubtitle.value.length > 0)
const previewImageUrl = computed(() => (form.image ? getImageUrl(form.image) : ''))

const toISO = (raw: string) => {
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return ''
  return date.toISOString()
}

const toLocalInput = (raw?: string) => {
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return ''
  const offset = date.getTimezoneOffset()
  const local = new Date(date.getTime() - offset * 60000)
  return local.toISOString().slice(0, 16)
}

const normalizeFilterValue = (value: string) => (value === '__all__' ? '' : value)

const fetchBanners = async (page = 1) => {
  loading.value = true
  try {
    const normalizedIsActive = normalizeFilterValue(filters.isActive)
    const isActiveValue = normalizedIsActive === '' ? undefined : normalizedIsActive === 'true'
    const normalizedPosition = normalizeFilterValue(filters.position)
    const res = await adminAPI.getBanners({
      page,
      page_size: pagination.page_size,
      search: filters.search || undefined,
      position: normalizedPosition || undefined,
      is_active: isActiveValue,
    })
    banners.value = res.data.data || []
    const p = res.data.pagination
    if (p) {
      pagination.page = p.page
      pagination.page_size = p.page_size
      pagination.total = p.total
      pagination.total_page = p.total_page
    }
  } catch {
    banners.value = []
  } finally {
    loading.value = false
  }
}

const handleSearch = () => {
  fetchBanners(1)
}
const debouncedSearch = useDebounceFn(handleSearch, 300)

const changePage = (page: number) => {
  if (page < 1 || page > pagination.total_page) return
  fetchBanners(page)
}

const pageSizeOptions = [10, 20, 50, 100]

const changePageSize = (size: number) => {
  if (size === pagination.page_size) return
  pagination.page_size = size
  fetchBanners(1)
}

const resetForm = () => {
  currentLang.value = 'zh-CN'
  Object.assign(form, {
    id: 0,
    name: '',
    position: 'home_hero',
    display_style: 'slim' as BannerDisplayStyle,
    display_scope: 'home_only' as BannerDisplayScope,
    is_sticky: false,
    auto_play_seconds: 5,
    title: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    subtitle: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    image: '',
    mobile_image: '',
    link_type: 'none',
    link_value: '',
    open_in_new_tab: false,
    is_active: true,
    start_at: '',
    end_at: '',
    sort_order: 0,
  })
}

const openCreateModal = () => {
  isEditing.value = false
  resetForm()
  clearErrors()
  showModal.value = true
}

const openEditModal = (banner: AdminBanner) => {
  isEditing.value = true
  currentLang.value = 'zh-CN'
  Object.assign(form, {
    id: banner.id,
    name: banner.name || '',
    position: banner.position || 'home_hero',
    display_style: normalizeStyle(banner.display_style),
    display_scope: normalizeScope(banner.display_scope),
    is_sticky: Boolean(banner.is_sticky),
    auto_play_seconds: normalizeAutoPlay(banner.auto_play_seconds),
    title: {
      'zh-CN': banner.title?.['zh-CN'] || '',
      'zh-TW': banner.title?.['zh-TW'] || '',
      'en-US': banner.title?.['en-US'] || '',
    },
    subtitle: {
      'zh-CN': banner.subtitle?.['zh-CN'] || '',
      'zh-TW': banner.subtitle?.['zh-TW'] || '',
      'en-US': banner.subtitle?.['en-US'] || '',
    },
    image: banner.image || '',
    mobile_image: banner.mobile_image || '',
    link_type: banner.link_type || 'none',
    link_value: banner.link_value || '',
    open_in_new_tab: Boolean(banner.open_in_new_tab),
    is_active: Boolean(banner.is_active),
    start_at: toLocalInput(banner.start_at),
    end_at: toLocalInput(banner.end_at),
    sort_order: banner.sort_order || 0,
  })
  showModal.value = true
}

const closeModal = () => {
  showModal.value = false
  clearErrors()
}

const buildPayload = () => ({
  name: form.name,
  position: form.position,
  display_style: form.display_style,
  display_scope: form.display_scope,
  is_sticky: form.is_sticky,
  auto_play_seconds: normalizeAutoPlay(Number(form.auto_play_seconds)),
  title: form.title,
  subtitle: form.subtitle,
  image: form.image,
  mobile_image: form.mobile_image,
  link_type: form.link_type,
  link_value: form.link_type === 'none' ? '' : form.link_value,
  open_in_new_tab: form.open_in_new_tab,
  is_active: form.is_active,
  start_at: form.start_at ? toISO(form.start_at) : '',
  end_at: form.end_at ? toISO(form.end_at) : '',
  sort_order: Number(form.sort_order || 0),
})

const buildPayloadFromRow = (banner: AdminBanner, patch: Partial<AdminBanner>) => ({
  name: banner.name || '',
  position: patch.position ?? banner.position ?? 'home_hero',
  display_style: normalizeStyle(patch.display_style ?? banner.display_style),
  display_scope: normalizeScope(patch.display_scope ?? banner.display_scope),
  is_sticky: patch.is_sticky ?? Boolean(banner.is_sticky),
  auto_play_seconds: normalizeAutoPlay(patch.auto_play_seconds ?? banner.auto_play_seconds),
  title: banner.title || { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
  subtitle: banner.subtitle || { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
  image: banner.image || '',
  mobile_image: banner.mobile_image || '',
  link_type: banner.link_type || 'none',
  link_value: (banner.link_type || 'none') === 'none' ? '' : (banner.link_value || ''),
  open_in_new_tab: Boolean(banner.open_in_new_tab),
  is_active: patch.is_active ?? Boolean(banner.is_active),
  start_at: banner.start_at || '',
  end_at: banner.end_at || '',
  sort_order: Number(banner.sort_order || 0),
})

const quickUpdateBanner = async (banner: AdminBanner, patch: Partial<AdminBanner>) => {
  if (quickUpdatingId.value === banner.id) return
  const snapshot: AdminBanner = { ...banner }
  Object.assign(banner, patch)
  quickUpdatingId.value = banner.id
  try {
    const res = await adminAPI.updateBanner(banner.id, buildPayloadFromRow(snapshot, patch))
    if (res.data?.data) {
      Object.assign(banner, res.data.data)
    }
    notifySuccess(t('admin.banners.quickUpdateSuccess'))
  } catch (err: any) {
    Object.assign(banner, snapshot)
    notifyError(t('admin.banners.errors.operationFailed', { message: err?.message || '' }))
  } finally {
    quickUpdatingId.value = null
  }
}

const handleSubmit = async () => {
  if (!validate({ name: form.name, position: form.position, image: form.image } as Record<string, unknown>)) return
  submitting.value = true
  try {
    const payload = buildPayload()
    if (isEditing.value && form.id) {
      await adminAPI.updateBanner(form.id, payload)
    } else {
      await adminAPI.createBanner(payload)
    }
    closeModal()
    fetchBanners(1)
  } catch (err: any) {
    notifyError(t('admin.banners.errors.operationFailed', { message: err?.message || '' }))
  } finally {
    submitting.value = false
  }
}

const handleDelete = async (banner: AdminBanner) => {
  const confirmed = await confirmAction({
    description: t('admin.banners.confirmDelete', { name: banner.name || '#' + banner.id }),
    confirmText: t('admin.common.delete'),
    variant: 'destructive',
  })
  if (!confirmed) return
  try {
    await adminAPI.deleteBanner(banner.id)
    fetchBanners(pagination.page)
  } catch (err: any) {
    notifyError(t('admin.banners.errors.deleteFailed', { message: err?.message || '' }))
  }
}

const openEditById = async (rawId: unknown) => {
  const id = Number(rawId)
  if (!Number.isFinite(id) || id <= 0) return
  try {
    const res = await adminAPI.getBanner(id)
    openEditModal(res.data.data)
  } catch (err: any) {
    notifyError(t('admin.banners.errors.operationFailed', { message: err?.message || '' }))
  }
}

useListQuery(pagination, fetchBanners, queryFilters(filters, {
  position: positionFilterOptions.value.map(item => item.value),
  isActive: activeFilterOptions.value.map(item => item.value),
}), pageSizeOptions)

onMounted(() => {
  fetchBanners(pagination.page)
  if (route.query.banner_id) {
    openEditById(route.query.banner_id)
  }
})

watch(
  () => route.query.banner_id,
  (value) => {
    if (value) {
      openEditById(value)
    }
  }
)
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <h1 class="text-2xl font-semibold">{{ t('admin.banners.title') }}</h1>
      <Button class="w-full sm:w-auto" @click="openCreateModal">{{ t('admin.banners.create') }}</Button>
    </div>

    <div class="rounded-xl border border-border bg-card p-4 shadow-sm">
      <div class="flex flex-wrap items-center gap-3">
        <div class="w-full md:w-72">
          <Input v-model="filters.search" :placeholder="t('admin.banners.searchPlaceholder')" @update:modelValue="debouncedSearch" />
        </div>
        <Select v-model="filters.position" @update:modelValue="handleSearch">
          <SelectTrigger class="h-9 w-full md:w-[220px]">
            <SelectValue :placeholder="t('admin.banners.filters.positionPlaceholder')" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem v-for="item in positionFilterOptions" :key="item.value" :value="item.value">{{ item.label }}</SelectItem>
          </SelectContent>
        </Select>
        <Select v-model="filters.isActive" @update:modelValue="handleSearch">
          <SelectTrigger class="h-9 w-full md:w-[180px]">
            <SelectValue :placeholder="t('admin.banners.filters.statusPlaceholder')" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem v-for="item in activeFilterOptions" :key="item.value" :value="item.value">{{ item.label }}</SelectItem>
          </SelectContent>
        </Select>
      </div>
    </div>

    <div class="rounded-xl border border-border bg-card overflow-x-auto">
      <Table class="min-w-[1160px]">
        <TableHeader class="border-b border-border bg-muted/40 text-xs uppercase text-muted-foreground">
          <TableRow>
            <TableHead class="px-5 py-3">{{ t('admin.banners.table.id') }}</TableHead>
            <TableHead class="min-w-[96px] px-4 py-3">{{ t('admin.banners.table.image') }}</TableHead>
            <TableHead class="min-w-[180px] px-4 py-3">{{ t('admin.banners.table.name') }}</TableHead>
            <TableHead class="min-w-[140px] px-4 py-3">{{ t('admin.banners.table.position') }}</TableHead>
            <TableHead class="min-w-[165px] px-4 py-3">{{ t('admin.banners.table.style') }}</TableHead>
            <TableHead class="min-w-[100px] px-4 py-3">{{ t('admin.banners.table.sticky') }}</TableHead>
            <TableHead class="px-4 py-3">{{ t('admin.banners.table.sort') }}</TableHead>
            <TableHead class="min-w-[100px] px-4 py-3">{{ t('admin.banners.table.status') }}</TableHead>
            <TableHead class="min-w-[140px] px-5 py-3 text-right">{{ t('admin.banners.table.action') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody class="divide-y divide-border">
          <TableRow v-if="loading">
            <TableCell :colspan="9" class="p-0">
              <TableSkeleton :columns="9" :rows="5" />
            </TableCell>
          </TableRow>
          <TableRow v-else-if="banners.length === 0">
            <TableCell colspan="9" class="px-6 py-8 text-center text-muted-foreground">{{ t('admin.banners.empty') }}</TableCell>
          </TableRow>
          <TableRow v-for="banner in banners" :key="banner.id" class="hover:bg-muted/30">
            <TableCell class="px-5 py-4">
              <IdCell :value="banner.id" />
            </TableCell>
            <TableCell class="min-w-[96px] px-4 py-4">
              <img v-if="banner.image" :src="getImageUrl(banner.image)" class="h-12 w-24 shrink-0 rounded-md border border-border/60 object-cover" />
            </TableCell>
            <TableCell class="min-w-[180px] px-4 py-4 space-y-1">
              <div class="break-words font-medium text-foreground">{{ banner.name }}</div>
              <div v-if="getLocalizedText(banner.title)" class="break-words text-xs text-muted-foreground">{{ getLocalizedText(banner.title) }}</div>
              <div class="flex flex-wrap items-center gap-1.5 pt-0.5 text-[11px]">
                <span class="rounded-full border border-border bg-secondary/60 px-2 py-0.5 text-muted-foreground">
                  {{ getDisplayScopeLabel(banner.display_scope) }}
                </span>
                <span class="rounded-full border border-border bg-secondary/60 px-2 py-0.5 font-mono text-muted-foreground">
                  {{ normalizeAutoPlay(banner.auto_play_seconds) > 0 ? t('admin.banners.badges.autoPlay', { seconds: normalizeAutoPlay(banner.auto_play_seconds) }) : t('admin.banners.badges.autoPlayOff') }}
                </span>
                <span class="text-muted-foreground">{{ getLinkTypeLabel(banner.link_type) }}</span>
              </div>
            </TableCell>
            <TableCell class="min-w-[140px] px-4 py-4">
              <Select
                :model-value="banner.position || 'home_hero'"
                :disabled="quickUpdatingId === banner.id"
                @update:model-value="(val) => quickUpdateBanner(banner, { position: String(val) })"
              >
                <SelectTrigger class="h-8 w-[132px] text-xs" :data-testid="`banner-position-${banner.id}`">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem v-for="item in positionOptions" :key="item.value" :value="item.value">{{ item.label }}</SelectItem>
                </SelectContent>
              </Select>
            </TableCell>
            <TableCell class="min-w-[165px] px-4 py-4">
              <Select
                :model-value="normalizeStyle(banner.display_style)"
                :disabled="quickUpdatingId === banner.id"
                @update:model-value="(val) => quickUpdateBanner(banner, { display_style: normalizeStyle(String(val)) })"
              >
                <SelectTrigger class="h-8 w-[152px] text-xs" :data-testid="`banner-style-${banner.id}`">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem v-for="item in displayStyleOptions" :key="item.value" :value="item.value">{{ item.label }}</SelectItem>
                </SelectContent>
              </Select>
            </TableCell>
            <TableCell class="min-w-[100px] px-4 py-4">
              <div class="flex items-center gap-2">
                <Switch
                  :model-value="Boolean(banner.is_sticky)"
                  :disabled="quickUpdatingId === banner.id"
                  :data-testid="`banner-sticky-${banner.id}`"
                  @update:model-value="(val) => quickUpdateBanner(banner, { is_sticky: Boolean(val) })"
                />
                <span v-if="banner.is_sticky" class="text-[11px] font-medium text-amber-700 dark:text-amber-300">
                  {{ banner.position === 'home_bottom' ? t('admin.banners.badges.floatingBottom') : t('admin.banners.badges.sticky') }}
                </span>
              </div>
            </TableCell>
            <TableCell class="px-4 py-4 text-xs text-muted-foreground font-mono">{{ banner.sort_order || 0 }}</TableCell>
            <TableCell class="min-w-[100px] px-4 py-4">
              <div class="flex items-center gap-2">
                <Switch
                  :model-value="Boolean(banner.is_active)"
                  :disabled="quickUpdatingId === banner.id"
                  :data-testid="`banner-active-${banner.id}`"
                  @update:model-value="(val) => quickUpdateBanner(banner, { is_active: Boolean(val) })"
                />
                <span class="text-xs" :class="banner.is_active ? 'text-emerald-700 dark:text-emerald-300 font-medium' : 'text-muted-foreground'">
                  {{ banner.is_active ? t('admin.common.enabled') : t('admin.common.disabled') }}
                </span>
              </div>
            </TableCell>
            <TableCell class="min-w-[140px] px-5 py-4 text-right">
              <div class="flex flex-wrap items-center justify-end gap-2">
                <Button size="sm" variant="outline" @click="openEditModal(banner)">{{ t('admin.banners.actions.edit') }}</Button>
                <Button size="sm" variant="destructive" @click="handleDelete(banner)">{{ t('admin.banners.actions.delete') }}</Button>
              </div>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>

      <ListPagination
        :page="pagination.page"
        :total-page="pagination.total_page"
        :total="pagination.total"
        :page-size="pagination.page_size"
        :page-size-options="pageSizeOptions"
        @change-page="changePage"
        @change-page-size="changePageSize"
      />
    </div>

    <Dialog v-model:open="showModal" @update:open="(value) => { if (!value) closeModal() }">
      <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-4xl p-4 sm:p-6" @interact-outside="(e) => e.preventDefault()">
        <DialogHeader>
          <DialogTitle>{{ isEditing ? t('admin.banners.modal.editTitle') : t('admin.banners.modal.createTitle') }}</DialogTitle>
        </DialogHeader>

        <form class="space-y-6" @submit.prevent="handleSubmit">
          <div class="border-b border-border">
            <div class="flex gap-4 overflow-x-auto pb-1">
              <button
                v-for="lang in languages"
                :key="lang.code"
                type="button"
                class="shrink-0 border-b-2 px-4 py-2 text-sm font-medium"
                :class="currentLang === lang.code ? 'border-primary text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'"
                @click="currentLang = lang.code"
              >
                {{ lang.name }}
              </button>
            </div>
          </div>

          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.name') }}</label>
              <Input v-model="form.name" :placeholder="t('admin.banners.form.namePlaceholder')" />
              <p v-if="errors.name" class="text-xs text-destructive mt-1">{{ errors.name }}</p>
            </div>
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.position') }}</label>
              <Select v-model="form.position">
                <SelectTrigger class="h-9 w-full">
                  <SelectValue :placeholder="t('admin.banners.form.positionPlaceholder')" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem v-for="item in positionOptions" :key="item.value" :value="item.value">{{ item.label }}</SelectItem>
                </SelectContent>
              </Select>
              <p v-if="errors.position" class="text-xs text-destructive mt-1">{{ errors.position }}</p>
            </div>

            <!-- Visual Display Style Picker -->
            <div class="md:col-span-2 space-y-2">
              <label class="block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.displayStyle') }}</label>
              <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
                <button
                  v-for="opt in displayStyleOptions"
                  :key="opt.value"
                  type="button"
                  class="rounded-xl border p-2.5 text-left space-y-2 transition-all"
                  :class="form.display_style === opt.value ? 'border-primary bg-primary/8 ring-1 ring-primary/40' : 'border-border bg-card hover:border-primary/40'"
                  @click="form.display_style = opt.value"
                >
                  <div v-if="opt.value === 'slim'" class="h-10 rounded-lg bg-gradient-to-r from-slate-900 via-slate-800 to-indigo-900 p-1.5 flex items-end justify-between">
                    <span class="h-1.5 w-12 rounded bg-white/80" />
                    <span class="h-2.5 w-6 rounded-full bg-white" />
                  </div>
                  <div v-else-if="opt.value === 'pill'" class="h-10 rounded-lg bg-secondary/80 px-1.5 flex items-center">
                    <div class="h-5 w-full rounded-full border border-border bg-card px-1.5 flex items-center justify-between gap-1">
                      <span class="h-3 w-4 shrink-0 rounded bg-gradient-to-r from-slate-800 to-indigo-700" />
                      <span class="h-1.5 flex-1 rounded bg-foreground/35" />
                      <span class="h-2.5 w-5 shrink-0 rounded-full bg-primary" />
                    </div>
                  </div>
                  <div v-else-if="opt.value === 'hero'" class="h-10 rounded-lg bg-gradient-to-r from-slate-900 via-slate-800 to-indigo-900 p-1.5 flex flex-col justify-between">
                    <span class="h-1.5 w-7 rounded-full bg-emerald-400/85" />
                    <div class="flex items-end justify-between">
                      <span class="h-2 w-14 rounded bg-white/85" />
                      <span class="h-2.5 w-6 rounded-full bg-white" />
                    </div>
                  </div>
                  <div v-else class="h-10 rounded-lg border border-border bg-secondary/50 p-1.5 grid grid-cols-12 gap-1.5 items-center">
                    <div class="col-span-7 space-y-1">
                      <div class="h-1.5 w-11 rounded bg-foreground/65" />
                      <div class="h-1 w-8 rounded bg-muted-foreground/50" />
                    </div>
                    <div class="col-span-5 h-full rounded bg-gradient-to-br from-slate-800 to-indigo-800" />
                  </div>
                  <div>
                    <div class="text-xs font-semibold text-foreground">{{ opt.label }}</div>
                    <div class="text-[11px] text-muted-foreground leading-tight">{{ opt.desc }}</div>
                  </div>
                </button>
              </div>
            </div>

            <!-- Display Scope Picker -->
            <div class="md:col-span-2 space-y-2">
              <label class="block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.displayScope') }}</label>
              <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                <button
                  v-for="opt in displayScopeOptions"
                  :key="opt.value"
                  type="button"
                  class="rounded-xl border p-3 text-left transition-all"
                  :class="form.display_scope === opt.value ? 'border-primary bg-primary/8 ring-1 ring-primary/40' : 'border-border bg-card hover:border-primary/40'"
                  @click="form.display_scope = opt.value"
                >
                  <div class="text-xs font-semibold text-foreground">{{ opt.label }}</div>
                  <div class="mt-0.5 text-[11px] text-muted-foreground leading-relaxed">{{ opt.desc }}</div>
                </button>
              </div>
            </div>

            <!-- Auto-Play Seconds + Sticky Toggle -->
            <div class="rounded-xl border border-border bg-secondary/35 px-4 py-3 space-y-2">
              <div class="flex items-center justify-between gap-2">
                <label class="text-xs font-semibold text-foreground">{{ t('admin.banners.form.autoPlaySeconds') }}</label>
                <Input
                  v-model.number="form.auto_play_seconds"
                  type="number"
                  min="0"
                  max="60"
                  class="h-8 w-20 text-center font-mono text-xs"
                />
              </div>
              <div class="flex flex-wrap gap-1.5">
                <button
                  v-for="sec in autoPlayPresets"
                  :key="sec"
                  type="button"
                  class="rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors"
                  :class="Number(form.auto_play_seconds) === sec ? 'border-primary bg-primary text-primary-foreground' : 'border-border bg-card text-muted-foreground hover:border-primary/50'"
                  @click="form.auto_play_seconds = sec"
                >
                  {{ sec === 0 ? t('admin.banners.form.autoPlayOff') : `${sec}s` }}
                </button>
              </div>
              <p class="text-[11px] text-muted-foreground leading-relaxed">{{ t('admin.banners.form.autoPlayHint') }}</p>
            </div>

            <div class="rounded-xl border border-border bg-secondary/35 px-4 py-3 flex flex-col justify-between gap-2">
              <div class="flex items-center justify-between gap-3">
                <div class="text-xs font-semibold text-foreground">{{ t('admin.banners.form.isSticky') }}</div>
                <Switch v-model="form.is_sticky" />
              </div>
              <p class="text-[11px] text-muted-foreground leading-relaxed">
                {{ form.position === 'home_bottom' ? t('admin.banners.form.stickyHintBottom') : t('admin.banners.form.stickyHintTop') }}
              </p>
            </div>

            <!-- Live WYSIWYG Preview -->
            <div class="md:col-span-2 rounded-xl border border-dashed border-border bg-muted/20 p-3.5 space-y-2.5">
              <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
                <span class="font-semibold text-foreground">{{ t('admin.banners.form.previewTitle') }}</span>
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="rounded-full bg-secondary px-2 py-0.5 text-[11px] font-medium text-foreground">{{ getPositionLabel(form.position) }}</span>
                  <span class="rounded-full bg-primary/10 px-2 py-0.5 text-[11px] font-medium text-primary">{{ getDisplayStyleLabel(form.display_style) }}</span>
                  <span class="rounded-full bg-secondary px-2 py-0.5 text-[11px] font-medium text-muted-foreground">{{ getDisplayScopeLabel(form.display_scope) }}</span>
                  <span class="rounded-full bg-secondary px-2 py-0.5 font-mono text-[11px] text-muted-foreground">
                    {{ normalizeAutoPlay(Number(form.auto_play_seconds)) > 0 ? t('admin.banners.badges.autoPlay', { seconds: normalizeAutoPlay(Number(form.auto_play_seconds)) }) : t('admin.banners.badges.autoPlayOff') }}
                  </span>
                  <span v-if="form.is_sticky" class="rounded-full bg-amber-500/15 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:text-amber-300">
                    {{ form.position === 'home_bottom' ? t('admin.banners.badges.floatingBottom') : t('admin.banners.badges.sticky') }}
                  </span>
                </div>
              </div>

              <!-- Pill Style Preview -->
              <div
                v-if="form.display_style === 'pill'"
                class="rounded-2xl border border-border bg-card px-3 py-2 shadow-xs flex items-center justify-between gap-3"
              >
                <div class="flex min-w-0 items-center gap-2.5">
                  <img v-if="previewImageUrl" :src="previewImageUrl" alt="" class="h-8 w-12 shrink-0 rounded-lg object-cover" />
                  <div v-else class="h-8 w-12 shrink-0 rounded-lg bg-gradient-to-r from-slate-900 to-indigo-900" />
                  <div class="min-w-0">
                    <div class="truncate text-xs font-bold text-foreground">{{ previewTitle || form.name || t('admin.banners.form.titlePlaceholder') }}</div>
                    <div v-if="previewSubtitle" class="truncate text-[11px] text-muted-foreground">{{ previewSubtitle }}</div>
                  </div>
                </div>
                <span v-if="form.link_type !== 'none'" class="shrink-0 rounded-full bg-primary px-3 py-1 text-[11px] font-semibold text-primary-foreground">
                  {{ t('admin.banners.form.previewCta') }}
                </span>
              </div>

              <!-- Glass Split Style Preview -->
              <div
                v-else-if="form.display_style === 'glass'"
                class="rounded-2xl border border-border bg-card p-3.5 shadow-xs grid grid-cols-1 gap-3 sm:grid-cols-12 items-center"
              >
                <div class="sm:col-span-7 space-y-1.5 min-w-0">
                  <div class="line-clamp-2 text-sm font-bold text-foreground">{{ previewTitle || form.name || t('admin.banners.form.titlePlaceholder') }}</div>
                  <div v-if="previewSubtitle" class="line-clamp-2 text-xs text-muted-foreground">{{ previewSubtitle }}</div>
                  <span v-if="form.link_type !== 'none'" class="inline-flex rounded-full bg-primary px-3 py-1 text-[11px] font-semibold text-primary-foreground">
                    {{ t('admin.banners.form.previewCta') }}
                  </span>
                </div>
                <div class="sm:col-span-5">
                  <img v-if="previewImageUrl" :src="previewImageUrl" alt="" class="aspect-[16/9] w-full rounded-xl object-cover" />
                  <div v-else class="aspect-[16/9] w-full rounded-xl bg-gradient-to-br from-slate-900 via-slate-800 to-indigo-900" />
                </div>
              </div>

              <!-- Slim / Hero Card Preview -->
              <div
                v-else
                class="relative isolate overflow-hidden rounded-2xl border border-border/80 bg-neutral-900 text-white p-4 flex flex-col justify-end"
                :class="form.display_style === 'hero' ? 'min-h-[148px]' : 'min-h-[104px]'"
              >
                <img v-if="previewImageUrl" :src="previewImageUrl" alt="" class="absolute inset-0 -z-20 h-full w-full object-cover" />
                <div v-else class="absolute inset-0 -z-20 bg-gradient-to-r from-slate-950 via-slate-800 to-indigo-900" />
                <div v-if="previewHasCopy" class="absolute inset-0 -z-10 bg-gradient-to-r from-black/65 via-black/30 to-transparent" />
                <div v-if="previewHasCopy" class="flex flex-wrap items-end justify-between gap-3">
                  <div class="min-w-0 max-w-xl space-y-1">
                    <div v-if="previewTitle" class="line-clamp-2 text-sm sm:text-base font-extrabold">{{ previewTitle }}</div>
                    <div v-if="previewSubtitle" class="line-clamp-1 text-xs text-white/80">{{ previewSubtitle }}</div>
                  </div>
                  <span v-if="form.link_type !== 'none'" class="shrink-0 rounded-full bg-white px-3 py-1 text-[11px] font-bold text-slate-900">
                    {{ t('admin.banners.form.previewCta') }}
                  </span>
                </div>
                <div v-else class="text-[11px] text-white/80 drop-shadow">
                  {{ t('admin.banners.form.previewEmptyCopy') }}
                </div>
              </div>
            </div>

            <div class="md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.title', { lang: getCurrentLangName() }) }}</label>
              <Input v-model="form.title[currentLang]" :placeholder="t('admin.banners.form.titlePlaceholder')" />
            </div>

            <div class="md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.subtitle', { lang: getCurrentLangName() }) }}</label>
              <Input v-model="form.subtitle[currentLang]" :placeholder="t('admin.banners.form.subtitlePlaceholder')" />
            </div>

            <div class="md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.image') }}</label>
              <MediaPicker v-model="form.image" scene="banner" />
              <p v-if="errors.image" class="text-xs text-destructive mt-1">{{ errors.image }}</p>
            </div>

            <div class="md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.mobileImage') }}</label>
              <MediaPicker v-model="form.mobile_image" scene="banner" />
              <Input v-model="form.mobile_image" class="mt-2" :placeholder="t('admin.banners.form.mobileImagePlaceholder')" />
            </div>

            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.linkType') }}</label>
              <Select v-model="form.link_type">
                <SelectTrigger class="h-9 w-full">
                  <SelectValue :placeholder="t('admin.banners.form.linkTypePlaceholder')" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem v-for="item in linkTypes" :key="item.value" :value="item.value">{{ item.label }}</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.linkValue') }}</label>
              <Input v-model="form.link_value" :disabled="form.link_type === 'none'" :placeholder="t('admin.banners.form.linkValuePlaceholder')" />
            </div>

            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.startAt') }}</label>
              <Input v-model="form.start_at" type="datetime-local" />
            </div>
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.endAt') }}</label>
              <Input v-model="form.end_at" type="datetime-local" />
            </div>

            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.banners.form.sortOrder') }}</label>
              <Input v-model.number="form.sort_order" type="number" placeholder="0" />
            </div>

            <div class="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center sm:gap-6">
              <Label class="inline-flex items-center gap-2 text-sm text-muted-foreground cursor-pointer">
                <Switch v-model="form.is_active" />
                {{ t('admin.banners.form.activeNow') }}
              </Label>
              <Label class="inline-flex items-center gap-2 text-sm text-muted-foreground cursor-pointer">
                <Switch v-model="form.open_in_new_tab" />
                {{ t('admin.banners.form.openInNewTab') }}
              </Label>
            </div>
          </div>

          <div class="flex flex-col-reverse gap-3 border-t border-border pt-6 sm:flex-row sm:justify-end">
            <Button type="button" variant="outline" class="w-full sm:w-auto" @click="closeModal">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" class="w-full sm:w-auto" :disabled="submitting">{{ isEditing ? t('admin.banners.actions.saveChanges') : t('admin.banners.actions.createNow') }}</Button>
          </div>
        </form>
      </DialogScrollContent>
    </Dialog>
  </div>
</template>
