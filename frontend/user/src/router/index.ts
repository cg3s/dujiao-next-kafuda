import { createRouter, createWebHistory } from 'vue-router'
import { useUserAuthStore } from '../stores/userAuth'
import { useAppStore } from '../stores/app'
import { ticketEnabled } from '../utils/ticket'
import { useTelegramMiniAppStore } from '../stores/telegramMiniApp'
import { captureAffiliateFromRoute } from '../utils/affiliate'
import { isConsentGranted, resolveCookieConsentConfig } from '../utils/cookieConsent'
import { invoiceReturnRoute } from '../utils/invoiceReissue'
import { installBuyNowLinks } from '../utils/buyNowLink'
import { installPageProgress, pageOffset, restoreOffset } from './pageProgress'
import { validGuestOrderNo } from '../utils/guestOrderClaim'
import { plazaPath } from '../utils/groupBuyLink'
import { getActiveTemplate, templateView } from '../templates/registry'
import { GOOGLE_REDIRECT_FRONTEND_CALLBACK_PATH } from '../utils/googleRedirect'
import { waitForListScrollSignal } from '../utils/listScrollSignal'
import { hasAdminAssistToken } from '../api/order'
import { registerSmsRoute } from '../utils/smsRoute'
import { registrationRedirect } from '../utils/authEndpoints'
import { currentUserToken, isMemberView, memberViewRouteAllowed } from '../utils/memberView'
import { toast } from '../composables/useToast'
import i18n from '../i18n'

type RouteComponentLoader = () => Promise<unknown>

const homeViewLoader: RouteComponentLoader = () => import('../views/Home.vue')
const productsViewLoader: RouteComponentLoader = () => import('../views/Products.vue')
const productDetailViewLoader: RouteComponentLoader = () => import('../views/ProductDetail.vue')
const cartViewLoader: RouteComponentLoader = () => import('../views/Cart.vue')
const checkoutViewLoader: RouteComponentLoader = () => import('../views/Checkout.vue')
const paymentViewLoader: RouteComponentLoader = () => import('../views/Payment.vue')
const blogViewLoader: RouteComponentLoader = () => import('../views/Blog.vue')
const noticeViewLoader: RouteComponentLoader = () => import('../views/Notice.vue')
const loginViewLoader: RouteComponentLoader = () => import('../views/auth/Login.vue')
const resellerLayoutLoader: RouteComponentLoader = () => import('../views/reseller/ResellerConsoleLayout.vue')

const routeWarmupLoaders: RouteComponentLoader[] = [
    productsViewLoader,
    productDetailViewLoader,
    cartViewLoader,
    checkoutViewLoader,
    paymentViewLoader,
    blogViewLoader,
    noticeViewLoader,
    loginViewLoader,
]

let hasScheduledRouteWarmup = false

const shouldWarmupRoutes = () => {
    if (typeof window === 'undefined' || typeof navigator === 'undefined') {
        return false
    }

    const connection = (navigator as Navigator & {
        connection?: {
            saveData?: boolean
            effectiveType?: string
        }
    }).connection

    if (connection?.saveData) {
        return false
    }

    return connection?.effectiveType !== 'slow-2g' && connection?.effectiveType !== '2g'
}

const scheduleIdleTask = (task: () => void) => {
    if (typeof window === 'undefined') {
        return
    }

    if ('requestIdleCallback' in window && typeof window.requestIdleCallback === 'function') {
        window.requestIdleCallback(task, { timeout: 1500 })
        return
    }

    window.setTimeout(task, 600)
}

const runRouteWarmupQueue = (loaders: RouteComponentLoader[]) => {
    const nextLoader = loaders.shift()
    if (!nextLoader || typeof window === 'undefined') {
        return
    }

    void nextLoader()
        .catch(() => undefined)
        .finally(() => {
            window.setTimeout(() => {
                scheduleIdleTask(() => runRouteWarmupQueue(loaders))
            }, 400)
        })
}

