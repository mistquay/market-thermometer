import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

function luminance(hex) {
  const channels = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
  const linear = channels.map((value) => value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4)
  return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2]
}

test('history uses categorical colors and readable tertiary text', async () => {
  const history = await readFile(new URL('./History.tsx', import.meta.url), 'utf8')
  const styles = await readFile(new URL('./styles.css', import.meta.url), 'utf8')
  assert.match(history, /科创50', color: '#0ea5e9'/)
  assert.match(history, /中证1000', color: '#9333ea'/)
  const dark = styles.match(/--bg: #090b10;[\s\S]*?--ink-3: (#[0-9a-f]{6})/i)?.[1]
  const light = styles.match(/--bg: #f1f5f9;[\s\S]*?--ink-3: (#[0-9a-f]{6})/i)?.[1]
  assert.ok(dark && light)
  assert.notEqual(light, '#475569')
  assert.ok((luminance(dark) + 0.05) / (luminance('#090b10') + 0.05) >= 4.5)
  assert.ok((luminance('#f1f5f9') + 0.05) / (luminance(light) + 0.05) >= 4.5)
})
