import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

test('quote workspace keeps the chart in the center with draggable persisted dividers', async () => {
  const source = await readFile(new URL('./Quote.tsx', import.meta.url), 'utf8')
  const styles = await readFile(new URL('./styles.css', import.meta.url), 'utf8')
  assert.match(source, /className="quote-workspace"/)
  assert.match(source, /Alt \+ ↑ \/ ↓ 切换/)
  assert.match(source, /mt-quote-left/)
  assert.match(source, /mt-quote-right/)
  assert.match(source, /quote-resizer-left/)
  assert.match(source, /quote-resizer-right/)
  assert.match(source, /beginResize/)
  assert.doesNotMatch(source, /quote-workspace-slider/)
  assert.match(styles, /\.quote-workspace-shell \{/) 
  assert.match(styles, /\.quote-workspace-shell > \.panel \{ grid-column: 3; grid-row: 1;/)
  assert.match(styles, /\.quote-mobile-actions/)
})
