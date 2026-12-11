import '../../test/registerTsx.mjs'
import test from 'node:test'
import assert from 'node:assert/strict'
import React from 'react'
import ReactDOMServer from 'react-dom/server'

const { TodayBrief } = await import('./TodayBrief.tsx')
const { pageHelpFor } = await import('../../help/registry.ts')

// v4 P18（复评 P2-13）：今日页和其他页面一样有“这页怎么用”，挂在今日一句话这一行的右侧（不增加首屏高度）。
test('today page shows the “how to use this page” button in the brief row', () => {
  const html = ReactDOMServer.renderToStaticMarkup(React.createElement(TodayBrief, { initial: undefined, phaseTitle: '休市', fallback: '' }))
  assert.match(html, /data-page-help="overview"/)
  assert.match(html, /这页怎么用/)
  assert.ok(pageHelpFor('overview'), 'overview page help entry exists')
})
