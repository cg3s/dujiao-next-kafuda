export const teamPath = '/promotions/team'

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
