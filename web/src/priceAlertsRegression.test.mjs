import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('composite alert cooldown is controlled and factor rank explains missing daily data', async () => {
  const source = await readFile(new URL('./PriceAlerts.tsx', import.meta.url), 'utf8')
  assert.match(source, /value=\{cooldownMin\}/)
  assert.match(source, /setCooldownMin\(/)
  // 指标标签已抽到 compositeConditions.mjs（条件行组件与规则列表共用）
  const meta = await readFile(new URL('./compositeConditions.mjs', import.meta.url), 'utf8')
  assert.match(meta, /factor_rank:\s*\{\s*label:\s*['"]综合因子排名/)
  assert.match(source, /无当日截面排名时不触发/)
  assert.match(meta, /1便宜 \/ 2合理 \/ 3昂贵/)
})
