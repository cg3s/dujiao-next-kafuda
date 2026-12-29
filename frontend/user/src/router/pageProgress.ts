import type { RouteLocationNormalized, Router } from 'vue-router'
import { pageQueryWriter } from '../composables/usePageQuery.ts'

// Auth callbacks and payment returns own their URL until verification ends.
function canTrack(route: RouteLocationNormalized) {
  return route.name && !route.path.startsWith('/auth/')
    && !['payment', 'invoice-reissue-cart', 'not-found', 'admin-user-view', 'avanfinity-preview'].includes(String(route.name))
}

export function pageOffset(route: RouteLocationNormalized) {
  const raw = route.query.y
  if (canTrack(route) && typeof raw === 'string' && /^[1-9]\d{0,6}$/.test(raw)) return Number(raw)
}

let cancelRestore: (() => void) | undefined

// Wait for async content to provide enough height. Stop as soon as the
// visitor takes control, including when a slow request is still in flight.
export function restoreOffset(top: number, path: string, router: Router): Promise<false | { top: number }> {
  cancelRestore?.()
  return new Promise(resolve => {
    const finish = (cancel = false) => {
      observer.disconnect()
      window.clearTimeout(timer)
      cancelRestore = undefined
      resolve(cancel || router.currentRoute.value.path !== path ? false : { top })
    }
    const check = () => {
      if (document.documentElement.scrollHeight >= top + window.innerHeight) finish()
    }
    const observer = new ResizeObserver(check)
    const timer = window.setTimeout(() => finish(), 4000)
    cancelRestore = () => finish(true)
    observer.observe(document.body)
    check()
  })
}

export function installPageProgress(router: Router) {
  const write = pageQueryWriter(router)
  let timer: number | undefined
  let ready = false
  router.afterEach((to, from, failure) => {
    if (failure || (from.name && to.path === from.path && to.hash === from.hash)) return
    ready = false
    window.clearTimeout(timer)
    cancelRestore?.()
  })
  const interact = () => {
    cancelRestore?.()
    ready = true
  }
  for (const event of ['wheel', 'touchstart', 'pointerdown', 'keydown']) {
    window.addEventListener(event, interact, { passive: true })
  }
  window.addEventListener('scroll', () => {
    if (!ready || !canTrack(router.currentRoute.value)) return
    window.clearTimeout(timer)
    timer = window.setTimeout(() => {
      const y = Math.round(window.scrollY)
      write({ y: y > 0 ? String(y) : undefined })
    }, 300)
  }, { passive: true })
}
