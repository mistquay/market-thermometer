import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

test('migrated order and screener views do not retain hidden legacy tables', async () => {
  for (const file of ['Screener.tsx', 'Sim.tsx', 'PMSim.tsx']) {
    const source = await readFile(new URL(`./${file}`, import.meta.url), 'utf8')
    assert.doesNotMatch(source, /className="hidden table-scroll/)
  }
})
