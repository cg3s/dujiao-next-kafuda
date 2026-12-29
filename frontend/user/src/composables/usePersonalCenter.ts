import { computed, onMounted, provide, ref, watch, type Component } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Zap, Store, CreditCard, Building2, LayoutDashboard, ShoppingBag, Wallet, Gift, ShieldCheck, UserCircle, Megaphone, KeyRound, MessagesSquare, UsersRound, Ticket } from 'lucide-vue-next'
import { useTicketStore } from '../stores/ticket'
import { orderStatusLabel, orderStatusVariant } from '../utils/status'
import type { PageAlert } from '../utils/alerts'
import { useAppStore } from '../stores/app'
import { useUserProfileStore } from '../stores/userProfile'
import { userApi } from '../api/client'
import type { PublicMemberLevel } from '../api'
import { useLocalized } from './useProduct'
import { useGroupEntry } from './useGroupEntry'
import { queryFlag, usePageState } from './usePageQuery'
import { pointsKey, usePointsSummary } from './usePointsSummary'
import { formatSkuSpecValues } from '../utils/sku'
import { filterVisiblePersonalSections } from '../utils/tenantFeature'

export type PersonalSection = 'overview' | 'vcards' | 'enterprise' | 'coupons' | 'profile' | 'security' | 'orders' | 'groupBuys' | 'points' | 'tickets' | 'wallet' | 'giftCard' | 'affiliate' | 'reseller' | 'api'

export interface PersonalSectionItem {
  key: PersonalSection
  group: 'overview' | 'services' | 'promotion' | 'account'
  label: string
  icon: Component
}

/**
 * 个人中心壳逻辑（classic + vault 壳共用）：账户头部、侧栏导航、概览数据、初始化。
 */
