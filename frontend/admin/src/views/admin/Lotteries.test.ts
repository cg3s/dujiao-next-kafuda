import { describe, expect, it } from 'vitest'
import i18n from '@/i18n'
import { lotteryMessages } from '@/i18n/lottery'

const collectKeys = (obj: Record<string, unknown>, prefix = ''): string[] => {
  const keys: string[] = []
  for (const [k, v] of Object.entries(obj)) {
    const next = prefix ? `${prefix}.${k}` : k
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      keys.push(...collectKeys(v as Record<string, unknown>, next))
    } else {
      keys.push(next)
    }
  }
  return keys.sort()
}

describe('Admin lottery i18n', () => {
  it('keeps identical key sets across zh-CN, zh-TW, and en-US and resolves in i18n', () => {
    const zhCN = collectKeys(lotteryMessages['zh-CN'])
    const zhTW = collectKeys(lotteryMessages['zh-TW'])
    const enUS = collectKeys(lotteryMessages['en-US'])
    expect(zhTW).toEqual(zhCN)
    expect(enUS).toEqual(zhCN)

    for (const loc of ['zh-CN', 'zh-TW', 'en-US'] as const) {
      expect(i18n.global.t('admin.navItems.lotteries', {}, { locale: loc })).not.toBe('admin.navItems.lotteries')
      expect(i18n.global.t('lottery.title', {}, { locale: loc })).not.toBe('lottery.title')
    }
  })
})
