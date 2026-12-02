import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('composite alert cooldown is controlled and factor rank is not offered', async () => {
  const source = await readFile(new URL('./PriceAlerts.tsx', import.meta.url), 'utf8')
  assert.match(source, /value=\{cooldownMin\}/)
  assert.match(source, /setCooldownMin\(/)
  assert.doesNotMatch(source, /factor_rank:\s*['"]因子排名/)
  assert.match(source, /1便宜 \/ 2合理 \/ 3昂贵/)
})
