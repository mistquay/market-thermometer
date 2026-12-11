import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

// v4 P3：设置与帮助组件各状态的可读性。文字 ≥ 4.5:1（WCAG AA 正文），控件与滑块、焦点环 ≥ 3:1（WCAG 1.4.11 非文字）。
// 只用 styles.css 里两套主题的 token 计算，换色时只要仍达标就不用改测试。半透明的 --accent-soft 先按 alpha 合成到面板底色上。
const styles = await readFile(new URL('../styles.css', import.meta.url), 'utf8')

function themeTokens(theme) {
  const tokens = {}
  for (const [, selector, body] of styles.matchAll(/([^{}]*)\{([^{}]*)\}/g)) {
    if (!selector.includes(`:root[data-theme="${theme}"]`)) continue
    for (const [, name, value] of body.matchAll(/--([\w-]+):\s*([^;]+);/g)) tokens[name] = value.trim()
  }
  return tokens
}

const hex = (v) => {
  const m = /^#([0-9a-f]{6})$/i.exec(v)
  if (m) return [0, 2, 4].map((i) => parseInt(m[1].slice(i, i + 2), 16))
  const r = /^rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)/i.exec(v)
  assert.ok(r, `unsupported color ${v}`)
  return [r[1], r[2], r[3]].map(Number)
}
const alpha = (v) => Number(/rgba\([^)]*,\s*([\d.]+)\s*\)/i.exec(v)?.[1] ?? 1)
const over = (fg, bg) => {
  const a = alpha(fg)
  const [f, b] = [hex(fg), hex(bg)]
  return f.map((c, i) => Math.round(c * a + b[i] * (1 - a)))
}
const luminance = (rgb) => {
  const [r, g, b] = rgb.map((c) => c / 255).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
const ratio = (a, b) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}

for (const theme of ['dark', 'light']) {
  const t = themeTokens(theme)
  const rgb = (name) => hex(t[name])
  const check = (fg, bg, min, what) => {
    const value = ratio(fg, bg)
    assert.ok(value >= min, `${theme}: ${what} is ${value.toFixed(2)}:1 (< ${min})`)
  }

  test(`${theme}: switch track, thumb and focus ring are visible`, () => {
    check(rgb('ink-3'), rgb('panel'), 3, 'off track on panel')
    check(rgb('ink-3'), rgb('bg'), 3, 'off track on page')
    check(rgb('panel'), rgb('ink-3'), 3, 'off thumb on off track')
    check(rgb('accent'), rgb('panel'), 3, 'on track on panel')
    check(rgb('accent-ink'), rgb('accent'), 3, 'on thumb on on track')
    check(rgb('accent'), rgb('bg'), 3, 'focus ring on page')
  })

  test(`${theme}: segmented, help card and setting text stay readable`, () => {
    const soft = over(t['accent-soft'], t.panel)
    check(rgb('ink'), soft, 4.5, 'selected segment text on accent-soft')
    check(rgb('accent'), rgb('panel'), 3, 'selected segment ring on panel')
    check(rgb('ink'), soft, 4.5, 'help aim tag text')
    for (const fg of ['ink', 'ink-2']) check(rgb(fg), rgb('panel'), 4.5, `--${fg} setting text on panel`)
    check(rgb('ink-2'), rgb('panel-2'), 4.5, 'save-bar reason on panel-2')
    check(rgb('ink-3'), rgb('panel'), 4.5, 'help card labels on panel')
    check(rgb('bad'), rgb('panel'), 4.5, 'danger group title on panel')
  })
}
