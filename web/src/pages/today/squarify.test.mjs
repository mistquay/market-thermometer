import assert from 'node:assert/strict'
import test from 'node:test'
import { squarify } from './squarify.ts'

const area = (r) => r.w * r.h
const close = (a, b, eps = 1e-6) => Math.abs(a - b) < eps

test('areas are proportional to weights and fill the box exactly', () => {
  const weights = [6, 6, 4, 3, 2, 2, 1]
  const rects = squarify(weights.map((weight, i) => ({ weight, item: i })), 600, 400)
  assert.equal(rects.length, weights.length)
  const total = weights.reduce((s, w) => s + w, 0)
  for (const r of rects) assert.ok(close(area(r), (weights[r.item] / total) * 600 * 400, 1e-3), `rect ${r.item}`)
  assert.ok(close(rects.reduce((s, r) => s + area(r), 0), 600 * 400, 1e-3))
  for (const r of rects) {
    assert.ok(r.x >= -1e-9 && r.y >= -1e-9 && r.x + r.w <= 600 + 1e-6 && r.y + r.h <= 400 + 1e-6, `rect ${r.item} inside the box`)
  }
})

test('rectangles do not overlap', () => {
  const rects = squarify([9, 7, 5, 5, 3, 2, 1, 1].map((weight, i) => ({ weight, item: i })), 300, 200)
  for (let i = 0; i < rects.length; i++) {
    for (let j = i + 1; j < rects.length; j++) {
      const a = rects[i]
      const b = rects[j]
      const overlapW = Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x)
      const overlapH = Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y)
      assert.ok(overlapW <= 1e-6 || overlapH <= 1e-6, `${i} and ${j} overlap`)
    }
  }
})

test('the classic example gives squarish tiles (worst aspect ratio under 3)', () => {
  const rects = squarify([6, 6, 4, 3, 2, 2, 1].map((weight, i) => ({ weight, item: i })), 6, 4)
  for (const r of rects) assert.ok(Math.max(r.w / r.h, r.h / r.w) < 3, `rect ${r.item} aspect ${r.w}x${r.h}`)
})

test('ignores zero, negative and non-finite weights and degenerate boxes', () => {
  assert.deepEqual(squarify([{ weight: 0, item: 'a' }, { weight: -1, item: 'b' }, { weight: Number.NaN, item: 'c' }], 100, 100), [])
  assert.deepEqual(squarify([{ weight: 1, item: 'a' }], 0, 100), [])
  const one = squarify([{ weight: 5, item: 'a' }], 120, 80)
  assert.deepEqual(one, [{ x: 0, y: 0, w: 120, h: 80, item: 'a' }])
})

test('sorts by weight so the biggest tile comes first', () => {
  const rects = squarify([{ weight: 1, item: 'small' }, { weight: 10, item: 'big' }], 100, 100)
  assert.equal(rects[0].item, 'big')
})
