import { createApp } from 'vue'
import { createPinia } from 'pinia'
import './style.css'
import App from './App.vue'
import router from './router'
import { adminQueryRouter } from './composables/useAdminQuery'
import i18n from './i18n'
import { bindAdminSession, scheduleSessionKeepAlive } from './api/session'
import { useAdminAuthStore } from './stores/auth'

const app = createApp(App)
app.use(createPinia())
bindAdminSession(useAdminAuthStore())
app.use(router)
app.provide(adminQueryRouter, router)
app.use(i18n)
app.mount('#app')

// 已有登录态时提前续期，避免编辑中断。
scheduleSessionKeepAlive()
