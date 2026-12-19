import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAdminAuthStore } from '@/stores/auth'
import { adminAPI } from '@/api/admin'
import { notifyError, notifySuccess } from '@/utils/notify'

const supportedLanguages = ['zh-CN', 'zh-TW', 'en-US'] as const
type SupportedLanguage = (typeof supportedLanguages)[number]
type LocalizedText = Record<SupportedLanguage, string>
type MenuActionType = 'builtin' | 'url' | 'web_app' | 'command'

interface MenuItem {
  key: string
  enabled: boolean
  order: number
  label: LocalizedText
  action: {
    type: MenuActionType
    value: string
  }
}

interface HelpItem {
  key: string
  enabled: boolean
  order: number
  summary: LocalizedText
  title: LocalizedText
  content: LocalizedText
  show_support_link: boolean
}

interface TelegramBotSettingsForm {
  default_locale: SupportedLanguage
  basic: {
    display_name: string
    description: LocalizedText
    support_url: string
    cover_url: string
  }
  help: {
    enabled: boolean
    title: LocalizedText
    intro: LocalizedText
    center_hint: LocalizedText
    support_hint: LocalizedText
    items: HelpItem[]
  }
  menu: {
    items: MenuItem[]
  }
}

const menuActionTypes: MenuActionType[] = ['builtin', 'url', 'web_app', 'command']
const menuItemsMaxCount = 20
const helpItemsMaxCount = 12

const emptyLocalized = (): LocalizedText => ({
  'zh-CN': '',
  'zh-TW': '',
  'en-US': '',
})

const createMenuItem = (): MenuItem => ({
  key: '',
  enabled: true,
  order: 0,
  label: emptyLocalized(),
  action: { type: 'builtin', value: '' },
})

const createHelpItem = (): HelpItem => ({
  key: '',
  enabled: true,
  order: 0,
  summary: emptyLocalized(),
  title: emptyLocalized(),
  content: emptyLocalized(),
  show_support_link: false,
})

const createTelegramBotSettingsForm = (): TelegramBotSettingsForm => ({
  default_locale: 'zh-CN',
  basic: {
    display_name: '',
    description: emptyLocalized(),
    support_url: '',
    cover_url: '',
  },
  help: {
    enabled: true,
    title: emptyLocalized(),
    intro: emptyLocalized(),
    center_hint: emptyLocalized(),
    support_hint: emptyLocalized(),
    items: [],
  },
  menu: {
    items: [],
  },
})

const parseLocalized = (raw: unknown): LocalizedText => {
  const result = emptyLocalized()
  if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
    const obj = raw as Record<string, unknown>
    for (const lang of supportedLanguages) {
      if (typeof obj[lang] === 'string') {
        result[lang] = obj[lang]
      }
    }
  }
  return result
}

const parseMenuItem = (raw: unknown): MenuItem => {
  const item = createMenuItem()
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return item

  const obj = raw as Record<string, unknown>
  if (typeof obj.key === 'string') item.key = obj.key
  if (typeof obj.enabled === 'boolean') item.enabled = obj.enabled
  if (typeof obj.order === 'number') item.order = obj.order
  item.label = parseLocalized(obj.label)

  if (obj.action && typeof obj.action === 'object' && !Array.isArray(obj.action)) {
    const action = obj.action as Record<string, unknown>
    if (action.type === 'builtin' || action.type === 'url' || action.type === 'web_app' || action.type === 'command') {
      item.action.type = action.type
    }
    if (typeof action.value === 'string') {
      item.action.value = action.value
    }
  }

  return item
}

const parseHelpItem = (raw: unknown): HelpItem => {
  const item = createHelpItem()
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return item

  const obj = raw as Record<string, unknown>
  if (typeof obj.key === 'string') item.key = obj.key
  if (typeof obj.enabled === 'boolean') item.enabled = obj.enabled
  if (typeof obj.order === 'number') item.order = obj.order
  if (typeof obj.show_support_link === 'boolean') item.show_support_link = obj.show_support_link
  item.summary = parseLocalized(obj.summary)
  item.title = parseLocalized(obj.title)
  item.content = parseLocalized(obj.content)

  return item
}

export const builtInKeys = ['shop_home', 'my_orders', 'my_wallet', 'affiliate', 'gift_card', 'switch_language', 'contact_support']
const readCommands = ['start', 'products', 'balance', 'orders', 'tickets', 'affiliate', 'language', 'help']
export const menuCommands = [...readCommands, 'notify', 'stop', 'support', 'reply']

const validLink = (value: string) => {
  if (!value || /[\\\s]/.test(value)) return false
  if (value.startsWith('/')) return !value.startsWith('//')
  try {
    const url = new URL(value)
    return url.protocol === 'https:' && !!url.hostname && !url.username && !url.password
  } catch {
    return false
  }
}

