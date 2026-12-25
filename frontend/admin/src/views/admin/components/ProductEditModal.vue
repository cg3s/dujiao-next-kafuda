<script setup lang="ts">
import { computed, ref, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI, type KafudaCatalogOption, type QuefaCatalogProduct } from '@/api/admin'
import { orbit } from '@/api/orbitcard'
import DeliveryUISelector from './DeliveryUISelector.vue'
import InvoiceReissueSettings from './InvoiceReissueSettings.vue'
import {
  parsePaymentChannelIDs,
  resolveSelectedReissueChannels,
  type InvoiceReissueSiteConfig,
} from './invoiceReissue'
import { gptDeliveryModules } from '../../../../../shared/deliveryUI'
import { useAdminAuthStore } from '@/stores/auth'
import type { AdminProduct, AdminCategory, AdminProductSKU, AdminPaymentChannel, LocalizedText } from '@/api/types'
import MediaPicker from '@/components/admin/MediaPicker.vue'
import RichEditor from '@/components/RichEditor.vue'
// image utils removed - MediaPicker handles image display
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Dialog, DialogScrollContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { notifyError } from '@/utils/notify'
import { confirmAction } from '@/utils/confirm'
import { getLocalizedText } from '@/utils/format'
import { useFormDraft } from '@/composables/useFormDraft'
import { buildAdminCategoryPath, createAdminCategoryChildCountMap, createAdminCategoryMap, flattenAdminCategories, isAdminProductCategorySelectable } from '@/utils/category'
import {
  resolveQuefaDeliveryModeKey,
  resolveQuefaCountry,
  resolveQuefaPlan,
} from '@/utils/quefaCatalog'
import {
  formatDirectCreditPlanLabel,
  formatHostedPlanLabel,
  getHostedRechargeSkuPlan,
  hostedPlanLabelKey,
} from '../../../../../shared/hostedPlans'

const props = defineProps<{
  modelValue: boolean
  productId: number | null
  categories: AdminCategory[]
  siteCurrency: string
  invoiceConfig?: InvoiceReissueSiteConfig
  supportedLocales: string[]
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  success: []
}>()

const { t, locale } = useI18n()
const authStore = useAdminAuthStore()
const submitting = ref(false)
const productLoading = ref(false)
const isEditing = ref(false)
const originalManualStockTotal = ref<number | null>(null)
const paymentChannels = ref<AdminPaymentChannel[]>([])
const editingIsMapped = ref(false)
const initialCategoryID = ref<number | null>(null)
const catalogBusy = ref(false)
const catalogStale = ref<boolean | null>(null)
const catalogError = ref('')
const catalogSyncedAt = ref('')
const catalogSalesBlockReason = ref('')
const catalogFXUnavailable = ref(false)
const activeSKUPlan = ref('')
const directAvailability = ref<Record<string, boolean>>({})
const directReviewRequired = ref<Record<string, boolean>>({})
const directEstimatedCostCNY = ref<Record<string, number>>({})
let catalogRequest = 0
const newTag = ref('')
const currentLang = ref('zh-CN')

const languages = computed(() => [
  { code: 'zh-CN', name: t('admin.common.lang.zhCN') },
  { code: 'zh-TW', name: t('admin.common.lang.zhTW') },
  { code: 'en-US', name: t('admin.common.lang.enUS') },
])

const categoryMap = computed(() => createAdminCategoryMap(props.categories))
const categoryChildCountMap = computed(() => createAdminCategoryChildCountMap(props.categories))
const categoryOptions = computed(() => flattenAdminCategories(props.categories).map((item) => ({
  ...item,
  selectable: isProductCategorySelectable(item.category.id),
})))

const getCategoryOptionLabel = (category: AdminCategory) => {
  return buildAdminCategoryPath(category, categoryMap.value, (item) => getLocalizedText(item.name))
}

const getCategoryOptionName = (category: AdminCategory) => {
  return getLocalizedText(category.name)
}

const getCategoryLeafTip = () => {
  if (locale.value === 'en-US') {
    return 'Root categories with child categories cannot receive products directly. Choose a leaf category.'
  }
  if (locale.value === 'zh-TW') {
    return '已有二級分類的一級分類不能直接掛商品，請選擇末級分類'
  }
  return '已有二级分类的一级分类不能直接挂商品，请选择末级分类'
}

const getCategoryRequiredError = () => {
  if (locale.value === 'en-US') return 'Please select a category'
  if (locale.value === 'zh-TW') return '請選擇商品分類'
  return '请选择商品分类'
}

const isProductCategorySelectable = (categoryID: number | null | undefined) => {
  const normalizedCategoryID = Number(categoryID)
  if (!Number.isFinite(normalizedCategoryID) || normalizedCategoryID <= 0) return false

  const exactCategoryID = Math.floor(normalizedCategoryID)
  const category = categoryMap.value.get(exactCategoryID)
  if (!category) return false

  return isAdminProductCategorySelectable(category, categoryChildCountMap.value) || initialCategoryID.value === exactCategoryID
}

type SKUFormItem = {
  direct_markup_percent: number | ''
  direct_catalog_revision: number
  direct_cost_configured: boolean
  id: number
  sku_code: string
  spec_values: Record<string, string>
  price_amount: number
  cost_price_amount: number | ''
  manual_stock_total: number
  // 打开编辑框时的库存；保存时未改动则不提交，后端保留期间被下单预占后的实时库存
  original_manual_stock_total: number | null
  // 返利比例（%）：空字符串表示继承商品/全站比例，0 表示该规格不参与返利
  affiliate_rate_percent: number | ''
  is_active: boolean
  sort_order: number
}

const originalDirectSKUs = new Map<string, SKUFormItem>()
const directCostConfirmations = reactive(new Map<string, number>())
let originalDirectProductActive: boolean | undefined

const directSpecLocales = ['zh-CN', 'zh-TW', 'en-US'] as const

const directSKUKey = (sku: { sku_code?: string; spec_values?: Record<string, string> }) => {
  const plan = String(sku.spec_values?.plan || '').trim()
  const country = String(sku.spec_values?.country || '').trim()
  if (plan && country) return `${plan}\0${country}`
  return String(sku.sku_code || '').trim()
}

const directOptionKey = (option: { sku_code?: string; plan?: string; country?: string }) => {
  const plan = String(option.plan || '').trim()
  const country = String(option.country || '').trim()
  if (plan && country) return `${plan}\0${country}`
  return String(option.sku_code || '').trim()
}

