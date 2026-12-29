import { computed, inject, toRef, unref, watch, type InjectionKey, type Ref } from 'vue'
import type { LocationQuery, LocationQueryRaw, Router } from 'vue-router'

// Also used in standalone editors that have no enclosing router.
export const adminQueryRouter: InjectionKey<Router> = Symbol('adminQueryRouter')

type Rule = 'token' | 'date' | 'id' | 'page' | readonly (string | number)[]
type Value = string | number | boolean | undefined
type Field = {
  read: () => string | undefined
  restore: (raw: unknown) => void
}
type Fields = Record<string, Field>

function valid(raw: string, rule: Rule): boolean {
  if (rule === 'id' || rule === 'page') {
    return /^[1-9]\d{0,14}$/.test(raw) && (rule !== 'page' || Number(raw) <= 100000)
  }
  if (rule === 'date') {
    return /^\d{4}-\d{2}-\d{2}(T\d{2}:\d{2}(:\d{2})?)?$/.test(raw) && Number.isFinite(Date.parse(raw))
  }
  if (rule === 'token') return /^[a-zA-Z0-9_.:-]{1,64}$/.test(raw)
  return rule.some(value => String(value) === raw)
}

// Only explicitly registered controls can appear in the URL. Never serialize
// whole filter objects: they may contain emails, order numbers or credentials.
export function queryValue(source: Ref<Value>, rule: Rule): Field {
  const initial = source.value
  return {
    read: () => {
      const value = source.value
      if (value === initial || value === undefined) return undefined
      const raw = typeof value === 'boolean' ? (value ? '1' : '0') : String(value)
      return valid(raw, rule) ? raw : undefined
    },
    restore: raw => {
      if (typeof raw !== 'string' || !valid(raw, rule)) source.value = initial
      else if (typeof initial === 'boolean') source.value = raw === '1'
      else if (typeof initial === 'number') source.value = Number(raw)
      else source.value = raw
    },
  }
}

export function queryFilters<T extends Record<string, Value>>(filters: T, allowed: Partial<Record<keyof T, Rule>>, prefix = '') {
  const fields: Fields = {}
  for (const key of Object.keys(allowed)) {
    const name = key.replace(/[A-Z]/g, letter => '_' + letter.toLowerCase())
    fields[prefix + name] = queryValue(toRef(filters, key) as Ref<Value>, allowed[key]!)
  }
  return fields
}

type Pagination = { page: number; page_size: number }
export function queryPagination(source: Pagination | Ref<Pagination>, sizes?: readonly number[], prefix = '') {
  const fields: Fields = {
    [prefix + 'page']: queryValue(toRefPage('page'), 'page'),
  }
  if (sizes) fields[prefix + 'page_size'] = queryValue(toRefPage('page_size'), sizes)
  return fields

  // Many API clients replace the pagination object on every successful load.
  function toRefPage(key: keyof Pagination): Ref<number> {
    return computed({ get: () => unref(source)[key], set: value => { unref(source)[key] = value } })
  }
}

type Pending = { path: string; query: LocationQueryRaw; target?: string }
const pending = new WeakMap<Router, Pending>()

function write(router: Router, patch: LocationQueryRaw) {
  const { path } = router.currentRoute.value
  const previous = pending.get(router)
  if (previous?.path === path && !previous.target) {
    Object.assign(previous.query, patch)
    return
  }
  // A router guard may still be resolving the last change. Carry its keys
  // forward so a quick second selection does not cancel the first one.
  const change: Pending = { path, query: { ...(previous?.path === path ? previous.query : {}), ...patch } }
  pending.set(router, change)
  queueMicrotask(() => {
    if (pending.get(router) !== change) return
    const route = router.currentRoute.value
    if (route.path !== path) {
      pending.delete(router)
      return
    }
    const query = { ...route.query, ...change.query }
    const location = { path, query, hash: route.hash }
    change.target = router.resolve(location).fullPath
    void router.replace(location).finally(() => {
      if (pending.get(router) === change) pending.delete(router)
    })
  })
}

// Restore before onMounted's first fetch. Subsequent history navigation only
// reloads when a registered value changes, never on the view's own URL update.
export function useAdminQuery(fields: Fields, reload?: () => void, readOnly: string[] = []) {
  const router = inject(adminQueryRouter, null)
  if (!router) return
  let { path } = router.currentRoute.value
  const entries = Object.entries(fields)
  const snapshot = () => entries.map(([, field]) => field.read())
  const restore = (params: LocationQuery) => entries.forEach(([key, field]) => field.restore(params[key]))
  restore(router.currentRoute.value.query)
  let previous = snapshot()
  watch(router.currentRoute, (to, from) => {
    if (from.path !== path || pending.get(router)?.target === to.fullPath) return
    if (to.path !== path) {
      // The same view may remain mounted for a different resource ID.
      const nextView = to.matched[to.matched.length - 1]?.components?.default
      const currentView = from.matched[from.matched.length - 1]?.components?.default
      if (nextView !== currentView) return
      path = to.path
      restore(to.query)
      previous = snapshot()
      return
    }
    const changed = (key: string) => to.query[key] !== from.query[key]
    const contextChanged = readOnly.some(changed)
    if (!contextChanged && !entries.some(([key]) => changed(key))) return
    const current = snapshot()
    restore(to.query)
    previous = snapshot()
    if (contextChanged || previous.some((value, index) => value !== current[index])) reload?.()
  }, { flush: 'sync' })
  watch(snapshot, values => {
    if (router.currentRoute.value.path !== path) return
    const patch: LocationQueryRaw = {}
    entries.forEach(([key], index) => {
      if (values[index] !== previous[index]) patch[key] = values[index]
    })
    previous = values
    if (Object.keys(patch).length) write(router, patch)
  })
}

export function useListQuery(source: Pagination | Ref<Pagination>, fetch: (page: number) => unknown, fields: Fields = {}, sizes?: readonly number[]) {
  useAdminQuery({ ...queryPagination(source, sizes), ...fields }, () => { void fetch(unref(source).page) })
}
