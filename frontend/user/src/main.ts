import './utils/groupBuyLink'
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createHead } from '@unhead/vue/client'
import './style.css'
import App from './App.vue'
import router, { warmupCommonRoutes } from './router'
import i18n, { detectLocale, setI18nLocale, warmupLocaleMessages } from './i18n'
import { useTelegramMiniAppStore } from './stores/telegramMiniApp'
import { initTemplateOverride } from './templates/registry'
import { adaptiveIconDirective } from './utils/adaptiveIcon'
import { captureOrderSource } from './utils/orderSource'
import { isBootConsentGranted } from './utils/cookieConsent'
import { API_PREFIX } from './api/client'
import { initMemberView, isMemberView } from './utils/memberView'

const brandLog = (globalThis as any).console?.log?.bind(console)
brandLog?.(
  '%c Dujiao-Next %c Digital Commerce Platform ',
  'background:#0071e3;color:#fff;padding:4px 8px;border-radius:4px 0 0 4px;font-weight:bold;',
  'background:#1d1d1f;color:#f5f5f7;padding:4px 8px;border-radius:0 4px 4px 0;',
)
brandLog?.('%cGitHub → https://github.com/dujiao-next', 'color:#6e6e73;')

async function start() {
  // Embedded product-editor preview uses fixture data only. Skip router, auth and order startup.
  const params = new URLSearchParams(window.location.search)
  if (window.self !== window.top && params.has('delivery_ui_preview')) {
    const { default: Preview } = await import('./components/recharge/DeliveryPreview.vue')
    await setI18nLocale(params.get('locale') || 'zh-CN')
    createApp(Preview, { params }).use(i18n).mount('#app')
    return
  }
  await initMemberView(API_PREFIX)
  if (!isMemberView()) {
    if (isBootConsentGranted('analytics')) {
      captureOrderSource()
    }
    initTemplateOverride()
  }
  const app = createApp(App)
  const pinia = createPinia()
  app.use(pinia)
  app.use(createHead())
  app.use(router)
  app.use(i18n)
  app.directive('adaptive-icon', adaptiveIconDirective)

  // 非默认语言的语言包为懒加载 chunk，挂载前并行加载，避免首屏文案闪现兜底语言
  await Promise.all([
    !isMemberView() && useTelegramMiniAppStore(pinia).init(),
    setI18nLocale(detectLocale()),
  ])
  app.mount('#app')
  if (!isMemberView()) {
    await router.isReady()
    warmupCommonRoutes()
    warmupLocaleMessages()
  }
}

void start()
