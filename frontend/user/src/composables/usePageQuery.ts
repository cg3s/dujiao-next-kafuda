import { inject, onScopeDispose, watch, type Ref } from 'vue'
import { routerKey, type LocationQuery, type Router } from 'vue-router'

type Patch = Record<string, string | undefined>
type Writer = (patch: Patch, push?: boolean) => void
const inFlight = new WeakMap<Router, { target: string; patch: Patch }>()

// A page may have multiple independent controls. Serialize their updates so a
// delayed navigation cannot drop another control's params or cancel a page exit.
function pageWriter(router: Router): Writer {
  let queue: { path: string; patch: Patch; push: boolean } | undefined
  let scheduled = false
  let leaving = false
  router.beforeEach((to, from) => {
    leaving = to.path !== from.path
    if (leaving) queue = undefined
  })
  router.afterEach(() => { leaving = false })
  router.onError(() => { leaving = false })

  function schedule() {
    if (scheduled || inFlight.has(router) || !queue) return
    scheduled = true
    setTimeout(async () => {
      scheduled = false
      const request = queue
      queue = undefined
      const route = router.currentRoute.value
      if (!request || leaving || route.path !== request.path) return
      const query: LocationQuery = { ...route.query }
      let changed = false
      for (const [key, value] of Object.entries(request.patch)) {
        if (query[key] === value) continue
        changed = true
        if (value === undefined) delete query[key]
        else query[key] = value
      }
      if (!changed) return
      const target = { path: route.path, query, hash: route.hash }
      inFlight.set(router, { target: router.resolve(target).fullPath, patch: request.patch })
      try {
        await (request.push ? router.push(target) : router.replace(target))
      } finally {
        inFlight.delete(router)
        schedule()
      }
    }, 0)
  }

  return (patch, push = false) => {
    if (leaving) return
    const path = router.currentRoute.value.path
    if (!queue || queue.path !== path) queue = { path, patch: {}, push: false }
    Object.assign(queue.patch, patch)
    queue.push ||= push
    schedule()
  }
}

const writers = new WeakMap<Router, Writer>()
export function pageQueryWriter(router: Router): Writer {
  const write = writers.get(router) ?? pageWriter(router)
  writers.set(router, write)
  return write
}

export function usePageQuery(): Writer {
  const router = inject(routerKey, null)
  if (!router) return () => {}
  let active = true
  onScopeDispose(() => { active = false })
  const write = pageQueryWriter(router)
  const currentComponent = () => {
    const matched = router.currentRoute.value.matched
    return matched[matched.length - 1]?.components?.default
  }
  const component = currentComponent()
  return (patch, push) => {
    if (active && currentComponent() === component) write(patch, push)
  }
}

interface Field {
  read: () => string | undefined
  restore: (raw: unknown) => boolean
}

function field<T>(target: Ref<T>, parse: (value: string) => T | undefined, format = (v: T) => String(v)): Field {
  const initial = target.value
  return {
    read() {
      if (target.value === initial) return undefined
      const value = format(target.value)
      return parse(value) !== undefined ? value : undefined
    },
    restore(raw) {
      const value = (typeof raw === 'string' ? parse(raw) : undefined) ?? initial
      if (target.value === value) return false
      target.value = value
      return true
    },
  }
}

type Choice = string | number
export function queryChoice<T extends Choice | undefined>(target: Ref<T>, allowed: readonly Choice[] | (() => readonly Choice[])) {
  return field(target, raw => (typeof allowed === 'function' ? allowed() : allowed)
    .find(value => String(value) === raw) as T | undefined)
}

export const queryFlag = (target: Ref<boolean>) =>
  field(target, raw => raw === '1' ? true : raw === '0' ? false : undefined, value => value ? '1' : '0')
export const queryPage = (target: Ref<number>) =>
  field(target, raw => /^[1-9]\d{0,5}$/.test(raw) ? Number(raw) : undefined)
export const queryString = (target: Ref<string>, valid: (s: string) => boolean) =>
  field(target, raw => valid(raw) ? raw : undefined)
export const queryNumber = (target: Ref<number>, min: number, max: number, decimals = 0) =>
  field(target, raw => /^\d{1,10}(?:\.\d+)?$/.test(raw) && (raw.split('.')[1]?.length ?? 0) <= decimals
    && Number(raw) >= min && Number(raw) <= max ? Number(raw) : undefined)

// Only explicitly registered, validated view state belongs in a shareable URL.
// Restore before the first API request. History changes notify the caller only
// when values actually changed, so writing a filter never repeats its request.
export function usePageState(fields: Record<string, Field>, options: {
  enabled?: () => boolean
  onRestore?: () => void
  push?: boolean
} = {}) {
  const router = inject(routerKey, null)
  if (!router) return
  const patch = usePageQuery()
  const name = router.currentRoute.value.name
  const enabled = options.enabled ?? (() => router.currentRoute.value.name === name)
  const entries = Object.entries(fields)
  const routeValues = () => enabled() ? entries.map(([key]) => router.currentRoute.value.query[key]) : null
  const restore = (values: unknown[], previous?: unknown[] | null) => {
    let changed = false
    const own = inFlight.get(router)
    entries.forEach(([key, binding], i) => {
      // A slow guard can finish after the user has already picked the next
      // value. Echoing that intermediate URL would roll back the newer choice.
      if (previous && own?.target === router.currentRoute.value.fullPath
        && Object.prototype.hasOwnProperty.call(own.patch, key)) return
      if (!previous || values[i] !== previous[i]) changed = binding.restore(values[i]) || changed
    })
    return changed
  }
  const initial = routeValues()
  if (initial) restore(initial)
  watch(routeValues, (values, previous) => {
    if (values && restore(values, previous)) options.onRestore?.()
  })
  watch(entries.map(([, binding]) => binding.read), (values, previous) => {
    if (!enabled()) return
    const changes: Patch = {}
    entries.forEach(([key], i) => {
      if (values[i] !== previous[i]) changes[key] = values[i]
    })
    if (Object.keys(changes).length) patch(changes, options.push)
  }, { flush: 'post' })
}
