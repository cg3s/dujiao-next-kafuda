// 管理端会话恢复。
//
// token 失效时不再整页跳转登录页（那会销毁编辑器里的未提交内容），而是：
// 1) 先静默调用 /admin/auth/refresh 续期；
// 2) 续期失败（token 过期/被吊销/超过会话上限）再原地弹出重新登录；
// 3) 用户放弃登录时返回 null，页面状态原样保留。

import { adminUrl } from '@/utils/adminBase'

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || ''
const API_PREFIX = '/api/v1'
const TOKEN_KEY = 'admin_token'

export type ReloginHandler = (originalToken: string) => Promise<boolean>

let reloginHandler: ReloginHandler | null = null
let recoverPromise: Promise<string | null> | null = null

/** 由 ReloginDialogHost 注册，保证同一时刻只有一个重新登录弹窗。 */
export const registerReloginHandler = (handler: ReloginHandler | null) => {
  reloginHandler = handler
}

const readToken = () => localStorage.getItem(TOKEN_KEY) || ''

// 声明只用于安排续期和隔离管理员界面，鉴权仍由服务端执行。
const readClaims = (token: string) => {
  const payload = token.split('.')[1]
  if (!payload) return null
  try {
    const normalized = payload.replace(/-/g, '+').replace(/_/g, '/')
    const padded = normalized + '='.repeat((4 - (normalized.length % 4)) % 4)
    return JSON.parse(atob(padded)) as { exp?: number; admin_id?: number } | null
  } catch {
    return null
  }
}

const readExpiryMs = (token: string): number | null => {
  const exp = readClaims(token)?.exp
  return typeof exp === 'number' ? exp * 1000 : null
}

export const getAdminSessionId = (token = readToken()): number | null => {
  const id = readClaims(token)?.admin_id
  return typeof id === 'number' && Number.isSafeInteger(id) && id > 0 ? id : null
}

export const sameAdmin = (before: string, after: string): boolean => {
  const id = getAdminSessionId(before)
  return id !== null && id === getAdminSessionId(after)
}

let pageAuth: { token: string } | undefined

// 另一个标签页可能在 storage 事件送达前就已切换账号。旧页面不得用新身份发送请求。
export function pageSessionMatches(token: string) {
  return !pageAuth || pageAuth.token === token || sameAdmin(pageAuth.token, token)
}

export function bindAdminSession(store: { token: string }) {
  pageAuth = store
  window.addEventListener('storage', (event) => {
    if (event.key !== null && event.key !== TOKEN_KEY) return
    const token = readToken()
    if (token === store.token) return
    if (!pageSessionMatches(token)) {
      cancelSessionKeepAlive()
      window.location.replace(adminUrl(token ? '/' : '/login'))
      return
    }
    const before = readExpiryMs(store.token)
    const after = readExpiryMs(token)
    store.token = token
    // 另一个标签页已续到会话上限，避免两个页面互相触发立即续期。
    if (before != null && after != null && after <= before && after - Date.now() <= REFRESH_AHEAD_MS) {
      cancelSessionKeepAlive()
      return
    }
    scheduleSessionKeepAlive()
  })
}

const REFRESH_AHEAD_MS = 5 * 60 * 1000
const MAX_TIMER_MS = 24 * 60 * 60 * 1000

let keepAliveTimer: ReturnType<typeof setTimeout> | null = null
let silentRefreshPromise: Promise<string | null> | null = null

/** 取消待触发的保活定时器（登出时调用，避免登出后又被续期拉回登录态）。 */
export function cancelSessionKeepAlive() {
  if (keepAliveTimer) {
    clearTimeout(keepAliveTimer)
    keepAliveTimer = null
  }
}

/**
 * 静默续期：只刷新 token，失败返回 null，**不会**弹出重新登录框。
 * 自动保活只走这里；弹窗重登留给业务请求真正收到 401 时触发（recoverSession）。
 */
export function refreshSessionSilently(): Promise<string | null> {
  if (silentRefreshPromise) return silentRefreshPromise
  silentRefreshPromise = requestRefresh().finally(() => {
    silentRefreshPromise = null
  })
  return silentRefreshPromise
}

