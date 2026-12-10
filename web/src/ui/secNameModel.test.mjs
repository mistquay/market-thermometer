import '../test/registerTsx.mjs'
import test from 'node:test'
import assert from 'node:assert/strict'
import React from 'react'
import ReactDOMServer from 'react-dom/server'
import { cleanSecName, secLabel, NAME_PENDING } from './secNameModel.ts'

const { SecName } = await import('./SecName.tsx')
const html = (props) => ReactDOMServer.renderToStaticMarkup(React.createElement(SecName, props))

test('cleanSecName：空白与“名称 = 代码”视为缺失', () => {
  assert.equal(cleanSecName('600519', ' 贵州茅台 '), '贵州茅台')
  assert.equal(cleanSecName('000858', '五 粮 液'), '五粮液', 'TDX pads short names with spaces between characters')
  assert.equal(cleanSecName('510300', '沪深300ETF 华泰'), '沪深300ETF 华泰', 'spaces next to non-Han characters are kept')
  assert.equal(cleanSecName('600519', '600519'), '')
  assert.equal(cleanSecName('600519', ''), '')
  assert.equal(cleanSecName('600519', null), '')
  assert.equal(cleanSecName('600519', undefined), '')
})

test('secLabel：名称 + 代码；缺名时提示同步中', () => {
  assert.equal(secLabel('920000', '安徽凤凰'), '安徽凤凰 920000')
  assert.equal(secLabel('920000', ''), `920000（${NAME_PENDING}）`)
  assert.equal(secLabel('600519', '600519'), '600519（名称同步中）')
})

test('SecName 渲染名称与灰色代码，链接可选', () => {
  const a = html({ code: '600519', name: '贵州茅台', href: '#/quote/stock/600519' })
  assert.match(a, /^<a /)
  assert.match(a, /href="#\/quote\/stock\/600519"/)
  assert.match(a, /<span class="sec-name truncate">贵州茅台<\/span>/)
  assert.match(a, /class="sec-code mono muted[^"]*">600519</)
  assert.match(a, /title="贵州茅台 600519"/)
  const b = html({ code: '920000', name: '' })
  assert.match(b, /^<span /)
  assert.match(b, /920000/)
  assert.match(b, /（名称同步中）/)
  assert.doesNotMatch(b, /sec-name/)
})
