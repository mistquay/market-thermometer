import assert from 'node:assert/strict'
import test from 'node:test'
import { marketPalette } from './marketPalette.ts'

test('marketPalette maps CSS tokens to market-specific classes', () => {
  globalThis.document = { documentElement: {}, }
  globalThis.getComputedStyle = () => ({ getPropertyValue: (name) => name === '--us-up' ? '#0a0' : name === '--us-down' ? '#a00' : '' })
  assert.deepEqual(marketPalette('us'), { up: '#0a0', down: '#a00', upClass: 'us-up', downClass: 'us-down' })
})