const defaultDirectSKUCode = (option: { sku_code?: string; plan?: string; country?: string }) => {
  const fromAPI = String(option.sku_code || '').trim()
  if (fromAPI) return fromAPI
  const normalize = (val?: string) =>
    String(val || '')
      .trim()
      .toUpperCase()
      .replace(/[^A-Z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
  const prefix = isOrbitCard.value ? 'OC' : isAvanfinity.value ? 'AV' : 'GPT'
  return [prefix, normalize(option.plan), normalize(option.country)].filter(Boolean).join('-')
}

const hasLocalizedSpecText = (spec?: Record<string, string>) =>
  directSpecLocales.some((code) => Boolean(String(spec?.[code] || '').trim()))

const buildDirectSpecValues = (option: { plan: string; country: string; label?: string }, existingSpec?: Record<string, string>) => {
  const spec: Record<string, string> = {
    ...createEmptyLocaleText(),
    plan: option.plan,
    country: option.country,
  }
  const label = String(option.label || '').trim()
  const hasExistingLocale = hasLocalizedSpecText(existingSpec)
  for (const code of directSpecLocales) {
    const existingText = String(existingSpec?.[code] || '').trim()
    if (existingText) {
      spec[code] = existingText
    } else if (!hasExistingLocale && label) {
      spec[code] = label
    }
  }
  return spec
}

const directSKULocalesEqual = (a?: Record<string, string>, b?: Record<string, string>) =>
  directSpecLocales.every((code) => String(a?.[code] || '').trim() === String(b?.[code] || '').trim())

type AffiliateMode = 'inherit' | 'disabled' | 'custom'

// 后端用 NULL 表示继承、0 表示不参与，接口以两位小数字符串返回，缺省/null 都视为继承。
const parseOptionalRate = (raw: unknown): number | '' => {
  if (raw === null || raw === undefined || raw === '') return ''
  const value = Number(raw)
  return Number.isFinite(value) ? value : ''
}

const resolveAffiliateMode = (raw: unknown): AffiliateMode => {
  const rate = parseOptionalRate(raw)
  if (rate === '') return 'inherit'
  return rate === 0 ? 'disabled' : 'custom'
}

const isValidAffiliateRate = (value: number) => Number.isFinite(value) && value >= 0 && value <= 100

type ManualFormField = {
  key: string
  type: string
  required: boolean
  label: LocalizedText
  placeholder: LocalizedText
  regex: string
  min: string
  max: string
  max_len: string
  options_text: string
}

const createEmptyLocaleText = () => ({
  'zh-CN': '',
  'zh-TW': '',
  'en-US': '',
})

// resolveEditableSKURows 把接口返回的 SKU 列表转换为表单可编辑的规格行。
//
// 单规格商品在后端固定表示为「恰好一行 DEFAULT」，它承载价格与库存，并不是一条用户可见的
// 规格。若把它填进规格列表，用户删掉它再保存时会被后端重新生成，表现为「关不掉规格配置」，
// 所以这里只隐藏「有且仅有一行且编码为 DEFAULT」的情况；多规格中恰好叫 DEFAULT 的自定义
// 编码属于真实规格，照常展示。
const resolveEditableSKURows = (product: AdminProduct): SKUFormItem[] => {
  const rows = Array.isArray(product.skus) ? product.skus : []
  const isSingleSpecMode = rows.length === 1 && String(rows[0]?.sku_code || '').trim().toUpperCase() === 'DEFAULT'
  if (isSingleSpecMode) return []
  return rows.map((item) => createSKUFormItem(item, usesPlanCatalog(product.fulfillment_type)))
}

const createSKUFormItem = (raw?: Partial<AdminProductSKU>, direct = false): SKUFormItem => ({
  direct_markup_percent: parseOptionalRate(raw?.direct_markup_percent),
  direct_catalog_revision: Number(raw?.direct_catalog_revision || 0),
  direct_cost_configured: Boolean(raw?.direct_cost_configured),
  id: Number(raw?.id || 0),
  sku_code: String(raw?.sku_code || '').trim(),
  spec_values: {
    ...createEmptyLocaleText(),
    ...Object.keys(raw?.spec_values || {}).reduce((result: Record<string, string>, key) => {
      const text = String(raw?.spec_values?.[key] ?? '').trim()
      if (text) {
        result[key] = text
      }
      return result
    }, {}),
  },
  price_amount: Number(raw?.price_amount || 0),
  cost_price_amount: direct && !raw?.direct_cost_configured && Number(raw?.cost_price_amount || 0) === 0 ? '' : Number(raw?.cost_price_amount || 0),
  manual_stock_total: toSafeStockTotal(raw?.manual_stock_total),
  original_manual_stock_total: raw?.id ? toSafeStockTotal(raw?.manual_stock_total) : null,
  affiliate_rate_percent: parseOptionalRate(raw?.affiliate_rate_percent),
  is_active: raw?.is_active ?? true,
  sort_order: Number(raw?.sort_order || 0),
})

const DEFAULT_SHOWCASE_SPLIT_RATIO = 42
const MIN_SHOWCASE_SPLIT_RATIO = 30
const MAX_SHOWCASE_SPLIT_RATIO = 65
const SHOWCASE_SPLIT_PRESETS = [38, 42, 46, 50, 55] as const

const DEFAULT_STAGE_FOOTER_INTERVAL = 3
const MIN_STAGE_FOOTER_INTERVAL = 1
const MAX_STAGE_FOOTER_INTERVAL = 30
const STAGE_FOOTER_INTERVAL_PRESETS = [2, 3, 5, 8] as const

const clampShowcaseSplitRatio = (raw: unknown): number => {
  const num = Math.round(Number(raw))
  if (!Number.isFinite(num) || num <= 0) return DEFAULT_SHOWCASE_SPLIT_RATIO
  return Math.min(MAX_SHOWCASE_SPLIT_RATIO, Math.max(MIN_SHOWCASE_SPLIT_RATIO, num))
}

const clampStageFooterInterval = (raw: unknown): number => {
  const num = Math.round(Number(raw))
  if (!Number.isFinite(num) || num <= 0) return DEFAULT_STAGE_FOOTER_INTERVAL
  return Math.min(MAX_STAGE_FOOTER_INTERVAL, Math.max(MIN_STAGE_FOOTER_INTERVAL, num))
}

const form = reactive({
  directSKUManualSort: false,
  kafudaPercent: 10,
  kafudaMaxMarkup: 150,
  avanfinityPercent: 10,
  avanfinityMaxMarkup: 150,
  orbitcardPercent: 10,
  orbitcardMaxMarkup: 150,
  quefaPercent: 10,
  quefaMaxMarkup: 150,
  id: 0,
  title: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' } as LocalizedText,
  slug: '',
  seo_meta: { keywords: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' }, description: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' } } as { keywords: LocalizedText; description: LocalizedText; [key: string]: LocalizedText },
  description: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' } as LocalizedText,
  content: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' } as LocalizedText,
  instructions: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' } as LocalizedText,
  price_amount: 0,
  cost_price_amount: 0,
  images: [] as string[],
  tags: [] as string[],
  purchase_type: 'member',
  min_purchase_quantity: '' as number | '',
  max_purchase_quantity: '' as number | '',
  stock_display_mode: 'exact',
  fulfillment_type: 'manual',
  route_path: '',
  manual_stock_total: 0,
  skus: [] as SKUFormItem[],
  category_id: null as number | null,
  payment_channel_ids: [] as number[],
  invoice_enabled: true,
  invoice_reissue_enabled: false,
  invoice_reissue_custom: false,
  invoice_reissue_payment_channel_ids: [] as number[],
  chatgpt_billing_enabled: true,
  self_check_enabled: true,
  self_check_position: 'bottom' as 'bottom' | 'center' | 'right' | 'left',
  self_check_trigger_mode: 'manual' as 'manual' | 'auto_once',
  self_check_entry_position: 'plan_header' as 'plan_header' | 'bottom_actions',
  details_display_mode: 'default' as 'default' | 'right' | 'left' | 'bottom' | 'center' | 'expand' | 'inline',
  plan_group_tab_style: 'cards' as 'cards' | 'segmented' | 'underline' | 'header_pill',
  showcase_split_ratio: DEFAULT_SHOWCASE_SPLIT_RATIO,
  stage_footer_mode: 'flip' as 'flip' | 'slide' | 'stacked',
  stage_footer_interval_seconds: DEFAULT_STAGE_FOOTER_INTERVAL,
  stage_footer_flip_effect: 'flip_up' as 'flip_up' | 'flip_down' | 'flip_card',
  stage_footer_slide_effect: 'slide_up' as 'slide_up' | 'slide_down' | 'slide_fade',
  mobile_card_transition: 'droplet_tension' as 'droplet_tension' | 'droplet_ripple' | 'droplet_gooey' | 'standard',
  delivery_ui_module: '',
  affiliate_mode: 'disabled' as AffiliateMode,
  affiliate_rate_percent: '' as number | '',
  is_active: true,
  sort_order: 0,
  manual_form_schema: { fields: [] as ManualFormField[] },
})

const productDraftKey = (productId: number | null | undefined) =>
  productId != null && productId > 0 ? `product-${productId}` : 'product-new'

const originalFulfillmentType = ref('')
const usesPlanCatalog = (type?: string) => type === 'kafuda_gpt_direct' || type === 'avanfinity' || type === 'orbitcard'
const usesCatalog = (type: string) => usesPlanCatalog(type) || type === 'quefa_hosted'

// A plan and country can exist under multiple providers. Never carry an
// OrbitCard binding, historical cost or activation across a provider change.
function changeFulfillment(value: unknown) {
  if (typeof value !== 'string' || value === form.fulfillment_type) return
  if (value === 'orbitcard' || form.fulfillment_type === 'orbitcard') {
    form.skus = []
    form.cost_price_amount = 0
    form.price_amount = 0
    if (value === originalFulfillmentType.value) {
      for (const item of originalDirectSKUs.values()) {
        form.skus.push({ ...item, spec_values: { ...item.spec_values } })
      }
    }
  }
  form.fulfillment_type = value
}

const productDraft = useFormDraft({
  key: () => (props.modelValue ? productDraftKey(props.productId) : ''),
  snapshot: (): Partial<typeof form> => {
    if (editingIsMapped.value || usesCatalog(originalFulfillmentType.value) || usesCatalog(form.fulfillment_type)) {
      // 目录的异步更新不属于人工编辑。仅恢复展示内容，不恢复报价、SKU、库存或启用状态。
      const { title, slug, seo_meta, description, content, instructions, images, tags } = form
      return {
        title, slug, seo_meta, description, content, instructions, images, tags,
        delivery_ui_module: form.delivery_ui_module,
        ...(!isEditing.value && { fulfillment_type: form.fulfillment_type, category_id: form.category_id }),
      }
    }
    const { id: _id, ...editable } = form
    return editable
  },
  apply: (draft) => {
    Object.assign(form, draft)
  },
  hasContent: (draft) =>
    Object.values(draft.title || {}).some((value) => String(value || '').trim() !== '') ||
    String(draft.slug || '').trim() !== '',
})

const offerProductDraftRestore = () => productDraft.open(() =>
  confirmAction({
    description: t('draft.found'),
    confirmText: t('draft.restore'),
    cancelText: t('draft.discard'),
  }))

const loadPaymentChannels = async () => {
  try {
    const res = await adminAPI.getPaymentChannels({ page: 1, page_size: 200 })
    paymentChannels.value = (res.data?.data ?? []).filter((ch: AdminPaymentChannel) => ch.is_active)
  } catch {
    paymentChannels.value = []
  }
}

const selectedReissueChannels = computed(() =>
  resolveSelectedReissueChannels(
    paymentChannels.value,
    form.invoice_reissue_custom,
    form.invoice_reissue_payment_channel_ids,
    form.payment_channel_ids,
  ),
)

const togglePaymentChannel = (channelId: number) => {
  const idx = form.payment_channel_ids.indexOf(channelId)
  if (idx >= 0) {
    form.payment_channel_ids.splice(idx, 1)
  } else {
    form.payment_channel_ids.push(channelId)
  }
}

const getCurrentLangName = () => {
  return languages.value.find((item) => item.code === currentLang.value)?.name || t('admin.common.lang.zhCN')
}

const emptyI18nString = () => ({ 'zh-CN': '', 'zh-TW': '', 'en-US': '' })

const normalizeSeoMeta = (raw: Record<string, LocalizedText> | null | undefined) => {
  if (!raw) return { keywords: emptyI18nString(), description: emptyI18nString() }
  const normalize = (val: string | LocalizedText | null | undefined) => {
    if (!val) return emptyI18nString()
    if (typeof val === 'string') {
      return { 'zh-CN': val, 'zh-TW': '', 'en-US': '' }
    }
    if (typeof val === 'object') {
      return { 'zh-CN': val['zh-CN'] || '', 'zh-TW': val['zh-TW'] || '', 'en-US': val['en-US'] || '' }
    }
    return emptyI18nString()
  }
  return {
    keywords: normalize(raw.keywords),
    description: normalize(raw.description),
  }
}

const toSafeInt = (value: unknown) => {
  const num = Number(value)
  if (!Number.isFinite(num)) return 0
  return Math.max(Math.floor(num), 0)
}

const toSafeStockTotal = (value: unknown) => {
  const num = Number(value)
  if (!Number.isFinite(num)) return 0
  const integer = Math.floor(num)
  if (integer === -1) return -1
  return Math.max(integer, 0)
}

const isNotifiedError = (error: unknown) => {
  return Boolean((error as { __notified?: boolean } | null)?.__notified)
}

const resolveManualStockMetrics = (product: AdminProduct) => {
  const skuRows = Array.isArray(product?.skus) ? product.skus : []
  const activeRows = skuRows.filter((item: AdminProductSKU) => Boolean(item?.is_active))
  if (!activeRows.length) {
    return {
      total: toSafeStockTotal(product?.manual_stock_total),
      locked: toSafeInt(product?.manual_stock_locked),
      sold: toSafeInt(product?.manual_stock_sold),
    }
  }

  const locked = activeRows.reduce((sum: number, item: AdminProductSKU) => sum + toSafeInt(item?.manual_stock_locked), 0)
  const sold = activeRows.reduce((sum: number, item: AdminProductSKU) => sum + toSafeInt(item?.manual_stock_sold), 0)
  if (activeRows.some((item: AdminProductSKU) => toSafeStockTotal(item?.manual_stock_total) === -1)) {
    return { total: -1, locked, sold }
  }
  const total = activeRows.reduce((sum: number, item: AdminProductSKU) => sum + toSafeStockTotal(item?.manual_stock_total), 0)
  return { total, locked, sold }
}

const createManualFormField = () => ({
  key: '',
  type: 'text',
  required: false,
  label: createEmptyLocaleText(),
  placeholder: createEmptyLocaleText(),
  regex: '',
  min: '',
  max: '',
  max_len: '',
  options_text: '',
})

const manualFieldTypeOptions = computed(() => [
  { value: 'text', label: t('admin.products.form.manualFormFieldTypes.text') },
  { value: 'textarea', label: t('admin.products.form.manualFormFieldTypes.textarea') },
  { value: 'phone', label: t('admin.products.form.manualFormFieldTypes.phone') },
  { value: 'email', label: t('admin.products.form.manualFormFieldTypes.email') },
  { value: 'number', label: t('admin.products.form.manualFormFieldTypes.number') },
  { value: 'select', label: t('admin.products.form.manualFormFieldTypes.select') },
  { value: 'radio', label: t('admin.products.form.manualFormFieldTypes.radio') },
  { value: 'checkbox', label: t('admin.products.form.manualFormFieldTypes.checkbox') },
])

const stockDisplayModeOptions = computed(() => [
  { value: 'exact', label: t('admin.products.form.stockDisplayModes.exact') },
  { value: 'status', label: t('admin.products.form.stockDisplayModes.status') },
  { value: 'range', label: t('admin.products.form.stockDisplayModes.range') },
  { value: 'hidden', label: t('admin.products.form.stockDisplayModes.hidden') },
])

const normalizeLocaleText = (value: unknown) => {
  const result: Record<string, string> = {}
  const obj = (value && typeof value === 'object' ? value : {}) as Record<string, string>
  for (const code of ['zh-CN', 'zh-TW', 'en-US']) {
    const text = String(obj[code] || '').trim()
    if (text) {
      result[code] = text
    }
  }
  return result
}

const normalizeSpecValues = (value: unknown) => {
  const result: Record<string, string> = {}
  if (!value || typeof value !== 'object') {
    return result
  }
  const obj = value as Record<string, unknown>
  Object.keys(obj).forEach((key) => {
    const text = String(obj[key] ?? '').trim()
    if (text) {
      result[key] = text
    }
  })
  return result
}

const parseManualOptions = (value: unknown) => {
  if (Array.isArray(value)) {
    return value.map((item) => String(item || '').trim()).filter(Boolean)
  }
  return []
}

const parseManualFormSchemaForEdit = (rawSchema: Record<string, unknown> | null | undefined) => {
  const rawFields = Array.isArray(rawSchema?.fields) ? (rawSchema!.fields as Record<string, unknown>[]) : []
  const fields = rawFields.map((rawField: Record<string, unknown>) => {
    const type = String(rawField?.type || 'text').trim() || 'text'
    return {
      key: String(rawField?.key || '').trim(),
      type,
      required: Boolean(rawField?.required),
      label: {
        ...createEmptyLocaleText(),
        ...((rawField?.label || {}) as Record<string, string>),
      },
      placeholder: {
        ...createEmptyLocaleText(),
        ...((rawField?.placeholder || {}) as Record<string, string>),
      },
      regex: String(rawField?.regex || '').trim(),
      min: rawField?.min == null ? '' : String(rawField.min),
      max: rawField?.max == null ? '' : String(rawField.max),
      max_len: rawField?.max_len == null ? '' : String(rawField.max_len),
      options_text: parseManualOptions(rawField?.options).join('\n'),
    }
  })
  return { fields }
}

const normalizeManualFormSchemaForSubmit = () => {
  if (form.fulfillment_type !== 'manual') {
    return { fields: [] }
  }
  const fields = (form.manual_form_schema?.fields || [])
    .map((field: ManualFormField) => {
      const key = String(field?.key || '').trim()
      const type = String(field?.type || 'text').trim() || 'text'
      if (!key) {
        return null
      }
      const normalized: Record<string, unknown> = {
        key,
        type,
        required: Boolean(field?.required),
      }
      const label = normalizeLocaleText(field?.label)
      if (Object.keys(label).length) {
        normalized.label = label
      }
      const placeholder = normalizeLocaleText(field?.placeholder)
      if (Object.keys(placeholder).length) {
        normalized.placeholder = placeholder
      }
      const regex = String(field?.regex || '').trim()
      if (regex) {
        normalized.regex = regex
      }
      const min = Number(field?.min)
      if (Number.isFinite(min) && field?.min !== '') {
        normalized.min = min
      }
      const max = Number(field?.max)
      if (Number.isFinite(max) && field?.max !== '') {
        normalized.max = max
      }
      const maxLen = Number(field?.max_len)
      if (Number.isInteger(maxLen) && maxLen > 0) {
        normalized.max_len = maxLen
      }
      if (type === 'select' || type === 'radio' || type === 'checkbox') {
        const options = String(field?.options_text || '')
          .split(/\n|,/)
          .map((item) => item.trim())
          .filter(Boolean)
        if (options.length) {
          normalized.options = Array.from(new Set(options))
        }
      }
      return normalized
    })
    .filter(Boolean)

  return { fields }
}

const addManualFormField = () => {
  form.manual_form_schema.fields.push(createManualFormField())
}

const removeManualFormField = (index: number) => {
  form.manual_form_schema.fields.splice(index, 1)
}

const addSKU = () => {
  form.skus.push(
    createSKUFormItem({
      sku_code: `SKU-${form.skus.length + 1}`,
      price_amount: Number(form.price_amount || 0),
      manual_stock_total: toSafeStockTotal(form.manual_stock_total),
      is_active: true,
      sort_order: form.skus.length,
    })
  )
}

const removeSKU = (index: number) => {
  form.skus.splice(index, 1)
}

// 商品级返利比例：继承 → null，不参与 → 0，自定义 → 校验后的数值。
// 必须显式提交 null：后端把缺省/null 都视为继承，但 0 必须与它区分开。
const resolveAffiliateRateForSubmit = (): number | null => {
  if (form.affiliate_mode === 'inherit') return null
  if (form.affiliate_mode === 'disabled') return 0
  const rate = Number(form.affiliate_rate_percent)
  if (form.affiliate_rate_percent === '' || !isValidAffiliateRate(rate)) {
    throw new Error(t('admin.products.errors.affiliateRateInvalid'))
  }
  return rate
}

const normalizeSKUsForSubmit = () => {
  if (!form.skus.length) {
    return []
  }

  const isDirectOrQuefa = isDirect.value || isQuefa.value
  const seenCode = new Set<string>()
  const normalized = form.skus.map((item, index) => {
    const skuCode = String(item.sku_code || '').trim()
    if (!skuCode) {
      if (isDirectOrQuefa) activeSKUPlan.value = skuPlan(item)
      throw new Error(t('admin.products.errors.skuCodeRequired', { index: index + 1 }))
    }
    const codeKey = skuCode.toLowerCase()
    if (seenCode.has(codeKey)) {
      if (isDirectOrQuefa) activeSKUPlan.value = skuPlan(item)
      throw new Error(t('admin.products.errors.skuCodeDuplicate', { code: skuCode }))
    }
    seenCode.add(codeKey)

    const markup = item.direct_markup_percent
    if (isDirectOrQuefa && markup !== '' && !isValidMarkupValue(markup)) {
      activeSKUPlan.value = skuPlan(item)
      throw new Error(t('quefa.invalidPricing'))
    }
    const priceAmount = salePriceForDisplay(item)
    if (!Number.isFinite(priceAmount) || (priceAmount <= 0 && !(isDirectOrQuefa && !item.is_active && priceAmount === 0))) {
      if (isDirectOrQuefa) activeSKUPlan.value = skuPlan(item)
      throw new Error(t('admin.products.errors.skuPriceInvalid', { index: index + 1 }))
    }

    const isActive = Boolean(item.is_active)
    const costPriceAmount = isDirectOrQuefa && item.cost_price_amount === '' ? undefined : Number(item.cost_price_amount)
    if ((isDirectOrQuefa && isActive && costPriceAmount === undefined) ||
        (costPriceAmount !== undefined && (!Number.isFinite(costPriceAmount) || costPriceAmount < 0))) {
      if (isDirectOrQuefa) activeSKUPlan.value = skuPlan(item)
      throw new Error(t('admin.products.errors.skuCostPriceInvalid', { index: index + 1 }))
    }
    const manualStockTotal = form.fulfillment_type === 'manual' ? toSafeStockTotal(item.manual_stock_total) : 0
    const stockUnchanged = item.id > 0 && form.fulfillment_type === 'manual' && manualStockTotal === item.original_manual_stock_total
    const specValues = normalizeSpecValues(isQuefa.value
      ? { ...item.spec_values, ...quefaStorefrontPlans.value.get(getHostedRechargeSkuPlan(item))?.labels }
      : item.spec_values)
    const skuAffiliateRate = parseOptionalRate(item.affiliate_rate_percent)
    if (skuAffiliateRate !== '' && !isValidAffiliateRate(skuAffiliateRate)) {
      throw new Error(t('admin.products.errors.skuAffiliateRateInvalid', { index: index + 1 }))
    }

    return {
      id: item.id > 0 ? item.id : undefined,
      sku_code: skuCode,
      spec_values: specValues,
      price_amount: priceAmount,
      direct_markup_percent: isDirectOrQuefa ? (markup === '' ? null : markup) : undefined,
      cost_price_amount: costPriceAmount,
      direct_catalog_revision: isDirect.value ? item.direct_catalog_revision : undefined,
      manual_stock_total: stockUnchanged ? undefined : manualStockTotal,
      affiliate_rate_percent: skuAffiliateRate === '' ? null : skuAffiliateRate,
      is_active: isActive,
      sort_order: Number(item.sort_order) || 0,
    }
  })

  if (!isDirectOrQuefa && !normalized.some((item) => item.is_active)) {
    throw new Error(t('admin.products.errors.skuNeedActive'))
  }
  return normalized
}

type NormalizedSKU = ReturnType<typeof normalizeSKUsForSubmit>[number]

const needsDirectCostConfirmation = (sku: SKUFormItem) => {
  const cost = sku.cost_price_amount
  if (sku.direct_cost_configured || cost === '' || cost < 0) return false
  const key = directSKUKey(sku)
  return originalDirectSKUs.get(key)?.cost_price_amount === cost && directCostConfirmations.get(key) !== cost
}

const hasUpstreamCost = (sku: SKUFormItem) =>
  editingIsMapped.value || isQuefa.value || isOrbitCard.value || (isDirect.value && directEstimatedCostCNY.value[directSKUKey(sku)] !== undefined)

const confirmDirectCost = (sku: SKUFormItem) => {
  if (sku.cost_price_amount !== '') directCostConfirmations.set(directSKUKey(sku), sku.cost_price_amount)
}

const directSKUChanges = (skus: NormalizedSKU[]) => skus.flatMap<Partial<NormalizedSKU>>((sku) => {
  const key = directSKUKey(sku)
  const original = originalDirectSKUs.get(key)
  if (!original) return [sku]
  const codeChanged = sku.sku_code !== original.sku_code
  const specChanged = !directSKULocalesEqual(sku.spec_values, original.spec_values)
  const activeChanged = sku.is_active !== original.is_active
  const costConfirmed = sku.cost_price_amount !== undefined && directCostConfirmations.get(key) === sku.cost_price_amount
  const includeCost = !isOrbitCard.value && (costConfirmed || sku.cost_price_amount !== (original.cost_price_amount === '' ? undefined : original.cost_price_amount))
  const markupChanged = sku.direct_markup_percent !== (original.direct_markup_percent === '' ? null : original.direct_markup_percent)
  const sortChanged = sku.sort_order !== original.sort_order
  const rateChanged = sku.affiliate_rate_percent !== (original.affiliate_rate_percent === '' ? null : original.affiliate_rate_percent)
  if (!rateChanged && !codeChanged && !specChanged && !activeChanged && !includeCost && !markupChanged && !sortChanged) return []
  if (!sku.id) return [sku]
  return [{
    ...sku,
    affiliate_rate_percent: rateChanged ? sku.affiliate_rate_percent : undefined,
    is_active: activeChanged ? sku.is_active : undefined,
    cost_price_amount: includeCost ? sku.cost_price_amount : undefined,
    direct_markup_percent: markupChanged ? sku.direct_markup_percent : undefined,
    sort_order: sortChanged ? sku.sort_order : undefined,
  }]
})

const isTextLikeField = (fieldType: string) => {
  return fieldType === 'text' || fieldType === 'textarea' || fieldType === 'phone' || fieldType === 'email'
}

const resetDirectCatalog = () => {
  catalogRequest++
  catalogBusy.value = false
  catalogStale.value = null
  catalogError.value = ''
  catalogSyncedAt.value = ''
  catalogSalesBlockReason.value = ''
  catalogFXUnavailable.value = false
  directAvailability.value = {}
  directReviewRequired.value = {}
  directEstimatedCostCNY.value = {}
  directCostConfirmations.clear()
}

const isDirectTypeChangeWarning = computed(() => {
  if (!isEditing.value || !originalFulfillmentType.value || form.fulfillment_type === originalFulfillmentType.value) {
    return false
  }
  return isDirect.value || isQuefa.value || usesCatalog(originalFulfillmentType.value)
})

const resetForm = () => {
  initialCategoryID.value = null
  originalManualStockTotal.value = null
  originalFulfillmentType.value = ''
  originalDirectProductActive = undefined
  originalDirectSKUs.clear()
  activeSKUPlan.value = ''
  Object.assign(form, {
    directSKUManualSort: false,
    kafudaPercent: 10,
    kafudaMaxMarkup: 150,
    avanfinityPercent: 10,
    avanfinityMaxMarkup: 150,
    orbitcardPercent: 10,
    orbitcardMaxMarkup: 150,
    quefaPercent: 10,
    quefaMaxMarkup: 150,
    id: 0,
    title: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    slug: '',
    seo_meta: { keywords: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' }, description: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' } },
    description: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    content: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    instructions: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    price_amount: 0,
    cost_price_amount: 0,
    images: [],
    tags: [],
    purchase_type: 'member',
    min_purchase_quantity: '',
    max_purchase_quantity: '',
    stock_display_mode: 'exact',
    fulfillment_type: 'manual',
    route_path: '',
    manual_stock_total: 0,
    skus: [],
    category_id: null,
    payment_channel_ids: [],
    invoice_enabled: true,
    invoice_reissue_enabled: false,
    invoice_reissue_custom: false,
    invoice_reissue_payment_channel_ids: [],
    chatgpt_billing_enabled: true,
    self_check_enabled: true,
    self_check_position: 'bottom',
    self_check_trigger_mode: 'manual',
    self_check_entry_position: 'plan_header',
    details_display_mode: 'default',
    plan_group_tab_style: 'cards',
    showcase_split_ratio: DEFAULT_SHOWCASE_SPLIT_RATIO,
    stage_footer_mode: 'flip',
    stage_footer_interval_seconds: DEFAULT_STAGE_FOOTER_INTERVAL,
    stage_footer_flip_effect: 'flip_up',
    stage_footer_slide_effect: 'slide_up',
    mobile_card_transition: 'droplet_tension',
    delivery_ui_module: '',
    affiliate_mode: 'disabled',
    affiliate_rate_percent: '',
    is_active: true,
    sort_order: 0,
    manual_form_schema: { fields: [] },
  })
}

