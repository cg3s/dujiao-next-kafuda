import assert from 'node:assert/strict'
import test from 'node:test'
import { readFileSync } from 'node:fs'
import {
  blogDate, blogFilters, blogLocale, blogPages, blogParams, blogQuery, blogText, canonicalTags,
  matchingTags, toggleTag, type BlogTag,
} from '../src/utils/blog.ts'

test('blog URL keeps every filter and maps only server options to the lightweight query', () => {
  const state = blogFilters({
    q: ' Sonnet ', category: 'model-selection', tags: ['claude,benchmark', 'claude'],
    sort: 'oldest', page: '3', layout: 'compact',
  })
  assert.deepEqual(blogParams(state), {
    type: 'blog', view: 'card', include: 'facets', page_size: 12, page: 3,
    search: 'Sonnet', category: 'model-selection', tags: 'claude,benchmark', sort: 'oldest',
  })
  assert.deepEqual(blogFilters(blogQuery(state)), state)
  assert.equal(blogQuery(state).layout, 'compact')
})

test('malformed pagination resets and unknown tags stay removable without broadening the result', () => {
  for (const page of ['0', '-1', '0.3', 'abc', 'Infinity', '9007199254740992']) {
    assert.equal(blogFilters({ page }).page, 1)
  }
  const state = blogFilters({ tags: 'old,old,,missing', category: 'disabled', q: 'x'.repeat(130), sort: 'unknown' })
  assert.deepEqual(state.tags, ['old', 'missing'])
  assert.equal(state.sort, 'newest')
  assert.equal(state.q.length, 120)
  assert.equal(blogParams(state).category, 'disabled')
  assert.deepEqual(toggleTag(state.tags, 'old'), ['missing'])
  assert.deepEqual(toggleTag(state.tags, 'claude'), ['old', 'missing', 'claude'])
  assert.deepEqual(blogPages(1, 25), [1, 2, 25])
  assert.deepEqual(blogPages(14, 25), [1, 13, 14, 15, 25])
  assert.deepEqual(blogPages(25, 25), [1, 24, 25])
})

test('tag picker searches all localized labels, aliases and slugs while preserving zero counts', () => {
  const tags: BlogTag[] = [
    { id: 1, slug: 'benchmark', name: { 'zh-CN': '模型评测', 'zh-TW': '模型評測', 'en-US': 'Model tests' }, aliases: ['eval'], count: 0 },
    { id: 2, slug: 'claude', name: { 'en-US': 'Claude' }, count: 18 },
  ]
  for (const query of ['模型评', '評測', 'ＭＯＤＥＬ', 'eval', '#BENCHMARK']) {
    assert.deepEqual(matchingTags(tags, query).map(tag => tag.id), [1])
  }
  assert.deepEqual(matchingTags(tags, '').map(tag => tag.id), [2, 1])
  assert.deepEqual(canonicalTags(['eval', 'benchmark', 'missing'], tags), ['benchmark', 'missing'])
  assert.equal(tags[0]?.slug, 'benchmark')
})

test('blog date follows Beijing midnight and reading language requires title and body', () => {
  assert.equal(blogDate('2026-02-15T16:00:00Z'), '2026-02-16')
  assert.equal(blogDate('2026-02-15T23:59:59+08:00'), '2026-02-15')
  assert.equal(blogDate(''), '')
  const post = {
    id: 1, slug: 'test', title: { 'zh-CN': '测试', 'en-US': 'Test' },
    reading_minutes: { 'zh-CN': 3, 'zh-TW': 3, 'en-US': 0 },
  }
  assert.equal(blogLocale(post, 'en-US'), 'zh-CN')
  assert.equal(blogLocale(post, 'zh-TW'), 'zh-CN')
  post.reading_minutes['en-US'] = 1
  assert.equal(blogLocale(post, 'en-US'), 'en-US')
  assert.equal(blogText({ 'zh-TW': '測試' }, 'en-US'), '測試')
})

test('the three storefront catalogs provide matching blog copy and count placeholders', () => {
  const catalogs = ['zh-CN', 'zh-TW', 'en-US'].map(locale =>
    JSON.parse(readFileSync(new URL('../src/i18n/locales/' + locale + '.json', import.meta.url), 'utf8')).blog)
  for (const catalog of catalogs) {
    assert.deepEqual(Object.keys(catalog).sort(), Object.keys(catalogs[0]).sort())
    assert.deepEqual(Object.keys(catalog.original).sort(), ['en-US', 'zh-CN', 'zh-TW'])
    for (const key of ['minutes', 'count', 'showResults']) assert.match(catalog[key], /\{n\}/)
  }
})
