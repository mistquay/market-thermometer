import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'

const source = fs.readFileSync(new URL('./newsStore.tsx', import.meta.url), 'utf8')

test('news store keeps one bounded deduplicated stream and cursor fallback', () => {
  assert.match(source, /new EventSource\('\/api\/stream\?topics=news'\)/)
  assert.match(source, /slice\(0, 300\)/)
  assert.match(source, /new Map\(current\.map\(item => \[item\.id, item\]\)\)/)
  assert.match(source, /since: latest\.current/)
})

test('news rendering uses text nodes and safe external links', () => {
  assert.doesNotMatch(source, /dangerouslySetInnerHTML/)
  assert.match(source, /target="_blank" rel="noopener noreferrer"/)
})
