import i18n from '../i18n'
import { resolveAuthFailureLoginPath, shouldClearExpiredUserAuth } from '../utils/authEndpoints'
import { currentUserToken, endMemberView, isMemberView } from '../utils/memberView'

export const t = (key: string, params?: Record<string, any>) =>
    (params ? i18n.global.t(key, params) : i18n.global.t(key)) as string

export interface ApiResponse<T = any> {
    status_code: number
    msg: string
    data: T
    pagination?: {
        page: number
        page_size: number
        total: number
        total_page: number
    }
}

type ApiRequestErrorKind = 'network' | 'timeout' | 'http' | 'business' | 'invalid-response'

export class ApiRequestError extends Error {
    declare silentBusinessError?: boolean
    readonly kind: ApiRequestErrorKind
    readonly status: number | undefined

    constructor(message: string, kind: ApiRequestErrorKind, status?: number) {
        super(message)
        this.kind = kind
        this.status = status
    }
}

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || ''
export const API_PREFIX = API_BASE_URL + '/api/v1'

interface RequestOptions {
    params?: Record<string, any>
    headers?: Record<string, string>
    authToken?: string
    blob?: boolean
    silentBusinessError?: boolean
    sensitiveBody?: boolean
    credentials?: RequestCredentials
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

function createClient(injectAuth: boolean) {
    const baseURL = API_PREFIX
    // 与后端 http.Server WriteTimeout（60s）对齐
    const timeout = 60000
    let loginRedirectPending = false

    async function request(method: string, path: string, bodyOrOptions?: any, options?: RequestOptions): Promise<{ data: any }> {
        let body: any = undefined
        let opts: RequestOptions = {}

        if (method === 'GET' || method === 'DELETE') {
            opts = bodyOrOptions || {}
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

        const viewing = isMemberView()
        let requestToken: string | null | undefined
        if (viewing) {
            if (method !== 'GET' || opts.blob || /^\/(admin|guest|auth)(?:\/|$)/.test(path)) {
                throw new ApiRequestError(t('memberView.readOnlyAction'), 'business', 403)
            }
            const token = currentUserToken()
            if (!token) throw new ApiRequestError(t('memberView.expired'), 'business', 401)
            // Some optional-auth calls (e.g. the lottery badge) pass a header directly.
            // Ignore caller-supplied credentials and pin all authenticated reads to this tab.
            const authHeaders = Object.keys(headers).filter(key => key.toLowerCase() === 'authorization')
            for (const key of authHeaders) delete headers[key]
            if (injectAuth || opts.authToken || authHeaders.length) requestToken = token
        } else if (injectAuth && !headers['Authorization']) {
            requestToken = opts.authToken ?? currentUserToken()
        }
        if (requestToken) {
            headers['Authorization'] = `Bearer ${requestToken}`
        }

        const expireUserAuth = (): boolean => {
            if (viewing) {
                if (requestToken) endMemberView('expired')
                return !!requestToken
            }
            if (requestToken === undefined || loginRedirectPending || !shouldClearExpiredUserAuth(path, requestToken, localStorage.getItem('user_token'))) return false
            localStorage.removeItem('user_token')
            localStorage.removeItem('user_profile')
            const loginPath = resolveAuthFailureLoginPath(window.location.pathname, window.location.search)
            if (loginPath) {
                loginRedirectPending = true
                window.location.replace(loginPath)
            }
            return true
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
                credentials: viewing ? 'omit' : opts.credentials,
                mode: viewing ? 'same-origin' : undefined,
                signal: controller.signal,
                cache: viewing || opts.sensitiveBody ? 'no-store' : undefined,
                redirect: viewing || opts.sensitiveBody ? 'error' : undefined,
            })
        } catch (err: any) {
            if (err.name === 'AbortError') {
                const message = t('common.api.timeout')
                console.error('Request Timeout:', message)
                return Promise.reject(new ApiRequestError(message, 'timeout'))
            }
            const message = t('common.api.networkError')
            console.error('Network Error:', message)
            return Promise.reject(new ApiRequestError(message, 'network'))
        } finally {
            clearTimeout(timer)
        }

        // Blob response
        if (opts.blob) {
            if (!response.ok) {
                const message = getHttpErrorMessage(response.status)
                console.error('HTTP Error:', message)
                return Promise.reject(new ApiRequestError(message, 'http', response.status))
            }
            const blob = await response.blob()
            return { data: blob }
        }

        // Parse JSON
        let data: ApiResponse
        try {
            data = await response.json()
        } catch {
            if (!response.ok) {
                const status = response.status
                const message = getHttpErrorMessage(status)
                if (status === 401) expireUserAuth()
                console.error('HTTP Error:', message)
                return Promise.reject(new ApiRequestError(message, 'http', status))
            }
            console.error('API Error: No response data')
            return Promise.reject(new ApiRequestError(t('common.api.responseMissing'), 'invalid-response'))
        }

        // HTTP error with JSON body
        if (viewing && !currentUserToken()) {
            throw new ApiRequestError(t('memberView.expired'), 'business', 401)
        }
        if (viewing && (response.status === 403 || data?.status_code === 403)) {
            throw new ApiRequestError(t('memberView.readOnlyAction'), 'business', 403)
        }
        if (!response.ok) {
            const status = response.status
            const message = (!opts.sensitiveBody && data?.msg) || getHttpErrorMessage(status)
            if (status === 401) expireUserAuth()
            console.error('HTTP Error:', message)
            return Promise.reject(new ApiRequestError(message, 'http', status))
        }

        // Business error check
        if (typeof data.status_code !== 'undefined' && data.status_code !== 0) {
            if (data.status_code === 401 && expireUserAuth()) {
                return Promise.reject(new ApiRequestError(t('common.api.unauthorized'), 'business', data.status_code))
            }
            const fallbackMessage = t('common.api.requestFailed')
            const errorMessage = data.msg || fallbackMessage
            const silentBusinessError = Boolean(opts.silentBusinessError)
            if (!silentBusinessError) {
                console.error('API Error:', errorMessage)
            }
            const status = typeof data.status_code === 'number' ? data.status_code : undefined
            const businessError = new ApiRequestError(errorMessage, 'business', status)
            businessError.silentBusinessError = silentBusinessError
            return Promise.reject(businessError)
        }

        return { data }
    }

    return {
        get: (path: string, options?: RequestOptions) => request('GET', path, options),
        post: (path: string, body?: any, options?: RequestOptions) => request('POST', path, body, options),
        put: (path: string, body?: any, options?: RequestOptions) => request('PUT', path, body, options),
        patch: (path: string, body?: any, options?: RequestOptions) => request('PATCH', path, body, options),
        delete: (path: string, options?: RequestOptions) => request('DELETE', path, options),
    }
}

const api = createClient(false)
const userApi = createClient(true)

export { api, userApi }
export default api
