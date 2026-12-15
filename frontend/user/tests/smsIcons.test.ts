import test from 'node:test'
import assert from 'node:assert/strict'
import {
  resolveCountryFlagSpec,
  resolveCountryIso2,
  resolveSmsServiceIcon,
} from '../src/utils/smsIcons.ts'

test('resolveSmsServiceIcon matches major SMS brands and generates clean fallback monograms', () => {
  assert.equal(resolveSmsServiceIcon('OpenAI/ChatGPT', '2754', 'openai').brand, 'openai')
  assert.equal(resolveSmsServiceIcon('Google,youtube,Gmail', '102', 'google').brand, 'google')
  assert.equal(resolveSmsServiceIcon('Claude', '3100', 'claude').brand, 'claude')
  assert.equal(resolveSmsServiceIcon('Telegram', '3').brand, 'telegram')
  assert.equal(resolveSmsServiceIcon('WhatsApp', '2').brand, 'whatsapp')
  assert.equal(resolveSmsServiceIcon('Discord', '14').brand, 'discord')
  assert.equal(resolveSmsServiceIcon('YouTube', '400').brand, 'youtube')

  const unknown = resolveSmsServiceIcon('Shopee Express', '9999')
  assert.equal(unknown.brand, 'generic')
  assert.equal(unknown.monogram, 'SE')
})

test('resolveCountryIso2 and resolveCountryFlagSpec resolve slash aliases and render vector flags', () => {
  assert.equal(resolveCountryIso2('United States/USA', '5'), 'US')
  assert.equal(resolveCountryIso2('United Kingdom/England', '100'), 'GB')
  assert.equal(resolveCountryIso2('Argentina', '39'), 'AR')
  assert.equal(resolveCountryIso2('Brazil', '150'), 'BR')
  assert.equal(resolveCountryIso2('Philippines', '8'), 'PH')
  assert.equal(resolveCountryIso2('Netherlands', '128'), 'NL')

  assert.equal(resolveCountryFlagSpec('United States/USA', '5').spec.kind, 'canton-stripes')
  assert.equal(resolveCountryFlagSpec('United Kingdom/England', '100').spec.kind, 'special')
  assert.equal(resolveCountryFlagSpec('Brazil', '150').spec.kind, 'special')
  assert.equal(resolveCountryFlagSpec('Germany', '123').spec.kind, 'h3')

  const fallback = resolveCountryFlagSpec('Atlantis', '999')
  assert.equal(fallback.spec.kind, 'fallback')
  if (fallback.spec.kind === 'fallback') {
    assert.equal(fallback.spec.label, 'AT')
  }
})
