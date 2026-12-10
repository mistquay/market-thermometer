import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import test from 'node:test'

// WP-9：自托管字体必须经 Vite 处理（相对路径 → assets/<name>-<hash>.woff2），
// 这样文件名带内容哈希，Go 端对 assets/ 返回 immutable 长缓存；写成 /fonts/ 绝对路径会绕过哈希、拿不到长缓存。
const styles = readFileSync(new URL('./styles.css', import.meta.url), 'utf8')
const faces = [...styles.matchAll(/@font-face\s*\{([^}]*)\}/g)].map(([, body]) => body)

test('self-hosted fonts are hashed by Vite and use font-display: swap', () => {
  const families = faces.map((body) => /font-family:\s*"([^"]+)"/.exec(body)?.[1])
  assert.deepEqual(families.sort(), ['Inter', 'JetBrains Mono'])
  for (const body of faces) {
    assert.match(body, /font-display:\s*swap/)
    const url = /src:\s*url\("([^"]+)"\)/.exec(body)?.[1]
    assert.ok(url?.startsWith('./assets/fonts/') && url.endsWith('.woff2'), `relative woff2 url: ${url}`)
    assert.ok(existsSync(new URL(url, import.meta.url)), `${url} exists`)
  }
})

test('the OFL licences ship next to the fonts', () => {
  for (const name of ['OFL-Inter.txt', 'OFL-JetBrainsMono.txt']) {
    assert.ok(existsSync(new URL(`../public/fonts/${name}`, import.meta.url)), name)
  }
})
