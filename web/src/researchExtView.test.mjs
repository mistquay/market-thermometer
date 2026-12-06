import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { consensusText, cyqBars, cyqRows, partError, pct, safeHref, yuan, RESEARCH_TABS } from './researchExtView.mjs'
import { requestTimeoutMs, LONG_TIMEOUT_MS } from './api/timeouts.mjs'

const read = (name) => readFile(new URL(`./${name}`, import.meta.url), 'utf8')

test('外链只放行 http/https', () => {
  assert.equal(safeHref('https://pdf.dfcfw.com/pdf/H3_A_1.pdf'), 'https://pdf.dfcfw.com/pdf/H3_A_1.pdf')
  assert.equal(safeHref('http://static.cninfo.com.cn/finalpage/x.PDF'), 'http://static.cninfo.com.cn/finalpage/x.PDF')
  for (const bad of ['javascript:alert(1)', 'data:text/html,1', '/relative', '', null, undefined, 'ftp://x/y']) assert.equal(safeHref(bad), '')
})

test('筹码指标与分布条', () => {
  const cyq = { price: 10, profitRatio: 0.4567, avgCost: 10.5, cost70Low: 9, cost70High: 11, concentration70: 0.1, cost90Low: 8, cost90High: 12, concentration90: 0.2, peakPrice: 10.2,
    buckets: [{ price: 8, weight: 0.1 }, { price: 9, weight: 0.2 }, { price: 10, weight: 0.4 }, { price: 11, weight: 0.3 }] }
  const rows = cyqRows(cyq)
  assert.deepEqual(rows[0], ['获利比例', '45.7%'])
  assert.equal(rows.length, 8)
  const bars = cyqBars(cyq)
  assert.equal(bars[0].price, 11) // 价格从高到低
  assert.equal(bars.find((b) => b.price === 10).width, 100)
  assert.equal(bars.find((b) => b.price === 11).profit, false)
  assert.equal(cyqBars(cyq, 2).length, 2)
  assert.deepEqual(cyqBars(null), [])
  assert.deepEqual(cyqRows(null), [])
})

test('格式化与一致预期', () => {
  assert.equal(pct(null), '—')
  assert.equal(yuan(-123456789), '-1.23 亿')
  assert.equal(yuan(56000), '5.6 万')
  assert.equal(consensusText({ windowDays: 180, orgs: 2, caution: true, years: [{ year: 2026, eps: 66.873, orgs: 2 }] }), '近 180 天 2 家机构一致预期：2026 EPS 66.87（2 家）（覆盖机构少于 3 家，谨慎参考）')
  assert.equal(consensusText(null), '')
  assert.equal(partError({ available: false, error: 'http 403' }), 'http 403')
  assert.equal(partError({ available: true }), '')
  assert.deepEqual(RESEARCH_TABS.map((t) => t.key), ['cyq', 'reports', 'qa', 'lhb', 'announcements'])
})

test('研究扩展折叠区：展开才请求、按 Tab 单部分拉取、不注入 HTML', async () => {
  const src = await read('QuoteResearchExt.tsx')
  assert.doesNotMatch(src, /dangerouslySetInnerHTML/)
  assert.match(src, /if \(!open\) return/)
  assert.match(src, /api\.researchExt\(code, \[tab\]/)
  assert.match(src, /rel="noopener noreferrer"/)
  assert.match(src, /safeHref\(href\)/)
  const pane = await read('QuoteResearchPane.tsx')
  assert.match(pane, /<QuoteResearchExt code=\{data\.code\} \/>/)
  const quote = await read('Quote.tsx')
  assert.doesNotMatch(quote, /researchExt/)
  assert.equal(requestTimeoutMs('/api/macro/cn'), LONG_TIMEOUT_MS)
  assert.equal(requestTimeoutMs('/api/securities/stock/600519/research-ext'), LONG_TIMEOUT_MS)
})