export const warmupCommonRoutes = () => {
    if (hasScheduledRouteWarmup || !shouldWarmupRoutes()) {
        return
    }

    hasScheduledRouteWarmup = true

    const startWarmup = () => {
        window.setTimeout(() => {
            scheduleIdleTask(() => runRouteWarmupQueue([...routeWarmupLoaders]))
        }, 1200)
    }

    if (document.readyState === 'complete') {
        startWarmup()
        return
    }

    window.addEventListener('load', startWarmup, { once: true })
}

// 页面以 out-in 过渡，后退时列表组件可能还未挂载，详情的正文锚点也要等接口返回。
function waitForBlogContent(path: string) {
    const ready = () => document.querySelector<HTMLElement>('[data-blog-ready]')?.dataset.blogReady === path
    if (ready()) return Promise.resolve()
    return new Promise<void>(resolve => {
        const observer = new MutationObserver(() => {
            if (ready()) finish()
        })
        const timeout = window.setTimeout(finish, 5000)
        function finish() {
            observer.disconnect()
            window.clearTimeout(timeout)
            resolve()
        }
        observer.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-blog-ready'] })
    })
}

const router = createRouter({
    history: createWebHistory(import.meta.env.BASE_URL),
    async scrollBehavior(to, from, savedPosition) {
        // Local view-state changes, including the scroll checkpoint itself,
        // must not restart the page's initial positioning.
        if (!savedPosition && from.name && to.path === from.path && to.hash === from.hash) return false
        const offset = pageOffset(to)
        if (!savedPosition && offset !== undefined) return restoreOffset(offset, to.path, router)
        const isListRoute = ['home', 'products', 'category-products'].includes(String(to.name))
        const isSpotlightShowcaseSwitch =
            getActiveTemplate() === 'spotlight' &&
            ['home', 'product-detail'].includes(String(to.name)) &&
            ['home', 'product-detail'].includes(String(from.name))
        if ((to.name === 'blog' && savedPosition) || (to.name === 'blog-detail' && (savedPosition || to.hash))) {
            await waitForBlogContent(to.name === 'blog' ? to.fullPath : to.path)
            if (router.currentRoute.value.fullPath !== to.fullPath) return false
            if (savedPosition) return savedPosition
            const anchor = document.getElementById(to.hash.slice(1))
            return anchor ? { el: anchor, top: 96 } : { top: 0 }
        }
        if (savedPosition) {
            // 后退/前进到列表页时，等数据加载完再恢复位置，避免页面未撑开就截断
            if (isListRoute) {
                await waitForListScrollSignal()
            }
            return savedPosition
        }
        // Spotlight 顶部商品胶囊切换保持当前视口稳定，不跳动
        if (isSpotlightShowcaseSwitch) {
            return false
        }
        if (to.hash && !/^#t=\d+$/i.test(to.hash)) {
            return { el: to.hash, top: 80 }
        }
        // 移动端个人中心的双列菜单较高，切换栏目时直接定位到菜单下方的内容。
        if (String(from.name).startsWith('personal-center') && String(to.name).startsWith('personal-center')
            && window.matchMedia('(width < 64rem)').matches) {
            return { el: '#personal-content', top: 96 }
        }
        return { top: 0 }
    },
    routes: [
        {
            path: '/',
            name: 'home',
            component: templateView('Home', homeViewLoader),
        },
        {
            path: '/promotions/points',
            name: 'points-preview',
            component: () => import('../views/personal/PointsPanel.vue'),
            props: { preview: true },
        },
        {
            path: plazaPath,
            name: 'group-plaza',
            component: templateView('GroupBuy', () => import('../views/GroupBuy.vue')),
        },
        {
            path: '/promotions/team',
            name: 'group-buy',
            component: templateView('GroupBuy', () => import('../views/GroupBuy.vue')),
        },
        {
            path: '/promotions',
            name: 'promotions',
            component: templateView('Promotions', productsViewLoader),
        },
        {
            path: '/products',
            name: 'products',
            component: () => {
                const appStore = useAppStore()
                return appStore.config?.template_mode === 'list'
                    ? templateView('Home', homeViewLoader)()
                    : templateView('Products', productsViewLoader)()
            },
        },
        {
            path: '/categories/:slug',
            name: 'category-products',
            component: () => {
                const appStore = useAppStore()
                return appStore.config?.template_mode === 'list'
                    ? templateView('Home', homeViewLoader)()
                    : templateView('Products', productsViewLoader)()
            },
        },
        {
            path: '/product/:slug',
            redirect: (to) => ({
                name: 'product-detail',
                params: { slug: to.params.slug },
                query: to.query,
            }),
        },
        {
            path: '/products/:slug',
            name: 'product-detail',
            component: () =>
                getActiveTemplate() === 'spotlight'
                    ? templateView('Home', homeViewLoader)()
                    : templateView('ProductDetail', productDetailViewLoader)(),
        },
        {
            path: '/cart',
            name: 'cart',
            component: templateView('Cart', cartViewLoader),
        },
        {
            path: '/cart/invoice/:order_no',
            name: 'invoice-reissue-cart',
            component: () => import('../views/InvoiceCart.vue'),
        },
        {
            path: '/checkout',
            name: 'checkout',
            component: templateView('Checkout', checkoutViewLoader),
        },
        {
            path: '/pay',
            name: 'payment',
            component: templateView('Payment', paymentViewLoader),
        },
        {
            path: '/me/avanfinity-preview/:checkoutKey',
            name: 'avanfinity-preview',
            component: () => import('../views/AvanfinityPreview.vue'),
            props: true,
        },
        {
            // Authenticated with the admin session only. Never redirect to member login.
            path: '/me/assist/:userId(\\d+)',
            name: 'admin-user-view',
            component: () => import('../views/AdminUserView.vue'),
            props: true,
        },
        {
            path: '/me/member-view/:userId(\\d+)',
            name: 'member-view',
            redirect: () => ({ name: 'personal-center', query: {}, hash: '' }),
        },
        {
            path: '/me',
            name: 'personal-center',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'overview' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/vcards',
            name: 'virtual-cards',
            component: () => import('../views/VirtualCards.vue'),
            meta: { requiresUserAuth: true }
        },
        {
            path: '/lottery',
            name: 'lottery',
            component: templateView('Lottery', () => import('../views/Lottery.vue')),
        },
        {
            path: '/me/enterprise',
            name: 'personal-center-enterprise',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'enterprise' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/coupons',
            name: 'personal-center-coupons',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'coupons' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/profile',
            name: 'personal-center-profile',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'profile' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/security',
            name: 'personal-center-security',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'security' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/points',
            name: 'personal-center-points',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'points' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/group-buys',
            name: 'personal-center-group-buys',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'groupBuys' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/orders',
            name: 'personal-center-orders',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'orders' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/tickets',
            name: 'personal-center-tickets',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'tickets' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/wallet',
            name: 'personal-center-wallet',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'wallet' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/gift-cards',
            name: 'personal-center-gift-cards',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'giftCard' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/api',
            name: 'personal-center-api',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'api' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/affiliate',
            name: 'personal-center-affiliate',
            component: templateView('PersonalCenter', () => import('../views/PersonalCenter.vue')),
            props: { section: 'affiliate' },
            meta: { requiresUserAuth: true }
        },
        {
            path: '/me/reseller',
            name: 'personal-center-reseller',
            redirect: '/reseller',
            meta: { requiresUserAuth: true, resellerConsole: true }
        },
        {
            path: '/reseller',
            component: resellerLayoutLoader,
            meta: { requiresUserAuth: true, resellerConsole: true },
            children: [
                { path: '', name: 'reseller-dashboard', component: () => import('../views/reseller/ResellerDashboard.vue') },
                { path: 'apply', name: 'reseller-apply', component: () => import('../views/reseller/ResellerApply.vue') },
                { path: 'domains', name: 'reseller-domains', component: () => import('../views/reseller/ResellerDomains.vue') },
                { path: 'site', name: 'reseller-site', component: () => import('../views/reseller/ResellerSiteConfig.vue') },
                { path: 'products', name: 'reseller-products', component: () => import('../views/reseller/ResellerProducts.vue') },
                { path: 'orders', name: 'reseller-orders', component: () => import('../views/reseller/ResellerOrders.vue') },
                { path: 'orders/:order_no', name: 'reseller-order-detail', component: () => import('../views/reseller/ResellerOrderDetail.vue') },
                { path: 'finance', name: 'reseller-finance', component: () => import('../views/reseller/ResellerFinance.vue') },
                { path: 'ledger', name: 'reseller-ledger', component: () => import('../views/reseller/ResellerLedger.vue') },
                { path: 'withdraws', name: 'reseller-withdraws', component: () => import('../views/reseller/ResellerWithdraws.vue') },
            ],
        },
        {
            path: '/orders/:order_no',
            name: 'order-detail',
            component: templateView('OrderDetail', () => import('../views/OrderDetail.vue')),
            meta: { requiresUserAuth: true, allowAdminAssist: true }
        },
        {
            path: '/recharge-orders/:recharge_no',
            name: 'recharge-order-detail',
            component: templateView('RechargeOrderDetail', () => import('../views/RechargeOrderDetail.vue')),
            meta: { requiresUserAuth: true }
        },
        {
            path: '/guest/orders',
            name: 'guest-orders',
            component: templateView('GuestOrders', () => import('../views/GuestOrders.vue')),
        },
        {
            path: '/guest/orders/:order_no',
            name: 'guest-order-detail',
            component: templateView('GuestOrderDetail', () => import('../views/GuestOrderDetail.vue')),
        },
        {
            path: '/blog',
            name: 'blog',
            component: templateView('Blog', blogViewLoader),
        },
        {
            path: '/blog/:slug',
            name: 'blog-detail',
            component: templateView('BlogDetail', () => import('../views/BlogDetail.vue')),
        },
        {
            path: '/notice',
            name: 'notice',
            component: templateView('Notice', noticeViewLoader),
        },
        {
            path: '/tutorials/:slug',
            name: 'tutorial-detail',
            component: templateView('TutorialDetail', () => import('../views/TutorialDetail.vue')),
        },
        {
            path: '/invoice',
            name: 'invoice',
            component: templateView('Invoice', () => import('../views/Invoice.vue')),
        },
        {
            path: '/about',
            name: 'about',
            component: templateView('About', () => import('../views/About.vue')),
        },
        {
            path: '/terms',
            name: 'terms',
            component: templateView('Legal', () => import('../views/Legal.vue')),
            props: { type: 'terms' }
        },
        {
            path: '/privacy',
            name: 'privacy',
            component: templateView('Legal', () => import('../views/Legal.vue')),
            props: { type: 'privacy' }
        },
        {
            path: '/auth/login',
            name: 'user-login',
            component: templateView('auth/Login', loginViewLoader),
            meta: { userGuest: true }
        },
        {
            path: '/auth/register',
            name: 'user-register',
            component: templateView('auth/Register', () => import('../views/auth/Register.vue')),
            meta: { userGuest: true }
        },
        {
            path: '/auth/forgot',
            name: 'user-forgot',
            component: templateView('auth/Forgot', () => import('../views/auth/Forgot.vue')),
            meta: { userGuest: true }
        },
        {
            path: '/auth/telegram/callback',
            name: 'user-telegram-callback',
            component: templateView('auth/TelegramCallback', () => import('../views/auth/TelegramCallback.vue')),
        },
        {
            path: GOOGLE_REDIRECT_FRONTEND_CALLBACK_PATH,
            name: 'user-google-callback',
            component: templateView('auth/GoogleCallback', () => import('../views/auth/GoogleCallback.vue')),
        },
        {
            path: '/:pathMatch(.*)*',
            name: 'not-found',
            component: templateView('NotFound', () => import('../views/NotFound.vue')),
        },
    ],
})

