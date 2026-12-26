import assert from 'node:assert/strict'
import test from 'node:test'
import { normalizeStorefrontColor, relativeLuminance, storefrontPalette } from '../../shared/storefrontTheme.ts'
import { buildAuroraThemeVars } from '../src/templates/aurora/utils/auroraConfig.ts'

function contrast(a: string, b: string) {
  const x = relativeLuminance(a)
  const y = relativeLuminance(b)
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05)
}

test('empty, malformed or injected colors leave template colors untouched', () => {
  for (const input of [
    undefined, null, false, 123456, ['#123456'], {}, '', '   ', '123456', '#abc', '#abcdef00',
    '#12GG56', 'var(--ui-accent)', '#123456; background: red', '#123456\n} body { color: red',
  ]) {
    assert.equal(normalizeStorefrontColor(input), '')
    assert.equal(storefrontPalette(input), null)
    assert.equal(storefrontPalette(input, true), null)
  }
})

test('a six-digit color is normalized and preserved on buttons in both modes', () => {
  const input = '  #aBcD09  '
  assert.equal(normalizeStorefrontColor(input), '#ABCD09')
  assert.equal(storefrontPalette(input)?.primary, '#ABCD09')
  assert.equal(storefrontPalette(input, true)?.primary, '#ABCD09')
})

test('button labels and links remain legible for pale, dark and mid-tone custom colors', () => {
  for (const primary of ['#FFFFFF', '#000000', '#FEF3C7', '#18181B', '#767676', '#777777', '#10A37F', '#4F46E5']) {
    for (const dark of [false, true]) {
      const palette = storefrontPalette(primary, dark)
      assert.ok(palette)
      assert.equal(palette.primary, primary)
      const surface = dark ? '#151820' : '#F7F8FA'
      for (const fill of [palette.primary, palette.hover]) {
        assert.ok(contrast(palette.foreground, fill) >= 4.5, `button label on ${fill}`)
      }
      for (const link of [palette.accent, palette.accentHover]) {
        assert.ok(contrast(link, surface) >= 4.5, `link ${link} on ${surface}`)
      }
    }
  }
  assert.equal(storefrontPalette('#18181B')?.accent, '#18181B')
  assert.equal(storefrontPalette('#FEF3C7', true)?.accent, '#FEF3C7')
})

test('Aurora keeps its original default and two-color preset when no global color is set', () => {
  for (const dark of [false, true]) {
    assert.deepEqual(buildAuroraThemeVars(undefined, dark), {})
    const vars = buildAuroraThemeVars({ preset: 'indigo' }, dark)
    assert.deepEqual(buildAuroraThemeVars({ preset: 'indigo' }, dark, '#2563eb'), {})
    assert.deepEqual(buildAuroraThemeVars({ preset: 'indigo' }, dark, ''), vars)
    assert.deepEqual(buildAuroraThemeVars({ preset: 'indigo' }, dark, 'invalid'), vars)
    assert.equal(vars['--au-btn-from'], '#4f46e5')
    assert.equal(vars['--au-btn-to'], '#7c3aed')
    assert.equal(vars['--ui-accent'], vars['--au-brand'])
    assert.equal(vars['--ui-accent-soft'], dark ? 'rgba(146, 140, 239, 0.16)' : 'rgba(79, 70, 229, 0.1)')
  }
})
