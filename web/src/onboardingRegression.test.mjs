import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('onboarding waits for overview context and only opens for an empty overview', async () => {
  const app = await readFile(new URL('./App.tsx', import.meta.url), 'utf8')
  assert.match(app, /overviewData === undefined \|\| overviewData\.last/)
  assert.match(app, /OverviewDataContext\.Provider/)
  assert.doesNotMatch(app, /api\.overview\(\)/)
  assert.match(app, /if \(auth === 'in'\) loadModules\(\)/)
  assert.match(app, /\}, \[auth, loadModules\]\)/)
})
