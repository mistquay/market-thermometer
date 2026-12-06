import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile, readdir } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseInline, parseMarkdown, safeHref } from './markdownModel.mjs'

const links = (nodes) => JSON.stringify(nodes).match(/"href":"[^"]*"/g) ?? []

test('链接只放行 http/https，其余协议降级为纯文本', () => {
  for (const bad of ['javascript:alert(1)', 'JaVaScRiPt:alert(1)', ' javascript:alert(1)', 'java\tscript:alert(1)', 'data:text/html,<script>alert(1)</script>', 'vbscript:msgbox', '/relative/path', '//evil.com/x', 'file:///etc/passwd', 'ftp://x/y']) {
    const nodes = parseInline(`[点我](${bad})`)
    assert.equal(links(nodes).length, 0, bad)
    assert.ok(nodes.every((n) => n.type === 'text'), bad)
  }
  const ok = parseInline('[公告](https://static.cninfo.com.cn/a.PDF) 与 http://example.com/x?a=1。')
  assert.deepEqual(ok.filter((n) => n.type === 'link').map((n) => n.href), ['https://static.cninfo.com.cn/a.PDF', 'http://example.com/x?a=1'])
  assert.equal(safeHref('https://a.com'), 'https://a.com/')
})

test('原始 HTML 不被解析，按文本保留', () => {
  const blocks = parseMarkdown('<script>alert(1)</script>\n<img src=x onerror=alert(1)>\n<a href="javascript:alert(1)">x</a>')
  assert.equal(blocks.length, 1)
  assert.equal(blocks[0].type, 'paragraph')
  const text = blocks[0].lines.flat().map((n) => n.text).join('\n')
  assert.match(text, /<script>alert\(1\)<\/script>/)
  assert.match(text, /onerror=alert\(1\)/)
  assert.equal(links(blocks).length, 0)
})

test('标题、列表、粗体、行内代码、代码块、表格、引用', () => {
  const md = [
    '## 结论',
    '估值**偏低**，`PE` 分位 12%。',
    '',
    '- 第一条',
    '- 第二条 **重点**',
    '',
    '1. 甲',
    '2. 乙',
    '',
    '```json',
    '{"a": "<b>"}',
    '```',
    '| 指标 | 数值 |',
    '| --- | ---: |',
    '| PE | 12.3 |',
    '| 链接 | [x](javascript:1) |',
    '',
    '> 风险提示',
    '---',
  ].join('\n')
  const blocks = parseMarkdown(md)
  assert.deepEqual(blocks.map((b) => b.type), ['heading', 'paragraph', 'list', 'list', 'code', 'table', 'quote', 'hr'])
  assert.equal(blocks[0].level, 2)
  assert.deepEqual(blocks[1].lines[0].map((n) => n.type), ['text', 'strong', 'text', 'code', 'text'])
  assert.equal(blocks[2].ordered, false)
  assert.equal(blocks[2].items.length, 2)
  assert.equal(blocks[3].ordered, true)
  assert.equal(blocks[4].text, '{"a": "<b>"}')
  assert.equal(blocks[4].lang, 'json')
  assert.equal(blocks[5].header.length, 2)
  assert.equal(blocks[5].rows.length, 2)
  assert.equal(links(blocks[5]).length, 0)
})

test('粗体不嵌套、未闭合围栏与超长输入安全处理', () => {
  const nested = parseInline('**外 **内** 外**')
  assert.ok(nested.length >= 1)
  const open = parseMarkdown('```\nunterminated <script>')
  assert.equal(open[0].type, 'code')
  assert.equal(open[0].text, 'unterminated <script>')
  const big = parseMarkdown('x'.repeat(300_000))
  assert.ok(JSON.stringify(big).length < 260_000)
  assert.deepEqual(parseMarkdown(null), [])
})

test('前端源码不使用 dangerouslySetInnerHTML，且安全渲染器只经 AST 输出', async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const offenders = []
  const walk = async (dir) => {
    for (const entry of await readdir(dir, { withFileTypes: true })) {
      const path = join(dir, entry.name)
      if (entry.isDirectory()) await walk(path)
      else if (/\.(tsx?|mjs)$/.test(entry.name) && !entry.name.endsWith('.test.mjs')) {
        if (/dangerouslySetInnerHTML\s*[=:]/.test(await readFile(path, 'utf8'))) offenders.push(path)
      }
    }
  }
  await walk(root)
  assert.deepEqual(offenders, [])
  const renderer = await readFile(new URL('./SafeMarkdown.tsx', import.meta.url), 'utf8')
  assert.match(renderer, /parseMarkdown/)
  assert.match(renderer, /rel="noopener noreferrer nofollow"/)
  assert.doesNotMatch(renderer, /innerHTML/)
})
