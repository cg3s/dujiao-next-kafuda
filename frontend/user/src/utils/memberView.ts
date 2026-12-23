import { shallowRef } from 'vue'

type EndReason = 'expired' | 'closed' | 'failed' | 'forbidden'
type MemberViewState = EndReason | 'starting' | 'active' | 'off'
interface Session {
    token: string
    user_id: number
    deadline: number
    adminDigest: string
}

const storageKey = 'dj_storefront_session'
const entryPath = /^\/me\/member-view\/([1-9]\d*)\/?$/
export const memberViewState = shallowRef<MemberViewState>('off')
export const viewedMember = shallowRef<{ id: number; nickname?: string; email?: string; locale?: string } | null>(null)
let session: Session | null = null
let adminUnchanged: (() => boolean) | null = null
let apiPrefix = '/api/v1'

export const isMemberView = () => memberViewState.value !== 'off'
export const memberViewDeadline = () => session?.deadline ?? 0
export const currentAdminToken = () => isMemberView() || typeof localStorage === 'undefined' ? null : localStorage.getItem('admin_token')
export const preferenceStorage = () => isMemberView() ? sessionStorage : localStorage

// Never fall through to the browser's ordinary account, even after this view ends.
export function currentUserToken(): string | null {
    if (!isMemberView()) return localStorage.getItem('user_token')
    if (!session) return null
    try {
        if (Date.now() < session.deadline && adminUnchanged?.()
            && sessionStorage.getItem(storageKey) === JSON.stringify(session)) return session.token
    } catch { /* Storage access was revoked. */ }
    endMemberView('expired')
    return null
}

function sessionRequest(path: string, method: string, token: string) {
    return fetch(apiPrefix + path, {
        method, headers: { Authorization: 'Bearer ' + token },
        credentials: 'omit', mode: 'same-origin', cache: 'no-store', redirect: 'error',
        keepalive: method === 'DELETE', signal: AbortSignal.timeout(15000),
    })
}

export function endMemberView(reason: EndReason = 'closed') {
    if (!isMemberView() || (!session && memberViewState.value !== 'starting')) return
    const token = session?.token
    session = null
    adminUnchanged = null
    viewedMember.value = null
    memberViewState.value = reason
    // A non-secret marker keeps reload/back from switching this tab to user_token.
    try { sessionStorage.setItem(storageKey, 'ended') } catch { /* Storage unavailable. */ }
    if (token) void sessionRequest('/storefront-session', 'DELETE', token).catch(() => {})
}

async function adminDigest(token: string) {
    const hash = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(token))
    return Array.from(new Uint8Array(hash), byte => byte.toString(16).padStart(2, '0')).join('')
}

// Run before Pinia or the router can instantiate an ordinary shopper's stores.
export async function initMemberView(base: string) {
    const path = window.location.pathname
    const entry = entryPath.exec(path)
    let stored: string | null = null
    try { stored = sessionStorage.getItem(storageKey) } catch { /* Fail closed on the entry route. */ }
    if (!path.startsWith('/me/member-view/') && stored === null && !window.history.state?.memberView) return
    memberViewState.value = 'starting'
    try {
        const admin = localStorage.getItem('admin_token')
        if (!admin || (!entry && (!stored || stored === 'ended'))) return endMemberView('expired')
        if (new URL(base, window.location.origin).origin !== window.location.origin) return endMemberView('failed')
        apiPrefix = base
        adminUnchanged = () => localStorage.getItem('admin_token') === admin
        const digest = await adminDigest(admin)
        if (entry) {
            const id = Number(entry[1])
            if (!Number.isSafeInteger(id) || !adminUnchanged()) return endMemberView('expired')
            const started = Date.now()
            const response = await sessionRequest('/admin/users/' + id + '/storefront-session', 'POST', admin)
            if (response.status === 403) return endMemberView('forbidden')
            if (response.status === 401) return endMemberView('expired')
            if (!response.ok) return endMemberView('failed')
            const { data, status_code } = await response.json()
            if (status_code !== 0 || data?.user_id !== id || !data.token?.startsWith('mv1_')
                || !Number.isSafeInteger(data.expires_in) || data.expires_in <= 0) return endMemberView('failed')
            // The relative TTL also works when the workstation clock is skewed.
            session = { token: data.token, user_id: id, deadline: started + data.expires_in * 1000, adminDigest: digest }
            sessionStorage.setItem(storageKey, JSON.stringify(session))
        } else {
            const saved: Session = JSON.parse(stored!)
            if (saved?.adminDigest !== digest || !saved.token?.startsWith('mv1_') || !Number.isSafeInteger(saved.user_id)
                || saved.user_id <= 0 || !Number.isSafeInteger(saved.deadline)) return endMemberView('expired')
            session = saved
        }
        const token = currentUserToken()
        if (!token) return
        const profile = await sessionRequest('/me', 'GET', token)
        if (!currentUserToken()) return
        if (profile.status === 401) return endMemberView('expired')
        if (profile.status === 403) return endMemberView('forbidden')
        if (!profile.ok) return endMemberView('failed')
        const { data, status_code } = await profile.json()
        if (!currentUserToken() || status_code !== 0 || data?.id !== session.user_id) return endMemberView('failed')
        viewedMember.value = data
        memberViewState.value = 'active'
    } catch {
        endMemberView('failed')
    }
}

// The server separately enforces its own method and endpoint allowlist.
const memberRoutes = new Set([
    'home', 'products', 'category-products', 'product-detail', 'promotions', 'group-buy', 'group-plaza', 'lottery', 'cart',
    'personal-center', 'personal-center-enterprise', 'personal-center-coupons', 'personal-center-profile', 'personal-center-security',
    'personal-center-group-buys', 'personal-center-orders', 'personal-center-wallet', 'personal-center-affiliate',
    'personal-center-tickets', 'personal-center-points', 'personal-center-gift-cards', 'personal-center-api',
    'personal-center-reseller', 'virtual-cards', 'points-preview',
    'order-detail', 'blog', 'blog-detail', 'notice', 'tutorial-detail', 'invoice', 'about', 'terms', 'privacy',
])
export const memberViewRouteAllowed = (name: unknown) => typeof name === 'string' && memberRoutes.has(name)
