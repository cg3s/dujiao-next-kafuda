import i18n from '@/i18n'
import type { ApiResponse } from './types'
import { notifyError } from '@/utils/notify'
import { pageSessionMatches, recoverSession, sameAdmin } from './session'

export type { ApiResponse }

const t = (key: string, params?: Record<string, unknown>) =>
  (params ? i18n.global.t(key, params) : i18n.global.t(key)) as string

interface NotifiedError extends Error {
  __notified?: boolean
  statusCode?: number
}

const createNotifiedError = (message: string, statusCode?: number): NotifiedError => {
  const error = new Error(message) as NotifiedError
  error.__notified = true
  error.statusCode = statusCode
  return error
}

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || ''
const API_PREFIX = '/api/v1'

// 登录、续期与登录时读取权限自身不能递归恢复，否则会等待当前尚未关闭的重登框。
const isAuthEndpoint = (url: string) => /^\/admin\/(login\b|auth\/refresh\b|authz\/me\b)/.test(url)

interface RequestOptions {
  loginToken?: string
  params?: Record<string, any>
  headers?: Record<string, string>
  blob?: boolean
  data?: any
  [key: string]: any
}

function buildUrl(base: string, path: string, params?: Record<string, any>): string {
  const url = `${base}${path}`
  if (!params) return url
  const searchParams = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== null) {
      searchParams.append(key, String(value))
    }
  }
  const qs = searchParams.toString()
  return qs ? `${url}?${qs}` : url
}

function getLocale(): string {
  return (i18n.global.locale as any).value || i18n.global.locale || ''
}

function getHttpErrorMessage(status: number): string {
  switch (status) {
    case 401: return t('common.api.unauthorized')
    case 403: return t('common.api.forbidden')
    case 404: return t('common.api.notFound')
    case 500: return t('common.api.serverError')
    case 502: return t('common.api.badGateway')
    case 503: return t('common.api.serviceUnavailable')
    default: return t('common.api.requestFailedStatus', { status })
  }
}

const baseURL = `${API_BASE_URL}${API_PREFIX}`
// 与后端 http.Server WriteTimeout（60s）对齐，大表查询/导出/上传不应被前端提前中断
const timeout = 60000

function responseHeadersToObject(headers: Headers): Record<string, string> {
  const result: Record<string, string> = {}
  headers.forEach((value, key) => {
    result[key] = value
  })
  return result
}

async function readBlobErrorMessage(blob: Blob, fallbackMessage: string): Promise<string> {
  try {
    const text = await blob.text()
    const payload = JSON.parse(text)
    return payload?.msg || fallbackMessage
  } catch {
    return fallbackMessage
  }
}

// 同一管理员的读取只重试一次。修改、退款、打款等由原操作者核实后重新提交。
async function recoverAndRetry(
  originalToken: string,
  method: string,
  path: string,
  bodyOrOptions: any,
  options: RequestOptions | undefined,
  isRetry: boolean,
): Promise<{ data: any; headers?: Record<string, string> } | null> {
  if (!originalToken || isRetry || isAuthEndpoint(path) || !path.startsWith('/admin/')) return null
  const current = localStorage.getItem('admin_token')
  const token = current === originalToken ? await recoverSession() : current
  if (!token || !sameAdmin(originalToken, token) || localStorage.getItem('admin_token') !== token) return null
  if (method !== 'GET') {
    const message = t('relogin.retryWrite')
    notifyError(message)
    throw createNotifiedError(message)
  }
  return request(method, path, bodyOrOptions, options, true)
}

