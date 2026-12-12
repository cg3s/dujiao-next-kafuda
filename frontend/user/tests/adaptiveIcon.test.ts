import assert from 'node:assert/strict'
import test from 'node:test'
import {
  analyzeIconPixels,
  classifyIconPixels,
  needsLightBackdropOnCard,
} from '../src/utils/adaptiveIcon.ts'

function createBuffer(
  width: number,
  height: number,
  painter: (x: number, y: number) => [number, number, number, number],
): Uint8ClampedArray {
  const buf = new Uint8ClampedArray(width * height * 4)
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const [r, g, b, a] = painter(x, y)
      const offset = (y * width + x) * 4
      buf[offset] = r
      buf[offset + 1] = g
      buf[offset + 2] = b
      buf[offset + 3] = a
    }
  }
  return buf
}

test('classifyIconPixels identifies transparent pure-black monochrome icon as mono-dark', () => {
  const buf = createBuffer(32, 32, (x, y) => {
    const inGlyph = x >= 8 && x < 24 && y >= 8 && y < 24 && (x < 11 || x > 20 || y < 11 || y > 20)
    return inGlyph ? [18, 18, 20, 255] : [0, 0, 0, 0]
  })
  assert.equal(classifyIconPixels(buf, 32, 32), 'mono-dark')
})

test('classifyIconPixels identifies transparent pure-white monochrome icon as mono-light', () => {
  const buf = createBuffer(32, 32, (x, y) => {
    const inGlyph = x >= 8 && x < 24 && y >= 8 && y < 24 && (x < 11 || x > 20 || y < 11 || y > 20)
    return inGlyph ? [250, 250, 252, 255] : [0, 0, 0, 0]
  })
  assert.equal(classifyIconPixels(buf, 32, 32), 'mono-light')
})

test('classifyIconPixels keeps colorful transparent icons as transparent-color (no invert)', () => {
  // Simulates cobalt-blue chat bubble with three white dots on transparent background
  const buf = createBuffer(32, 32, (x, y) => {
    const inBubble = x >= 5 && x < 27 && y >= 6 && y < 25
    if (!inBubble) return [0, 0, 0, 0]
    const inDot = y >= 14 && y <= 16 && ((x >= 9 && x <= 11) || (x >= 15 && x <= 17) || (x >= 21 && x <= 23))
    return inDot ? [255, 255, 255, 255] : [54, 102, 238, 255]
  })
  assert.equal(classifyIconPixels(buf, 32, 32), 'transparent-color')
})

test('classifyIconPixels does NOT misclassify dark rounded-square badge with white glyph as mono-dark', () => {
  // Simulates chatgpt_icon_bw_dark.png: transparent corners + black rounded square + white symbol
  const buf = createBuffer(32, 32, (x, y) => {
    const corner = (x < 4 || x >= 28) && (y < 4 || y >= 28)
    if (corner) return [0, 0, 0, 0]
    const inWhiteGlyph = x >= 10 && x < 22 && y >= 10 && y < 22
    return inWhiteGlyph ? [255, 255, 255, 255] : [16, 17, 20, 255]
  })
  assert.equal(classifyIconPixels(buf, 32, 32), 'opaque')
})

test('classifyIconPixels does NOT misclassify white rounded-square badge with black glyph as mono-light', () => {
  // Simulates chatgpt_icon_bw_light.png: transparent corners + white rounded square + black symbol
  const buf = createBuffer(32, 32, (x, y) => {
    const corner = (x < 4 || x >= 28) && (y < 4 || y >= 28)
    if (corner) return [0, 0, 0, 0]
    const inBlackGlyph = x >= 10 && x < 22 && y >= 10 && y < 22
    return inBlackGlyph ? [16, 17, 20, 255] : [255, 255, 255, 255]
  })
  assert.equal(classifyIconPixels(buf, 32, 32), 'opaque')
})

test('classifyIconPixels returns opaque for solid photographic or fully opaque black/white images', () => {
  const solidBlack = createBuffer(32, 32, () => [12, 12, 12, 255])
  assert.equal(classifyIconPixels(solidBlack, 32, 32), 'opaque')

  const empty = createBuffer(32, 32, () => [0, 0, 0, 0])
  assert.equal(classifyIconPixels(empty, 32, 32), 'opaque')
})

test('needsLightBackdropOnCard detects cobalt-blue icon on cobalt-sapphire card but leaves high-contrast logos bare', () => {
  const cobaltSms = createBuffer(32, 32, (x, y) => {
    const inBubble = x >= 5 && x < 27 && y >= 6 && y < 25
    if (!inBubble) return [0, 0, 0, 0]
    const inDot = y >= 14 && y <= 16 && ((x >= 9 && x <= 11) || (x >= 15 && x <= 17) || (x >= 21 && x <= 23))
    return inDot ? [255, 255, 255, 255] : [64, 114, 240, 255]
  })
  const smsProfile = analyzeIconPixels(cobaltSms, 32, 32)
  assert.equal(smsProfile.tone, 'transparent-color')
  assert.ok(smsProfile.hue > 200 && smsProfile.hue < 245)
  // Blue SMS icon on cobalt-sapphire (#3c69c8) MUST get frosted light backdrop
  assert.equal(needsLightBackdropOnCard(smsProfile, '#3c69c8', false), true)
  // Light card (frosted-silver) never wraps with light backdrop
  assert.equal(needsLightBackdropOnCard(smsProfile, '#eef2f8', true), false)

  // Bright gold icon on dark navy (#2d405c) has high contrast -> no extra backdrop
  const brightGold = createBuffer(32, 32, (x, y) => {
    const inMark = x >= 6 && x < 26 && y >= 6 && y < 26
    return inMark ? [255, 198, 56, 255] : [0, 0, 0, 0]
  })
  const goldProfile = analyzeIconPixels(brightGold, 32, 32)
  assert.equal(goldProfile.tone, 'transparent-color')
  assert.equal(needsLightBackdropOnCard(goldProfile, '#2d405c', false), false)
})
