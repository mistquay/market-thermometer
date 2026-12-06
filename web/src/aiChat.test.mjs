import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { aiPageContext, conversationMarkdown, createSSEParser, describeAIContext, noteTarget, normalizeToolCalls, publishAIContext, quickPrompts, toolLabel } from './aiChat.mjs'

const read = (name) => readFile(new URL(`./${name}`, import.meta.url), 'utf8')

test('SSE 解析器处理任意切分、CRLF、注释与坏数据', () => {
  const events = []
  const parser = createSSEParser((name, data) => events.push([name, data]))
  const stream = 'event: session\r\ndata: {"session":{"id":1},"created":true}\r\n\r\n: keepalive\n\nevent: delta\ndata: {"text":"你好"}\n\nevent: delta\ndata: not-json\n\nevent: done\ndata: {"text":"你好","sessionId":1}\n\n'
  for (let i = 0; i < stream.length; i += 7) parser.push(stream.slice(i, i + 7))
  parser.end()
  assert.deepEqual(events.map(([name]) => name), ['session', 'delta', 'done'])
  assert.equal(events[1][1].text, '你好')
  const tail = []
  const p2 = createSSEParser((name, data) => tail.push([name, data]))
  p2.push('event: error\ndata: {"code":"daily_limit"}')
  p2.end()
  assert.deepEqual(tail, [['error', { code: 'daily_limit' }]])
})

test('页面上下文从 hash 推导，非法值丢弃，并合并页面发布的上下文', () => {
  assert.deepEqual(aiPageContext('#/quote?kind=fund&code=510300'), { page: 'quote', kind: 'fund', code: '510300' })
  assert.deepEqual(aiPageContext('#/quote/stock/600519'), { page: 'quote', kind: 'stock', code: '600519' })
  assert.deepEqual(aiPageContext('#/quote?code=60051<script>'), { page: 'quote' })
  assert.deepEqual(aiPageContext('#/crypto?symbol=btcusdt&venue=okx'), { page: 'crypto', symbol: 'BTCUSDT' })
  assert.deepEqual(aiPageContext('#/portfolio?id=3'), { page: 'portfolio', portfolioId: 3 })
  assert.deepEqual(aiPageContext('#/portfolio?id=-1'), { page: 'portfolio' })
  publishAIContext('sim', { accountId: 7 })
  assert.deepEqual(aiPageContext('#/sim'), { page: 'sim', accountId: 7 })
  publishAIContext('sim', null)
  assert.deepEqual(aiPageContext('#/sim'), { page: 'sim' })
  assert.deepEqual(aiPageContext(''), {})
  assert.equal(describeAIContext({ page: 'quote', kind: 'stock', code: '600519' }), '股票 600519')
  assert.match(quickPrompts({ page: 'quote', code: '600519' })[0], /600519/)
  assert.ok(quickPrompts({}).length > 0)
})

test('研究笔记归属、导出 Markdown 与工具轨迹规范化', () => {
  assert.equal(noteTarget({ code: '600519', kind: 'stock' }), 'stock:600519')
  assert.equal(noteTarget({ code: '510300', kind: 'fund' }), 'fund:510300')
  assert.equal(noteTarget({ portfolioId: 2 }), 'portfolio:2')
  assert.equal(noteTarget({ symbol: 'BTCUSDT' }), 'general')
  const md = conversationMarkdown('茅台', [
    { role: 'user', content: '估值？' },
    { role: 'assistant', content: '偏低', tools: [{ tool: 'get_stock_profile', ok: true }, { tool: 'x_unknown', ok: false }] },
    { role: 'assistant', content: '' },
  ], '2026-12-06')
  assert.match(md, /^# 茅台/)
  assert.match(md, /## 提问\n\n估值？/)
  assert.match(md, /调用的本地工具：个股档案、x_unknown（失败）/)
  assert.match(md, /不构成投资建议/)
  assert.equal(toolLabel('query_screener'), '选股器')
  const tools = normalizeToolCalls([{ step: 1, tool: 'query_screener', args: '{}', ok: true, durationMs: 12 }, null, { nope: 1 }])
  assert.equal(tools.length, 1)
  assert.equal(tools[0].running, false)
  assert.deepEqual(normalizeToolCalls(null), [])
})

test('AI 副驾页面与抽屉懒加载，流式请求可中止且不常驻连接', async () => {
  const app = await read('App.tsx')
  assert.match(app, /const AICopilot = lazy\(\(\) => import\('\.\/AICopilot'\)\)/)
  assert.match(app, /const AIDrawer = lazy\(\(\) => import\('\.\/ui\/AIDrawer'\)\)/)
  assert.doesNotMatch(app, /from '\.\/AICopilot'|from '\.\/ui\/AIDrawer'/)
  assert.match(app, /ai: \{ icon: Bot/)
  const client = await read('aiChatClient.ts')
  assert.match(client, /signal,/)
  assert.doesNotMatch(client, /EventSource/)
  const hook = await read('ui/useAIChat.ts')
  assert.match(hook, /controller\.current\?\.abort\(\)/)
  const drawer = await read('ui/AIDrawer.tsx')
  assert.match(drawer, /aiPageContext\(location\.hash\)/)
  const sim = await read('Sim.tsx')
  assert.match(sim, /publishAIContext\('sim'/)
})
