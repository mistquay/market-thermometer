import assert from 'node:assert/strict'
import test from 'node:test'
import { escapeHtml, markPointDateNameTooltip, markPointNameTooltip } from './escapeHtml.ts'

const payload = '<img src=x onerror="alert(1)">新闻 & \'标题\''

test('escapeHtml neutralizes HTML special characters', () => {
  assert.equal(escapeHtml('<b>&"\'</b>'), '&lt;b&gt;&amp;&quot;&#39;&lt;/b&gt;')
  assert.equal(escapeHtml(null), '')
  assert.equal(escapeHtml(undefined), '')
  assert.equal(escapeHtml(42), '42')
})

test('mark point tooltip formatters never emit raw <img tags', () => {
  const single = markPointNameTooltip({ name: payload })
  const dated = markPointDateNameTooltip(' · ')({ name: payload, data: { coord: ['2026-01-02<script>', 1] } })
  for (const out of [single, dated]) {
    assert.ok(!out.includes('<img'), out)
    assert.ok(!out.includes('<script'), out)
    assert.ok(out.includes('&lt;img'), out)
  }
  assert.ok(dated.startsWith('2026-01-02&lt;script&gt; · '))
})

test('mark point tooltip formatters tolerate missing fields', () => {
  assert.equal(markPointNameTooltip({}), '')
  assert.equal(markPointDateNameTooltip(' ')({ name: 'a' }), ' a')
})
