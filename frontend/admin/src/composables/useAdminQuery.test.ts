import { createApp, nextTick, onMounted, reactive, ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { expect, it, onTestFinished, vi } from 'vitest'
import { adminQueryRouter, queryFilters, queryValue, useAdminQuery, useListQuery } from './useAdminQuery'

const flush = async () => {
  await nextTick()
  await new Promise(resolve => setTimeout(resolve, 0))
}

async function mountList(url: string) {
  const router = createRouter({
    history: createMemoryHistory('/custom-admin'),
    routes: [{ path: '/list', component: {} }, { path: '/other', component: {} }],
  })
  await router.push(url)
  const pagination = ref({ page: 1, page_size: 20 })
  const filters = reactive({ status: '', createdFrom: '', email: '', orderNo: '' })
  const tab = ref('settings')
  const fetch = vi.fn((page: number) => [page, pagination.value.page_size, filters.status])
  const app = createApp({
    setup() {
      useListQuery(pagination, fetch, queryFilters(filters, {
        status: ['active', 'disabled'], createdFrom: 'date',
      }), [10, 20, 50])
      useAdminQuery({ tab: queryValue(tab, ['settings', 'records']) })
      onMounted(() => fetch(pagination.value.page))
      return () => null
    },
  }).use(router).provide(adminQueryRouter, router)
  app.mount(document.createElement('div'))
  onTestFinished(() => app.unmount())
  return { router, pagination, filters, tab, fetch }
}

it('restores before the first request, merges child changes, and keeps private inputs out of the URL', async () => {
  const { router, pagination, filters, tab, fetch } = await mountList('/list?status=active&page=3&page_size=50&source=nav#summary')
  expect(fetch.mock.results[0]?.value).toEqual([3, 50, 'active'])
  filters.email = 'test@example.com'
  filters.orderNo = 'private-order'
  filters.createdFrom = '2026-12-28T01:23'
  filters.status = 'disabled'
  tab.value = 'records'
  pagination.value = { page: 5, page_size: 20 }
  await flush()
  expect(router.currentRoute.value.query).toEqual({
    status: 'disabled', page: '5', source: 'nav', created_from: '2026-12-28T01:23', tab: 'records',
  })
  expect(router.currentRoute.value.hash).toBe('#summary')
  expect(fetch).toHaveBeenCalledTimes(1)
  pagination.value.page = 1
  filters.status = ''
  await flush()
  expect(router.currentRoute.value.query).toEqual({ source: 'nav', created_from: '2026-12-28T01:23', tab: 'records' })
  expect(fetch).toHaveBeenCalledTimes(1)
})

it('reloads once per navigation, including back and forward, without reacting to unrelated keys', async () => {
  const { router, pagination, filters, fetch } = await mountList('/list?status=active&page=4')
  await router.push('/list?status=disabled&page=2&page_size=10')
  expect(fetch.mock.results[1]?.value).toEqual([2, 10, 'disabled'])
  await router.replace('/list?status=disabled&page=2&page_size=10&source=nav')
  expect(fetch).toHaveBeenCalledTimes(2)
  router.back()
  await flush()
  expect(fetch.mock.results[2]?.value).toEqual([4, 20, 'active'])
  router.forward()
  await flush()
  expect(fetch).toHaveBeenCalledTimes(4)
  expect(pagination.value).toEqual({ page: 2, page_size: 10 })
  expect(filters.status).toBe('disabled')
  await router.push('/other')
  filters.status = 'active'
  await flush()
  expect(router.currentRoute.value.fullPath).toBe('/other')
})

it('rejects malformed and repeated values before loading', async () => {
  const { filters, tab, fetch } = await mountList('/list?page=-1&page_size=100000&status=active&status=disabled&created_from=bad&tab=unknown')
  expect(fetch.mock.results[0]?.value).toEqual([1, 20, ''])
  expect(filters.createdFrom).toBe('')
  expect(tab.value).toBe('settings')
})

it('merges consecutive changes while an earlier navigation guard is pending', async () => {
  const { router, tab, filters, fetch } = await mountList('/list')
  let release!: () => void
  router.beforeEach(to => {
    if (!to.query.tab) return new Promise<void>(resolve => { release = resolve })
  })
  filters.status = 'active'
  await flush()
  tab.value = 'records'
  await flush()
  release()
  await flush()
  expect(router.currentRoute.value.query).toEqual({ status: 'active', tab: 'records' })
  expect(fetch).toHaveBeenCalledTimes(1)
})
