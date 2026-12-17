import { DEFAULT_SMS_PATH } from '../../../shared/smsRoute.ts'
import type { Router, RouteLocationNormalized, RouteRecordSingleView } from 'vue-router'

export function isSmsRoutePath(rawPath: string, smsPath = DEFAULT_SMS_PATH): boolean {
  const path = rawPath.split(/[?#]/, 1)[0]!.replace(/\/$/, '').toLowerCase()
  return path === DEFAULT_SMS_PATH || path === smsPath.toLowerCase()
}

// Only rewrite the stable product/menu binding. Keep the original query and fragment.
export function resolveSmsLink(rawPath: string, smsPath: string): string {
  return rawPath.replace(/^\/sms\/?(?=[?#]|$)/i, smsPath)
}

// Vue Router matches the first URL before the async public config is available.
// Re-match that navigation once after registering the configured path.
export function registerSmsRoute(router: Router, component: RouteRecordSingleView['component']) {
  const name = 'sms-verify'
  let installed = DEFAULT_SMS_PATH
  router.addRoute({ name, path: installed, component })

  return (to: RouteLocationNormalized, path: string) => {
    if (path !== installed) {
      const existing = router.resolve(path)
      if (existing.name !== 'not-found' && existing.name !== name) path = DEFAULT_SMS_PATH
    }
    if (path !== installed) {
      // Replacing the named record also removes the previous alias.
      router.addRoute({ name, path, component, alias: path === DEFAULT_SMS_PATH ? [] : [DEFAULT_SMS_PATH] })
      installed = path
    }
    if ((to.name === name && to.path !== installed)
      || (to.name === 'not-found' && isSmsRoutePath(to.path, installed))) {
      return { path: installed, query: to.query, hash: to.hash }
    }
  }
}
