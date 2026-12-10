import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

// 主题 token 的可读性校验：解析 styles.css 里各主题的颜色变量并计算 WCAG 对比度。
// 只断言对比度阈值，不锁定具体色值——视觉 token 调整时随便换色，只要仍满足 AA 正文 4.5:1。
const luminance = (hex) => {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
const contrast = (a, b) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}

/** 合并选择器里包含 [data-theme="<theme>"] 的规则块中的 --name: #rrggbb 变量。 */
async function themeTokens(theme) {
  const styles = await readFile(new URL('./styles.css', import.meta.url), 'utf8')
  const tokens = {}
  for (const [, selector, body] of styles.matchAll(/([^{}]*)\{([^{}]*)\}/g)) {
    if (!selector.includes(`:root[data-theme="${theme}"]`)) continue
    for (const [, name, value] of body.matchAll(/--([\w-]+):\s*(#[0-9a-f]{6})\s*;/gi)) tokens[name] = value
  }
  return tokens
}

const assertReadable = (tokens, fg, bg, theme) => {
  assert.ok(tokens[fg] && tokens[bg], `${theme} theme defines --${fg} and --${bg} as hex colors`)
  const ratio = contrast(tokens[fg], tokens[bg])
  assert.ok(ratio >= 4.5, `${theme}: --${fg} on --${bg} is ${ratio.toFixed(2)}:1`)
}

test('contrast helper matches known WCAG ratios', () => {
  assert.equal(contrast('#000000', '#ffffff').toFixed(1), '21.0')
  assert.equal(contrast('#059669', '#ffffff').toFixed(2), '3.77')
  assert.equal(contrast('#047857', '#ffffff').toFixed(2), '5.48')
  assert.equal(contrast('#b45309', '#ffffff').toFixed(2), '5.02')
})

// WP-5 U7 / WP-9：浅色主题下语义色（涨 / 跌 / 成功 / 警告 / 错误）在面板与页面底色上须达到 WCAG AA 正文对比度。
test('light theme semantic colors meet WCAG AA on panel and page background', async () => {
  const tokens = await themeTokens('light')
  for (const name of ['cn-up', 'cn-down', 'ok', 'warn', 'bad', 'us-up', 'us-down']) {
    for (const bg of ['panel', 'bg']) assertReadable(tokens, name, bg, 'light')
  }
})

// WP-9：错误色与 A 股“上涨”色必须是两个不同的颜色，否则“涨”和“出错”无法区分。
test('error color is distinct from the A-share up color in both themes', async () => {
  for (const theme of ['dark', 'light']) {
    const tokens = await themeTokens(theme)
    assert.ok(tokens.bad && tokens['cn-up'], `${theme} theme defines --bad and --cn-up`)
    assert.notEqual(tokens.bad.toLowerCase(), tokens['cn-up'].toLowerCase(), `${theme}: --bad must differ from --cn-up`)
  }
})

// 原 historyRegression：三级文字（坐标轴、注释）在两种主题的页面底色上都须可读。
test('tertiary text stays readable on the page background in both themes', async () => {
  for (const theme of ['dark', 'light']) assertReadable(await themeTokens(theme), 'ink-3', 'bg', theme)
})