async function request(
  method: string,
  path: string,
  bodyOrOptions?: any,
  options?: RequestOptions,
  isRetry = false,
): Promise<{ data: any; headers?: Record<string, string> }> {
  let body: any = undefined
  let opts: RequestOptions = {}

  if (method === 'GET' || method === 'DELETE') {
    opts = bodyOrOptions || {}
    if (opts.data) {
      body = opts.data
    }
  } else {
    body = bodyOrOptions
    opts = options || {}
  }

  const url = buildUrl(baseURL, path, opts.params)
  const headers: Record<string, string> = { ...opts.headers }

  const locale = getLocale()
  if (locale) {
    headers['X-Lang'] = locale
  }

  const token = localStorage.getItem('admin_token') || ''
  if (!pageSessionMatches(token)) {
    const message = t('relogin.sameAccount')
    notifyError(message)
    throw createNotifiedError(message)
  }
  // 新登录的令牌仅用于核验本人权限，通过后才交给其余请求使用。
  const bearer = method === 'GET' && path === '/admin/authz/me' && opts.loginToken ? opts.loginToken : token
  if (bearer) {
    headers['Authorization'] = `Bearer ${bearer}`
  }

  if (body !== undefined && !(body instanceof FormData)) {
    headers['Content-Type'] = 'application/json'
  }

  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), timeout)

  let response: Response
  try {
    response = await fetch(url, {
      method,
      headers,
      body: body instanceof FormData ? body : body !== undefined ? JSON.stringify(body) : undefined,
      signal: controller.signal,
    })
  } catch (err: any) {
    const message = t(err?.name === 'AbortError' ? 'common.api.timeout' : 'common.api.networkError')
    notifyError(message)
    return Promise.reject(createNotifiedError(message))
  } finally {
    clearTimeout(timer)
  }

  // Blob response
  if (opts.blob) {
    const contentType = response.headers.get('content-type') || ''
    const blob = await response.blob()
    if (!response.ok) {
      const fallbackMessage = getHttpErrorMessage(response.status)
      const message = contentType.includes('application/json')
        ? await readBlobErrorMessage(blob, fallbackMessage)
        : fallbackMessage
      if (response.status === 401) {
        const recovered = await recoverAndRetry(token, method, path, bodyOrOptions, options, isRetry)
        if (recovered) return recovered
      }
      notifyError(message)
      return Promise.reject(createNotifiedError(message))
    }
    if (contentType.includes('application/json')) {
      const fallbackMessage = t('common.api.requestFailed')
      const message = await readBlobErrorMessage(blob, fallbackMessage)
      notifyError(message)
      return Promise.reject(createNotifiedError(message))
    }
    return { data: blob, headers: responseHeadersToObject(response.headers) }
  }

  // Parse JSON
  let data: ApiResponse
  try {
    data = await response.json()
  } catch {
    if (!response.ok) {
      const status = response.status
      const message = getHttpErrorMessage(status)
      if (status === 401) {
        const recovered = await recoverAndRetry(token, method, path, bodyOrOptions, options, isRetry)
        if (recovered) return recovered
      }
      notifyError(message)
      return Promise.reject(createNotifiedError(message, status))
    }
    const message = t('common.api.responseMissing')
    notifyError(message)
    return Promise.reject(createNotifiedError(message))
  }

  // HTTP error with JSON body
  if (!response.ok) {
    const status = response.status
    const message = data?.msg || getHttpErrorMessage(status)
    if (status === 401) {
      const recovered = await recoverAndRetry(token, method, path, bodyOrOptions, options, isRetry)
      if (recovered) return recovered
    }
    notifyError(message)
    return Promise.reject(createNotifiedError(message, status))
  }

  // Business error check
  if (typeof data.status_code !== 'undefined' && data.status_code !== 0) {
    const fallbackMessage = t('common.api.requestFailed')
    const message = data.msg || fallbackMessage
    if (data.status_code === 401) {
      const recovered = await recoverAndRetry(token, method, path, bodyOrOptions, options, isRetry)
      if (recovered) return recovered
      notifyError(message)
      return Promise.reject(createNotifiedError(message, data.status_code))
    }
    // 合规声明拦截：消息由路由守卫/页面 wrapper 处理，不展示通用 toast
    if (message === 'compliance_required' || message === 'compliance_required_by_super_admin') {
      return Promise.reject(createNotifiedError(message))
    }
    notifyError(message)
    return Promise.reject(createNotifiedError(message, data.status_code))
  }

  return { data }
}

export const api = {
  get: (path: string, options?: RequestOptions) => request('GET', path, options),
  post: (path: string, body?: any, options?: RequestOptions) => request('POST', path, body, options),
  put: (path: string, body?: any, options?: RequestOptions) => request('PUT', path, body, options),
  patch: (path: string, body?: any, options?: RequestOptions) => request('PATCH', path, body, options),
  delete: (path: string, options?: RequestOptions) => request('DELETE', path, options),
}
