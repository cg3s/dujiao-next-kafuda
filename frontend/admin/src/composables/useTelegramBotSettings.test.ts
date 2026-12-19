import { beforeEach, expect, it, vi } from 'vitest'
import { useTelegramBotSettings } from './useTelegramBotSettings'

const { get, update, error } = vi.hoisted(() => ({ get: vi.fn(), update: vi.fn(), error: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { getTelegramBotSettings: get, updateTelegramBotSettings: update } }))
vi.mock('@/stores/auth', () => ({ useAdminAuthStore: () => ({ hasPermission: () => true }) }))
vi.mock('@/utils/notify', () => ({ notifySuccess: vi.fn(), notifyError: error }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const saved = {
  basic: { display_name: 'Store' },
  help: { items: [] },
  menu: { items: ['my_orders', 'my_wallet'].map((key, i) => ({
    key, order: i + 1, label: { 'zh-CN': key }, action: { type: 'builtin', value: '' },
  })) },
}

beforeEach(() => {
  vi.resetAllMocks()
  get.mockResolvedValue({ data: { data: saved } })
})

it('persists button order and keeps changes made on other pages', async () => {
  const page = useTelegramBotSettings('menu')
  await page.fetchConfig()
  page.moveMenuItem(1, 'up')
  const latest = { ...saved, basic: { display_name: 'Renamed' }, welcome: { enabled: true } }
  get.mockResolvedValueOnce({ data: { data: latest } })
  await page.saveConfig()
  expect(update).toHaveBeenCalledWith({
    ...latest,
    menu: { items: [
      expect.objectContaining({ key: 'my_wallet', order: 1 }),
      expect.objectContaining({ key: 'my_orders', order: 2 }),
    ] },
  })
})

it('rejects duplicate keys and unsafe actions before replacing saved settings', async () => {
  const page = useTelegramBotSettings('menu')
  await page.fetchConfig()
  const first = page.form.value.menu.items[0]!
  first.key = 'my_wallet'
  await page.saveConfig()
  expect(error).toHaveBeenCalledWith('telegramBot.settings.invalidKeys')
  first.key = 'custom'
  first.action = { type: 'url', value: 'javascript:alert(1)' }
  await page.saveConfig()
  expect(error).toHaveBeenCalledWith('telegramBot.settings.invalidAction')
  expect(update).not.toHaveBeenCalled()
})

it('does not save a blank document after a load failure', async () => {
  const page = useTelegramBotSettings('help')
  get.mockRejectedValueOnce(new Error())
  await page.fetchConfig()
  await page.saveConfig()
  expect(page.canSave.value).toBe(false)
  expect(update).not.toHaveBeenCalled()
})