function validItem(item: MenuItem) {
  if (!item.enabled) return true
  if (!Object.values(item.label).some(label => label.trim())) return false
  const value = item.action.value.trim()
  if (item.action.type === 'builtin') return [...builtInKeys, ...menuCommands].includes(value || item.key.trim())
  if (item.action.type === 'command') return menuCommands.includes(value.replace(/^\//, ''))
  return validLink(value)
}

export function useTelegramBotSettings(section: 'basic' | 'help' | 'menu') {
  const auth = useAdminAuthStore()
  const ready = ref(false)
  const canSave = computed(() => ready.value && auth.hasPermission('PUT:/admin/settings/telegram-bot'))
  const { t } = useI18n()

  const currentLang = ref<SupportedLanguage>('zh-CN')
  const loading = ref(false)
  const saving = ref(false)
  const form = ref<TelegramBotSettingsForm>(createTelegramBotSettingsForm())

  const languages = computed(() => [
    { code: 'zh-CN' as SupportedLanguage, name: t('admin.common.lang.zhCN') },
    { code: 'zh-TW' as SupportedLanguage, name: t('admin.common.lang.zhTW') },
    { code: 'en-US' as SupportedLanguage, name: t('admin.common.lang.enUS') },
  ])

  const fetchConfig = async () => {
    ready.value = false
    loading.value = true
    try {
      form.value = createTelegramBotSettingsForm()

      const res = await adminAPI.getTelegramBotSettings()
      const data = res.data?.data as Record<string, unknown> | undefined
      if (!data) {
        return
      }

      form.value.default_locale = (data.default_locale as SupportedLanguage) ?? 'zh-CN'

      const basic = data.basic as Record<string, unknown> | undefined
      if (basic) {
        form.value.basic.display_name = (basic.display_name as string) ?? ''
        form.value.basic.description = parseLocalized(basic.description)
        form.value.basic.support_url = (basic.support_url as string) ?? ''
        form.value.basic.cover_url = (basic.cover_url as string) ?? ''
      }

      const help = data.help as Record<string, unknown> | undefined
      if (help) {
        form.value.help.enabled = (help.enabled as boolean) ?? true
        form.value.help.title = parseLocalized(help.title)
        form.value.help.intro = parseLocalized(help.intro)
        form.value.help.center_hint = parseLocalized(help.center_hint)
        form.value.help.support_hint = parseLocalized(help.support_hint)
        if (Array.isArray(help.items)) {
          form.value.help.items = help.items.map(parseHelpItem).sort((a, b) => a.order - b.order)
        }
      }

      const menu = data.menu as Record<string, unknown> | undefined
      if (menu && Array.isArray(menu.items)) {
        form.value.menu.items = menu.items.map(parseMenuItem).sort((a, b) => a.order - b.order)
      }
      ready.value = true
    } catch {
      notifyError(t('telegramBot.settings.loadFailed'))
    } finally {
      loading.value = false
    }
  }

  const saveConfig = async () => {
    if (saving.value || !canSave.value) return
    const draft = form.value
    if (section === 'basic' && draft.basic.support_url && !validLink(draft.basic.support_url.trim())) {
      return notifyError(t('telegramBot.settings.invalidLink'))
    }
    if (section !== 'basic') {
      const items = draft[section].items
      const keys = items.map(item => item.key.trim())
      if (keys.includes('') || new Set(keys).size !== keys.length) return notifyError(t('telegramBot.settings.invalidKeys'))
      if (section === 'menu' && !draft.menu.items.every(validItem)) return notifyError(t('telegramBot.settings.invalidAction'))
    }
    saving.value = true
    try {
      // The existing API replaces the whole document. Keep other editors' sections intact.
      const latest = (await adminAPI.getTelegramBotSettings()).data?.data
      if (!latest?.basic || !latest?.menu || !latest?.help) throw new Error()
      const changes = section === 'basic'
        ? { basic: draft.basic, default_locale: draft.default_locale }
        : { [section]: draft[section] }
      await adminAPI.updateTelegramBotSettings({ ...latest, ...changes })
      notifySuccess(t('telegramBot.settings.saveSuccess'))
    } catch {
      notifyError(t('telegramBot.settings.saveFailed'))
    } finally {
      saving.value = false
    }
  }

  const addMenuItem = () => {
    if (form.value.menu.items.length >= menuItemsMaxCount) {
      notifyError(t('telegramBot.settings.menuMaxHint', { max: menuItemsMaxCount }))
      return
    }
    const items = form.value.menu.items
    items.push({ ...createMenuItem(), order: Math.max(0, ...items.map(item => item.order)) + 1 })
  }

  const removeMenuItem = (index: number) => {
    form.value.menu.items.splice(index, 1)
  }

  const moveMenuItem = (index: number, direction: 'up' | 'down') => {
    const items = form.value.menu.items
    const targetIndex = direction === 'up' ? index - 1 : index + 1
    if (targetIndex < 0 || targetIndex >= items.length) return
    ;[items[index], items[targetIndex]] = [items[targetIndex]!, items[index]!]
    items.forEach((item, i) => { item.order = i + 1 })
  }

  const addHelpItem = () => {
    if (form.value.help.items.length >= helpItemsMaxCount) {
      notifyError(t('telegramBot.settings.helpMaxHint', { max: helpItemsMaxCount }))
      return
    }
    const items = form.value.help.items
    items.push({ ...createHelpItem(), order: Math.max(0, ...items.map(item => item.order)) + 1 })
  }

  const removeHelpItem = (index: number) => {
    form.value.help.items.splice(index, 1)
  }

  const moveHelpItem = (index: number, direction: 'up' | 'down') => {
    const items = form.value.help.items
    const targetIndex = direction === 'up' ? index - 1 : index + 1
    if (targetIndex < 0 || targetIndex >= items.length) return
    ;[items[index], items[targetIndex]] = [items[targetIndex]!, items[index]!]
    items.forEach((item, i) => { item.order = i + 1 })
  }

  const getMenuActionValuePlaceholder = (type: MenuActionType) => t(`telegramBot.settings.menuActionValuePlaceholder_${type}`)

  const getMenuActionValueHint = (type: MenuActionType) => t(`telegramBot.settings.menuActionValueHint_${type}`)

  return {
    canSave,
    currentLang,
    fetchConfig,
    form,
    addHelpItem,
    addMenuItem,
    getMenuActionValueHint,
    getMenuActionValuePlaceholder,
    languages,
    loading,
    menuActionTypes,
    moveHelpItem,
    moveMenuItem,
    removeHelpItem,
    removeMenuItem,
    saveConfig,
    saving,
  }
}
