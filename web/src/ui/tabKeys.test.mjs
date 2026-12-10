import test from 'node:test'
import assert from 'node:assert/strict'
import { nextTabIndex, onTabListKeyDown } from './tabKeys.ts'

test('nextTabIndex wraps with arrow keys and jumps with Home/End', () => {
  assert.equal(nextTabIndex('ArrowRight', 0, 4), 1)
  assert.equal(nextTabIndex('ArrowRight', 3, 4), 0)
  assert.equal(nextTabIndex('ArrowLeft', 0, 4), 3)
  assert.equal(nextTabIndex('ArrowLeft', 2, 4), 1)
  assert.equal(nextTabIndex('Home', 2, 4), 0)
  assert.equal(nextTabIndex('End', 1, 4), 3)
})

test('nextTabIndex ignores other keys and empty lists, and enters from outside the list', () => {
  assert.equal(nextTabIndex('Enter', 1, 4), -1)
  assert.equal(nextTabIndex('Tab', 1, 4), -1)
  assert.equal(nextTabIndex('ArrowRight', 0, 0), -1)
  assert.equal(nextTabIndex('ArrowRight', -1, 3), 0)
  assert.equal(nextTabIndex('ArrowLeft', -1, 3), 2)
})

function fakeTabList(count) {
  const log = []
  const tabs = Array.from({ length: count }, (_, i) => ({
    focus() { log.push(`focus:${i}`) },
    click() { log.push(`click:${i}`) },
  }))
  let selector = ''
  const currentTarget = { querySelectorAll(value) { selector = value; return tabs } }
  return { tabs, log, currentTarget, selector: () => selector }
}

test('automatic activation moves focus and clicks the next tab (selection still goes through onClick)', () => {
  const list = fakeTabList(3)
  let prevented = 0
  onTabListKeyDown({ key: 'ArrowRight', target: list.tabs[2], currentTarget: list.currentTarget, preventDefault() { prevented++ } })
  assert.deepEqual(list.log, ['focus:0', 'click:0'])
  assert.equal(prevented, 1)
  assert.equal(list.selector(), '[role="tab"]:not([disabled])', 'disabled tabs are skipped')
})

test('manual activation only moves focus; Enter/Space on the button selects it', () => {
  const list = fakeTabList(3)
  onTabListKeyDown({ key: 'End', target: list.tabs[0], currentTarget: list.currentTarget, preventDefault() {} }, false)
  assert.deepEqual(list.log, ['focus:2'])
})

test('non-navigation keys are left alone', () => {
  const list = fakeTabList(3)
  let prevented = 0
  onTabListKeyDown({ key: 'Enter', target: list.tabs[1], currentTarget: list.currentTarget, preventDefault() { prevented++ } })
  assert.deepEqual(list.log, [])
  assert.equal(prevented, 0)
})
