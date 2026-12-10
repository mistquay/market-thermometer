import assert from 'node:assert/strict'
import test from 'node:test'
import { readStorage, readStorageJSON, removeStorage, safeLocalStorage, writeStorage, writeStorageJSON } from './safeStorage.ts'

function memoryStorage() {
  const map = new Map()
  return {
    getItem: (key) => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => { map.set(key, String(value)) },
    removeItem: (key) => { map.delete(key) },
  }
}

const throwing = {
  getItem: () => { throw new Error('SecurityError') },
  setItem: () => { throw new Error('QuotaExceededError') },
  removeItem: () => { throw new Error('SecurityError') },
}

test('reads and writes through a working storage', () => {
  const s = memoryStorage()
  assert.equal(readStorage('k', s), null)
  assert.equal(writeStorage('k', 'v', s), true)
  assert.equal(readStorage('k', s), 'v')
  removeStorage('k', s)
  assert.equal(readStorage('k', s), null)
})

test('a throwing storage degrades to null reads and ignored writes', () => {
  assert.equal(readStorage('k', throwing), null)
  assert.equal(writeStorage('k', 'v', throwing), false)
  assert.doesNotThrow(() => removeStorage('k', throwing))
  assert.equal(readStorageJSON('k', throwing), null)
  assert.equal(writeStorageJSON('k', { a: 1 }, throwing), false)
})

test('JSON helpers round-trip and ignore corrupt values', () => {
  const s = memoryStorage()
  assert.equal(writeStorageJSON('j', { a: [1, 2] }, s), true)
  assert.deepEqual(readStorageJSON('j', s), { a: [1, 2] })
  s.setItem('bad', '{oops')
  assert.equal(readStorageJSON('bad', s), null)
  const cyclic = {}
  cyclic.self = cyclic
  assert.equal(writeStorageJSON('c', cyclic, s), false)
})

test('named areas never throw even when the global accessor throws', () => {
  const descriptor = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, get() { throw new Error('SecurityError') } })
  try {
    assert.equal(readStorage('k'), null)
    assert.equal(writeStorage('k', 'v'), false)
    assert.equal(safeLocalStorage.getItem('k'), null)
    assert.doesNotThrow(() => safeLocalStorage.setItem('k', 'v'))
  } finally {
    if (descriptor) Object.defineProperty(globalThis, 'localStorage', descriptor)
    else delete globalThis.localStorage
  }
})
