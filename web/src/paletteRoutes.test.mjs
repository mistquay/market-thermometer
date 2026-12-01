import assert from 'node:assert/strict'
import test from 'node:test'
import { readPaletteVisits, rememberPaletteVisit } from './paletteRoutes.ts'

function storage() {
  const values = new Map()
  return { getItem: (key) => values.get(key) ?? null, setItem: (key, value) => values.set(key, value) }
}

test('palette history ignores malformed localStorage records', () => {
  globalThis.localStorage = storage()
  localStorage.setItem('mt-recent-routes', '{bad')
  assert.deepEqual(readPaletteVisits(), [])
  rememberPaletteVisit({ href: '#/overview', title: '市场', detail: '工作区' })
  assert.equal(readPaletteVisits()[0].href, '#/overview')
})