const populateForm = (product: AdminProduct) => {
  initialCategoryID.value = Number(product.category_id || 0) || null
  originalManualStockTotal.value = resolveManualStockMetrics(product).total
  let imagesList: string[] = []
  if (product.images) {
    if (Array.isArray(product.images)) {
      imagesList = product.images
    } else if ((product.images as any).images && Array.isArray((product.images as any).images)) {
      imagesList = (product.images as any).images
    }
  }

  let tagsList: string[] = []
  if (product.tags) {
    if (Array.isArray(product.tags)) {
      tagsList = product.tags
    } else if ((product.tags as any).tags && Array.isArray((product.tags as any).tags)) {
      tagsList = (product.tags as any).tags
    }
  }

  const reissueChannelIDs = parsePaymentChannelIDs(product.invoice_reissue_payment_channel_ids)
  Object.assign(form, {
    id: product.id,
    directSKUManualSort: product.direct_sku_manual_sort ?? false,
    kafudaPercent: Number(product.kafuda_pricing?.percent ?? 0),
    kafudaMaxMarkup: Number(product.kafuda_pricing?.max_markup ?? 150),
    avanfinityPercent: Number(product.avanfinity_pricing?.percent ?? 0),
    avanfinityMaxMarkup: Number(product.avanfinity_pricing?.max_markup ?? 150),
    orbitcardPercent: Number(product.orbitcard_pricing?.percent ?? 10),
    orbitcardMaxMarkup: Number(product.orbitcard_pricing?.max_markup ?? 150),
    quefaPercent: Number(product.quefa_pricing?.percent ?? 0),
    quefaMaxMarkup: Number(product.quefa_pricing?.max_markup ?? 150),
    title: product.title || { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    slug: product.slug,
    seo_meta: normalizeSeoMeta(product.seo_meta),
    description: product.description || { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    content: product.content || { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    instructions: (product as AdminProduct & { instructions?: LocalizedText }).instructions || { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
    price_amount: Number(product.price_amount || 0),
    cost_price_amount: Number(product.cost_price_amount || 0),
    images: imagesList,
    tags: tagsList,
    purchase_type: product.purchase_type || 'member',
    min_purchase_quantity: Number(product.min_purchase_quantity || 0) > 0 ? Math.floor(Number(product.min_purchase_quantity || 0)) : '',
    max_purchase_quantity: Number(product.max_purchase_quantity || 0) > 0 ? Math.floor(Number(product.max_purchase_quantity || 0)) : '',
    stock_display_mode: product.stock_display_mode || 'exact',
    fulfillment_type: product.fulfillment_type || 'manual',
    route_path: String(product.route_path || '').trim(),
    manual_stock_total: resolveManualStockMetrics(product).total,
    skus: resolveEditableSKURows(product),
    category_id: Number(product.category_id || 0) || null,
    payment_channel_ids: parsePaymentChannelIDs(product.payment_channel_ids),
    invoice_enabled: product.invoice_enabled ?? true,
    invoice_reissue_enabled: product.invoice_reissue_enabled ?? false,
    invoice_reissue_custom: reissueChannelIDs.length > 0,
    invoice_reissue_payment_channel_ids: reissueChannelIDs,
    chatgpt_billing_enabled: product.chatgpt_billing_enabled ?? true,
    self_check_enabled: product.self_check_config?.enabled ?? true,
    self_check_position: (['bottom', 'center', 'right', 'left'].includes(product.self_check_config?.position || '')
      ? product.self_check_config!.position
      : 'bottom') as 'bottom' | 'center' | 'right' | 'left',
    self_check_trigger_mode: (product.self_check_config?.trigger_mode === 'auto_once' ? 'auto_once' : 'manual') as 'manual' | 'auto_once',
    self_check_entry_position: (product.self_check_config?.entry_position === 'bottom_actions' ? 'bottom_actions' : 'plan_header') as 'plan_header' | 'bottom_actions',
    details_display_mode: (['right', 'left', 'bottom', 'center', 'expand', 'inline'].includes(product.details_display_mode || '')
      ? product.details_display_mode!
      : 'default') as 'default' | 'right' | 'left' | 'bottom' | 'center' | 'expand' | 'inline',
    plan_group_tab_style: (['cards', 'segmented', 'underline', 'header_pill'].includes(product.plan_group_tab_style || '')
      ? product.plan_group_tab_style!
      : 'cards') as 'cards' | 'segmented' | 'underline' | 'header_pill',
    showcase_split_ratio: clampShowcaseSplitRatio(product.showcase_split_ratio),
    stage_footer_mode: (['flip', 'slide', 'stacked'].includes(product.stage_footer_config?.mode || '')
      ? product.stage_footer_config!.mode
      : 'flip') as 'flip' | 'slide' | 'stacked',
    stage_footer_interval_seconds: clampStageFooterInterval(product.stage_footer_config?.interval_seconds),
    stage_footer_flip_effect: (['flip_up', 'flip_down', 'flip_card'].includes(product.stage_footer_config?.flip_effect || '')
      ? product.stage_footer_config!.flip_effect
      : 'flip_up') as 'flip_up' | 'flip_down' | 'flip_card',
    stage_footer_slide_effect: (['slide_up', 'slide_down', 'slide_fade'].includes(product.stage_footer_config?.slide_effect || '')
      ? product.stage_footer_config!.slide_effect
      : 'slide_up') as 'slide_up' | 'slide_down' | 'slide_fade',
    mobile_card_transition: (['droplet_tension', 'droplet_ripple', 'droplet_gooey', 'standard'].includes(product.mobile_card_transition || '')
      ? product.mobile_card_transition!
      : 'droplet_tension') as 'droplet_tension' | 'droplet_ripple' | 'droplet_gooey' | 'standard',
    delivery_ui_module: gptDeliveryModules.find(module => module.id === product.delivery_ui_module)?.id ?? '',
    affiliate_mode: resolveAffiliateMode(product.affiliate_rate_percent),
    affiliate_rate_percent: resolveAffiliateMode(product.affiliate_rate_percent) === 'custom' ? parseOptionalRate(product.affiliate_rate_percent) : '',
    is_active: product.is_active ?? true,
    sort_order: Number(product.sort_order || 0),
    manual_form_schema: parseManualFormSchemaForEdit(product.manual_form_schema),
  })
  originalFulfillmentType.value = product.fulfillment_type || 'manual'
  if (usesPlanCatalog(product.fulfillment_type)) {
    originalDirectProductActive = form.is_active
    for (const sku of form.skus) originalDirectSKUs.set(directSKUKey(sku), { ...sku, spec_values: { ...sku.spec_values } })
  }
}

const isKafuda = computed(() => form.fulfillment_type === 'kafuda_gpt_direct')
const isAvanfinity = computed(() => form.fulfillment_type === 'avanfinity')
const isOrbitCard = computed(() => form.fulfillment_type === 'orbitcard')
const isDirect = computed(() => usesPlanCatalog(form.fulfillment_type))
const isQuefa = computed(() => form.fulfillment_type === 'quefa_hosted')
const activeDirectPercent = computed({
  get: () => isOrbitCard.value ? form.orbitcardPercent : isAvanfinity.value ? form.avanfinityPercent : form.kafudaPercent,
  set: (value: number) => {
    if (isOrbitCard.value) form.orbitcardPercent = value
    else if (isAvanfinity.value) form.avanfinityPercent = value
    else form.kafudaPercent = value
  },
})
const activeDirectMaxMarkup = computed({
  get: () => isOrbitCard.value ? form.orbitcardMaxMarkup : isAvanfinity.value ? form.avanfinityMaxMarkup : form.kafudaMaxMarkup,
  set: (value: number) => {
    if (isOrbitCard.value) form.orbitcardMaxMarkup = value
    else if (isAvanfinity.value) form.avanfinityMaxMarkup = value
    else form.kafudaMaxMarkup = value
  },
})
const productCostAmount = computed({
  get() {
    if ((!isDirect.value && !isQuefa.value) || !form.skus.length) return form.cost_price_amount
    const costs = form.skus.flatMap(sku =>
      sku.is_active && sku.cost_price_amount !== '' && (!isQuefa.value || sku.cost_price_amount > 0) ? [sku.cost_price_amount] : [])
    return costs.length ? Math.min(...costs) : 0
  },
  set(value: number) { form.cost_price_amount = value },
})

let quefaCatalogRequest = 0
const quefaCatalogBusy = ref(false)
const quefaCatalogStale = ref<boolean | null>(null)
const quefaCatalogError = ref('')
const quefaCatalogSyncedAt = ref('')
const quefaBlockReasons = ref<string[]>([])
const quefaAvailability = ref<Record<string, boolean>>({})
const quefaProductsByCode = ref(new Map<string, QuefaCatalogProduct>())
const quefaSearchQuery = ref('')
const quefaOnlySellable = ref(false)

const quefaSKUKey = (sku: Pick<SKUFormItem, 'sku_code' | 'spec_values'>) =>
  String(sku.spec_values?.product_code || sku.sku_code || '').trim().toLowerCase()

const resetQuefaCatalog = () => {
  quefaCatalogRequest++
  quefaCatalogBusy.value = false
  quefaCatalogStale.value = null
  quefaCatalogError.value = ''
  quefaCatalogSyncedAt.value = ''
  quefaBlockReasons.value = []
  quefaAvailability.value = {}
  quefaProductsByCode.value = new Map()
  quefaSearchQuery.value = ''
  quefaOnlySellable.value = false
}

const buildQuefaSpecValues = (
  productCode: string,
  title: string,
  paymentCountry?: string,
  fulfillmentMode?: string,
  existing?: Record<string, string>,
): Record<string, string> => {
  const fallback = String(title || productCode).trim()
  const country = String(paymentCountry || existing?.country || '').trim().toUpperCase()
  const mode = String(fulfillmentMode || existing?.fulfillment_mode || '').trim().toLowerCase()
  const out: Record<string, string> = {
    ...(existing || {}),
    product_code: productCode,
    'zh-CN': String(existing?.['zh-CN'] || '').trim() || fallback,
    'zh-TW': String(existing?.['zh-TW'] || '').trim() || fallback,
    'en-US': String(existing?.['en-US'] || '').trim() || fallback,
  }
  if (country) {
    out.country = country
  }
  if (mode) {
    out.fulfillment_mode = mode
  }
  return out
}

const salePriceForDisplay = (sku: SKUFormItem) => {
  let supply: number | undefined
  let floor = 0
  let defaultPercent = activeDirectPercent.value
  let cap = activeDirectMaxMarkup.value
  if (isDirect.value) {
    const key = directSKUKey(sku)
    const upstreamCost = directEstimatedCostCNY.value[key]
    if (upstreamCost !== undefined) {
      supply = upstreamCost
    } else if (!isOrbitCard.value && directAvailability.value[key] && sku.cost_price_amount !== '') {
      const manualCost = Number(sku.cost_price_amount)
      if (Number.isFinite(manualCost) && manualCost > 0) {
        supply = manualCost
      }
    }
  } else if (isQuefa.value) {
    const key = quefaSKUKey(sku)
    const item = quefaProductsByCode.value.get(key)
    if (item && quefaAvailability.value[key]) {
      supply = Number(item.supply_price)
      floor = Number(item.min_sale_price || 0)
    }
    defaultPercent = form.quefaPercent
    cap = form.quefaMaxMarkup
  }
  if (supply === undefined || !Number.isFinite(supply) || supply <= 0) return sku.price_amount
  const supplyCents = Math.round(supply * 100)
  const override = sku.direct_markup_percent
  const percent = override === '' ? defaultPercent : override
  // Work in cents and hundredths of a percent before rounding up to yuan.
  const markup = supplyCents * Math.round(Number(percent) * 100)
  const effectiveMarkup = override === '' ? Math.min(markup, Math.round(Number(cap) * 100) * 10000) : markup
  return Math.ceil(Math.max((supplyCents * 10000 + effectiveMarkup) / 1000000, floor))
}

const loadQuefaCatalog = async (sync: boolean) => {
  const request = ++quefaCatalogRequest
  const productId = props.productId
  const isCurrent = () => request === quefaCatalogRequest && props.modelValue && props.productId === productId && isQuefa.value
  quefaCatalogBusy.value = true
  quefaCatalogError.value = ''
  try {
    const res = sync ? await adminAPI.syncQuefaCatalog() : await adminAPI.getQuefaCatalog()
    if (!isCurrent()) return
    const payload = res.data?.data
    const products: QuefaCatalogProduct[] = Array.isArray(payload?.products) ? payload.products : []
    const old = new Map(
      form.skus
        .filter((item) => {
          const code = quefaSKUKey(item)
          return Boolean(code && code !== 'default')
        })
        .map((item) => [quefaSKUKey(item), item]),
    )
    const availableMap: Record<string, boolean> = {}
    const productsByCode = new Map<string, QuefaCatalogProduct>()

    const merged: SKUFormItem[] = products.map((item) => {
      const productCode = String(item.product_code || '').trim()
      const key = productCode.toLowerCase()
      const supply = roundCurrencyAmount(Number(item.supply_price || 0))
      const quoteRequired = Boolean(item.quote_required)
      const sellable = Boolean(item.available && !quoteRequired && item.currency.toUpperCase() === 'CNY' && Number.isFinite(supply) && supply > 0 &&
        (!item.collection_modes?.length || item.collection_modes.some(mode => ['platform_collect', 'agent_collect'].includes(mode.toLowerCase()))) &&
        (!item.delivery_modes?.length || item.delivery_modes.some(mode => mode.toLowerCase() === 'auto_recharge')))
      availableMap[key] = sellable
      productsByCode.set(key, item)
      const existing = old.get(key)
      old.delete(key)
      const specValues = buildQuefaSpecValues(productCode, item.title, item.payment_country, item.fulfillment_mode, existing?.spec_values)
      const defaults = createSKUFormItem({ sku_code: productCode, spec_values: specValues, is_active: false })
      return {
        ...defaults,
        ...existing,
        sku_code: existing?.sku_code || productCode,
        cost_price_amount: sellable ? supply : existing?.cost_price_amount ?? '',
        spec_values: specValues,
        manual_stock_total: 0,
        is_active: Boolean(existing?.is_active && sellable),
      }
    })
    for (const item of old.values()) {
      merged.push({ ...item, manual_stock_total: 0, is_active: false })
    }

    form.skus = merged
    quefaAvailability.value = availableMap
    quefaProductsByCode.value = productsByCode
    quefaCatalogStale.value = Boolean(payload?.stale)
    quefaBlockReasons.value = Array.isArray(payload?.readiness?.block_reasons) ? payload.readiness.block_reasons : []
    quefaCatalogSyncedAt.value = payload?.synced_at ? new Date(payload.synced_at).toLocaleString() : ''
  } catch (error) {
    if (isCurrent()) {
      quefaCatalogError.value = error instanceof Error && isNotifiedError(error) && error.message
        ? error.message
        : t('quefa.catalogReadFailed')
    }
  } finally {
    if (request === quefaCatalogRequest) quefaCatalogBusy.value = false
  }
}

const unknownSKUPlan = '__unknown__'
const skuPlan = (sku: SKUFormItem) =>
  (isQuefa.value ? resolveQuefaPlan(sku) : sku.spec_values.plan?.trim()) || unknownSKUPlan

// An upstream tab can represent one channel of a storefront plan. Keep its name
// shared across all regions and channels, including new rows from catalog sync.
const quefaStorefrontPlans = computed(() => {
  const groups = new Map<string, { plan: string; skus: SKUFormItem[]; labels: Record<string, string> }>()
  if (!isQuefa.value) return groups
  for (const sku of form.skus) {
    const plan = getHostedRechargeSkuPlan(sku)
    let group = groups.get(plan)
    if (!group) {
      group = { plan, skus: [], labels: {} }
      groups.set(plan, group)
    }
    group.skus.push(sku)
    for (const lang of directSpecLocales) {
      const key = hostedPlanLabelKey(lang)
      const label = sku.spec_values[key]
      if (label) group.labels[key] ||= label
    }
  }
  return groups
})
const activeStorefrontPlans = computed(() => Array.from(quefaStorefrontPlans.value.values())
  .filter(({ skus }) => skus.some(sku => skuPlan(sku) === activeSKUPlan.value)))
const storefrontLabelKey = computed(() => hostedPlanLabelKey(currentLang.value))
const setStorefrontPlanLabel = (skus: SKUFormItem[], value: string | number) => {
  for (const sku of skus) sku.spec_values[storefrontLabelKey.value] = String(value)
}
const storefrontPlanPlaceholder = (plan: string) => {
  if (plan === unknownSKUPlan) return t('kafuda.unknownPlan')
  const label = formatHostedPlanLabel(plan, t('quefa.oneMonth', {}, { locale: currentLang.value }))
  return plan.startsWith('codex_') ? formatDirectCreditPlanLabel(label) : label
}

const regionNames = computed(() => new Intl.DisplayNames([locale.value], { type: 'region' }))
const skuRegionLabel = (sku: SKUFormItem) => {
  const region = isQuefa.value ? resolveQuefaCountry(sku) : sku.spec_values.country?.trim().toUpperCase()
  if (!region) return t('kafuda.unknownRegion')
  return /^[A-Z]{2}$/.test(region) ? (regionNames.value.of(region) || region) : region
}

const skuSortCost = (sku: SKUFormItem) => {
  if (isQuefa.value && sku.cost_price_amount === 0) return Number.POSITIVE_INFINITY
  return sku.cost_price_amount === '' ? Number.POSITIVE_INFINITY : Number(sku.cost_price_amount)
}

const indexedSKUs = computed(() => form.skus.map((sku, index) => ({
  sku,
  index,
  upstream: isQuefa.value ? quefaProductsByCode.value.get(quefaSKUKey(sku)) : undefined,
})))
const directSKUPlans = computed(() => {
  if (!isDirect.value && !isQuefa.value) return []
  const groups = new Map<string, {
    plan: string
    count: number
    index: number
    minCost: number
    maxSortOrder: number
  }>()
  let nextIndex = 0
  for (const { sku } of indexedSKUs.value) {
    const plan = skuPlan(sku)
    const cost = skuSortCost(sku)
    const sortOrder = Number(sku.sort_order || 0)
    const existing = groups.get(plan)
    if (existing) {
      existing.count += 1
      if (cost < existing.minCost) existing.minCost = cost
      if (sortOrder > existing.maxSortOrder) existing.maxSortOrder = sortOrder
    } else {
      groups.set(plan, {
        plan,
        count: 1,
        index: nextIndex++,
        minCost: cost,
        maxSortOrder: sortOrder,
      })
    }
  }
  const sorted = Array.from(groups.values()).sort((a, b) => {
    if (form.directSKUManualSort) {
      const orderDiff = b.maxSortOrder - a.maxSortOrder
      if (orderDiff) return orderDiff
    }
    if (a.minCost !== b.minCost) return a.minCost - b.minCost
    return a.index - b.index
  })
  return sorted.map(({ plan, count }) => {
    const name = plan === unknownSKUPlan
      ? t('kafuda.unknownPlan')
      : isOrbitCard.value ? plan : formatHostedPlanLabel(plan)
    return { value: plan, label: `${name} (${count})` }
  })
})

watch(directSKUPlans, (plans) => {
  if (!plans.some(({ value }) => value === activeSKUPlan.value)) {
    activeSKUPlan.value = plans[0]?.value ?? ''
  }
})

const visibleSKUs = computed(() => {
  if (!directSKUPlans.value.length) return indexedSKUs.value
  let rows = indexedSKUs.value.filter(({ sku }) => skuPlan(sku) === activeSKUPlan.value)
  if (isQuefa.value) {
    const q = quefaSearchQuery.value.trim().toLowerCase()
    if (quefaOnlySellable.value) {
      rows = rows.filter(({ sku }) => Boolean(quefaAvailability.value[quefaSKUKey(sku)] || sku.is_active))
    }
    if (q) {
      rows = rows.filter(({ sku }) => {
        const code = String(sku.sku_code || '').toLowerCase()
        const pcode = String(sku.spec_values?.product_code || '').toLowerCase()
        const name = String(sku.spec_values?.[currentLang.value] || sku.spec_values?.['zh-CN'] || '').toLowerCase()
        return code.includes(q) || pcode.includes(q) || name.includes(q)
      })
    }
  }
  return rows.sort(({ sku: a }, { sku: b }) => {
    if (form.directSKUManualSort) {
      const order = Number(b.sort_order || 0) - Number(a.sort_order || 0)
      if (order) return order
    }
    const costA = skuSortCost(a)
    const costB = skuSortCost(b)
    if (costA !== costB) return costA - costB
    return a.sku_code.localeCompare(b.sku_code)
  })
})

const roundCurrencyAmount = (value: number) => Math.round(value * 100) / 100
const isValidMarkupValue = (value: number) => Number.isFinite(value) && value >= 0 && value < 100000000 && roundCurrencyAmount(value) === value

const loadDirectCatalog = async (sync: boolean) => {
  const request = ++catalogRequest
  const productId = props.productId
  const targetType = form.fulfillment_type
  const isCurrent = () => request === catalogRequest && props.modelValue && props.productId === productId && form.fulfillment_type === targetType && isDirect.value
  catalogBusy.value = true
  catalogError.value = ''
  try {
    const catalog = targetType === 'orbitcard'
      ? await orbit.directCatalog()
      : targetType === 'avanfinity'
        ? (sync ? await adminAPI.syncAvanfinityDirectCatalog() : await adminAPI.getAvanfinityDirectCatalog()).data.data
        : (sync ? await adminAPI.syncKafudaCatalog() : await adminAPI.getKafudaCatalog()).data.data
    if (!isCurrent()) return
    const options: KafudaCatalogOption[] = Array.isArray(catalog.options) ? catalog.options : []
    const old = new Map(
      form.skus
        .filter((item) => Boolean(item.spec_values.plan && item.spec_values.country))
        .map((item) => [directSKUKey(item), item]),
    )
    const available: Record<string, boolean> = {}
    const reviewRequired: Record<string, boolean> = {}
    const estimatedCosts: Record<string, number> = {}
    const merged: SKUFormItem[] = options.map((option) => {
      const key = directOptionKey(option)
      const defaultCode = defaultDirectSKUCode(option)
      available[key] = option.available
      const presetCost = option.available && typeof option.estimated_cost_cny === 'number' && Number.isFinite(option.estimated_cost_cny) && option.estimated_cost_cny > 0
        ? roundCurrencyAmount(option.estimated_cost_cny)
        : undefined
      if (presetCost !== undefined) {
        estimatedCosts[key] = presetCost
      }
      const existing = old.get(key)
      const revision = Number(option.catalog_revision || 0)
      if (isOrbitCard.value && presetCost === undefined) available[key] = false
      reviewRequired[key] = Boolean(existing && existing.direct_catalog_revision !== revision)
      old.delete(key)
      const specValues = buildDirectSpecValues(option, existing?.spec_values)
      const defaults = createSKUFormItem({ sku_code: defaultCode, spec_values: specValues, is_active: false }, true)
      if (originalDirectProductActive !== undefined && targetType === originalFulfillmentType.value) {
        // Advance the catalog view of the baseline without absorbing form edits.
        const original = originalDirectSKUs.get(key) ?? defaults
        originalDirectSKUs.set(key, {
          ...original,
          spec_values: buildDirectSpecValues(option, original.spec_values),
          is_active: original.is_active && option.available && original.direct_catalog_revision === revision,
          direct_catalog_revision: revision,
        })
      }
      return {
        ...defaults,
        ...existing,
        sku_code: existing?.sku_code || defaultCode,
        cost_price_amount: presetCost ?? existing?.cost_price_amount ?? defaults.cost_price_amount,
        spec_values: specValues,
        is_active: Boolean(existing?.is_active && option.available && existing.direct_catalog_revision === revision),
        direct_catalog_revision: revision,
      }
    })
    for (const item of old.values()) {
      const original = targetType === originalFulfillmentType.value ? originalDirectSKUs.get(directSKUKey(item)) : undefined
      if (original) original.is_active = false
      merged.push({ ...item, is_active: false })
    }
    form.skus = merged
    directAvailability.value = available
    directReviewRequired.value = reviewRequired
    directEstimatedCostCNY.value = estimatedCosts
    catalogStale.value = Boolean(catalog.stale)
    catalogFXUnavailable.value = Boolean(catalog.fx_unavailable)
    catalogSalesBlockReason.value = isOrbitCard.value ? '' : String(catalog.sales_block_reason || '')
    catalogSyncedAt.value = catalog.synced_at ? new Date(catalog.synced_at).toLocaleString() : ''
  } catch (error) {
    if (isCurrent()) {
      catalogError.value = error instanceof Error && isNotifiedError(error) && error.message ? error.message : t('kafuda.failed')
    }
  } finally {
    if (request === catalogRequest) catalogBusy.value = false
  }
}

watch(() => form.fulfillment_type, (next, prev) => {
  if (isOrbitCard.value) {
    form.is_active = false
    form.route_path = ''
  }
  if (!isDirect.value || (prev && prev !== next && usesPlanCatalog(prev))) {
    resetDirectCatalog()
  }
  if (!isQuefa.value) {
    resetQuefaCatalog()
  }
  if (isDirect.value) {
    form.min_purchase_quantity = 1
    form.max_purchase_quantity = 1
    form.stock_display_mode = 'hidden'
    void loadDirectCatalog(false)
    return
  }
  if (isQuefa.value) {
    form.min_purchase_quantity = 1
    form.max_purchase_quantity = 1
    form.stock_display_mode = 'hidden'
    void loadQuefaCatalog(false)
  }
})

const closeModal = () => {
  emit('update:modelValue', false)
}

const handleSubmit = async () => {
  if (productLoading.value || submitting.value || !props.modelValue) return
  const targetId = props.productId
  submitting.value = true
  try {
    const normalizedCategoryID = Number(form.category_id)
    if (!Number.isFinite(normalizedCategoryID) || normalizedCategoryID <= 0) {
      throw new Error(getCategoryRequiredError())
    }
    if (!isProductCategorySelectable(normalizedCategoryID)) {
      throw new Error(getCategoryLeafTip())
    }
    const reissueEnabled = form.invoice_enabled && form.invoice_reissue_enabled
    const reissueIDs = form.invoice_reissue_custom ? selectedReissueChannels.value.map(channel => channel.id) : []
    if (reissueEnabled && form.invoice_reissue_custom && !reissueIDs.length) {
      throw new Error(t('admin.products.form.invoiceReissueRequired'))
    }

    const markupValues = isDirect.value ? [activeDirectPercent.value, activeDirectMaxMarkup.value]
      : isQuefa.value ? [form.quefaPercent, form.quefaMaxMarkup] : []
    if (!markupValues.every(isValidMarkupValue)) {
      throw new Error(t('quefa.invalidPricing'))
    }
    if (isOrbitCard.value && !form.skus.length) throw new Error(t('orbitcard.catalogEmpty'))
    const normalizedSKUs = normalizeSKUsForSubmit()
    const editingDirect = isDirect.value && originalDirectProductActive !== undefined && form.fulfillment_type === originalFulfillmentType.value
    const submittedSKUs = editingDirect ? directSKUChanges(normalizedSKUs) : normalizedSKUs
    const skuPayload = isDirect.value || isQuefa.value
      ? submittedSKUs.map(({ price_amount: _price, ...sku }) => isOrbitCard.value ? { ...sku, cost_price_amount: undefined } : sku)
      : submittedSKUs
    const activeSKU = normalizedSKUs.find((item) => item.is_active)
    let effectivePrice = Number(form.price_amount)
    let effectiveCostPrice = Number(form.cost_price_amount)
    if (normalizedSKUs.length > 0) {
      const priceSource = activeSKU || normalizedSKUs[0]!
      effectivePrice = Number(priceSource.price_amount)
      effectiveCostPrice = isDirect.value || isQuefa.value ? productCostAmount.value : Number(priceSource.cost_price_amount || 0)
    }
    const normalizedMinPurchaseQuantity = Number(form.min_purchase_quantity)
    const normalizedMaxPurchaseQuantity = Number(form.max_purchase_quantity)
    const minPurchaseQuantityValue = Number.isFinite(normalizedMinPurchaseQuantity) && normalizedMinPurchaseQuantity > 0
      ? Math.floor(normalizedMinPurchaseQuantity)
      : 0
    const maxPurchaseQuantityValue = Number.isFinite(normalizedMaxPurchaseQuantity) && normalizedMaxPurchaseQuantity > 0
      ? Math.floor(normalizedMaxPurchaseQuantity)
      : 0
    if (minPurchaseQuantityValue > 0 && maxPurchaseQuantityValue > 0 && minPurchaseQuantityValue > maxPurchaseQuantityValue) {
      throw new Error(t('admin.products.form.purchaseLimitInvalid'))
    }
    const normalizedRoutePath = String(form.route_path || '').trim()
    if (normalizedRoutePath && (!normalizedRoutePath.startsWith('/') || normalizedRoutePath.startsWith('//'))) {
      throw new Error(t('admin.products.form.routePathInvalid'))
    }
    const effectiveManualStockTotal = normalizedSKUs.length
      ? (() => {
          const activeRows = normalizedSKUs.filter((item) => item.is_active)
          const stockOf = (item: (typeof activeRows)[number]) =>
            toSafeStockTotal(item.manual_stock_total ?? form.skus.find((sku) => sku.id === item.id)?.original_manual_stock_total)
          if (activeRows.some((item) => stockOf(item) === -1)) {
            return -1
          }
          return activeRows.reduce((sum, item) => sum + stockOf(item), 0)
        })()
      : toSafeStockTotal(form.manual_stock_total)
    const productStockUnchanged = isEditing.value && !normalizedSKUs.length && effectiveManualStockTotal === originalManualStockTotal.value

    const payload = {
      direct_sku_manual_sort: isDirect.value || isQuefa.value ? form.directSKUManualSort : undefined,
      kafuda_pricing: isKafuda.value ? {
        percent: form.kafudaPercent,
        max_markup: form.kafudaMaxMarkup,
      } : undefined,
      avanfinity_pricing: isAvanfinity.value ? {
        percent: form.avanfinityPercent,
        max_markup: form.avanfinityMaxMarkup,
      } : undefined,
      orbitcard_pricing: isOrbitCard.value ? {
        percent: form.orbitcardPercent,
        max_markup: form.orbitcardMaxMarkup,
      } : undefined,
      quefa_pricing: isQuefa.value ? {
        percent: form.quefaPercent,
        max_markup: form.quefaMaxMarkup,
      } : undefined,
      slug: String(form.slug || '').trim(),
      category_id: Math.floor(normalizedCategoryID),
      seo_meta: form.seo_meta,
      title: form.title,
      description: form.description,
      content: form.content,
      instructions: form.instructions,
      price_amount: isOrbitCard.value ? undefined : effectivePrice,
      cost_price_amount: isOrbitCard.value ? undefined : effectiveCostPrice,
      images: form.images,
      tags: form.tags,
      purchase_type: form.purchase_type,
      min_purchase_quantity: minPurchaseQuantityValue,
      max_purchase_quantity: maxPurchaseQuantityValue,
      stock_display_mode: form.stock_display_mode,
      fulfillment_type: form.fulfillment_type,
      route_path: normalizedRoutePath,
      manual_stock_total: productStockUnchanged ? undefined : effectiveManualStockTotal,
      skus: editingDirect && skuPayload.length === 0 ? undefined : skuPayload,
      payment_channel_ids: form.payment_channel_ids.length > 0 ? form.payment_channel_ids : [],
      invoice_enabled: form.invoice_enabled,
      invoice_reissue_enabled: reissueEnabled,
      invoice_reissue_payment_channel_ids: reissueEnabled ? reissueIDs : undefined,
      chatgpt_billing_enabled: isDirect.value || isQuefa.value ? form.chatgpt_billing_enabled : undefined,
      self_check_config: isDirect.value || isQuefa.value
        ? {
            enabled: form.self_check_enabled,
            position: form.self_check_position,
            trigger_mode: form.self_check_trigger_mode,
            entry_position: form.self_check_entry_position,
          }
        : undefined,
      details_display_mode: form.details_display_mode === 'default' ? '' : form.details_display_mode,
      plan_group_tab_style: isDirect.value || isQuefa.value ? form.plan_group_tab_style : undefined,
      showcase_split_ratio: clampShowcaseSplitRatio(form.showcase_split_ratio),
      stage_footer_config: {
        mode: form.stage_footer_mode,
        interval_seconds: clampStageFooterInterval(form.stage_footer_interval_seconds),
        flip_effect: form.stage_footer_flip_effect,
        slide_effect: form.stage_footer_slide_effect,
      },
      mobile_card_transition: form.mobile_card_transition,
      delivery_ui_module: isDirect.value || isQuefa.value ? form.delivery_ui_module : undefined,
      affiliate_rate_percent: resolveAffiliateRateForSubmit(),
      is_active: isOrbitCard.value ? false : editingDirect && form.is_active === originalDirectProductActive ? undefined : form.is_active,
      sort_order: Number(form.sort_order) || 0,
      manual_form_schema: normalizeManualFormSchemaForSubmit(),
    }

    if (isEditing.value) {
      await adminAPI.updateProduct(form.id, payload as unknown as Partial<AdminProduct>)
    } else {
      await adminAPI.createProduct(payload as unknown as Partial<AdminProduct>)
    }
    productDraft.clear(productDraftKey(targetId))
    if (props.productId === targetId) closeModal()
    emit('success')
  } catch (err: any) {
    if (isNotifiedError(err)) return
    notifyError(t('admin.products.errors.operationFailed', { message: err?.message || '' }))
  } finally {
    submitting.value = false
  }
}

const addTag = () => {
  if (newTag.value.trim() && !form.tags.includes(newTag.value.trim())) {
    form.tags.push(newTag.value.trim())
    newTag.value = ''
  }
}

const removeTag = (index: number) => {
  form.tags.splice(index, 1)
}

watch(
  [() => props.modelValue, () => props.productId],
  async ([open, productId], _, onCleanup) => {
    productDraft.pause()
    resetDirectCatalog()
    resetQuefaCatalog()
    productLoading.value = false
    if (!open) return
    currentLang.value = 'zh-CN'
    editingIsMapped.value = false
    isEditing.value = productId != null && productId > 0
    resetForm()
    if (paymentChannels.value.length === 0) {
      void loadPaymentChannels()
    }
    if (productId == null || productId <= 0) {
      void offerProductDraftRestore()
      return
    }

    let canceled = false
    onCleanup(() => { canceled = true })
    const isCurrent = () => !canceled && props.modelValue && props.productId === productId
    productLoading.value = true
    try {
      const res = await adminAPI.getProduct(productId)
      if (!isCurrent()) return
      const product = res.data.data
      editingIsMapped.value = Boolean(product.is_mapped)
      populateForm(product)
      void offerProductDraftRestore()
    } catch (err: any) {
      if (!isCurrent()) return
      if (!isNotifiedError(err)) {
        notifyError(t('admin.products.errors.operationFailed', { message: err?.message || '' }))
      }
      closeModal()
    } finally {
      if (isCurrent()) productLoading.value = false
    }
  },
  { immediate: true },
)
</script>

<template>
  <Dialog :open="modelValue" @update:open="(value) => { if (!value) closeModal() }">
    <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-5xl p-4 sm:p-6" @interact-outside="(e) => e.preventDefault()">
      <DialogHeader>
        <DialogTitle>{{ isEditing ? t('admin.products.modal.editTitle') : t('admin.products.modal.createTitle') }}</DialogTitle>
      </DialogHeader>
      <p v-if="productLoading" class="text-sm text-muted-foreground" role="status">{{ t('admin.common.loading') }}</p>
      <form v-else class="space-y-6" @submit.prevent="handleSubmit">
        <div class="border-b border-border">
          <div class="flex gap-2 overflow-x-auto pb-1 sm:gap-4">
            <button
              v-for="lang in languages"
              :key="lang.code"
              type="button"
              class="shrink-0 border-b-2 px-3 py-2 text-sm font-medium sm:px-4"
              :class="currentLang === lang.code ? 'border-primary text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'"
              @click="currentLang = lang.code"
            >
              {{ lang.name }}
            </button>
          </div>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
          <div class="col-span-1 md:col-span-2">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.title', { lang: getCurrentLangName() }) }}</label>
            <Input v-model="form.title[currentLang]" required :placeholder="t('admin.products.form.titlePlaceholder')" />
          </div>

          <div class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.slug') }}</label>
            <Input v-model="form.slug" required :placeholder="t('admin.products.form.slugPlaceholder')" />
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.slugTip') }}</p>
          </div>

          <div class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.seoMetaKeywords', { lang: getCurrentLangName() }) }}</label>
            <Input v-model="form.seo_meta.keywords[currentLang]" :placeholder="t('admin.products.form.seoMetaKeywordsPlaceholder')" />
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.seoMetaKeywordsTip') }}</p>
          </div>

          <div class="col-span-1 md:col-span-2">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.seoMetaDescription', { lang: getCurrentLangName() }) }}</label>
            <Textarea v-model="form.seo_meta.description[currentLang]" :placeholder="t('admin.products.form.seoMetaDescriptionPlaceholder')" class="min-h-[80px]" />
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.seoMetaDescriptionTip') }}</p>
          </div>

          <div class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.category') }}</label>
            <Select
              :model-value="form.category_id ? String(form.category_id) : '__none__'"
              @update:modelValue="(value) => { form.category_id = value && value !== '__none__' ? Number(value) : null }"
            >
              <SelectTrigger class="h-9 w-full">
                <SelectValue :placeholder="t('admin.products.form.categoryPlaceholder')" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="__none__">{{ t('admin.products.form.categoryPlaceholder') }}</SelectItem>
                <SelectItem
                  v-for="item in categoryOptions"
                  :key="item.category.id"
                  :value="String(item.category.id)"
                  :disabled="!item.selectable"
                  :class="item.depth > 0 ? 'pl-6' : ''"
                >
                  {{ item.depth > 0 ? getCategoryOptionName(item.category) : getCategoryOptionLabel(item.category) }}
                </SelectItem>
              </SelectContent>
            </Select>
            <p class="mt-1 text-xs text-muted-foreground">{{ getCategoryLeafTip() }}</p>
          </div>

          <div class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.purchaseType') }}</label>
            <Select v-model="form.purchase_type">
              <SelectTrigger class="h-9 w-full">
                <SelectValue :placeholder="t('admin.products.purchaseType.member')" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="member">{{ t('admin.products.purchaseType.member') }}</SelectItem>
                <SelectItem value="guest">{{ t('admin.products.purchaseType.guest') }}</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.minPurchaseQuantity') }}</label>
            <Input
              v-model.number="form.min_purchase_quantity"
              type="number"
              min="1"
              :placeholder="t('admin.products.form.minPurchaseQuantityPlaceholder')"
            />
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.minPurchaseQuantityTip') }}</p>
          </div>

          <div class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.maxPurchaseQuantity') }}</label>
            <Input
              v-model.number="form.max_purchase_quantity"
              type="number"
              min="1"
              :placeholder="t('admin.products.form.maxPurchaseQuantityPlaceholder')"
            />
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.maxPurchaseQuantityTip') }}</p>
          </div>

          <div v-if="!isDirect && !isQuefa" class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.stockDisplayMode') }}</label>
            <Select v-model="form.stock_display_mode">
              <SelectTrigger class="h-9 w-full">
                <SelectValue :placeholder="t('admin.products.form.stockDisplayModes.exact')" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem v-for="item in stockDisplayModeOptions" :key="item.value" :value="item.value">
                  {{ item.label }}
                </SelectItem>
              </SelectContent>
            </Select>
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.stockDisplayModeTip') }}</p>
          </div>

          <div class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.fulfillmentType') }}</label>
            <Select :model-value="form.fulfillment_type" :disabled="editingIsMapped" @update:model-value="changeFulfillment">
              <SelectTrigger class="h-9 w-full">
                <SelectValue :placeholder="t('admin.products.fulfillmentType.manual')" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="manual">{{ t('admin.products.fulfillmentType.manual') }}</SelectItem>
                <SelectItem value="auto">{{ t('admin.products.fulfillmentType.auto') }}</SelectItem>
                <SelectItem value="kafuda_gpt_direct">{{ t('kafuda.type') }}</SelectItem>
                <SelectItem value="avanfinity">{{ t('avanfinity.type') }}</SelectItem>
                <SelectItem value="quefa_hosted">{{ t('quefa.type') }}</SelectItem>
                <SelectItem value="orbitcard">{{ t('orbitcard.directType') }}</SelectItem>
              </SelectContent>
            </Select>
            <p v-if="isOrbitCard" class="mt-1 text-xs text-amber-700 dark:text-amber-300" role="status">{{ t('orbitcard.draftOnly') }}</p>
            <p v-if="editingIsMapped" class="mt-1 text-xs text-indigo-600">{{ t('admin.products.mappedFulfillmentLocked') }}</p>
            <p v-else-if="isDirectTypeChangeWarning" class="mt-1 text-xs text-amber-600">{{ t('quefa.directTypeChangeNotice') }}</p>
          </div>

          <DeliveryUISelector
            v-if="!editingIsMapped && (isDirect || isQuefa)"
            :key="form.fulfillment_type"
            v-model="form.delivery_ui_module"
            :hosted="isQuefa"
            :billing="form.chatgpt_billing_enabled"
          />

          <div v-if="!editingIsMapped && !isDirect && !isQuefa" class="col-span-1 md:col-span-2 rounded-lg border border-border bg-muted/20 p-3.5 space-y-2">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <label class="text-xs font-medium text-foreground">{{ t('admin.products.form.routePath') }}</label>
              <div class="flex flex-wrap items-center gap-1.5">
                <button
                  type="button"
                  data-route-preset="/sms"
                  class="rounded-md border border-border bg-background px-2 py-0.5 font-mono text-[11px] text-foreground transition-colors hover:border-primary"
                  @click="form.route_path = '/sms'"
                >
                  {{ t('admin.products.form.routePathPresetSms') }}
                </button>
                <button
                  type="button"
                  data-route-preset="/vcards"
                  class="rounded-md border border-border bg-background px-2 py-0.5 font-mono text-[11px] text-foreground transition-colors hover:border-primary"
                  @click="form.route_path = '/vcards'"
                >
                  {{ t('admin.products.form.routePathPresetVcards') }}
                </button>
                <button
                  v-if="form.route_path"
                  type="button"
                  data-route-preset-clear
                  class="rounded-md border border-border bg-background px-2 py-0.5 text-[11px] text-muted-foreground transition-colors hover:text-foreground"
                  @click="form.route_path = ''"
                >
                  {{ t('admin.products.form.routePathClear') }}
                </button>
              </div>
            </div>
            <Input
              v-model="form.route_path"
              data-product-route-path-input
              autocomplete="off"
              class="font-mono text-xs"
              :placeholder="t('admin.products.form.routePathPlaceholder')"
            />
            <p class="text-xs text-muted-foreground">{{ t('admin.products.form.routePathTip') }}</p>
          </div>

          <div v-if="!isDirect && !isQuefa" class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.manualStockTotal') }}</label>
            <Input
              v-model.number="form.manual_stock_total"
              type="number"
              min="-1"
              :placeholder="t('admin.products.form.manualStockTotalPlaceholder')"
              :disabled="form.skus.length > 0"
            />
            <p v-if="form.skus.length > 0" class="mt-1 text-xs text-muted-foreground">
              {{ t('admin.products.form.manualStockTotalSkuTip') }}
            </p>
            <p v-else class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.manualStockTotalTip') }}</p>
          </div>

          <div v-if="form.fulfillment_type === 'manual' || editingIsMapped" class="col-span-1 md:col-span-2 rounded-xl border border-border bg-muted/20 p-4 space-y-4">
            <div class="flex items-center justify-between">
              <div>
                <h3 class="text-sm font-semibold text-foreground">{{ t('admin.products.form.manualFormSchemaTitle') }}</h3>
                <p class="text-xs text-muted-foreground mt-1">{{ t('admin.products.form.manualFormSchemaTip') }}</p>
                <p v-if="editingIsMapped" class="mt-1 text-xs text-indigo-600">{{ t('admin.products.mappedFormSchemaLocked') }}</p>
              </div>
              <Button v-if="!editingIsMapped" type="button" size="sm" variant="outline" @click="addManualFormField">
                {{ t('admin.products.form.manualFormAddField') }}
              </Button>
            </div>

            <div v-if="!form.manual_form_schema.fields.length" class="rounded-lg border border-dashed border-border p-4 text-xs text-muted-foreground">
              {{ t('admin.products.form.manualFormEmpty') }}
            </div>

            <div v-for="(field, index) in form.manual_form_schema.fields" :key="index" class="rounded-lg border border-border bg-background p-4 space-y-3">
              <div class="flex items-center justify-between">
                <div class="text-xs font-medium text-muted-foreground">{{ t('admin.products.form.manualFormFieldTitle', { index: index + 1 }) }}</div>
                <Button v-if="!editingIsMapped" type="button" variant="destructive" size="sm" @click="removeManualFormField(index)">
                  {{ t('admin.products.form.manualFormRemoveField') }}
                </Button>
              </div>

              <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
                <div>
                  <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.manualFormFieldKey') }}</label>
                  <Input v-model="field.key" :placeholder="t('admin.products.form.manualFormFieldKeyPlaceholder')" :disabled="editingIsMapped" />
                </div>
                <div>
                  <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.manualFormFieldType') }}</label>
                  <Select v-model="field.type" :disabled="editingIsMapped">
                    <SelectTrigger class="h-9">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem v-for="typeItem in manualFieldTypeOptions" :key="typeItem.value" :value="typeItem.value">{{ typeItem.label }}</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div class="flex items-end">
                  <div class="inline-flex items-center gap-2">
                    <Switch v-model="field.required" :disabled="editingIsMapped" />
                    <Label class="text-sm text-muted-foreground">{{ t('admin.products.form.manualFormFieldRequired') }}</Label>
                  </div>
                </div>
              </div>

              <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
                <div>
                  <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.manualFormFieldLabel', { lang: getCurrentLangName() }) }}</label>
                  <Input v-model="field.label[currentLang]" :placeholder="t('admin.products.form.manualFormFieldLabelPlaceholder')" :disabled="editingIsMapped" />
                </div>
                <div>
                  <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.manualFormFieldPlaceholder', { lang: getCurrentLangName() }) }}</label>
                  <Input v-model="field.placeholder[currentLang]" :placeholder="t('admin.products.form.manualFormFieldPlaceholderPlaceholder')" :disabled="editingIsMapped" />
                </div>
              </div>

              <div v-if="isTextLikeField(field.type)" class="grid grid-cols-1 md:grid-cols-2 gap-3">
                <div>
                  <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.manualFormFieldRegex') }}</label>
                  <Input v-model="field.regex" :placeholder="t('admin.products.form.manualFormFieldRegexPlaceholder')" :disabled="editingIsMapped" />
                </div>
                <div>
                  <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.manualFormFieldMaxLength') }}</label>
                  <Input v-model="field.max_len" type="number" min="1" :placeholder="t('admin.products.form.manualFormFieldMaxLengthPlaceholder')" :disabled="editingIsMapped" />
                </div>
              </div>

              <div v-if="field.type === 'number'" class="grid grid-cols-1 md:grid-cols-2 gap-3">
                <div>
                  <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.manualFormFieldMin') }}</label>
                  <Input v-model="field.min" type="number" :placeholder="t('admin.products.form.manualFormFieldMinPlaceholder')" :disabled="editingIsMapped" />
                </div>
                <div>
                  <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.manualFormFieldMax') }}</label>
                  <Input v-model="field.max" type="number" :placeholder="t('admin.products.form.manualFormFieldMaxPlaceholder')" :disabled="editingIsMapped" />
                </div>
              </div>

              <div v-if="field.type === 'select' || field.type === 'radio' || field.type === 'checkbox'">
                <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.manualFormFieldOptions') }}</label>
                <Textarea v-model="field.options_text" rows="4" :placeholder="t('admin.products.form.manualFormFieldOptionsPlaceholder')" :disabled="editingIsMapped" />
                <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.manualFormFieldOptionsTip') }}</p>
              </div>
            </div>
          </div>

          <div class="col-span-1 md:col-span-2 rounded-xl border border-border bg-muted/20 p-4 space-y-4">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 class="text-sm font-semibold text-foreground">{{ t('admin.products.form.skuTitle') }}</h3>
                <p class="text-xs text-muted-foreground mt-1">{{ t('admin.products.form.skuTip') }}</p>
                <p v-if="editingIsMapped" class="mt-1 text-xs text-indigo-600">{{ t('admin.products.mappedSkuLocked') }}</p>
              </div>
              <div v-if="isDirect" class="flex flex-wrap items-center gap-2">
                <span class="text-xs font-medium">{{ t('kafuda.pricingTitle') }}</span>
                <label class="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                  <span>{{ t('kafuda.markupLabel') }}</span>
                  <Input
                    v-model.number="activeDirectPercent"
                    type="number"
                    step="0.01"
                    min="0"
                    class="h-8 w-20 text-xs"
                    :aria-label="t('kafuda.markupLabel')"
                  />
                </label>
                <label class="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                  {{ t('quefa.maxMarkup') }}
                  <Input v-model.number="activeDirectMaxMarkup" type="number" min="0" step="0.01" class="h-8 w-24 text-xs" :aria-label="t('quefa.maxMarkup')" />
                </label>
                <Button type="button" size="sm" variant="outline" :disabled="catalogBusy" @click="loadDirectCatalog(!isOrbitCard)">
                  {{ t(isOrbitCard ? 'orbitcard.reloadDirect' : 'kafuda.sync') }}
                </Button>
              </div>
              <div v-else-if="isQuefa" class="flex flex-wrap items-center gap-2">
                <label class="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                  <span>{{ t('kafuda.markupLabel') }}</span>
                  <Input
                    v-model.number="form.quefaPercent"
                    type="number"
                    step="0.01"
                    min="0"
                    class="h-8 w-20 text-xs"
                    :aria-label="t('kafuda.markupLabel')"
                  />
                </label>
                <label class="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                  {{ t('quefa.maxMarkup') }}
                  <Input v-model.number="form.quefaMaxMarkup" type="number" min="0" step="0.01" class="h-8 w-24 text-xs" />
                </label>
                <Button type="button" size="sm" variant="outline" :disabled="quefaCatalogBusy" @click="loadQuefaCatalog(true)">
                  {{ quefaCatalogBusy ? t('quefa.syncing') : t('quefa.syncCatalog') }}
                </Button>
              </div>
              <Button v-else-if="!editingIsMapped" type="button" size="sm" variant="outline" @click="addSKU">
                {{ t('admin.products.form.skuAdd') }}
              </Button>
            </div>

            <div v-if="isDirect" class="text-xs text-muted-foreground space-y-2">
              <p v-if="isOrbitCard" class="leading-relaxed">
                {{ t('orbitcard.bindingHint') }}
                <router-link v-if="authStore.hasPermission('GET:/admin/orbitcard/config')" class="font-medium text-primary hover:underline"
                  to="/orbitcard" target="_blank" rel="noopener noreferrer">{{ t('orbitcard.title') }} ↗</router-link>
              </p>
              <p v-else>{{ t('kafuda.tip') }}</p>
              <p v-if="catalogFXUnavailable" class="text-amber-600">{{ t('kafuda.fxUnavailable') }}</p>
              <p v-if="catalogError" class="text-amber-600" role="alert">{{ catalogError }}</p>
              <Button v-if="catalogError && catalogStale === null" type="button" size="sm" variant="outline" :disabled="catalogBusy" @click="loadDirectCatalog(false)">
                {{ t('kafuda.retryRead') }}
              </Button>
              <p v-if="catalogStale !== null && (!isOrbitCard || catalogSyncedAt)">{{ t('kafuda.lastSync', { time: catalogSyncedAt || t('kafuda.neverSynced') }) }}</p>
              <p v-if="catalogStale && catalogSalesBlockReason !== 'catalog_stale'" class="text-amber-600">{{ t('kafuda.salesBlockReasons.catalog_stale') }}</p>
              <p v-if="catalogSalesBlockReason" class="text-amber-600" role="status">
                {{ t(`kafuda.salesBlockReasons.${catalogSalesBlockReason}`) }}
              </p>
            </div>
            <div v-else-if="isQuefa" class="text-xs text-muted-foreground space-y-2">
              <p>{{ t('quefa.skuSyncTip') }}</p>
              <p v-if="quefaCatalogError" class="text-amber-600" role="alert">{{ quefaCatalogError }}</p>
              <Button v-if="quefaCatalogError && quefaCatalogStale === null" type="button" size="sm" variant="outline" :disabled="quefaCatalogBusy" @click="loadQuefaCatalog(false)">
                {{ t('quefa.retryRead') }}
              </Button>
              <p v-if="quefaCatalogStale !== null">{{ t('quefa.lastSynced') }}: {{ quefaCatalogSyncedAt || t('quefa.neverSynced') }}</p>
              <p v-if="quefaCatalogStale && !quefaBlockReasons.includes('catalog_stale')" class="text-amber-600">{{ t('quefa.blockReasons.catalog_stale') }}</p>
              <p v-for="code in quefaBlockReasons" :key="code" class="text-amber-600" role="status">
                {{ t(`quefa.blockReasons.${code}`) }}
              </p>
            </div>
            <div v-if="!form.skus.length" class="rounded-lg border border-dashed border-border p-4 text-xs text-muted-foreground">
              {{ t(isOrbitCard ? (catalogBusy ? 'admin.common.loading' : 'orbitcard.catalogEmpty') : 'admin.products.form.skuEmpty') }}
            </div>

            <div v-if="directSKUPlans.length" class="flex flex-wrap items-center gap-3">
              <label class="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                <input v-model="form.directSKUManualSort" type="checkbox" class="h-3.5 w-3.5 accent-primary" />
                {{ t('kafuda.skuManualSort') }}
              </label>
              <span v-if="!form.directSKUManualSort" class="text-xs text-muted-foreground">{{ t('kafuda.skuCostSort') }}</span>
              <Input
                v-if="isQuefa"
                v-model="quefaSearchQuery"
                class="h-8 w-full sm:w-64 text-xs"
                :placeholder="t('quefa.catalogFilters.searchPlaceholder')"
              />
              <label v-if="isQuefa" class="inline-flex items-center gap-1.5 text-xs text-muted-foreground cursor-pointer select-none">
                <input v-model="quefaOnlySellable" type="checkbox" class="h-3.5 w-3.5 rounded border-border accent-primary" />
                <span>{{ t('quefa.catalogFilters.onlySellable') }}</span>
              </label>
            </div>

            <component :is="directSKUPlans.length ? Tabs : 'div'" v-if="form.skus.length" v-model="activeSKUPlan">
              <TabsList v-if="directSKUPlans.length" :aria-label="t('kafuda.skuPlans')" class="h-auto w-full flex-wrap justify-start gap-1">
                <TabsTrigger v-for="plan in directSKUPlans" :key="plan.value" :value="plan.value" class="flex-none">
                  {{ plan.label }}
                </TabsTrigger>
              </TabsList>
              <component :is="directSKUPlans.length ? TabsContent : 'div'" v-bind="directSKUPlans.length ? { value: activeSKUPlan } : {}" class="space-y-4">
                <div v-for="group in activeStorefrontPlans" :key="group.plan" class="flex flex-wrap items-center gap-2">
                  <label class="flex flex-wrap items-center gap-2 text-xs font-medium">
                    {{ t('quefa.storefrontPlanLabel', { lang: getCurrentLangName() }) }}
                    <span v-if="activeStorefrontPlans.length > 1">{{ formatHostedPlanLabel(group.plan) }}</span>
                    <Input
                      :model-value="group.labels[storefrontLabelKey] || ''"
                      :placeholder="storefrontPlanPlaceholder(group.plan)"
                      :disabled="editingIsMapped"
                      class="h-8 w-full sm:w-56 text-xs"
                      @update:model-value="setStorefrontPlanLabel(group.skus, $event)"
                    />
                  </label>
                  <p class="text-xs text-muted-foreground">{{ t('quefa.storefrontPlanHint') }}</p>
                </div>
                <div v-if="isQuefa && visibleSKUs.length === 0" class="rounded-lg border border-dashed border-border p-4 text-center text-xs text-muted-foreground">
                  {{ t('quefa.catalogFilters.noMatches') }}
                </div>
                <div v-for="{ sku, index, upstream } in visibleSKUs" :key="`sku-${index}-${sku.id || 0}`" class="rounded-lg border border-border bg-background p-4 space-y-3">
                  <div class="flex items-center justify-between">
                    <div class="text-xs font-medium text-muted-foreground">
                      {{ isDirect || isQuefa ? skuRegionLabel(sku) : t('admin.products.form.skuItemTitle', { index: index + 1 }) }}
                    </div>
                    <Button v-if="!editingIsMapped && !isDirect && !isQuefa" type="button" size="sm" variant="destructive" @click="removeSKU(index)">
                      {{ t('admin.products.form.skuRemove') }}
                    </Button>
                  </div>

                  <div class="grid grid-cols-1 md:grid-cols-6 gap-3">
                    <div class="md:col-span-1">
                      <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.skuCode') }}</label>
                      <Input v-model="sku.sku_code" :placeholder="t('admin.products.form.skuCodePlaceholder')" :disabled="editingIsMapped || isOrbitCard" />
                      <p v-if="upstream" class="mt-1 break-all text-xs text-muted-foreground">{{ t('quefa.upstreamValue', { value: upstream.product_code }) }}</p>
                      <p v-else-if="isQuefa && quefaCatalogStale !== null" class="mt-1 break-all text-xs text-amber-600">{{ t('quefa.upstreamMissing', { code: sku.spec_values.product_code || sku.sku_code }) }}</p>
                    </div>
                    <div :class="form.fulfillment_type === 'manual' ? 'md:col-span-1' : 'md:col-span-2'">
                      <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.skuSpec', { lang: getCurrentLangName() }) }}</label>
                      <Input v-model="sku.spec_values[currentLang]" :placeholder="t('admin.products.form.skuSpecPlaceholder')" :disabled="editingIsMapped" />
                      <template v-if="isDirect">
                        <p v-if="isOrbitCard && !directAvailability[directSKUKey(sku)]" class="mt-1 text-xs text-amber-600">
                          {{ t(sku.price_amount > 0 ? 'orbitcard.keepPrice' : 'orbitcard.noPrice') }}
                        </p>
                        <p v-else-if="catalogStale !== null && !directAvailability[directSKUKey(sku)]" class="text-xs text-amber-600">{{ t('kafuda.unavailable') }}</p>
                        <p v-else-if="directReviewRequired[directSKUKey(sku)]" class="text-xs text-amber-600">{{ t('kafuda.review') }}</p>
                      </template>
                      <p v-else-if="upstream" class="mt-1 break-words text-xs text-muted-foreground">
                        {{ t('quefa.upstreamValue', { value: upstream.title }) }}
                        · {{ t(`quefa.deliveryModes.${resolveQuefaDeliveryModeKey(upstream)}`) }}
                      </p>
                    </div>
                    <div class="md:col-span-1">
                      <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.skuPrice') }}</label>
                      <Input v-if="isDirect || isQuefa" :model-value="isOrbitCard && !salePriceForDisplay(sku) ? '' : salePriceForDisplay(sku)"
                        :placeholder="isOrbitCard ? t('orbitcard.unquoted') : undefined" :aria-label="t('admin.products.form.skuPrice')" readonly type="number" />
                      <Input v-else v-model.number="sku.price_amount" type="number" step="0.01" min="0" :placeholder="t('admin.products.form.skuPricePlaceholder')" />
                      <label v-if="isDirect || isQuefa" class="mt-1 block text-xs">
                        {{ t('kafuda.skuMarkupLabel') }}
                        <Input v-model.number="sku.direct_markup_percent" type="number" min="0" step="0.01"
                          :placeholder="String(isDirect ? activeDirectPercent : form.quefaPercent)"
                          :aria-label="t('kafuda.skuMarkupLabel')" />
                      </label>
                      <p v-if="upstream && !upstream.quote_required" class="mt-1 text-xs text-muted-foreground">
                        {{ t('quefa.upstreamMinSalePrice', { amount: upstream.min_sale_price, currency: upstream.currency }) }}
                      </p>
                    </div>
                    <div class="md:col-span-1">
                      <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.skuCostPrice') }}</label>
                      <Input v-if="isOrbitCard" :model-value="directEstimatedCostCNY[directSKUKey(sku)] ?? ''" type="number" disabled
                        :aria-label="t('admin.products.form.skuCostPrice')" :placeholder="t('orbitcard.unquoted')" />
                      <Input v-else v-model.number="sku.cost_price_amount" type="number" step="0.01" min="0" :placeholder="t('admin.products.form.skuCostPricePlaceholder')" :disabled="hasUpstreamCost(sku)" />
                      <p v-if="upstream" class="mt-1 text-xs text-muted-foreground">
                        {{ upstream.quote_required ? t('quefa.skuQuoteRequired') : t('quefa.upstreamSupplyPrice', { amount: upstream.supply_price, currency: upstream.currency }) }}
                      </p>
                      <p v-if="isQuefa && !quefaAvailability[quefaSKUKey(sku)] && quefaCatalogStale !== null" class="mt-1 text-xs text-muted-foreground">{{ t('quefa.skuCostUnavailable') }}</p>
                      <p v-else-if="hasUpstreamCost(sku)" class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.costPriceAutoFromUpstream') }}</p>
                      <template v-else-if="isDirect && sku.is_active">
                        <p v-if="sku.cost_price_amount === ''" class="mt-1 text-xs text-amber-600">{{ t('kafuda.costMissing') }}</p>
                        <div v-else-if="needsDirectCostConfirmation(sku)" class="mt-1 space-y-1">
                          <p class="text-xs text-amber-600">{{ t('kafuda.costUnconfirmed') }}</p>
                          <Button type="button" size="sm" variant="outline" @click="confirmDirectCost(sku)">{{ t('kafuda.confirmCost') }}</Button>
                        </div>
                      </template>
                    </div>
                    <div v-if="form.fulfillment_type === 'manual'" class="md:col-span-1">
                      <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.skuManualStock') }}</label>
                      <Input v-model.number="sku.manual_stock_total" type="number" min="-1" :placeholder="t('admin.products.form.skuManualStockPlaceholder')" />
                    </div>
                    <div class="md:col-span-1">
                      <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.skuAffiliateRate') }}</label>
                      <Input v-model.number="sku.affiliate_rate_percent" type="number" min="0" max="100" step="0.01" :placeholder="t('admin.products.form.skuAffiliateRatePlaceholder')" :disabled="form.affiliate_mode === 'disabled'" />
                      <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.skuAffiliateRateTip') }}</p>
                    </div>
                    <div class="md:col-span-1 grid grid-cols-1 gap-3 sm:grid-cols-2">
                      <div v-if="(!isDirect && !isQuefa) || form.directSKUManualSort">
                        <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.skuSort') }}</label>
                        <Input v-model.number="sku.sort_order" type="number" :placeholder="t('admin.products.form.skuSortPlaceholder')" />
                        <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.skuSortTip') }}</p>
                      </div>
                      <div class="flex items-end">
                        <div class="inline-flex items-center gap-2">
                          <Switch
                            v-model="sku.is_active"
                            :disabled="(isDirect && (!directAvailability[directSKUKey(sku)] || salePriceForDisplay(sku) <= 0)) || (isQuefa && (!quefaAvailability[quefaSKUKey(sku)] || salePriceForDisplay(sku) <= 0))"
                          />
                          <Label class="text-sm text-muted-foreground">{{ t('admin.products.form.skuActive') }}</Label>
                        </div>
                      </div>
                      <p v-if="upstream" class="sm:col-span-2 text-xs text-muted-foreground">
                        {{ t('quefa.upstreamValue', { value: t(upstream.available ? 'quefa.available' : 'quefa.unavailable') }) }}
                      </p>
                    </div>
                  </div>
                </div>
              </component>
            </component>
          </div>

          <div v-if="!isOrbitCard" class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.priceAmount') }}</label>
            <Input
              v-model.number="form.price_amount"
              type="number"
              step="0.01"
              min="0"
              required
              :placeholder="t('admin.products.form.priceAmountPlaceholder')"
              :disabled="form.skus.length > 0"
            />
            <p v-if="form.skus.length > 0" class="mt-1 text-xs text-muted-foreground">
              {{ t('admin.products.form.priceAmountSkuTip') }}
            </p>
            <p v-else class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.priceAmountTip') }}</p>
          </div>

          <div v-if="!isOrbitCard" class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.costPriceAmount') }}</label>
            <Input
              v-model.number="productCostAmount"
              type="number"
              step="0.01"
              min="0"
              :placeholder="t('admin.products.form.costPriceAmountPlaceholder')"
              :disabled="form.skus.length > 0 || editingIsMapped || isQuefa"
            />
            <p v-if="form.skus.length > 0" class="mt-1 text-xs text-muted-foreground">
              {{ t('admin.products.form.costPriceAmountSkuTip') }}
            </p>
            <p v-else-if="editingIsMapped" class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.costPriceAutoFromUpstream') }}</p>
          </div>

          <div class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.sortOrder') }}</label>
            <Input v-model.number="form.sort_order" type="number" placeholder="0" />
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.sortTip') }}</p>
          </div>

          <div class="col-span-1 md:col-span-2">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.images') }}</label>
            <MediaPicker v-model="form.images" :multiple="true" scene="product" />
          </div>

          <div class="col-span-1 md:col-span-2">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.description', { lang: getCurrentLangName() }) }}</label>
            <Textarea v-model="form.description[currentLang]" rows="3" :placeholder="t('admin.products.form.descriptionPlaceholder')" />
          </div>

          <div class="col-span-1 md:col-span-2">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.content', { lang: getCurrentLangName() }) }}</label>
            <RichEditor :model-value="form.content[currentLang] || ''" @update:model-value="(v: string) => form.content[currentLang] = v" :placeholder="t('admin.products.form.contentPlaceholder')" />
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.contentTip') }}</p>
          </div>

          <div class="col-span-1 md:col-span-2">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.instructions', { lang: getCurrentLangName() }) }}</label>
            <RichEditor :model-value="form.instructions[currentLang] || ''" @update:model-value="(v: string) => form.instructions[currentLang] = v" :placeholder="t('admin.products.form.instructionsPlaceholder')" />
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.instructionsTip') }}</p>
          </div>

          <div class="col-span-1 md:col-span-2">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.tags') }}</label>
            <div class="flex flex-wrap gap-2 mb-2">
              <span v-for="(tag, index) in form.tags" :key="index" class="rounded-lg border border-border px-3 py-1 text-xs text-muted-foreground flex items-center gap-1">
                {{ tag }}
                <button type="button" class="hover:text-foreground" @click="removeTag(index)">x</button>
              </span>
            </div>
            <div class="flex flex-col gap-2 sm:flex-row">
              <Input v-model="newTag" :placeholder="t('admin.products.form.tagsPlaceholder')" @keydown.enter.prevent="addTag" />
              <Button type="button" variant="outline" class="w-full sm:w-auto" @click="addTag">{{ t('admin.products.actions.addTag') }}</Button>
            </div>
          </div>

          <div v-if="paymentChannels.length > 0" class="col-span-1 md:col-span-2">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.paymentChannels') }}</label>
            <div class="flex flex-wrap gap-2">
              <div v-for="ch in paymentChannels" :key="ch.id" class="inline-flex items-center gap-1.5 rounded-lg border border-border px-3 py-1.5 text-xs cursor-pointer select-none" :class="form.payment_channel_ids.includes(ch.id) ? 'bg-primary/10 border-primary text-primary' : 'text-muted-foreground hover:border-primary/40'" @click="togglePaymentChannel(ch.id)">
                <Checkbox
                  :model-value="form.payment_channel_ids.includes(ch.id)"
                  @update:model-value="() => togglePaymentChannel(ch.id)"
                  @click.stop
                />
                {{ ch.name }}
              </div>
            </div>
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.paymentChannelsTip') }}</p>
          </div>

          <div class="col-span-1 md:col-span-2 flex items-start justify-between gap-4 rounded-xl border border-border bg-muted/20 p-4">
            <div>
              <Label for="invoice_enabled">{{ t('admin.products.form.invoiceEnabled') }}</Label>
              <p id="invoice_enabled_tip" class="mt-1 text-xs leading-relaxed text-muted-foreground">
                {{ t('admin.products.form.invoiceEnabledTip') }}
              </p>
            </div>
            <Switch id="invoice_enabled" v-model="form.invoice_enabled" aria-describedby="invoice_enabled_tip" class="mt-0.5" />
          </div>

          <InvoiceReissueSettings
            v-if="form.invoice_enabled"
            v-model:enabled="form.invoice_reissue_enabled"
            v-model:custom="form.invoice_reissue_custom"
            v-model:channel-ids="form.invoice_reissue_payment_channel_ids"
            :payment-channels="paymentChannels"
            :inherit-channel-ids="form.payment_channel_ids"
            :invoice-config="invoiceConfig"
            :site-currency="siteCurrency"
            class="col-span-1 md:col-span-2"
          />

          <div v-if="isDirect || isQuefa" class="col-span-1 md:col-span-2 flex items-start justify-between gap-4 rounded-xl border border-border bg-muted/20 p-4">
            <div>
              <Label for="chatgpt_billing_enabled">{{ t('admin.products.form.chatgptBillingEnabled') }}</Label>
              <p id="chatgpt_billing_tip" class="mt-1 text-xs leading-relaxed text-muted-foreground">
                {{ t('admin.products.form.chatgptBillingTip') }}
              </p>
            </div>
            <Switch id="chatgpt_billing_enabled" v-model="form.chatgpt_billing_enabled" aria-describedby="chatgpt_billing_tip" class="mt-0.5" />
          </div>

          <div v-if="isDirect || isQuefa" class="col-span-1 md:col-span-2 rounded-xl border border-border bg-muted/20 p-4 space-y-3">
            <div class="flex items-start justify-between gap-4">
              <div>
                <Label for="self_check_enabled">{{ t('admin.products.form.selfCheckEnabled') }}</Label>
                <p id="self_check_tip" class="mt-1 text-xs leading-relaxed text-muted-foreground">
                  {{ t('admin.products.form.selfCheckTip') }}
                </p>
              </div>
              <Switch id="self_check_enabled" v-model="form.self_check_enabled" aria-describedby="self_check_tip" class="mt-0.5" />
            </div>

            <div v-if="form.self_check_enabled" class="grid grid-cols-1 gap-3 border-t border-border/60 pt-3 sm:grid-cols-3">
              <div>
                <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.selfCheckPosition') }}</label>
                <Select v-model="form.self_check_position">
                  <SelectTrigger id="self_check_position" class="h-9 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="bottom">{{ t('admin.products.form.selfCheckPositionBottom') }}</SelectItem>
                    <SelectItem value="center">{{ t('admin.products.form.selfCheckPositionCenter') }}</SelectItem>
                    <SelectItem value="right">{{ t('admin.products.form.selfCheckPositionRight') }}</SelectItem>
                    <SelectItem value="left">{{ t('admin.products.form.selfCheckPositionLeft') }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div>
                <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.selfCheckTriggerMode') }}</label>
                <Select v-model="form.self_check_trigger_mode">
                  <SelectTrigger id="self_check_trigger_mode" class="h-9 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="manual">{{ t('admin.products.form.selfCheckTriggerManual') }}</SelectItem>
                    <SelectItem value="auto_once">{{ t('admin.products.form.selfCheckTriggerAutoOnce') }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div>
                <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.selfCheckEntryPosition') }}</label>
                <Select v-model="form.self_check_entry_position">
                  <SelectTrigger id="self_check_entry_position" class="h-9 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="plan_header">{{ t('admin.products.form.selfCheckEntryPlanHeader') }}</SelectItem>
                    <SelectItem value="bottom_actions">{{ t('admin.products.form.selfCheckEntryBottomActions') }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
          </div>

          <div v-if="isDirect || isQuefa" class="col-span-1 md:col-span-2 rounded-xl border border-border bg-muted/20 p-4">
            <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div class="min-w-0">
                <Label for="plan_group_tab_style">{{ t('admin.products.form.planGroupTabStyle') }}</Label>
                <p id="plan_group_tab_style_tip" class="mt-1 text-xs leading-relaxed text-muted-foreground">
                  {{ t('admin.products.form.planGroupTabStyleTip') }}
                </p>
              </div>
              <div class="w-full shrink-0 sm:w-72">
                <Select v-model="form.plan_group_tab_style">
                  <SelectTrigger id="plan_group_tab_style" aria-describedby="plan_group_tab_style_tip" class="h-9 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="cards">{{ t('admin.products.form.planGroupStyleCards') }}</SelectItem>
                    <SelectItem value="segmented">{{ t('admin.products.form.planGroupStyleSegmented') }}</SelectItem>
                    <SelectItem value="underline">{{ t('admin.products.form.planGroupStyleUnderline') }}</SelectItem>
                    <SelectItem value="header_pill">{{ t('admin.products.form.planGroupStyleHeaderPill') }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
          </div>

          <div class="col-span-1 md:col-span-2 rounded-xl border border-border bg-muted/20 p-4">
            <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div class="min-w-0">
                <Label for="details_display_mode">{{ t('admin.products.form.detailsDisplayMode') }}</Label>
                <p id="details_display_mode_tip" class="mt-1 text-xs leading-relaxed text-muted-foreground">
                  {{ t('admin.products.form.detailsDisplayModeTip') }}
                </p>
              </div>
              <div class="w-full shrink-0 sm:w-64">
                <Select v-model="form.details_display_mode">
                  <SelectTrigger id="details_display_mode" aria-describedby="details_display_mode_tip" class="h-9 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="default">{{ t('admin.products.form.detailsModeDefault') }}</SelectItem>
                    <SelectItem value="right">{{ t('admin.products.form.detailsModeRight') }}</SelectItem>
                    <SelectItem value="left">{{ t('admin.products.form.detailsModeLeft') }}</SelectItem>
                    <SelectItem value="bottom">{{ t('admin.products.form.detailsModeBottom') }}</SelectItem>
                    <SelectItem value="center">{{ t('admin.products.form.detailsModeCenter') }}</SelectItem>
                    <SelectItem value="expand">{{ t('admin.products.form.detailsModeExpand') }}</SelectItem>
                    <SelectItem value="inline">{{ t('admin.products.form.detailsModeInline') }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
          </div>

          <div class="col-span-1 md:col-span-2 rounded-xl border border-border bg-muted/20 p-4 space-y-3">
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div class="min-w-0">
                <Label for="showcase_split_ratio">{{ t('admin.products.form.showcaseSplitRatio') }}</Label>
                <p id="showcase_split_ratio_tip" class="mt-1 text-xs leading-relaxed text-muted-foreground">
                  {{ t('admin.products.form.showcaseSplitRatioTip') }}
                </p>
              </div>
              <div class="flex flex-wrap items-center gap-1.5">
                <button
                  v-for="preset in SHOWCASE_SPLIT_PRESETS"
                  :key="preset"
                  type="button"
                  :data-split-preset="preset"
                  class="rounded-md border px-2 py-1 font-mono text-[11px] transition-colors"
                  :class="form.showcase_split_ratio === preset
                    ? 'border-primary bg-primary text-primary-foreground font-semibold'
                    : 'border-border bg-background text-muted-foreground hover:border-primary/50 hover:text-foreground'"
                  @click="form.showcase_split_ratio = preset"
                >
                  {{ preset }}:{{ 100 - preset }}
                </button>
                <button
                  v-if="form.showcase_split_ratio !== DEFAULT_SHOWCASE_SPLIT_RATIO"
                  type="button"
                  data-split-reset
                  class="rounded-md border border-border bg-background px-2 py-1 text-[11px] text-muted-foreground transition-colors hover:text-foreground"
                  @click="form.showcase_split_ratio = DEFAULT_SHOWCASE_SPLIT_RATIO"
                >
                  {{ t('admin.products.form.showcaseSplitReset') }}
                </button>
              </div>
            </div>

            <div class="space-y-2">
              <div class="flex items-center justify-between text-xs font-medium">
                <span class="text-foreground">{{ t('admin.products.form.showcaseSplitLeft', { n: form.showcase_split_ratio }) }}</span>
                <span class="font-mono text-[11px] text-muted-foreground">{{ form.showcase_split_ratio }}% / {{ 100 - form.showcase_split_ratio }}%</span>
                <span class="text-foreground">{{ t('admin.products.form.showcaseSplitRight', { n: 100 - form.showcase_split_ratio }) }}</span>
              </div>

              <input
                id="showcase_split_ratio"
                v-model.number="form.showcase_split_ratio"
                type="range"
                :min="MIN_SHOWCASE_SPLIT_RATIO"
                :max="MAX_SHOWCASE_SPLIT_RATIO"
                step="1"
                aria-describedby="showcase_split_ratio_tip"
                class="h-2 w-full cursor-pointer appearance-none rounded-lg bg-border accent-primary"
              />

              <div class="flex h-3 w-full overflow-hidden rounded-full border border-border/80 bg-background">
                <div
                  class="h-full bg-primary/25 transition-[width] duration-150"
                  :style="{ width: `${form.showcase_split_ratio}%` }"
                />
                <div class="w-0.5 shrink-0 bg-primary" />
                <div class="h-full flex-1 bg-muted/60" />
              </div>
            </div>
          </div>

          <div class="col-span-1 md:col-span-2 rounded-xl border border-border bg-muted/20 p-4 space-y-3">
            <div class="min-w-0">
              <Label for="stage_footer_mode">{{ t('admin.products.form.stageFooterTitle') }}</Label>
              <p id="stage_footer_tip" class="mt-1 text-xs leading-relaxed text-muted-foreground">
                {{ t('admin.products.form.stageFooterTip') }}
              </p>
            </div>

            <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
              <div>
                <Label for="stage_footer_mode" class="mb-1.5 block text-xs text-muted-foreground">{{ t('admin.products.form.stageFooterMode') }}</Label>
                <Select v-model="form.stage_footer_mode">
                  <SelectTrigger id="stage_footer_mode" aria-describedby="stage_footer_tip" class="h-9 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="flip">{{ t('admin.products.form.stageFooterModeFlip') }}</SelectItem>
                    <SelectItem value="slide">{{ t('admin.products.form.stageFooterModeSlide') }}</SelectItem>
                    <SelectItem value="stacked">{{ t('admin.products.form.stageFooterModeStacked') }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div v-if="form.stage_footer_mode === 'flip'">
                <Label for="stage_footer_flip_effect" class="mb-1.5 block text-xs text-muted-foreground">{{ t('admin.products.form.stageFooterFlipEffect') }}</Label>
                <Select v-model="form.stage_footer_flip_effect">
                  <SelectTrigger id="stage_footer_flip_effect" class="h-9 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="flip_up">{{ t('admin.products.form.stageFooterFlipUp') }}</SelectItem>
                    <SelectItem value="flip_down">{{ t('admin.products.form.stageFooterFlipDown') }}</SelectItem>
                    <SelectItem value="flip_card">{{ t('admin.products.form.stageFooterFlipCard') }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div v-if="form.stage_footer_mode === 'slide'">
                <Label for="stage_footer_slide_effect" class="mb-1.5 block text-xs text-muted-foreground">{{ t('admin.products.form.stageFooterSlideEffect') }}</Label>
                <Select v-model="form.stage_footer_slide_effect">
                  <SelectTrigger id="stage_footer_slide_effect" class="h-9 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="slide_up">{{ t('admin.products.form.stageFooterSlideUp') }}</SelectItem>
                    <SelectItem value="slide_down">{{ t('admin.products.form.stageFooterSlideDown') }}</SelectItem>
                    <SelectItem value="slide_fade">{{ t('admin.products.form.stageFooterSlideFade') }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div v-if="form.stage_footer_mode !== 'stacked'">
                <div class="mb-1.5 flex items-center justify-between gap-2">
                  <Label for="stage_footer_interval" class="text-xs text-muted-foreground">{{ t('admin.products.form.stageFooterInterval') }}</Label>
                  <div class="flex items-center gap-1">
                    <button
                      v-for="sec in STAGE_FOOTER_INTERVAL_PRESETS"
                      :key="sec"
                      type="button"
                      :data-stage-interval-preset="sec"
                      class="rounded border px-1.5 py-0.5 font-mono text-[10px] leading-none transition-colors"
                      :class="form.stage_footer_interval_seconds === sec
                        ? 'border-primary bg-primary text-primary-foreground font-semibold'
                        : 'border-border bg-background text-muted-foreground hover:border-primary/50 hover:text-foreground'"
                      @click="form.stage_footer_interval_seconds = sec"
                    >
                      {{ sec }}s
                    </button>
                  </div>
                </div>
                <Input
                  id="stage_footer_interval"
                  v-model.number="form.stage_footer_interval_seconds"
                  type="number"
                  :min="MIN_STAGE_FOOTER_INTERVAL"
                  :max="MAX_STAGE_FOOTER_INTERVAL"
                  step="1"
                  class="h-9"
                />
              </div>
            </div>
          </div>

          <div class="col-span-1 md:col-span-2 rounded-xl border border-border bg-muted/20 p-4">
            <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div class="min-w-0">
                <Label for="mobile_card_transition">{{ t('admin.products.form.mobileCardTransition') }}</Label>
                <p id="mobile_card_transition_tip" class="mt-1 text-xs leading-relaxed text-muted-foreground">
                  {{ t('admin.products.form.mobileCardTransitionTip') }}
                </p>
              </div>
              <div class="w-full shrink-0 sm:w-72">
                <Select v-model="form.mobile_card_transition">
                  <SelectTrigger id="mobile_card_transition" aria-describedby="mobile_card_transition_tip" class="h-9 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="droplet_tension">{{ t('admin.products.form.mobileCardTransitionTension') }}</SelectItem>
                    <SelectItem value="droplet_ripple">{{ t('admin.products.form.mobileCardTransitionRipple') }}</SelectItem>
                    <SelectItem value="droplet_gooey">{{ t('admin.products.form.mobileCardTransitionGooey') }}</SelectItem>
                    <SelectItem value="standard">{{ t('admin.products.form.mobileCardTransitionStandard') }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
          </div>

          <div class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.affiliateMode') }}</label>
            <Select v-model="form.affiliate_mode">
              <SelectTrigger class="h-9 w-full">
                <SelectValue :placeholder="t('admin.products.form.affiliateModeInherit')" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="inherit">{{ t('admin.products.form.affiliateModeInherit') }}</SelectItem>
                <SelectItem value="disabled">{{ t('admin.products.form.affiliateModeDisabled') }}</SelectItem>
                <SelectItem value="custom">{{ t('admin.products.form.affiliateModeCustom') }}</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div v-if="form.affiliate_mode === 'custom'" class="col-span-1">
            <label class="block text-xs font-medium text-muted-foreground mb-1.5">{{ t('admin.products.form.affiliateRate') }}</label>
            <Input v-model.number="form.affiliate_rate_percent" type="number" min="0.01" max="100" step="0.01" />
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.products.form.affiliateRateHint') }}</p>
          </div>

          <div class="col-span-1 md:col-span-2 flex flex-col items-start gap-4 border-t border-border pt-4 sm:flex-row sm:flex-wrap sm:items-center sm:gap-6">
            <div class="inline-flex items-center gap-2">
              <Switch id="is_active" v-model="form.is_active" :disabled="isOrbitCard" />
              <Label for="is_active" class="text-sm text-muted-foreground select-none">{{ t('admin.products.form.activeNow') }}</Label>
            </div>
          </div>
        </div>

        <div class="flex flex-col-reverse gap-3 border-t border-border pt-6 sm:flex-row sm:justify-end">
          <Button type="button" variant="outline" class="w-full sm:w-auto" @click="closeModal">{{ t('admin.common.cancel') }}</Button>
          <Button type="submit" class="w-full sm:w-auto" :disabled="submitting || (isOrbitCard && (catalogBusy || !form.skus.length))">
            {{ submitting ? t('admin.products.actions.submitting') : isOrbitCard ? t('orbitcard.saveDraft') : isEditing ? t('admin.products.actions.saveChanges') : t('admin.products.actions.createNow') }}
          </Button>
        </div>
      </form>
    </DialogScrollContent>
  </Dialog>
</template>
