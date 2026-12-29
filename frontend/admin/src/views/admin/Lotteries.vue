<script setup lang="ts">
import { queryFilters, useListQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Copy, Gift, KeyRound, Plus, ScrollText, Sparkles, Trash2 } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import ListPagination from '@/components/ListPagination.vue'
import TableSkeleton from '@/components/TableSkeleton.vue'
import { confirmAction } from '@/utils/confirm'
import { formatDate, getLocalizedText } from '@/utils/format'
import { notifyError, notifySuccess } from '@/utils/notify'

type LocaleCode = 'zh-CN' | 'zh-TW' | 'en-US'
type LocalizedMap = Record<LocaleCode, string>

interface PrizeFormItem {
  id: number
  slot_index: number
  name: LocalizedMap
  subtitle: LocalizedMap
  icon_url: string
  prize_type: 'wallet_balance' | 'coupon' | 'cdk' | 'thanks'
  reward_amount: number
  coupon_type: 'fixed' | 'percent'
  coupon_min_amount: number
  coupon_max_discount: number
  coupon_valid_days: number
  weight: number
  total_stock: number
  issued_count: number
  per_user_limit: number
  is_broadcast: boolean
  is_highlight: boolean
  available_code_count: number
}

interface CampaignRow {
  id: number
  slug: string
  title: Record<string, string>
  subtitle?: Record<string, string>
  status: string
  starts_at?: string | null
  ends_at?: string | null
  min_order_amount: string
  chances_per_order: number
  order_step_amount: string
  max_chances_per_order: number
  daily_draw_limit: number
  total_draw_limit: number
  chance_expire_days: number
  guarantee_after: number
  show_entry: boolean
  sort_order: number
  stats?: {
    total_draws: number
    total_winners: number
    total_grants: number
  }
}

const { t } = useI18n()

const languages: Array<{ code: LocaleCode; label: string }> = [
  { code: 'zh-CN', label: '简体中文' },
  { code: 'zh-TW', label: '繁體中文' },
  { code: 'en-US', label: 'English' },
]

const loading = ref(true)
const saving = ref(false)
const campaigns = ref<CampaignRow[]>([])
const pagination = ref({ page: 1, page_size: 20, total: 0, total_page: 1 })
const filters = reactive({
  status: '__all__',
  keyword: '',
})

const editModalOpen = ref(false)
const editingId = ref<number | null>(null)
const currentLang = ref<LocaleCode>('zh-CN')

const emptyLocalized = (zh = '', tw = '', en = ''): LocalizedMap => ({
  'zh-CN': zh,
  'zh-TW': tw || zh,
  'en-US': en || zh,
})

const normalizeLocalized = (raw?: Record<string, unknown> | null): LocalizedMap => ({
  'zh-CN': String(raw?.['zh-CN'] || ''),
  'zh-TW': String(raw?.['zh-TW'] || ''),
  'en-US': String(raw?.['en-US'] || ''),
})

const createDefaultPrizes = (): PrizeFormItem[] => [
  { id: 0, slot_index: 0, name: emptyLocalized('88 元余额大奖', '88 元餘額大獎', '88 Wallet Bonus'), subtitle: emptyLocalized('自动入账', '自動入帳', 'Auto credit'), icon_url: '', prize_type: 'wallet_balance', reward_amount: 88, coupon_type: 'fixed', coupon_min_amount: 0, coupon_max_discount: 0, coupon_valid_days: 30, weight: 2, total_stock: 5, issued_count: 0, per_user_limit: 1, is_broadcast: true, is_highlight: true, available_code_count: 0 },
  { id: 0, slot_index: 1, name: emptyLocalized('5 元无门槛券', '5 元無門檻券', '5 Off Coupon'), subtitle: emptyLocalized('全场通用', '全場通用', 'Sitewide'), icon_url: '', prize_type: 'coupon', reward_amount: 5, coupon_type: 'fixed', coupon_min_amount: 0, coupon_max_discount: 0, coupon_valid_days: 30, weight: 20, total_stock: -1, issued_count: 0, per_user_limit: 0, is_broadcast: true, is_highlight: false, available_code_count: 0 },
  { id: 0, slot_index: 2, name: emptyLocalized('10 元余额红包', '10 元餘額紅包', '10 Wallet Bonus'), subtitle: emptyLocalized('实时到账', '即時到帳', 'Instant'), icon_url: '', prize_type: 'wallet_balance', reward_amount: 10, coupon_type: 'fixed', coupon_min_amount: 0, coupon_max_discount: 0, coupon_valid_days: 30, weight: 10, total_stock: 50, issued_count: 0, per_user_limit: 2, is_broadcast: true, is_highlight: false, available_code_count: 0 },
  { id: 0, slot_index: 3, name: emptyLocalized('谢谢参与', '謝謝參與', 'Better Luck Next Time'), subtitle: emptyLocalized('再接再厉', '再接再厲', 'Try again'), icon_url: '', prize_type: 'thanks', reward_amount: 0, coupon_type: 'fixed', coupon_min_amount: 0, coupon_max_discount: 0, coupon_valid_days: 30, weight: 30, total_stock: -1, issued_count: 0, per_user_limit: 0, is_broadcast: false, is_highlight: false, available_code_count: 0 },
  { id: 0, slot_index: 4, name: emptyLocalized('神秘 CDK 兑换码', '神秘 CDK 兌換碼', 'Mystery CDK Code'), subtitle: emptyLocalized('限量发放', '限量發放', 'Limited'), icon_url: '', prize_type: 'cdk', reward_amount: 0, coupon_type: 'fixed', coupon_min_amount: 0, coupon_max_discount: 0, coupon_valid_days: 30, weight: 5, total_stock: 20, issued_count: 0, per_user_limit: 1, is_broadcast: true, is_highlight: true, available_code_count: 0 },
  { id: 0, slot_index: 5, name: emptyLocalized('9 折专属优惠券', '9 折專屬優惠券', '10% Off Coupon'), subtitle: emptyLocalized('30 天有效', '30 天有效', '30 days'), icon_url: '', prize_type: 'coupon', reward_amount: 10, coupon_type: 'percent', coupon_min_amount: 20, coupon_max_discount: 30, coupon_valid_days: 30, weight: 15, total_stock: -1, issued_count: 0, per_user_limit: 0, is_broadcast: true, is_highlight: false, available_code_count: 0 },
  { id: 0, slot_index: 6, name: emptyLocalized('2 元余额红包', '2 元餘額紅包', '2 Wallet Bonus'), subtitle: emptyLocalized('自动入账', '自動入帳', 'Instant'), icon_url: '', prize_type: 'wallet_balance', reward_amount: 2, coupon_type: 'fixed', coupon_min_amount: 0, coupon_max_discount: 0, coupon_valid_days: 30, weight: 18, total_stock: -1, issued_count: 0, per_user_limit: 0, is_broadcast: false, is_highlight: false, available_code_count: 0 },
  { id: 0, slot_index: 7, name: emptyLocalized('谢谢参与', '謝謝參與', 'Try Again'), subtitle: emptyLocalized('好运在下一抽', '好運在下一抽', 'Next spin'), icon_url: '', prize_type: 'thanks', reward_amount: 0, coupon_type: 'fixed', coupon_min_amount: 0, coupon_max_discount: 0, coupon_valid_days: 30, weight: 20, total_stock: -1, issued_count: 0, per_user_limit: 0, is_broadcast: false, is_highlight: false, available_code_count: 0 },
]

