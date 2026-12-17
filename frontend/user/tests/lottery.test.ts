import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import path from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

const currentDir = path.dirname(fileURLToPath(import.meta.url))
const readLocale = (name: string) =>
  JSON.parse(readFileSync(path.join(currentDir, `../src/i18n/locales/${name}.json`), 'utf8'))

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

test('storefront lottery i18n keys match across zh-CN, zh-TW, and en-US', () => {
  const zh = collectKeys(readLocale('zh-CN').lottery as Record<string, unknown>)
  const tw = collectKeys(readLocale('zh-TW').lottery as Record<string, unknown>)
  const en = collectKeys(readLocale('en-US').lottery as Record<string, unknown>)
  assert.ok(zh.length > 30)
  assert.deepEqual(tw, zh)
  assert.deepEqual(en, zh)
})
