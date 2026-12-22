export const teamPath = '/promotions/team'
export const plazaPath = '/group-buy'

export function campaignRoute(campaign: number, sku?: number) {
  return { path: plazaPath, query: { campaign, sku } }
}

export function soloProductRoute(slug: string, sku?: number) {
  return { name: 'product-detail', params: { slug }, query: { sku } }
}

// Only a public campaign ID may leave this page. Never reuse the current query or invitation hash.
export function plazaLink(campaignId?: number) {
  if (typeof window === 'undefined' || !window.location?.origin) return ''
  const url = new URL(plazaPath, window.location.origin)
  if (campaignId !== undefined) {
    if (!Number.isInteger(campaignId) || campaignId <= 0 || campaignId > 0xffffffff) return ''
    url.searchParams.set('campaign', String(campaignId))
  }
  return url.href
}

// Import this module before the router is constructed. Neither analytics nor
// auth redirects should ever see an invitation fragment.
let invitation = ''
if (typeof window !== 'undefined' && window.location?.pathname) {
  const { pathname, search, hash } = window.location
  if (pathname.replace(/\/$/, '') === teamPath && hash) {
    window.history.replaceState(window.history.state, '', pathname + search)
    invitation = hash.slice(1)
  }
}

export function takeInvitation() {
  const token = invitation
  invitation = ''
  return token
}

export function teamRedirect(value: unknown) {
  return value === teamPath ? { redirect: teamPath } : {}
}

export function teamLink(token: string) {
  return window.location.origin + teamPath + '#' + token
}
