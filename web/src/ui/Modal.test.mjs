import '../test/registerTsx.mjs'
import test from 'node:test'
import assert from 'node:assert/strict'
import React from 'react'
import ReactDOMServer from 'react-dom/server'
import { FOCUSABLE_SELECTOR, cancelHandler, isBackdropEvent, openModal, restoreFocus, trapFocusTarget } from './modalModel.ts'

const { Modal } = await import('./Modal.tsx')
const h = React.createElement
const html = (element) => ReactDOMServer.renderToStaticMarkup(element)

/** 最小的 <dialog> 替身：记录 showModal / close 调用。 */
function fakeDialog() {
  const calls = []
  return {
    calls,
    open: false,
    showModal() { calls.push('showModal'); this.open = true },
    close() { calls.push('close'); this.open = false },
  }
}
function fakeTrigger(isConnected = true) {
  const trigger = { isConnected, focused: 0, options: undefined, focus(options) { this.focused++; this.options = options } }
  return trigger
}

test('openModal shows the dialog modally and the cleanup closes it and returns focus to the trigger', () => {
  const dialog = fakeDialog()
  const trigger = fakeTrigger()
  const cleanup = openModal(dialog, trigger)
  assert.deepEqual(dialog.calls, ['showModal'])
  assert.equal(dialog.open, true)
  assert.equal(trigger.focused, 0)
  cleanup()
  assert.deepEqual(dialog.calls, ['showModal', 'close'])
  assert.equal(dialog.open, false)
  assert.equal(trigger.focused, 1)
  assert.deepEqual(trigger.options, { preventScroll: true })
})

test('openModal does not call showModal twice and tolerates a dialog the browser already closed', () => {
  const dialog = fakeDialog()
  dialog.open = true
  const cleanup = openModal(dialog, null)
  assert.deepEqual(dialog.calls, [])
  dialog.open = false
  cleanup()
  assert.deepEqual(dialog.calls, [])
})

test('StrictMode remount: cleanup then reopen leaves the dialog open and focus on the trigger', () => {
  const dialog = fakeDialog()
  const trigger = fakeTrigger()
  openModal(dialog, trigger)()
  openModal(dialog, trigger)
  assert.equal(dialog.open, true)
  assert.deepEqual(dialog.calls, ['showModal', 'close', 'showModal'])
})

test('focus is not restored to a trigger that has left the document', () => {
  const trigger = fakeTrigger(false)
  openModal(fakeDialog(), trigger)()
  assert.equal(trigger.focused, 0)
  restoreFocus(null)
  restoreFocus({})
  restoreFocus('button')
})

test('Esc (dialog cancel event) is intercepted and routed to onClose', () => {
  let prevented = 0
  let closed = 0
  const onCancel = cancelHandler(() => { closed++ })
  onCancel({ preventDefault() { prevented++ } })
  assert.equal(prevented, 1, 'native close is prevented so React stays the source of truth')
  assert.equal(closed, 1)
})

test('only a press on the backdrop itself counts as an outside click', () => {
  const dialog = {}
  assert.equal(isBackdropEvent({ target: dialog, currentTarget: dialog }), true)
  assert.equal(isBackdropEvent({ target: {}, currentTarget: dialog }), false)
})

test('Tab focus trap wraps between the first and last focusable elements', () => {
  const [a, b, c] = ['a', 'b', 'c']
  const items = [a, b, c]
  assert.equal(trapFocusTarget(items, c, false), a, 'Tab on the last element wraps to the first')
  assert.equal(trapFocusTarget(items, a, true), c, 'Shift+Tab on the first element wraps to the last')
  assert.equal(trapFocusTarget(items, a, false), null, 'moving forward inside the dialog is left to the browser')
  assert.equal(trapFocusTarget(items, b, true), null)
  assert.equal(trapFocusTarget(items, 'dialog', false), a, 'focus on the dialog itself enters at the first element')
  assert.equal(trapFocusTarget(items, 'dialog', true), c)
  assert.equal(trapFocusTarget([], 'dialog', false), null)
  assert.equal(trapFocusTarget([a], a, false), a)
})

test('focusable selector skips disabled controls and tabindex=-1', () => {
  assert.match(FOCUSABLE_SELECTOR, /button:not\(\[disabled\]\)/)
  assert.match(FOCUSABLE_SELECTOR, /\[tabindex\]:not\(\[tabindex="-1"\]\)/)
  assert.doesNotMatch(FOCUSABLE_SELECTOR, /(^|,)button(,|$)/)
})

test('Modal renders a labelled native dialog with a named close button', () => {
  const markup = html(h(Modal, { title: '加密行情设置', description: '修改后立即生效', closeLabel: '关闭加密行情设置', onClose() {} }, h('p', null, '正文')))
  assert.match(markup, /^<dialog /)
  assert.match(markup, /aria-modal="true"/)
  const labelledBy = markup.match(/aria-labelledby="([^"]+)"/)?.[1]
  assert.ok(labelledBy)
  assert.ok(markup.includes(`<h2 id="${labelledBy}"`), 'aria-labelledby points at the heading')
  assert.match(markup, />加密行情设置<\/h2>/)
  const describedBy = markup.match(/aria-describedby="([^"]+)"/)?.[1]
  assert.ok(describedBy)
  assert.ok(markup.includes(`<p id="${describedBy}"`), 'aria-describedby points at the description')
  assert.match(markup, />修改后立即生效<\/p>/)
  assert.match(markup, /<button type="button"[^>]*aria-label="关闭加密行情设置"/)
  assert.match(markup, /<p>正文<\/p>/)
  // 服务端渲染时不带 open：由 effect 里的 showModal() 以模态方式打开。
  assert.doesNotMatch(markup, /<dialog[^>]* open/)
})

test('Modal omits aria-describedby without a description and renders the footer only when given', () => {
  const bare = html(h(Modal, { title: 't', onClose() {} }, 'x'))
  assert.doesNotMatch(bare, /aria-describedby/)
  assert.doesNotMatch(bare, /mt-modal-footer/)
  assert.match(bare, /aria-label="关闭"/)
  const withFooter = html(h(Modal, { title: 't', onClose() {}, footer: h('button', { type: 'button' }, '保存') }, 'x'))
  assert.match(withFooter, /mt-modal-footer[^>]*><button type="button">保存<\/button>/)
})
