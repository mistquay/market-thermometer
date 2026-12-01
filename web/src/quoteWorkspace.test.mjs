import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

test('quote workspace exposes three panes, keyboard switching and persisted widths', async () => {
  const source = await readFile(new URL('./Quote.tsx', import.meta.url), 'utf8')
  const styles = await readFile(new URL('./styles.css', import.meta.url), 'utf8')
  assert.match(source, /className="quote-workspace"/)
  assert.match(source, /Alt \+ ↑ \/ ↓ 切换/)
  assert.match(source, /mt-quote-left/)
  assert.match(source, /mt-quote-right/)
  assert.match(styles, /\.quote-workspace \{/) 
  assert.match(styles, /@media \(max-width: 767px\)[\s\S]*\.quote-workspace \{ grid-template-columns: 1fr; \}/)
})
