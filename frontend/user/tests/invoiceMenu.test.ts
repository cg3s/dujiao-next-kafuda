import assert from 'node:assert/strict'
import test from 'node:test'
import { invoiceMenuVisible, isInvoiceMenuLink } from '../src/utils/invoiceMenu.ts'

test('invoice menus retain legacy visibility and independently honor the new flag', () => {
  assert.equal(invoiceMenuVisible(null), false)
  assert.equal(invoiceMenuVisible({ enabled: true }), true)
  assert.equal(invoiceMenuVisible({ enabled: false }), false)
  for (const enabled of [true, false]) {
    for (const show_menu_entry of [true, false]) {
      assert.equal(invoiceMenuVisible({ enabled, show_menu_entry }), enabled && show_menu_entry)
    }
  }
})

test('only internal invoice page links are treated as invoice menu links', () => {
  for (const path of ['/invoice', '/invoice/', '/invoice#notes', '/invoice?ref=custom']) assert.equal(isInvoiceMenuLink(path), true)
  for (const path of ['/me/orders', '/invoice-other', 'https://example.test/invoice']) assert.equal(isInvoiceMenuLink(path), false)
})