const keepAliveTick = async () => {
  cancelSessionKeepAlive()
  const before = readExpiryMs(readToken())
  const renewed = await refreshSessionSilently()
  // 续期失败说明 token 已过期或会话达到绝对上限，不再空转重试，
  // 等业务请求收到 401 后再原地弹窗，避免管理员点「稍后」后被反复打扰。
  if (!renewed) return
  const after = readExpiryMs(renewed)
  // 新 token 的 exp 没有再往后推，说明已经顶到 max_session_hours 上限。
  // 此时必须停止保活，否则「立即续期」会变成一轮接一轮的密集请求。
  if (before != null && after != null && after <= before) return
  scheduleSessionKeepAlive()
}

/**
 * 在 token 到期前提前续期，让会话在浏览器标签页开着时保持登录态。
 * 续期仍受服务端 max_session_hours 绝对上限约束，超过上限会静默失效，
 * 直到业务请求收到 401 才要求重新登录。
 */
export function scheduleSessionKeepAlive() {
  cancelSessionKeepAlive()
  const token = readToken()
  const expiresAt = token ? readExpiryMs(token) : null
  if (!expiresAt) return

  const remaining = expiresAt - Date.now()
  // 已过期：续期请求必然被拒，交给 401 流程处理。
  if (remaining <= 0) return
  // 剩余有效期已不足提前量（例如刚刷新页面、新开标签页）：立即补一次续期，
  // 否则会漏掉这一轮，只能等 token 过期后被动弹窗。
  const delay = remaining > REFRESH_AHEAD_MS ? remaining - REFRESH_AHEAD_MS : 0

  keepAliveTimer = setTimeout(() => {
    void keepAliveTick()
  }, Math.min(delay, MAX_TIMER_MS))
}

// 后台标签页的定时器会被浏览器节流，回到前台时补一次检查。
// 这里同样只做静默续期，不弹窗。
if (typeof document !== 'undefined') {
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState !== 'visible') return
    const token = readToken()
    const expiresAt = token ? readExpiryMs(token) : null
    if (!expiresAt) return
    const remaining = expiresAt - Date.now()
    if (remaining <= 0) return
    if (remaining < REFRESH_AHEAD_MS * 2) {
      void keepAliveTick()
    }
  })
}

async function requestRefresh(): Promise<string | null> {
  const token = readToken()
  if (!token || !pageSessionMatches(token)) return null

  try {
    const response = await fetch(`${API_BASE_URL}${API_PREFIX}/admin/auth/refresh`, {
      method: 'POST',
      headers: {
        Authorization: `Bearer ${token}`,
        'Content-Type': 'application/json',
      },
      body: '{}',
    })
    if (!response.ok) return null

    const payload = await response.json().catch(() => null)
    const next = payload?.data?.token
    if (payload?.status_code !== 0 || typeof next !== 'string' || !next) return null

    // 在请求途中可能已退出、切换账号，或由另一标签页完成了更新的续期。
    if (readToken() !== token || !sameAdmin(token, next)) return null
    localStorage.setItem(TOKEN_KEY, next)
    if (pageAuth) pageAuth.token = next
    return next
  } catch {
    return null
  }
}

async function doRecover(): Promise<string | null> {
  const original = readToken()
  if (!original || !pageSessionMatches(original)) return null
  // 与保活共用同一次续期请求，避免 401 恢复和定时续期同时打两次 refresh。
  const refreshed = await refreshSessionSilently()
  if (refreshed) {
    scheduleSessionKeepAlive()
    return refreshed
  }
  if (!reloginHandler || readToken() !== original) return null

  const ok = await reloginHandler(original)
  const token = ok ? readToken() || null : null
  if (!token || !sameAdmin(original, token)) return null
  scheduleSessionKeepAlive()
  return token
}

/**
 * 恢复登录态：静默续期优先，失败再原地重新登录。
 * 返回可用 token；用户放弃登录时返回 null。
 */
export function recoverSession(): Promise<string | null> {
  if (recoverPromise) return recoverPromise
  recoverPromise = doRecover().finally(() => {
    recoverPromise = null
  })
  return recoverPromise
}