const form = reactive({
  slug: '',
  title: emptyLocalized(),
  subtitle: emptyLocalized(),
  rules: emptyLocalized(),
  banner_url: '',
  status: 'active',
  starts_at: '',
  ends_at: '',
  min_order_amount: 0,
  chances_per_order: 1,
  order_step_amount: 0,
  max_chances_per_order: 10,
  daily_draw_limit: 0,
  total_draw_limit: 0,
  chance_expire_days: 30,
  guarantee_after: 0,
  show_entry: true,
  sort_order: 0,
  prizes: createDefaultPrizes(),
})

const totalWeight = computed(() => form.prizes.reduce((sum, p) => sum + Math.max(0, Number(p.weight) || 0), 0))
const prizeProbability = (weight: number) => {
  const total = totalWeight.value
  if (total <= 0) return '0.0'
  return (((Math.max(0, Number(weight) || 0)) / total) * 100).toFixed(1)
}
const currentLangName = computed(() => languages.find(item => item.code === currentLang.value)?.label || currentLang.value)

const toDatetimeLocal = (iso?: string | null) => {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

const fromDatetimeLocal = (val: string) => {
  const trimmed = val.trim()
  if (!trimmed) return ''
  const d = new Date(trimmed)
  return Number.isNaN(d.getTime()) ? '' : d.toISOString()
}

const fetchCampaigns = async (page = pagination.value.page) => {
  loading.value = true
  try {
    const res = await adminAPI.getLotteries({
      page,
      page_size: pagination.value.page_size,
      status: filters.status === '__all__' ? '' : filters.status,
      keyword: filters.keyword.trim(),
    })
    campaigns.value = Array.isArray(res.data?.data) ? res.data.data : []
    if (res.data?.pagination) {
      pagination.value = res.data.pagination
    }
  } catch (err: any) {
    notifyError(err?.message)
  } finally {
    loading.value = false
  }
}

const openCreateModal = () => {
  editingId.value = null
  currentLang.value = 'zh-CN'
  Object.assign(form, {
    slug: `lucky-${new Date().getFullYear()}`,
    title: emptyLocalized('下单有礼 · 幸运九宫格', '下單有禮 · 幸運九宮格', 'Order & Win · Lucky Draw'),
    subtitle: emptyLocalized('完成支付即可获得抽奖机会，余额/优惠券/CDK 即时到账', '完成付款即可獲得抽獎機會，餘額/優惠券/CDK 即時到帳', 'Earn draw chances on every paid order with instant rewards'),
    rules: emptyLocalized('1. 下单完成支付后自动发放抽奖次数；\n2. 钱包余额和专属优惠券中奖后即时到账；\n3. 订单若发生全额退款，未使用的赠送次数将自动收回。', '1. 下單完成付款後自動發放抽獎次數；\n2. 錢包餘額和專屬優惠券中獎後即時到帳；\n3. 訂單若發生全額退款，未使用的贈送次數將自動收回。', '1. Draw chances are credited automatically upon paid orders.\n2. Wallet balance and coupons are delivered instantly.\n3. Unused chances from fully refunded orders are automatically revoked.'),
    banner_url: '',
    status: 'active',
    starts_at: '',
    ends_at: '',
    min_order_amount: 0,
    chances_per_order: 1,
    order_step_amount: 0,
    max_chances_per_order: 10,
    daily_draw_limit: 0,
    total_draw_limit: 0,
    chance_expire_days: 30,
    guarantee_after: 5,
    show_entry: true,
    sort_order: 0,
    prizes: createDefaultPrizes(),
  })
  editModalOpen.value = true
}

const openEditModal = async (id: number) => {
  try {
    const res = await adminAPI.getLottery(id)
    const data = res.data?.data
    if (!data) return
    editingId.value = data.id
    currentLang.value = 'zh-CN'
    const serverPrizes: PrizeFormItem[] = Array.isArray(data.prizes)
      ? data.prizes.map((p: any, idx: number) => ({
          id: Number(p.id || 0),
          slot_index: Number(p.slot_index ?? idx),
          name: normalizeLocalized(p.name),
          subtitle: normalizeLocalized(p.subtitle),
          icon_url: String(p.icon_url || ''),
          prize_type: p.prize_type || 'thanks',
          reward_amount: Number(p.reward_amount || 0),
          coupon_type: p.coupon_type === 'percent' ? 'percent' : 'fixed',
          coupon_min_amount: Number(p.coupon_min_amount || 0),
          coupon_max_discount: Number(p.coupon_max_discount || 0),
          coupon_valid_days: Number(p.coupon_valid_days || 30),
          weight: Number(p.weight || 0),
          total_stock: Number(p.total_stock ?? -1),
          issued_count: Number(p.issued_count || 0),
          per_user_limit: Number(p.per_user_limit || 0),
          is_broadcast: Boolean(p.is_broadcast),
          is_highlight: Boolean(p.is_highlight),
          available_code_count: Number(p.available_code_count || 0),
        }))
      : createDefaultPrizes()
    Object.assign(form, {
      slug: String(data.slug || ''),
      title: normalizeLocalized(data.title),
      subtitle: normalizeLocalized(data.subtitle),
      rules: normalizeLocalized(data.rules),
      banner_url: String(data.banner_url || ''),
      status: String(data.status || 'draft'),
      starts_at: toDatetimeLocal(data.starts_at),
      ends_at: toDatetimeLocal(data.ends_at),
      min_order_amount: Number(data.min_order_amount || 0),
      chances_per_order: Number(data.chances_per_order ?? 1),
      order_step_amount: Number(data.order_step_amount || 0),
      max_chances_per_order: Number(data.max_chances_per_order ?? 10),
      daily_draw_limit: Number(data.daily_draw_limit || 0),
      total_draw_limit: Number(data.total_draw_limit || 0),
      chance_expire_days: Number(data.chance_expire_days ?? 30),
      guarantee_after: Number(data.guarantee_after || 0),
      show_entry: Boolean(data.show_entry ?? true),
      sort_order: Number(data.sort_order || 0),
      prizes: serverPrizes,
    })
    editModalOpen.value = true
  } catch (err: any) {
    notifyError(err?.message)
  }
}

const handleSave = async () => {
  saving.value = true
  try {
    const payload = {
      slug: form.slug.trim(),
      title: form.title,
      subtitle: form.subtitle,
      rules: form.rules,
      banner_url: form.banner_url.trim(),
      status: form.status,
      starts_at: fromDatetimeLocal(form.starts_at),
      ends_at: fromDatetimeLocal(form.ends_at),
      min_order_amount: Number(form.min_order_amount) || 0,
      chances_per_order: Number(form.chances_per_order) || 0,
      order_step_amount: Number(form.order_step_amount) || 0,
      max_chances_per_order: Number(form.max_chances_per_order) || 0,
      daily_draw_limit: Number(form.daily_draw_limit) || 0,
      total_draw_limit: Number(form.total_draw_limit) || 0,
      chance_expire_days: Number(form.chance_expire_days) || 0,
      guarantee_after: Number(form.guarantee_after) || 0,
      show_entry: form.show_entry,
      sort_order: Number(form.sort_order) || 0,
      prizes: form.prizes.map((p, idx) => ({
        id: p.id,
        slot_index: idx,
        name: p.name,
        subtitle: p.subtitle,
        icon_url: p.icon_url.trim(),
        prize_type: p.prize_type,
        reward_amount: Number(p.reward_amount) || 0,
        coupon_type: p.coupon_type,
        coupon_min_amount: Number(p.coupon_min_amount) || 0,
        coupon_max_discount: Number(p.coupon_max_discount) || 0,
        coupon_valid_days: Number(p.coupon_valid_days) || 30,
        weight: Number(p.weight) || 0,
        total_stock: Number(p.total_stock),
        per_user_limit: Number(p.per_user_limit) || 0,
        is_broadcast: p.is_broadcast,
        is_highlight: p.is_highlight,
      })),
    }
    if (editingId.value) {
      await adminAPI.updateLottery(editingId.value, payload)
    } else {
      await adminAPI.createLottery(payload)
    }
    notifySuccess(t('lottery.messages.saveSuccess'))
    editModalOpen.value = false
    await fetchCampaigns()
  } catch (err: any) {
    notifyError(err?.message)
  } finally {
    saving.value = false
  }
}

const handleDelete = async (row: CampaignRow) => {
  const confirmed = await confirmAction(t('lottery.messages.deleteConfirm'))
  if (!confirmed) return
  try {
    await adminAPI.deleteLottery(row.id)
    notifySuccess(t('lottery.messages.deleteSuccess'))
    await fetchCampaigns()
  } catch (err: any) {
    notifyError(err?.message)
  }
}

const copyStorefrontLink = async () => {
  const url = `${window.location.origin}/lottery`
  try {
    await navigator.clipboard.writeText(url)
    notifySuccess(t('lottery.messages.copiedLink'))
  } catch {
    notifyError()
  }
}

// --- CDK Code Pool Modal ---
const codesModalOpen = ref(false)
const codesTarget = reactive({ campaignId: 0, prizeId: 0, prizeName: '' })
const codesLoading = ref(false)
const codesImporting = ref(false)
const codesRawLines = ref('')
const codesStatusFilter = ref('__all__')
const prizeCodes = ref<any[]>([])
const codesPagination = ref({ page: 1, page_size: 20, total: 0, total_page: 1 })

const openCodesModal = async (prize: PrizeFormItem) => {
  if (!editingId.value || !prize.id) return
  codesTarget.campaignId = editingId.value
  codesTarget.prizeId = prize.id
  codesTarget.prizeName = prize.name[currentLang.value] || prize.name['zh-CN'] || ''
  codesRawLines.value = ''
  codesStatusFilter.value = '__all__'
  codesModalOpen.value = true
  await fetchPrizeCodes(1)
}

const fetchPrizeCodes = async (page = 1) => {
  codesLoading.value = true
  try {
    const res = await adminAPI.getLotteryPrizeCodes(codesTarget.campaignId, codesTarget.prizeId, {
      page,
      page_size: 20,
      status: codesStatusFilter.value === '__all__' ? '' : codesStatusFilter.value,
    })
    prizeCodes.value = Array.isArray(res.data?.data) ? res.data.data : []
    if (res.data?.pagination) codesPagination.value = res.data.pagination
  } catch (err: any) {
    notifyError(err?.message)
  } finally {
    codesLoading.value = false
  }
}

const handleImportCodes = async () => {
  if (!codesRawLines.value.trim()) return
  codesImporting.value = true
  try {
    const res = await adminAPI.importLotteryPrizeCodes(codesTarget.campaignId, codesTarget.prizeId, {
      raw_lines: codesRawLines.value,
    })
    const d = res.data?.data || { imported: 0, skipped: 0 }
    notifySuccess(t('lottery.codesModal.importSuccess', { imported: d.imported, skipped: d.skipped }))
    codesRawLines.value = ''
    await fetchPrizeCodes(1)
    if (editingId.value) {
      const updated = await adminAPI.getLottery(editingId.value)
      const list = updated.data?.data?.prizes || []
      const matched = list.find((p: any) => p.id === codesTarget.prizeId)
      const local = form.prizes.find(p => p.id === codesTarget.prizeId)
      if (matched && local) local.available_code_count = Number(matched.available_code_count || 0)
    }
  } catch (err: any) {
    notifyError(err?.message)
  } finally {
    codesImporting.value = false
  }
}

const handleDeleteCode = async (codeId: number) => {
  try {
    await adminAPI.deleteLotteryPrizeCode(codesTarget.campaignId, codesTarget.prizeId, codeId)
    await fetchPrizeCodes(codesPagination.value.page)
  } catch (err: any) {
    notifyError(err?.message)
  }
}

// --- Manual Grant Modal ---
const grantModalOpen = ref(false)
const grantSaving = ref(false)
const grantForm = reactive({
  campaignId: 0,
  user_email: '',
  user_id: '',
  chances: 1,
  remark: '',
})

const openGrantModal = (row: CampaignRow) => {
  grantForm.campaignId = row.id
  grantForm.user_email = ''
  grantForm.user_id = ''
  grantForm.chances = 1
  grantForm.remark = ''
  grantModalOpen.value = true
}

const handleGrantSubmit = async () => {
  grantSaving.value = true
  try {
    await adminAPI.grantLotteryChances(grantForm.campaignId, {
      user_email: grantForm.user_email.trim() || undefined,
      user_id: grantForm.user_id ? Number(grantForm.user_id) : undefined,
      chances: Number(grantForm.chances) || 1,
      remark: grantForm.remark.trim(),
    })
    notifySuccess(t('lottery.grantModal.success'))
    grantModalOpen.value = false
    await fetchCampaigns()
  } catch (err: any) {
    notifyError(err?.message)
  } finally {
    grantSaving.value = false
  }
}

// --- Draw Records Modal ---
const recordsModalOpen = ref(false)
const recordsLoading = ref(false)
const recordsCampaignId = ref(0)
const recordsFilter = reactive({ prize_type: '__all__', keyword: '' })
const records = ref<any[]>([])
const recordsPagination = ref({ page: 1, page_size: 20, total: 0, total_page: 1 })

const openRecordsModal = async (row: CampaignRow) => {
  recordsCampaignId.value = row.id
  recordsFilter.prize_type = '__all__'
  recordsFilter.keyword = ''
  recordsModalOpen.value = true
  await fetchRecords(1)
}

const fetchRecords = async (page = 1) => {
  recordsLoading.value = true
  try {
    const res = await adminAPI.getLotteryRecords(recordsCampaignId.value, {
      page,
      page_size: 20,
      prize_type: recordsFilter.prize_type === '__all__' ? '' : recordsFilter.prize_type,
      keyword: recordsFilter.keyword.trim(),
    })
    records.value = Array.isArray(res.data?.data) ? res.data.data : []
    if (res.data?.pagination) recordsPagination.value = res.data.pagination
  } catch (err: any) {
    notifyError(err?.message)
  } finally {
    recordsLoading.value = false
  }
}

const statusVariant = (status: string): 'default' | 'secondary' | 'destructive' | 'outline' => {
  if (status === 'active') return 'default'
  if (status === 'paused') return 'secondary'
  if (status === 'ended') return 'outline'
  return 'secondary'
}

const displayTitle = (raw?: Record<string, string>) => getLocalizedText(raw) || '-'

useListQuery(pagination, fetchCampaigns, queryFilters(filters, { status: ['active', 'draft', 'paused', 'ended'] }))

onMounted(() => {
  void fetchCampaigns(pagination.value.page)
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div>
        <h1 class="text-2xl font-semibold tracking-tight flex items-center gap-2">
          <Sparkles class="h-6 w-6 text-primary" />
          {{ t('lottery.title') }}
        </h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('lottery.subtitle') }}</p>
      </div>
      <div class="flex items-center gap-2">
        <Button variant="outline" size="sm" @click="copyStorefrontLink">
          <Copy class="mr-1.5 h-4 w-4" />
          {{ t('lottery.actions.copyLink') }}
        </Button>
        <Button size="sm" @click="openCreateModal">
          <Plus class="mr-1.5 h-4 w-4" />
          {{ t('lottery.createCampaign') }}
        </Button>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-3 rounded-lg border bg-card p-4">
      <Input
        v-model="filters.keyword"
        class="w-full sm:w-64"
        :placeholder="t('lottery.searchPlaceholder')"
        @keyup.enter="fetchCampaigns(1)"
      />
      <Select v-model="filters.status" @update:model-value="fetchCampaigns(1)">
        <SelectTrigger class="w-40">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="__all__">{{ t('lottery.allStatus') }}</SelectItem>
          <SelectItem value="active">{{ t('lottery.statuses.active') }}</SelectItem>
          <SelectItem value="draft">{{ t('lottery.statuses.draft') }}</SelectItem>
          <SelectItem value="paused">{{ t('lottery.statuses.paused') }}</SelectItem>
          <SelectItem value="ended">{{ t('lottery.statuses.ended') }}</SelectItem>
        </SelectContent>
      </Select>
      <Button variant="outline" size="sm" @click="fetchCampaigns(1)">{{ t('admin.common.search') }}</Button>
    </div>

    <div class="rounded-lg border bg-card">
      <TableSkeleton v-if="loading" :columns="6" :rows="5" />
      <Table v-else>
        <TableHeader>
          <TableRow>
            <TableHead>{{ t('lottery.table.campaign') }}</TableHead>
            <TableHead>{{ t('lottery.table.status') }}</TableHead>
            <TableHead>{{ t('lottery.table.orderRule') }}</TableHead>
            <TableHead>{{ t('lottery.table.schedule') }}</TableHead>
            <TableHead>{{ t('lottery.table.stats') }}</TableHead>
            <TableHead class="text-right">{{ t('lottery.table.actions') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-if="campaigns.length === 0">
            <TableCell colspan="6" class="py-10 text-center text-sm text-muted-foreground">
              {{ t('lottery.empty') }}
            </TableCell>
          </TableRow>
          <TableRow v-for="row in campaigns" :key="row.id">
            <TableCell>
              <div class="font-medium">{{ displayTitle(row.title) }}</div>
              <div class="text-xs font-mono text-muted-foreground">{{ row.slug }}</div>
            </TableCell>
            <TableCell>
              <Badge :variant="statusVariant(row.status)">
                {{ t(`lottery.statuses.${row.status}`) }}
              </Badge>
            </TableCell>
            <TableCell class="text-xs text-muted-foreground">
              <span v-if="Number(row.order_step_amount) > 0">
                {{ t('lottery.orderStepSummary', { step: row.order_step_amount, chances: row.chances_per_order, max: row.max_chances_per_order }) }}
              </span>
              <span v-else>
                {{ t('lottery.orderRuleSummary', { min: row.min_order_amount, chances: row.chances_per_order }) }}
              </span>
            </TableCell>
            <TableCell class="text-xs text-muted-foreground">
              <template v-if="row.starts_at || row.ends_at">
                <div>{{ row.starts_at ? formatDate(row.starts_at) : '-' }}</div>
                <div>{{ row.ends_at ? formatDate(row.ends_at) : '-' }}</div>
              </template>
              <span v-else>{{ t('lottery.permanent') }}</span>
            </TableCell>
            <TableCell class="text-xs text-muted-foreground">
              {{ t('lottery.statsSummary', { draws: row.stats?.total_draws ?? 0, winners: row.stats?.total_winners ?? 0, grants: row.stats?.total_grants ?? 0 }) }}
            </TableCell>
            <TableCell class="text-right">
              <div class="inline-flex flex-wrap justify-end gap-1.5">
                <Button size="sm" variant="outline" @click="openEditModal(row.id)">{{ t('lottery.actions.edit') }}</Button>
                <Button size="sm" variant="outline" @click="openRecordsModal(row)">
                  <ScrollText class="mr-1 h-3.5 w-3.5" />
                  {{ t('lottery.actions.records') }}
                </Button>
                <Button size="sm" variant="outline" @click="openGrantModal(row)">
                  <Gift class="mr-1 h-3.5 w-3.5" />
                  {{ t('lottery.actions.grant') }}
                </Button>
                <Button size="sm" variant="destructive" @click="handleDelete(row)">
                  <Trash2 class="h-3.5 w-3.5" />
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
      :total-page="pagination.total_page"
      :total="pagination.total"
      @change="fetchCampaigns"
    />

    <!-- Create / Edit Campaign Dialog -->
    <Dialog v-model:open="editModalOpen">
      <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-5xl p-4 sm:p-6">
        <DialogHeader>
          <DialogTitle>{{ editingId ? t('lottery.editCampaign') : t('lottery.createCampaign') }}</DialogTitle>
        </DialogHeader>

        <form class="space-y-6" @submit.prevent="handleSave">
          <div class="flex gap-2 border-b pb-2">
            <button
              v-for="lang in languages"
              :key="lang.code"
              type="button"
              class="rounded-md px-3 py-1.5 text-xs font-medium transition-colors"
              :class="currentLang === lang.code ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted'"
              @click="currentLang = lang.code"
            >
              {{ lang.label }}
            </button>
          </div>

          <section class="space-y-4">
            <h3 class="text-sm font-semibold">{{ t('lottery.form.basicSection') }}</h3>
            <div class="grid gap-4 md:grid-cols-3">
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.slug') }}</Label>
                <Input v-model="form.slug" required :placeholder="t('lottery.form.slugPlaceholder')" />
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.status') }}</Label>
                <Select v-model="form.status">
                  <SelectTrigger><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="draft">{{ t('lottery.statuses.draft') }}</SelectItem>
                    <SelectItem value="active">{{ t('lottery.statuses.active') }}</SelectItem>
                    <SelectItem value="paused">{{ t('lottery.statuses.paused') }}</SelectItem>
                    <SelectItem value="ended">{{ t('lottery.statuses.ended') }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.sortOrder') }}</Label>
                <Input v-model.number="form.sort_order" type="number" />
              </div>
              <div class="space-y-1.5 md:col-span-2">
                <Label>{{ t('lottery.form.title', { lang: currentLangName }) }}</Label>
                <Input v-model="form.title[currentLang]" required />
              </div>
              <div class="flex items-end pb-2">
                <div class="inline-flex items-center gap-2">
                  <Switch v-model="form.show_entry" />
                  <Label>{{ t('lottery.form.showEntry') }}</Label>
                </div>
              </div>
              <div class="space-y-1.5 md:col-span-3">
                <Label>{{ t('lottery.form.subtitle', { lang: currentLangName }) }}</Label>
                <Input v-model="form.subtitle[currentLang]" />
              </div>
              <div class="space-y-1.5 md:col-span-3">
                <Label>{{ t('lottery.form.rules', { lang: currentLangName }) }}</Label>
                <Textarea v-model="form.rules[currentLang]" rows="3" />
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.startsAt') }}</Label>
                <Input v-model="form.starts_at" type="datetime-local" />
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.endsAt') }}</Label>
                <Input v-model="form.ends_at" type="datetime-local" />
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.bannerUrl') }}</Label>
                <Input v-model="form.banner_url" />
              </div>
            </div>
          </section>

          <section class="space-y-4 border-t pt-4">
            <h3 class="text-sm font-semibold">{{ t('lottery.form.ruleSection') }}</h3>
            <div class="grid gap-4 md:grid-cols-4">
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.minOrderAmount') }}</Label>
                <Input v-model.number="form.min_order_amount" type="number" min="0" step="0.01" />
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.chancesPerOrder') }}</Label>
                <Input v-model.number="form.chances_per_order" type="number" min="0" />
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.orderStepAmount') }}</Label>
                <Input v-model.number="form.order_step_amount" type="number" min="0" step="0.01" />
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.maxChancesPerOrder') }}</Label>
                <Input v-model.number="form.max_chances_per_order" type="number" min="0" />
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.dailyDrawLimit') }}</Label>
                <Input v-model.number="form.daily_draw_limit" type="number" min="0" />
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.totalDrawLimit') }}</Label>
                <Input v-model.number="form.total_draw_limit" type="number" min="0" />
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.chanceExpireDays') }}</Label>
                <Input v-model.number="form.chance_expire_days" type="number" min="0" />
              </div>
              <div class="space-y-1.5">
                <Label>{{ t('lottery.form.guaranteeAfter') }}</Label>
                <Input v-model.number="form.guarantee_after" type="number" min="0" />
              </div>
            </div>
          </section>

          <section class="space-y-4 border-t pt-4">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h3 class="text-sm font-semibold">{{ t('lottery.form.prizesSection') }}</h3>
              <Badge variant="outline">{{ t('lottery.form.totalWeightHint', { total: totalWeight }) }}</Badge>
            </div>
            <div class="grid gap-4 md:grid-cols-2">
              <div
                v-for="(prize, idx) in form.prizes"
                :key="idx"
                class="rounded-lg border p-4 space-y-3"
                :class="prize.is_highlight ? 'border-amber-400/70 bg-amber-50/30 dark:bg-amber-950/15' : 'bg-muted/20'"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="text-xs font-semibold uppercase tracking-wide">
                    {{ t('lottery.form.slotLabel', { index: idx + 1 }) }}
                  </span>
                  <div class="flex items-center gap-2">
                    <Badge variant="secondary">{{ t('lottery.form.probability', { pct: prizeProbability(prize.weight) }) }}</Badge>
                    <Button
                      v-if="prize.prize_type === 'cdk' && editingId && prize.id"
                      type="button"
                      size="sm"
                      variant="outline"
                      @click="openCodesModal(prize)"
                    >
                      <KeyRound class="mr-1 h-3.5 w-3.5" />
                      {{ t('lottery.actions.manageCodes', { count: prize.available_code_count }) }}
                    </Button>
                  </div>
                </div>

                <div class="grid gap-3 sm:grid-cols-2">
                  <div class="space-y-1">
                    <Label class="text-xs">{{ t('lottery.form.prizeName', { lang: currentLangName }) }}</Label>
                    <Input v-model="prize.name[currentLang]" required />
                  </div>
                  <div class="space-y-1">
                    <Label class="text-xs">{{ t('lottery.form.prizeSubtitle', { lang: currentLangName }) }}</Label>
                    <Input v-model="prize.subtitle[currentLang]" />
                  </div>
                  <div class="space-y-1">
                    <Label class="text-xs">{{ t('lottery.form.prizeType') }}</Label>
                    <Select v-model="prize.prize_type">
                      <SelectTrigger><SelectValue /></SelectTrigger>
                      <SelectContent>
                        <SelectItem value="wallet_balance">{{ t('lottery.prizeTypes.wallet_balance') }}</SelectItem>
                        <SelectItem value="coupon">{{ t('lottery.prizeTypes.coupon') }}</SelectItem>
                        <SelectItem value="cdk">{{ t('lottery.prizeTypes.cdk') }}</SelectItem>
                        <SelectItem value="thanks">{{ t('lottery.prizeTypes.thanks') }}</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                  <div class="space-y-1">
                    <Label class="text-xs">{{ t('lottery.form.weight') }}</Label>
                    <Input v-model.number="prize.weight" type="number" min="0" />
                  </div>

                  <template v-if="prize.prize_type === 'wallet_balance' || prize.prize_type === 'coupon'">
                    <div class="space-y-1">
                      <Label class="text-xs">{{ t('lottery.form.rewardAmount') }}</Label>
                      <Input v-model.number="prize.reward_amount" type="number" min="0" step="0.01" />
                    </div>
                  </template>
                  <template v-if="prize.prize_type === 'coupon'">
                    <div class="space-y-1">
                      <Label class="text-xs">{{ t('lottery.form.couponType') }}</Label>
                      <Select v-model="prize.coupon_type">
                        <SelectTrigger><SelectValue /></SelectTrigger>
                        <SelectContent>
                          <SelectItem value="fixed">{{ t('lottery.couponTypes.fixed') }}</SelectItem>
                          <SelectItem value="percent">{{ t('lottery.couponTypes.percent') }}</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                    <div class="space-y-1">
                      <Label class="text-xs">{{ t('lottery.form.couponMinAmount') }}</Label>
                      <Input v-model.number="prize.coupon_min_amount" type="number" min="0" step="0.01" />
                    </div>
                    <div class="space-y-1">
                      <Label class="text-xs">{{ t('lottery.form.couponMaxDiscount') }}</Label>
                      <Input v-model.number="prize.coupon_max_discount" type="number" min="0" step="0.01" />
                    </div>
                    <div class="space-y-1">
                      <Label class="text-xs">{{ t('lottery.form.couponValidDays') }}</Label>
                      <Input v-model.number="prize.coupon_valid_days" type="number" min="1" />
                    </div>
                  </template>

                  <template v-if="prize.prize_type !== 'thanks'">
                    <div class="space-y-1">
                      <Label class="text-xs">{{ t('lottery.form.totalStock') }}</Label>
                      <Input v-model.number="prize.total_stock" type="number" min="-1" />
                    </div>
                    <div class="space-y-1">
                      <Label class="text-xs">{{ t('lottery.form.perUserLimit') }}</Label>
                      <Input v-model.number="prize.per_user_limit" type="number" min="0" />
                    </div>
                  </template>
                </div>

                <p v-if="prize.prize_type === 'cdk' && (!editingId || !prize.id)" class="text-xs text-amber-600">
                  {{ t('lottery.form.saveBeforeCodes') }}
                </p>
                <p v-else-if="prize.prize_type === 'cdk'" class="text-xs text-muted-foreground">
                  {{ t('lottery.form.cdkStockNote', { count: prize.available_code_count }) }}
                </p>

                <div class="flex flex-wrap items-center gap-4 pt-1">
                  <div v-if="prize.prize_type !== 'thanks'" class="inline-flex items-center gap-2">
                    <Switch v-model="prize.is_broadcast" />
                    <Label class="text-xs">{{ t('lottery.form.isBroadcast') }}</Label>
                  </div>
                  <div class="inline-flex items-center gap-2">
                    <Switch v-model="prize.is_highlight" />
                    <Label class="text-xs">{{ t('lottery.form.isHighlight') }}</Label>
                  </div>
                </div>
              </div>
            </div>
          </section>

          <div class="flex justify-end gap-2 border-t pt-4">
            <Button type="button" variant="outline" @click="editModalOpen = false">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" :disabled="saving">{{ t('admin.common.save') }}</Button>
          </div>
        </form>
      </DialogScrollContent>
    </Dialog>

    <!-- CDK Pool Modal -->
    <Dialog v-model:open="codesModalOpen">
      <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-3xl p-4 sm:p-6">
        <DialogHeader>
          <DialogTitle>{{ t('lottery.codesModal.title') }} · {{ codesTarget.prizeName }}</DialogTitle>
        </DialogHeader>
        <div class="space-y-4">
          <p class="text-xs text-muted-foreground">{{ t('lottery.codesModal.subtitle') }}</p>
          <Textarea v-model="codesRawLines" rows="4" :placeholder="t('lottery.codesModal.placeholder')" />
          <div class="flex items-center justify-between gap-2">
            <Select v-model="codesStatusFilter" @update:model-value="fetchPrizeCodes(1)">
              <SelectTrigger class="w-36"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="__all__">{{ t('lottery.codesModal.statusAll') }}</SelectItem>
                <SelectItem value="available">{{ t('lottery.codesModal.statusAvailable') }}</SelectItem>
                <SelectItem value="claimed">{{ t('lottery.codesModal.statusClaimed') }}</SelectItem>
              </SelectContent>
            </Select>
            <Button size="sm" :disabled="codesImporting || !codesRawLines.trim()" @click="handleImportCodes">
              {{ t('lottery.codesModal.importBtn') }}
            </Button>
          </div>
          <div class="rounded-md border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{{ t('lottery.codesModal.code') }}</TableHead>
                  <TableHead>{{ t('lottery.codesModal.status') }}</TableHead>
                  <TableHead>{{ t('lottery.codesModal.claimedAt') }}</TableHead>
                  <TableHead class="text-right">{{ t('lottery.codesModal.actions') }}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow v-if="!codesLoading && prizeCodes.length === 0">
                  <TableCell colspan="4" class="py-6 text-center text-xs text-muted-foreground">{{ t('lottery.codesModal.empty') }}</TableCell>
                </TableRow>
                <TableRow v-for="item in prizeCodes" :key="item.id">
                  <TableCell class="font-mono text-xs">{{ item.code }}</TableCell>
                  <TableCell>
                    <Badge :variant="item.status === 'available' ? 'default' : 'secondary'">
                      {{ item.status === 'available' ? t('lottery.codesModal.statusAvailable') : t('lottery.codesModal.statusClaimed') }}
                    </Badge>
                  </TableCell>
                  <TableCell class="text-xs text-muted-foreground">{{ item.claimed_at ? formatDate(item.claimed_at) : '-' }}</TableCell>
                  <TableCell class="text-right">
                    <Button
                      v-if="item.status === 'available'"
                      size="sm"
                      variant="ghost"
                      @click="handleDeleteCode(item.id)"
                    >
                      <Trash2 class="h-3.5 w-3.5 text-destructive" />
                    </Button>
                  </TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </div>
          <ListPagination
            v-if="codesPagination.total_page > 1"
            :page="codesPagination.page"
            :total-page="codesPagination.total_page"
            :total="codesPagination.total"
            @change="fetchPrizeCodes"
          />
        </div>
      </DialogScrollContent>
    </Dialog>

    <!-- Manual Grant Modal -->
    <Dialog v-model:open="grantModalOpen">
      <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-md p-4 sm:p-6">
        <DialogHeader>
          <DialogTitle>{{ t('lottery.grantModal.title') }}</DialogTitle>
        </DialogHeader>
        <form class="space-y-4" @submit.prevent="handleGrantSubmit">
          <p class="text-xs text-muted-foreground">{{ t('lottery.grantModal.subtitle') }}</p>
          <div class="space-y-1.5">
            <Label>{{ t('lottery.grantModal.userEmail') }}</Label>
            <Input v-model="grantForm.user_email" type="email" />
          </div>
          <div class="space-y-1.5">
            <Label>{{ t('lottery.grantModal.userId') }}</Label>
            <Input v-model="grantForm.user_id" type="number" min="1" />
          </div>
          <div class="space-y-1.5">
            <Label>{{ t('lottery.grantModal.chances') }}</Label>
            <Input v-model.number="grantForm.chances" type="number" min="1" max="1000" required />
          </div>
          <div class="space-y-1.5">
            <Label>{{ t('lottery.grantModal.remark') }}</Label>
            <Input v-model="grantForm.remark" />
          </div>
          <div class="flex justify-end gap-2">
            <Button type="button" variant="outline" @click="grantModalOpen = false">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" :disabled="grantSaving">{{ t('lottery.grantModal.submit') }}</Button>
          </div>
        </form>
      </DialogScrollContent>
    </Dialog>

    <!-- Draw Records Modal -->
    <Dialog v-model:open="recordsModalOpen">
      <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-4xl p-4 sm:p-6">
        <DialogHeader>
          <DialogTitle>{{ t('lottery.recordsModal.title') }}</DialogTitle>
        </DialogHeader>
        <div class="space-y-4">
          <div class="flex flex-wrap items-center gap-2">
            <Input
              v-model="recordsFilter.keyword"
              class="w-full sm:w-64"
              :placeholder="t('lottery.recordsModal.keywordPlaceholder')"
              @keyup.enter="fetchRecords(1)"
            />
            <Select v-model="recordsFilter.prize_type" @update:model-value="fetchRecords(1)">
              <SelectTrigger class="w-40"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="__all__">{{ t('lottery.recordsModal.allTypes') }}</SelectItem>
                <SelectItem value="wallet_balance">{{ t('lottery.prizeTypes.wallet_balance') }}</SelectItem>
                <SelectItem value="coupon">{{ t('lottery.prizeTypes.coupon') }}</SelectItem>
                <SelectItem value="cdk">{{ t('lottery.prizeTypes.cdk') }}</SelectItem>
                <SelectItem value="thanks">{{ t('lottery.prizeTypes.thanks') }}</SelectItem>
              </SelectContent>
            </Select>
            <Button variant="outline" size="sm" @click="fetchRecords(1)">{{ t('admin.common.search') }}</Button>
          </div>

          <div class="rounded-md border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{{ t('lottery.recordsModal.recordNo') }}</TableHead>
                  <TableHead>{{ t('lottery.recordsModal.user') }}</TableHead>
                  <TableHead>{{ t('lottery.recordsModal.prize') }}</TableHead>
                  <TableHead>{{ t('lottery.recordsModal.reward') }}</TableHead>
                  <TableHead>{{ t('lottery.recordsModal.ip') }}</TableHead>
                  <TableHead>{{ t('lottery.recordsModal.time') }}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow v-if="!recordsLoading && records.length === 0">
                  <TableCell colspan="6" class="py-8 text-center text-xs text-muted-foreground">{{ t('lottery.recordsModal.empty') }}</TableCell>
                </TableRow>
                <TableRow v-for="rec in records" :key="rec.id">
                  <TableCell class="font-mono text-xs">{{ rec.record_no }}</TableCell>
                  <TableCell class="text-xs">{{ rec.user_email || `#${rec.user_id}` }}</TableCell>
                  <TableCell class="text-xs">
                    <div class="font-medium">{{ displayTitle(rec.prize_name) }}</div>
                    <Badge variant="outline" class="mt-0.5 text-[10px]">{{ t(`lottery.prizeTypes.${rec.prize_type}`) }}</Badge>
                  </TableCell>
                  <TableCell class="font-mono text-xs">
                    <template v-if="rec.prize_type === 'wallet_balance'">+{{ rec.reward_amount }} {{ rec.reward_currency }}</template>
                    <template v-else-if="rec.reward_code">{{ rec.reward_code }}</template>
                    <template v-else>-</template>
                  </TableCell>
                  <TableCell class="font-mono text-xs text-muted-foreground">{{ rec.client_ip || '-' }}</TableCell>
                  <TableCell class="text-xs text-muted-foreground">{{ formatDate(rec.created_at) }}</TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </div>
          <ListPagination
            v-if="recordsPagination.total_page > 1"
            :page="recordsPagination.page"
            :total-page="recordsPagination.total_page"
            :total="recordsPagination.total"
            @change="fetchRecords"
          />
        </div>
      </DialogScrollContent>
    </Dialog>
  </div>
</template>
