import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

// WP-5 U7：浅色主题下语义色（跌 / 成功 / 警告）在面板与页面底色上须达到 WCAG AA 正文对比度 4.5:1。
const luminance = (hex) => {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
const contrast = (a, b) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}

test('contrast helper matches known WCAG ratios', () => {
  assert.equal(contrast('#000000', '#ffffff').toFixed(1), '21.0')
  assert.equal(contrast('#059669', '#ffffff').toFixed(2), '3.77')
  assert.equal(contrast('#047857', '#ffffff').toFixed(2), '5.48')
  assert.equal(contrast('#b45309', '#ffffff').toFixed(2), '5.02')
})

test('light theme semantic colors meet WCAG AA on panel and page background', async () => {
  const styles = await readFile(new URL('./styles.css', import.meta.url), 'utf8')
  const block = styles.match(/:root\[data-theme="light"\] \{([\s\S]*?)\n\}/)?.[1]
  assert.ok(block, 'light theme block exists')
  const token = (name) => block.match(new RegExp(`--${name}: (#[0-9a-f]{6});`, 'i'))?.[1]
  assert.equal(token('cn-down'), '#047857')
  assert.equal(token('ok'), '#047857')
  assert.equal(token('warn'), '#b45309')
  // 红色 #dc2626 在 --bg 上为 4.41:1，留待视觉 token 工作包统一处理，这里只锁定本次调整的绿色与警告色。
  for (const name of ['cn-down', 'ok', 'warn', 'us-up']) {
    for (const bg of ['panel', 'bg']) {
      const ratio = contrast(token(name), token(bg))
      assert.ok(ratio >= 4.5, `--${name} on --${bg} is ${ratio.toFixed(2)}:1`)
    }
  }
})
