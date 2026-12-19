import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { api } from './client'
import { bindAdminSession, registerReloginHandler } from './session'
import { useAdminAuthStore } from '@/stores/auth'

vi.mock('@/i18n', () => ({
  default: { global: { locale: { value: 'zh-CN' }, t: (key: string) => key } },
}))
vi.mock('@/utils/notify', () => ({ notifyError: vi.fn() }))

const tokenFor = (id: number, stamp: string) =>
  `header.${btoa(JSON.stringify({ admin_id: id }))}.${stamp}`
const original = tokenFor(7, 'old')
const renewed = tokenFor(7, 'renewed')
const different = tokenFor(9, 'other')
const loginData = { token: renewed, user: { id: 7, username: 'ops' }, requires_totp: false as const, expires_at: '' }
const permissions = { admin_id: 7, is_super: false, roles: ['support'], policies: [] }
const fetchMock = vi.fn()
const response = (status: number, statusCode: number, data?: object) => ({
  ok: status === 200,
  status,
  json: async () => ({ status_code: statusCode, data }),
})

beforeEach(() => {
  localStorage.clear()
  localStorage.setItem('admin_token', original)
  setActivePinia(createPinia())
  vi.stubGlobal('fetch', fetchMock.mockReset())
})

afterEach(() => {
  registerReloginHandler(null)
  vi.unstubAllGlobals()
  localStorage.clear()
})

describe('管理员会话恢复', () => {
  it('原管理员恢复会话后可重试一次读取', async () => {
    fetchMock.mockResolvedValueOnce(response(401, 401))
      .mockResolvedValueOnce(response(200, 0, { token: renewed }))
      .mockResolvedValueOnce(response(200, 0, { id: 5 }))
    await expect(api.get('/admin/orders/5')).resolves.toMatchObject({ data: { data: { id: 5 } } })
    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(fetchMock.mock.calls[2]?.[1].headers.Authorization).toBe('Bearer ' + renewed)
  })

  it.each(['post', 'put', 'patch', 'delete'] as const)('恢复登录后 %s 操作必须重新提交', async (method) => {
    fetchMock.mockResolvedValueOnce(response(200, 401))
      .mockResolvedValueOnce(response(200, 0, { token: renewed }))
    await expect(api[method]('/admin/orders/5/refund')).rejects.toThrow('relogin.retryWrite')
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(localStorage.getItem('admin_token')).toBe(renewed)
  })

  it('重登时切换到另一管理员也不重放旧请求', async () => {
    fetchMock.mockResolvedValue(response(401, 401))
    registerReloginHandler(async () => {
      localStorage.setItem('admin_token', different)
      return true
    })
    await expect(api.get('/admin/orders/5')).rejects.toThrow()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it.each(['password', 'totp'])('重登时 %s 返回另一身份，拒绝替换身份或权限', async (step) => {
    const store = useAdminAuthStore()
    fetchMock.mockResolvedValue(response(200, 0, { token: different, user: { id: 9 } }))
    store.challengeToken = 'challenge'
    const result = step === 'totp'
      ? store.verify2FA({ code: 'test' }, original)
      : store.login({ username: 'other', password: 'test' }, original)
    await expect(result).rejects.toThrow('relogin.sameAccount')
    expect(store.token).toBe(original)
    expect(localStorage.getItem('admin_token')).toBe(original)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('权限加载中断不发布新令牌、不沿用旧权限，原管理员可重新验证', async () => {
    const store = useAdminAuthStore()
    store.applyAuthz({ ...permissions, is_super: true })
    fetchMock.mockResolvedValueOnce(response(200, 0, loginData))
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce(response(200, 0, loginData))
      .mockResolvedValueOnce(response(200, 0, permissions))
    const payload = { username: 'ops', password: 'test' }
    await expect(store.login(payload, original)).rejects.toThrow('common.api.networkError')
    expect(fetchMock.mock.calls[1]?.[1].headers.Authorization).toBe('Bearer ' + renewed)
    expect(store.token).toBe(original)
    expect(localStorage.getItem('admin_token')).toBe(original)
    expect(store.permissionsLoaded).toBe(false)
    expect(store.isSuper).toBe(false)
    await store.login(payload, original)
    expect(localStorage.getItem('admin_token')).toBe(renewed)
    expect(store.roles).toEqual(['support'])
    expect(fetchMock).toHaveBeenCalledTimes(4)
  })

  it.each([[401, 401], [200, 403]])('权限请求被拒绝（HTTP %i，业务码 %i）即登出且不再续期', async (http, code) => {
    const store = useAdminAuthStore()
    store.applyAuthz({ ...permissions, is_super: true })
    fetchMock.mockResolvedValueOnce(response(http, code))
    await expect(store.acceptLogin(loginData, original)).rejects.toThrow()
    expect(store.token).toBe('')
    expect(localStorage.getItem('admin_token')).toBeNull()
    expect(store.permissionsLoaded).toBe(false)
    expect(store.isSuper).toBe(false)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it.each([0, 401])('权限响应 %i 不覆盖并发的新登录', async (code) => {
    const store = useAdminAuthStore()
    fetchMock.mockResolvedValueOnce(response(200, code, permissions))
    const pending = store.acceptLogin(loginData, original)
    localStorage.setItem('admin_token', different)
    localStorage.setItem('admin_roles', '["finance"]')
    await expect(pending).rejects.toThrow()
    expect(localStorage.getItem('admin_token')).toBe(different)
    expect(localStorage.getItem('admin_roles')).toBe('["finance"]')
  })

  it('权限响应到达前退出，不恢复原身份或令牌', async () => {
    const store = useAdminAuthStore()
    fetchMock.mockResolvedValueOnce(response(200, 0, permissions))
    const pending = store.acceptLogin(loginData, original)
    store.logout()
    await expect(pending).rejects.toThrow('relogin.sameAccount')
    expect(store.token).toBe('')
    expect(localStorage.getItem('admin_token')).toBeNull()
    expect(store.permissionsLoaded).toBe(false)
  })

  it('跨标签页切换账号的事件送达前也不能用新身份执行旧操作', async () => {
    bindAdminSession(useAdminAuthStore())
    localStorage.setItem('admin_token', different)
    await expect(api.post('/admin/orders/5/refund')).rejects.toThrow('relogin.sameAccount')
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
