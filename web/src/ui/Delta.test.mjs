import '../test/registerTsx.mjs'
import test from 'node:test'
import assert from 'node:assert/strict'
import React from 'react'
import ReactDOMServer from 'react-dom/server'

const { Delta } = await import('./Delta.tsx')
const html = (props) => ReactDOMServer.renderToStaticMarkup(React.createElement(Delta, props))

// V12（方案 12.1 / 12.2）：涨跌同时用颜色、正负号（价格再加箭头），数字等宽。
test('Delta shows sign, A-share color and optional arrow with monospaced digits', () => {
  const up = html({ value: 0.0123, arrow: true })
  assert.match(up, /class="mono tabular-nums whitespace-nowrap up"/)
  assert.match(up, /▲ <\/span>\+1\.23%/)
  const down = html({ value: -0.05, digits: 1 })
  assert.match(down, /class="[^"]*down"/)
  assert.match(down, />-5\.0%</)
  assert.doesNotMatch(down, /▼/)
  assert.match(html({ value: -0.05, arrow: true }), /▼/)
})

test('Delta leaves flat values uncolored and marks missing values as muted', () => {
  const flat = html({ value: 0, arrow: true })
  assert.doesNotMatch(flat, /\bup\b|\bdown\b|▲|▼/)
  assert.match(flat, /0\.00%/)
  const missing = html({ value: null })
  assert.match(missing, /muted/)
  assert.match(missing, />—</)
})
