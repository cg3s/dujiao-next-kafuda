<template>
  <div id="app" class="min-h-screen bg-background text-foreground flex flex-col" :class="{ 'member-view': viewing }">
    <MemberViewBanner v-if="viewing" />
    <SiteLogoFilter />
    <!-- 首次访问还不知道站点用哪套模板时先不渲染外壳，等配置返回（见 shellReady） -->
    <template v-if="showStorefront && shellReady">
      <!-- Keep the current shopper's navbar, cart and account controls out of the support view. -->
      <ErrorBoundary v-if="isAdminPreview">
        <RouterView :key="route.path" />
      </ErrorBoundary>
      <!-- vault 模板：自带顶栏/页脚的外壳包裹页面（控制台仍走下方分支） -->
      <VaultLayout v-else-if="activeTemplate === 'vault' && !isResellerConsole">
        <ErrorBoundary>
          <StorefrontRouteView />
        </ErrorBoundary>
      </VaultLayout>

      <!-- atelier 模板：Prism 精密科技外壳（悬浮导航 + 点阵画布 + 靛蓝令牌） -->
      <AtelierLayout v-else-if="activeTemplate === 'atelier' && !isResellerConsole">
        <ErrorBoundary>
          <StorefrontRouteView />
        </ErrorBoundary>
      </AtelierLayout>

      <!-- aurora 模板：极光直充高转化外壳（吸顶磨砂顶栏 + 深海蓝页脚 + 悬浮客服与欢迎弹窗） -->
      <AuroraLayout v-else-if="activeTemplate === 'aurora' && !isResellerConsole">
        <ErrorBoundary>
          <StorefrontRouteView />
        </ErrorBoundary>
      </AuroraLayout>

      <!-- spotlight 模板：聚焦展台极简直购外壳（顶部胶囊切换 + 留白光晕展台 + 极简页脚） -->
      <SpotlightLayout v-else-if="activeTemplate === 'spotlight' && !isResellerConsole">
        <ErrorBoundary>
          <StorefrontRouteView />
        </ErrorBoundary>
      </SpotlightLayout>

      <!-- classic 模板 / 分销控制台（保持原有结构不变） -->
      <template v-else>
        <Navbar v-if="!isResellerConsole" />
        <main class="flex-1" :class="isResellerConsole ? '' : 'pb-14 lg:pb-0'">
          <ErrorBoundary>
            <StorefrontRouteView />
          </ErrorBoundary>
        </main>
        <Footer v-if="!isResellerConsole" />
        <BackToTop v-if="!isResellerConsole" />
        <MobileBottomNav v-if="!isResellerConsole" />
      </template>
    </template>

    <template v-if="showStorefront">
      <CookieConsentBanner v-if="shellReady && !isAdminPreview && !isResellerConsole" />
      <Loading :loading="appStore.loading" />
      <Toast />
      <ConfirmDialog />
    </template>
  </div>
</template>

<script setup lang="ts">
import SiteLogoFilter from '../../shared/SiteLogoFilter.vue'
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAppStore } from './stores/app'
import { getActiveTemplate, hasTemplateHint, rememberTemplate } from './templates/registry'
import Navbar from './components/Navbar.vue'
import Footer from './components/Footer.vue'
import Loading from './components/Loading.vue'
import Toast from './components/Toast.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import ErrorBoundary from './components/ErrorBoundary.vue'
import StorefrontRouteView from './components/StorefrontRouteView.vue'
import BackToTop from './components/BackToTop.vue'
import MobileBottomNav from './components/MobileBottomNav.vue'
import MemberViewBanner from './components/MemberViewBanner.vue'
import CookieConsentBanner from './components/CookieConsentBanner.vue'
import { isMemberView, memberViewState } from './utils/memberView'
import { useCartStore } from './stores/cart'
import { useStorefrontColor } from './utils/theme'
import { userApi } from './api/client'

// 独立模板外壳按需加载，classic 用户不会拉取其 chunk/样式
const VaultLayout = defineAsyncComponent(() => import('./templates/vault/layout/VaultLayout.vue'))
const AtelierLayout = defineAsyncComponent(() => import('./templates/atelier/layout/AtelierLayout.vue'))
const AuroraLayout = defineAsyncComponent(() => import('./templates/aurora/layout/AuroraLayout.vue'))
const SpotlightLayout = defineAsyncComponent(() => import('./templates/spotlight/layout/SpotlightLayout.vue'))

// config 由 router.beforeEach 统一加载，无需在此重复调用
const appStore = useAppStore()
const viewing = isMemberView()
const showStorefront = computed(() => !viewing || memberViewState.value === 'active')
if (viewing && memberViewState.value === 'active') {
  void useCartStore().loadSyncedCart(async () => (await userApi.get('/cart')).data.data.items)
}
const route = useRoute()
const router = useRouter()
// A cached template can mount before the initial route's async component loads.
const isAdminPreview = computed(() => {
  const page = route.matched.length ? route : router.resolve(router.options.history.location)
  return page.name === 'admin-user-view' || page.name === 'avanfinity-preview'
})
const isResellerConsole = computed(() => route.meta.resellerConsole === true)
useStorefrontColor(() => showStorefront.value && !isResellerConsole.value && appStore.config?.storefront_theme_color)
// getActiveTemplate 读取 appStore.config（响应式），config 加载后会重新计算
const activeTemplate = computed(() => getActiveTemplate())

// 模板来自异步的站点配置。已有线索（预览覆盖 / 上次访问记住的模板）时立即渲染外壳；
// 首次访问则等配置返回再渲染，避免先闪一下 classic 外壳。配置加载失败时由首个路由就绪兜底
// （守卫里的加载无论成败都会结束），不会一直停在空白。
const shellReady = ref(!viewing && hasTemplateHint())
if (!shellReady.value) {
  watch(() => appStore.config, (config) => { if (config) shellReady.value = true }, { immediate: true })
  void router.isReady().catch(() => {}).finally(() => { shellReady.value = true })
}
if (!viewing) watch(() => appStore.config?.storefront_template, (value) => rememberTemplate(value), { immediate: true })
</script>

<style>
.member-view {
  --member-view-height: 48px;
}
.member-view > nav.fixed,
.member-view > .atelier-scope > .fixed.top-0,
.member-view > :is(.vault-scope, .aurora-scope, .spotlight-scope) > header.sticky {
  top: var(--member-view-height);
}

.page-fade-enter-active,
.page-fade-leave-active {
  transition: opacity 200ms ease;
}

.page-fade-enter-from,
.page-fade-leave-to {
  opacity: 0;
}
</style>