export function usePersonalCenter(sectionGetter: () => PersonalSection) {
  const router = useRouter()
  const { t, locale } = useI18n()
  const appStore = useAppStore()
  const tickets = useTicketStore()
  const userProfileStore = useUserProfileStore()

  const cardsVisible = ref(false)
  const { visible: showGroups, menuVisible: showGroupMenu } = useGroupEntry()
  const points = usePointsSummary(() => true)
  provide(pointsKey, points)
  watch([showGroups, sectionGetter], ([visible, section]) => {
    if (visible === false && section === 'groupBuys') void router.replace('/me/orders')
  })
  const sectionItems: PersonalSectionItem[] = [
    { key: 'overview', group: 'overview', label: 'personalCenter.tabs.overview', icon: LayoutDashboard },
    { key: 'orders', group: 'services', label: 'personalCenter.tabs.orders', icon: ShoppingBag },
    { key: 'groupBuys', group: 'services', label: 'groupBuy.mine', icon: UsersRound },
    { key: 'wallet', group: 'services', label: 'personalCenter.tabs.wallet', icon: Wallet },
    { key: 'coupons', group: 'services', label: 'personalCenter.tabs.coupons', icon: Ticket },
    { key: 'points', group: 'services', label: 'points.title', icon: Zap },
    { key: 'vcards', group: 'services', label: 'vcard.title', icon: CreditCard },
    { key: 'tickets', group: 'services', label: 'tickets.title', icon: MessagesSquare },
    { key: 'giftCard', group: 'services', label: 'personalCenter.tabs.giftCard', icon: Gift },
    { key: 'affiliate', group: 'promotion', label: 'personalCenter.tabs.affiliate', icon: Megaphone },
    { key: 'reseller', group: 'promotion', label: 'personalCenter.tabs.reseller', icon: Store },
    { key: 'enterprise', group: 'account', label: 'personalCenter.tabs.enterprise', icon: Building2 },
    { key: 'profile', group: 'account', label: 'personalCenter.tabs.profile', icon: UserCircle },
    { key: 'security', group: 'account', label: 'personalCenter.tabs.security', icon: ShieldCheck },
    { key: 'api', group: 'account', label: 'personalCenter.tabs.api', icon: KeyRound },
  ]

  const sectionRouteMap: Record<PersonalSection, string> = {
    overview: '/me',
    enterprise: '/me/enterprise',
    coupons: '/me/coupons',
    profile: '/me/profile',
    security: '/me/security',
    orders: '/me/orders',
    groupBuys: '/me/group-buys',
    tickets: '/me/tickets',
    wallet: '/me/wallet',
    points: '/me/points',
    vcards: '/vcards',
    affiliate: '/me/affiliate',
    reseller: '/me/reseller',
    giftCard: '/me/gift-cards',
    api: '/me/api',
  }

  const canAccessResellerConsole = computed(() => appStore.canAccessResellerConsole)
  const visibleSectionItems = computed(() => {
    const visible = sectionItems.filter(item => {
      if (item.key === 'tickets') return tickets.visible
      if (item.key === 'points') return points.visible.value
      if (item.key === 'groupBuys') return showGroupMenu.value === true
      return item.key !== 'vcards' || (cardsVisible.value && !appStore.isResellerTenant)
    })
    return filterVisiblePersonalSections(visible, {
      isResellerTenant: appStore.isResellerTenant,
      canAccessResellerConsole: canAccessResellerConsole.value,
    })
  })
  const currentSection = computed<PersonalSection>(() => {
    if (sectionGetter() === 'reseller' && !canAccessResellerConsole.value) {
      return 'overview'
    }
    return sectionGetter()
  })
  const globalAlert = ref<PageAlert | null>(null)

  const displayInitial = computed(() => {
    const name = userProfileStore.displayName || ''
    const normalized = name.trim()
    if (!normalized) return 'U'
    return normalized.slice(0, 1).toUpperCase()
  })

  const switchSection = (section: PersonalSection) => {
    router.push(sectionRouteMap[section])
  }

  const statusLabel = (status?: string) => orderStatusLabel(t, status)
  const statusVariant = (status?: string) => orderStatusVariant(status)

  // vault 模板：BadgeTone → vault pill 类名（classic 不使用）
  const statusPillClass = (status?: string) => {
    const map: Record<string, string> = {
      success: 'pill-done',
      warning: 'pill-low',
      danger: 'pill-sale',
      info: 'pill-stock',
      accent: 'pill-sale',
      neutral: 'pill-out',
    }
    return map[orderStatusVariant(status)] || 'pill-out'
  }

  const formatMoney = (amount?: string, currency?: string) => {
    if (!amount) return '-'
    if (!currency) return amount
    return `${amount} ${currency}`
  }

  const formatDate = (raw?: string) => {
    if (!raw) return '-'
    const date = new Date(raw)
    if (Number.isNaN(date.getTime())) return raw
    return date.toLocaleString()
  }

  const emailVerifiedLabel = computed(() => {
    if (userProfileStore.profile?.email_verified_at) {
      return t('personalCenter.overview.emailVerified')
    }
    return t('personalCenter.overview.emailUnverified')
  })

  const emailVerifiedVariant = computed<'success' | 'warning'>(() => {
    return userProfileStore.profile?.email_verified_at ? 'success' : 'warning'
  })

  const discountText = computed(() => {
    const lvl = userProfileStore.currentLevel
    if (lvl && lvl.discount_rate < 100) {
      return t('personalCenter.memberLevel.discountOff', { n: lvl.discount_rate / 10 })
    }
    return t('personalCenter.memberLevel.noDiscount')
  })

  const isImagePath = (icon: string | undefined | null) => icon?.startsWith('/uploads/') || icon?.startsWith('http')

  const levelName = (level: PublicMemberLevel | null | undefined) => {
    if (!level) return t('personalCenter.memberLevel.defaultLevel')
    const loc = locale.value as string
    return level.name[loc] || level.name['zh-CN'] || level.name['en'] || level.slug || t('personalCenter.memberLevel.defaultLevel')
  }

  // 我的专属价：独立于会员等级，没有任何专属价时列表为空，由模板决定不渲染。
  const { formatPrice, siteCurrency } = useLocalized()
  const exclusivePriceItems = computed(() => {
    const loc = locale.value as string
    return userProfileStore.myProductPrices.map((row) => {
      const titleMap = row.product_title || {}
      const title = titleMap[loc] || titleMap['zh-CN'] || titleMap['en-US'] || titleMap['zh-TW'] || Object.values(titleMap)[0] || ''
      const skuText = row.sku_id > 0
        ? formatSkuSpecValues(row.sku_spec_values, loc) || row.sku_code || ''
        : ''
      const active = row.product_active === true && !!row.product_slug
      // 折扣行的价格随原价浮动，这里只显示折数；具体折后价在商品详情页按当前价计算。
      const rate = Number(row.discount_rate || 0)
      const isDiscount = Number.isFinite(rate) && rate > 0 && rate < 100
      return {
        key: `${row.product_id}-${row.sku_id}`,
        title: title || `#${row.product_id}`,
        skuText,
        priceText: isDiscount
          ? t('personalCenter.exclusivePrice.discountOff', {
              n: Number((rate / 10).toFixed(1)),
              off: Number((100 - rate).toFixed(1)),
            })
          : formatPrice(row.price_amount, siteCurrency.value),
        to: active ? `/products/${row.product_slug}` : '',
        unavailable: !active,
      }
    })
  })

  // 概览只先展示前 N 条，其余点击展开，避免专属价很多时把最近订单挤到页面底部。
  const EXCLUSIVE_PREVIEW_COUNT = 5
  const exclusivePriceExpanded = ref(false)
  usePageState({ prices: queryFlag(exclusivePriceExpanded) }, {
    enabled: () => router.currentRoute.value.name === 'personal-center' && currentSection.value === 'overview',
  })
  const hasMoreExclusivePrices = computed(() => exclusivePriceItems.value.length > EXCLUSIVE_PREVIEW_COUNT)
  const visibleExclusivePriceItems = computed(() => {
    if (exclusivePriceExpanded.value || !hasMoreExclusivePrices.value) return exclusivePriceItems.value
    return exclusivePriceItems.value.slice(0, EXCLUSIVE_PREVIEW_COUNT)
  })
  const toggleExclusivePrices = () => {
    exclusivePriceExpanded.value = !exclusivePriceExpanded.value
  }

  const initialize = async () => {
    globalAlert.value = null
    const [profileOk] = await Promise.all([
      userProfileStore.loadProfile(),
      userProfileStore.loadRecentOrders(5),
      // 个人中心每次进入都强制刷新，后台改了折扣率/专属价不用整页刷新才能看到
      userProfileStore.loadMemberLevels(true),
      userProfileStore.loadMyProductPrices(true),
      userProfileStore.loadEnterpriseStatus(true),
      userProfileStore.loadAvailableCouponsCount(),
    ])
    if (!profileOk) {
      globalAlert.value = {
        level: 'error',
        message: userProfileStore.profileError || t('personalCenter.common.loadFailed'),
      }
    }
  }

  onMounted(() => {
    if (sectionGetter() !== 'tickets') void tickets.refresh()
    if (!appStore.isResellerTenant) {
      void userApi.get('/vcards/visibility', { silentBusinessError: true })
        .then(res => { cardsVisible.value = res.data?.data?.visible === true })
        .catch(() => { cardsVisible.value = false })
    }
    initialize()
  })

  return {
    tickets,
    userProfileStore,
    canAccessResellerConsole,
    visibleSectionItems,
    currentSection,
    globalAlert,
    displayInitial,
    switchSection,
    statusLabel,
    statusVariant,
    statusPillClass,
    formatMoney,
    formatDate,
    emailVerifiedLabel,
    emailVerifiedVariant,
    discountText,
    isImagePath,
    levelName,
    exclusivePriceItems,
    visibleExclusivePriceItems,
    hasMoreExclusivePrices,
    exclusivePriceExpanded,
    toggleExclusivePrices,
  }
}
