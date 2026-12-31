import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { configAPI } from '../api'
import { applyCustomScripts, clearCustomScripts } from '../utils/customScripts'
import { isConsentGranted, resolveCookieConsentConfig } from '../utils/cookieConsent'
import { captureOrderSource } from '../utils/orderSource'
import { isMemberView, preferenceStorage } from '../utils/memberView'
import { getImageUrl } from '../utils/image'
import { getLocalizedText } from '../utils/resellerSiteConfig'
import { initTheme } from '../utils/theme'
import { detectLocale, setI18nLocale } from '../i18n'
import { useHead } from '@unhead/vue'
import { DEFAULT_SMS_PATH, normalizeSmsPath } from '../../../shared/smsRoute'

export const useAppStore = defineStore('app', () => {
    // 与 vue-i18n 复用同一套语言检测逻辑，避免首次访问时
    // UI 语言（vue-i18n）与商品多语言取值（appStore.locale）不一致
    const locale = ref(detectLocale())
    const config = ref<any>(null)
    const autoClaimGuestOrdersEnabled = computed(() => config.value?.auto_claim_guest_orders_enabled === true)
    const smsVerifyPath = computed(() => normalizeSmsPath(config.value?.sms_verify_path) ?? DEFAULT_SMS_PATH)
    const loading = ref(false)
    // 服务器与客户端的时间偏移量（毫秒），serverTime = clientTime + offset
    const serverTimeOffset = ref(0)
    const siteIconHref = computed(() => {
        const siteIcon = String(config.value?.brand?.site_icon || '').trim()
        return siteIcon ? getImageUrl(siteIcon) : '/dj.svg'
    })
    const isResellerTenant = computed(() => {
        return String(config.value?.tenant?.mode || '').trim().toLowerCase() === 'reseller'
    })
    const canAccessResellerConsole = computed(() => !!config.value && !isResellerTenant.value)

    // 设置语言：同时驱动 vue-i18n（内部按需加载语言包）
    const setLocale = (newLocale: string) => {
        locale.value = newLocale
        preferenceStorage().setItem('locale', newLocale)
        void setI18nLocale(newLocale)
    }

    // 全局 head 默认值（标题/描述/keywords/favicon/html lang）。
    // canonical / og / twitter 等页面级别字段交由各页面通过 usePageSeo 接管，
    // 避免与页面级 useHead 冲突或产生重复标签。
    useHead({
        htmlAttrs: { lang: computed(() => locale.value) },
        title: () => {
            const seo = config.value?.seo
            const lang = locale.value
            const localized = getLocalizedText(seo?.title, lang)
            if (localized) return String(localized).trim() || undefined
            const siteName = String(config.value?.brand?.site_name || '').trim()
            return siteName || undefined
        },
        link: () => [{ key: 'favicon', rel: 'icon', href: siteIconHref.value }],
        meta: () => {
            const seo = config.value?.seo
            if (!seo) return []
            const lang = locale.value
            const tags: Array<{ name?: string; property?: string; content: string }> = []
            const keywords = getLocalizedText(seo.keywords, lang)
            if (keywords) {
                tags.push({ name: 'keywords', content: keywords })
            }
            const description = getLocalizedText(seo.description, lang)
            if (description) {
                tags.push({ name: 'description', content: description })
            }
            return tags
        }
    })

    // 更新SEO信息 (向后兼容的方法)
    const applySEO = () => {
        // 由于 useHead 已经是响应式的，这里不再需要显式调用
        // 留空函数以防其他组件出错
    }

    const syncConsentGatedFeatures = () => {
        if (isMemberView()) return
        const consentCfg = resolveCookieConsentConfig(config.value?.cookie_consent_config)
        if (isConsentGranted('analytics', consentCfg)) {
            captureOrderSource()
        }
        if (isConsentGranted(consentCfg.default_scripts, consentCfg)) {
            applyCustomScripts(config.value?.scripts)
        } else {
            clearCustomScripts()
        }
    }

    // 加载全局配置
    const loadConfig = async (force = false) => {
        if (config.value && !force) {
            applySEO()
            syncConsentGatedFeatures()
            return
        }
        if (!force) loading.value = true
        try {
            const requestTime = Date.now()
            const response = await configAPI.get()
            config.value = response.data.data
            // 站点默认主题：用户没手动切换过时按站长配置生效，切换过则保留用户选择
            initTheme(config.value?.default_theme)
            // 计算服务器与客户端的时间偏移量
            if (config.value?.server_time) {
                const responseTime = Date.now()
                const roundTripTime = responseTime - requestTime
                const estimatedServerNow = config.value.server_time + roundTripTime / 2
                serverTimeOffset.value = estimatedServerNow - responseTime
            }
            applySEO()
            syncConsentGatedFeatures()
            // Print version to console
            if (config.value?.app_version) {
                console.log(
                    '%c Version %c ' + config.value.app_version + ' %c',
                    'background:#34c759;color:#fff;padding:2px 6px;border-radius:4px 0 0 4px;font-weight:bold;',
                    'background:#1d1d1f;color:#f5f5f7;padding:2px 6px;border-radius:0 4px 4px 0;',
                    'background:transparent;',
                )
            }
        } catch (error) {
            console.error('Failed to load config:', error)
        } finally {
            if (!force) loading.value = false
        }
    }

    // 已打开的店铺再次进入接码页时刷新地址，避免重新执行全站自定义脚本。
    const refreshSmsEntry = async () => {
        const current = config.value
        try {
            const { data } = await configAPI.get()
            if (current && current === config.value && data.data) {
                current.sms_verify_path = data.data.sms_verify_path
                current.sms_verify_enabled = data.data.sms_verify_enabled
            }
        } catch {
            // 保留上次有效的入口，接码接口仍会校验服务是否开启。
        }
    }

    // 获取校正后的服务器当前时间（毫秒时间戳）
    const getServerTime = () => Date.now() + serverTimeOffset.value

    // 获取校正后的服务器当前 Date 对象
    const getServerDate = () => new Date(getServerTime())

    return {
        locale,
        config,
        autoClaimGuestOrdersEnabled,
        smsVerifyPath,
        refreshSmsEntry,
        loading,
        serverTimeOffset,
        isResellerTenant,
        canAccessResellerConsole,
        setLocale,
        loadConfig,
        applySEO,
        getServerTime,
        getServerDate,
    }
})
