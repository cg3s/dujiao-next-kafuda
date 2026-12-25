import { computed, onUnmounted, ref, watch, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '../stores/app'
import { isConsentGranted, resolveCookieConsentConfig } from '../utils/cookieConsent'
import { useUserAuthStore } from '../stores/userAuth'
import { guestOrderAPI, userOrderAPI } from '../api'

export interface InvoiceInfo {
  invoice_type: 'normal' | 'special'
  title: string
  tax_no: string
  email: string
  remark: string
}

type InvoiceTitleSuggestion = {
  title: string
  tax_no: string
  source: 'history' | 'external'
}
const RECENT_INVOICE_TITLES_KEY = 'dujiao_recent_invoice_titles'

const readRecentInvoiceTitles = (keyword: string): InvoiceTitleSuggestion[] => {
  try {
    const raw = localStorage.getItem(RECENT_INVOICE_TITLES_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    const lower = keyword.trim().toLowerCase()
    return parsed
      .filter((item: any) => item && typeof item.title === 'string' && item.title.trim())
      .map((item: any): InvoiceTitleSuggestion => ({
        title: String(item.title).trim(),
        tax_no: String(item.tax_no || '').trim(),
        source: 'history',
      }))
      .filter((item) => !lower || item.title.toLowerCase().includes(lower) || item.tax_no.toLowerCase().includes(lower))
      .slice(0, 10)
  } catch {
    return []
  }
}

const saveRecentInvoiceTitle = (title: string, taxNo: string) => {
  const cleanTitle = title.trim()
  const cleanTaxNo = taxNo.trim()
  if (!cleanTitle) return
  try {
    const existing = readRecentInvoiceTitles('')
    const filtered = existing.filter(
      (item) => !(item.title.toLowerCase() === cleanTitle.toLowerCase() && item.tax_no.toUpperCase() === cleanTaxNo.toUpperCase()),
    )
    const next = [{ title: cleanTitle, tax_no: cleanTaxNo }, ...filtered.map((item) => ({ title: item.title, tax_no: item.tax_no }))].slice(0, 10)
    localStorage.setItem(RECENT_INVOICE_TITLES_KEY, JSON.stringify(next))
  } catch {}
}

export function useInvoiceForm(guestEmail: Readonly<Ref<string>>, guest?: boolean, adminAssist = false) {
  const appStore = useAppStore()
  const userAuthStore = useUserAuthStore()
  const { t } = useI18n()
  // On order pages the order's owner type determines which lookup API and email to use.
  const member = computed(() => adminAssist ? false : (guest === undefined ? userAuthStore.isAuthenticated : !guest))
  let disposed = false
  const invoiceConfig = computed(() => {
    const raw = (appStore.config as Record<string, any> | null)?.invoice_config
    const normalRate = Number(raw?.surcharge_rate_percent ?? 10)
    const safeNormalRate = Number.isFinite(normalRate) && normalRate >= 0 ? Math.min(99.99, Math.round(normalRate * 100) / 100) : 0
    const specialRateRaw = raw?.special_surcharge_rate_percent
    const specialRate = specialRateRaw === undefined || specialRateRaw === null
      ? safeNormalRate
      : Number(specialRateRaw)
    const safeSpecialRate = Number.isFinite(specialRate) && specialRate >= 0 ? Math.min(99.99, Math.round(specialRate * 100) / 100) : safeNormalRate
    return {
      enabled: raw?.enabled === true,
      surchargeRatePercent: safeNormalRate,
      specialSurchargeRatePercent: safeSpecialRate,
      minAmount: Number(raw?.min_amount ?? 0) || 0,
    }
  })
  const invoiceRequested = ref(false)
  const invoiceType = ref<'normal' | 'special'>('normal')
  const invoiceTitle = ref('')
  const invoiceTaxNo = ref('')
  const invoiceEmail = ref('')
  const invoiceSyncEmail = ref(true)
  const invoiceRemark = ref('')
  const isTelegramPlaceholderEmail = (raw: unknown) => {
    const lower = String(raw || '').trim().toLowerCase()
    return lower.startsWith('telegram_') && lower.endsWith('@login.local')
  }
  const invoiceEmailValid = computed(() => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(invoiceEmail.value.trim()))

  const invoiceTitleSuggestions = ref<InvoiceTitleSuggestion[]>([])
  const invoiceTitleSearching = ref(false)
  const invoiceTitleDropdownOpen = ref(false)
  const invoiceTitleActiveIndex = ref(-1)
  let invoiceTitleSearchTimer: ReturnType<typeof setTimeout> | null = null
  let invoiceTitleSearchSeq = 0

  const mergeInvoiceSuggestions = (local: InvoiceTitleSuggestion[], remote: InvoiceTitleSuggestion[]): InvoiceTitleSuggestion[] => {
    const result: InvoiceTitleSuggestion[] = []
    const byTitleIdx = new Map<string, number>()
    const seenPair = new Set<string>()
    const pushItem = (item: InvoiceTitleSuggestion) => {
      const title = String(item.title || '').trim()
      const taxNo = String(item.tax_no || '').trim()
      if (!title) return
      const normTitle = title.toLowerCase()
      const pairKey = `${normTitle}|${taxNo.toUpperCase()}`
      if (seenPair.has(pairKey)) return
      const existingIdx = byTitleIdx.get(normTitle)
      if (existingIdx !== undefined) {
        const existingItem = result[existingIdx]
        if (existingItem && !existingItem.tax_no && taxNo) {
          result[existingIdx] = { ...existingItem, tax_no: taxNo }
          seenPair.add(pairKey)
          return
        }
        if (!taxNo) return
      }
      if (result.length >= 10) return
      byTitleIdx.set(normTitle, result.length)
      seenPair.add(pairKey)
      result.push({ title, tax_no: taxNo, source: item.source === 'external' ? 'external' : 'history' })
    }
    remote.forEach(pushItem)
    local.forEach(pushItem)
    return result
  }

  const fetchInvoiceTitleSuggestions = async (rawKeyword: string) => {
    const keyword = rawKeyword.trim()
    const seq = ++invoiceTitleSearchSeq
    const localItems = readRecentInvoiceTitles(keyword)
    if (localItems.length > 0) {
      invoiceTitleSuggestions.value = localItems
      invoiceTitleActiveIndex.value = 0
      invoiceTitleDropdownOpen.value = true
    }

    if (adminAssist) {
      invoiceTitleSearching.value = false
      invoiceTitleSuggestions.value = localItems
      invoiceTitleDropdownOpen.value = localItems.length > 0
      return
    }
    const authenticated = member.value
    if (!authenticated && keyword.length < 2) {
      invoiceTitleSearching.value = false
      invoiceTitleSuggestions.value = localItems
      invoiceTitleDropdownOpen.value = localItems.length > 0
      return
    }

    invoiceTitleSearching.value = true
    try {
      const res = authenticated
        ? await userOrderAPI.searchInvoiceTitles(keyword)
        : await guestOrderAPI.searchInvoiceTitles(keyword)
      if (seq !== invoiceTitleSearchSeq || disposed) return
      const remoteRaw = Array.isArray(res.data?.data) ? res.data.data : []
      const remoteItems: InvoiceTitleSuggestion[] = remoteRaw
        .filter((item: any) => item && typeof item.title === 'string' && item.title.trim())
        .map((item: any): InvoiceTitleSuggestion => ({
          title: String(item.title).trim(),
          tax_no: String(item.tax_no || '').trim(),
          source: item.source === 'external' ? 'external' : 'history',
        }))
      const merged = mergeInvoiceSuggestions(localItems, remoteItems)
      invoiceTitleSuggestions.value = merged
      invoiceTitleActiveIndex.value = merged.length > 0 ? 0 : -1
      invoiceTitleDropdownOpen.value = merged.length > 0
    } catch {
      if (seq === invoiceTitleSearchSeq && !disposed) {
        invoiceTitleSuggestions.value = localItems
        invoiceTitleDropdownOpen.value = localItems.length > 0
      }
    } finally {
      if (seq === invoiceTitleSearchSeq && !disposed) {
        invoiceTitleSearching.value = false
      }
    }
  }

  const handleInvoiceTitleInput = () => {
    if (invoiceTitleSearchTimer) {
      clearTimeout(invoiceTitleSearchTimer)
    }
    invoiceTitleSearchTimer = setTimeout(() => {
      void fetchInvoiceTitleSuggestions(invoiceTitle.value)
    }, 250)
  }

  const handleInvoiceTitleFocus = () => {
    void fetchInvoiceTitleSuggestions(invoiceTitle.value)
  }

  const handleInvoiceTitleBlur = () => {
    setTimeout(() => {
      invoiceTitleDropdownOpen.value = false
    }, 150)
  }

  const selectInvoiceTitleSuggestion = (item: InvoiceTitleSuggestion) => {
    invoiceTitle.value = item.title
    if (item.tax_no) {
      invoiceTaxNo.value = item.tax_no
    }
    invoiceTitleDropdownOpen.value = false
    invoiceTitleActiveIndex.value = -1
  }

  const handleInvoiceTitleKeydown = (event: KeyboardEvent) => {
    if (!invoiceTitleDropdownOpen.value || invoiceTitleSuggestions.value.length === 0) return
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      invoiceTitleActiveIndex.value = (invoiceTitleActiveIndex.value + 1) % invoiceTitleSuggestions.value.length
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      invoiceTitleActiveIndex.value =
        (invoiceTitleActiveIndex.value - 1 + invoiceTitleSuggestions.value.length) % invoiceTitleSuggestions.value.length
    } else if (event.key === 'Enter' && invoiceTitleActiveIndex.value >= 0) {
      event.preventDefault()
      const picked = invoiceTitleSuggestions.value[invoiceTitleActiveIndex.value]
      if (picked) selectInvoiceTitleSuggestion(picked)
    } else if (event.key === 'Escape') {
      invoiceTitleDropdownOpen.value = false
    }
  }
  const invoiceNormalRatePercent = computed(() => invoiceConfig.value.surchargeRatePercent)
  const invoiceSpecialRatePercent = computed(() => invoiceConfig.value.specialSurchargeRatePercent)
  const defaultInvoiceEmail = computed(() => {
    if (member.value) {
      const accountEmail = String(userAuthStore.user?.email || '').trim()
      if (!accountEmail || isTelegramPlaceholderEmail(accountEmail)) return ''
      return accountEmail
    }
    return guestEmail.value.trim()
  })
  const canSyncInvoiceEmail = computed(() => {
    if (adminAssist) return defaultInvoiceEmail.value !== ''
    if (!member.value) return true
    return defaultInvoiceEmail.value !== ''
  })
  watch(
    [() => member.value, () => userAuthStore.user, defaultInvoiceEmail, invoiceSyncEmail],
    ([isAuth, userProfile, syncedEmail, shouldSync]) => {
      if (isAuth && userProfile && !syncedEmail) {
        if (invoiceSyncEmail.value) {
          invoiceSyncEmail.value = false
        }
        return
      }
      if (shouldSync) {
        invoiceEmail.value = syncedEmail
      }
    },
    { immediate: true },
  )

  const invoiceInfo = computed<InvoiceInfo>(() => ({
    invoice_type: invoiceType.value,
    title: invoiceTitle.value.trim(),
    tax_no: invoiceTaxNo.value.trim(),
    email: invoiceEmail.value.trim(),
    remark: invoiceRemark.value.trim(),
  }))
  const invoiceError = computed(() => {
    if (!invoiceInfo.value.title || !invoiceInfo.value.tax_no || !invoiceEmailValid.value) {
      return t('invoice.errors.infoInvalid')
    }
    return ''
  })

  onUnmounted(() => {
    disposed = true
    if (invoiceTitleSearchTimer) clearTimeout(invoiceTitleSearchTimer)
  })

  const saveRecentInvoiceTitleForSession = (title: string, taxNo: string) => {
    if (!isConsentGranted('functional', resolveCookieConsentConfig(appStore.config?.cookie_consent_config))) return
    saveRecentInvoiceTitle(title, taxNo)
  }

  return {
    member, invoiceConfig, invoiceInfo, invoiceError, saveRecentInvoiceTitle: saveRecentInvoiceTitleForSession,
    invoiceRequested,
    invoiceType,
    invoiceNormalRatePercent,
    invoiceSpecialRatePercent,
    invoiceTitle,
    invoiceTaxNo,
    invoiceTitleSuggestions,
    invoiceTitleSearching,
    invoiceTitleDropdownOpen,
    invoiceTitleActiveIndex,
    handleInvoiceTitleInput,
    handleInvoiceTitleFocus,
    handleInvoiceTitleBlur,
    handleInvoiceTitleKeydown,
    selectInvoiceTitleSuggestion,
    invoiceEmail,
    invoiceSyncEmail,
    canSyncInvoiceEmail,
    invoiceRemark,
  }
}

export type InvoiceFormState = ReturnType<typeof useInvoiceForm>
