import assert from 'node:assert/strict'
import test from 'node:test'
import { allNonPositive, applyChartTheme, areaGradient, CHART_NUMERIC_FONT, transparentOf, withAreaGradient } from './chartStyle.ts'

const css = (name) => ({ '--ink-2': '#8b95a7', '--ink': '#f1f5f9', '--chart-grid': 'rgba(255, 255, 255, 0.06)', '--line-strong': '#333333', '--tooltip-bg': '#121620', '--tooltip-border': '#444444' })[name] ?? ''

test('transparentOf fades a color to the same hue at alpha 0', () => {
  assert.equal(transparentOf('#3b82f6'), 'rgba(59, 130, 246, 0)')
  assert.equal(transparentOf('#fff'), 'rgba(255, 255, 255, 0)')
  assert.equal(transparentOf('rgba(37, 99, 235, 0.14)'), 'rgba(37, 99, 235, 0)')
  assert.equal(transparentOf('rgb(1 2 3)'), 'rgba(1, 2, 3, 0)')
  assert.equal(transparentOf('var(--accent)'), null)
})

test('areaGradient runs top → bottom, inverted for series below zero', () => {
  const g = areaGradient('#ef4444')
  assert.deepEqual([g.x, g.y, g.x2, g.y2], [0, 0, 0, 1])
  assert.deepEqual(g.colorStops, [{ offset: 0, color: '#ef4444' }, { offset: 1, color: 'rgba(239, 68, 68, 0)' }])
  assert.deepEqual(areaGradient('#ef4444', true).colorStops.map((s) => s.color), ['rgba(239, 68, 68, 0)', '#ef4444'])
  assert.equal(areaGradient('not-a-color'), null)
})

test('allNonPositive detects drawdown-like series in the usual data shapes', () => {
  assert.equal(allNonPositive([0, -0.1, null, -0.2]), true)
  assert.equal(allNonPositive([['2024-01-02', -1], ['2024-01-03', 0]]), true)
  assert.equal(allNonPositive([{ value: -1 }, { value: ['x', -2] }]), true)
  assert.equal(allNonPositive([0, 0.1]), false)
  assert.equal(allNonPositive([null, NaN]), false)
  assert.equal(allNonPositive(undefined), false)
})

test('solid-color line areas become gradients; stacked, band and custom areas are untouched', () => {
  const solid = withAreaGradient({ type: 'line', data: [1, 2], lineStyle: { color: '#3b82f6' }, areaStyle: { opacity: 0.16 } })
  assert.equal(solid.areaStyle.opacity, 0.16, 'explicit opacity is kept')
  assert.equal(solid.areaStyle.color.colorStops[0].color, '#3b82f6', 'falls back to the line color')

  const drawdown = withAreaGradient({ type: 'line', data: [0, -0.05], areaStyle: { color: '#be123c' } })
  assert.equal(drawdown.areaStyle.color.colorStops[1].color, '#be123c', 'drawdown is strongest at the curve (bottom)')

  const stacked = { type: 'line', stack: 'positions', areaStyle: {}, data: [1] }
  assert.equal(withAreaGradient(stacked), stacked)
  const band = { type: 'line', lineStyle: { opacity: 0 }, areaStyle: { color: '#3b82f6', opacity: 0.11 } }
  assert.equal(withAreaGradient(band), band)
  const custom = { type: 'line', areaStyle: { color: { type: 'radial' } } }
  assert.equal(withAreaGradient(custom), custom)
  const bar = { type: 'bar', areaStyle: { color: '#3b82f6' } }
  assert.equal(withAreaGradient(bar), bar)
  const noColor = { type: 'line', areaStyle: {} }
  assert.equal(withAreaGradient(noColor), noColor)
})

test('applyChartTheme adds monospace axis labels and dashed grid lines without overriding explicit settings', () => {
  const out = applyChartTheme({
    xAxis: { type: 'category', axisLabel: { fontSize: 11 } },
    yAxis: [{ type: 'value' }, { type: 'value', axisLabel: { fontFamily: 'serif' }, splitLine: { lineStyle: { type: 'solid' } } }],
    series: [{ type: 'line', data: [1], areaStyle: { color: '#3b82f6' } }],
  }, css)
  assert.equal(out.xAxis.axisLabel.fontFamily, CHART_NUMERIC_FONT)
  assert.equal(out.xAxis.axisLabel.fontSize, 11)
  assert.equal(out.xAxis.axisLabel.color, '#8b95a7')
  assert.equal(out.yAxis[0].splitLine.lineStyle.type, 'dashed')
  assert.equal(out.yAxis[0].splitLine.lineStyle.color, 'rgba(255, 255, 255, 0.06)')
  assert.equal(out.yAxis[1].axisLabel.fontFamily, 'serif')
  assert.equal(out.yAxis[1].splitLine.lineStyle.type, 'solid')
  assert.equal(out.series[0].areaStyle.color.type, 'linear')
  // 中文类目标签必须能回落到中文无衬线字体，而不是等宽宋体。
  assert.match(CHART_NUMERIC_FONT, /JetBrains Mono/)
  assert.match(CHART_NUMERIC_FONT, /Microsoft YaHei/)
  assert.ok(!/\bmonospace\s*$/.test(CHART_NUMERIC_FONT))
})

test('applyChartTheme leaves options without series or axes alone', () => {
  const out = applyChartTheme({ title: { text: 'x' } }, css)
  assert.equal('series' in out, false)
  assert.equal(out.title.text, 'x')
})