const syncSmsRoute = registerSmsRoute(router, templateView('SmsVerify', () => import('../views/SmsVerify.vue')))
installBuyNowLinks(router)
installPageProgress(router)

// Navigation Guard
router.beforeEach(async (to, _from, next) => {
    if (isMemberView()) {
        // The root shell renders only the ended-session notice when no token remains.
        if (!currentUserToken()) return next()
        if (!memberViewRouteAllowed(to.name)) {
            toast.info(i18n.global.t('memberView.readOnlyAction'))
            return _from.name ? next(false) : next({ name: 'personal-center', replace: true })
        }
    }
    const userAuthStore = useUserAuthStore()
    const appStore = useAppStore()

    // Ensure config is loaded before checking template mode
    if (!appStore.config) {
        await appStore.loadConfig()
    } else if (!to.redirectedFrom && to.path !== _from.path && (to.name === 'sms-verify' || to.name === 'not-found')) {
        await appStore.refreshSmsEntry()
    }

    const smsRedirect = syncSmsRoute(to, appStore.smsVerifyPath)
    if (smsRedirect) return next(smsRedirect)
    if (appStore.isResellerTenant && (to.name === 'group-plaza' || to.name === 'group-buy' || to.name === 'personal-center-group-buys' || to.name === 'personal-center-coupons')) {
        return next('/products')
    }
    if (to.name === 'points-preview' || to.name === 'personal-center-points') {
        if (appStore.isResellerTenant) return next('/products')
        if (to.name === 'points-preview' && userAuthStore.isAuthenticated) return next('/me/points')
    }
    if (to.name === 'payment') {
        const reissue = invoiceReturnRoute(to.query)
        if (reissue) return next({ ...reissue, replace: true })
    }
    if (to.name === 'invoice-reissue-cart') {
        if (appStore.isResellerTenant || !validGuestOrderNo(String(to.params.order_no))) return next('/cart')
        if (to.query.guest !== '1' && !userAuthStore.isAuthenticated) {
            return next({ path: '/auth/login', query: { redirect: to.path } })
        }
    }
    if ((to.path !== _from.path || to.query.aff !== _from.query.aff)
        && !isMemberView() && isConsentGranted('marketing', resolveCookieConsentConfig(appStore.config?.cookie_consent_config))) {
        void captureAffiliateFromRoute(to)
    }

    if (to.meta.requiresUserAuth) {
        const canAdminAssist = Boolean(!isMemberView() && to.meta.allowAdminAssist && hasAdminAssistToken())
        if (!userAuthStore.isAuthenticated && !canAdminAssist) {
            const redirect = encodeURIComponent(to.fullPath)
            next(`/auth/login?redirect=${redirect}`)
        } else if (to.name === 'personal-center-tickets' && !ticketEnabled(appStore.config?.tickets?.mode, appStore.isResellerTenant)) {
            next('/me/orders')
        } else if (to.meta.resellerConsole && !appStore.canAccessResellerConsole) {
            next('/me/orders')
        } else {
            next()
        }
    }
    else if (to.meta.userGuest) {
        if (userAuthStore.isAuthenticated) {
            next(registrationRedirect(to.query.redirect).redirect || '/me/orders')
        } else {
            next()
        }
    }
    else {
        next()
    }
})

// Update SEO on route change
router.afterEach((to, from, failure) => {
    if (failure || (from.name && to.path === from.path)) return
    if (isMemberView()) {
        // Preserve the isolation boundary even if tab storage is cleared before a reload.
        window.history.replaceState({ ...window.history.state, memberView: true }, '')
        return
    }
    const appStore = useAppStore()
    const telegramMiniAppStore = useTelegramMiniAppStore()
    appStore.applySEO()
    telegramMiniAppStore.syncRouteBackButton(router.currentRoute.value.path, () => {
        if (window.history.length > 1) {
            router.back()
            return
        }
        void router.push('/')
    })
})

export default router
