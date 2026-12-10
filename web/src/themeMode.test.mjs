import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import vm from 'node:vm'
import { nextThemePreference, parseThemePreference, resolveTheme, SYSTEM_LIGHT_QUERY, THEME_PREFERENCES, THEME_STORAGE_KEY } from './themeMode.ts'

test('stored preferences are parsed with dark as the fallback', () => {
  assert.equal(parseThemePreference('light'), 'light')
  assert.equal(parseThemePreference('dark'), 'dark')
  assert.equal(parseThemePreference('system'), 'system')
  assert.equal(parseThemePreference(null), 'dark')
  assert.equal(parseThemePreference('auto'), 'dark')
})

test('system preference follows prefers-color-scheme, explicit ones ignore it', () => {
  assert.equal(resolveTheme('system', true), 'light')
  assert.equal(resolveTheme('system', false), 'dark')
  assert.equal(resolveTheme('dark', true), 'dark')
  assert.equal(resolveTheme('light', false), 'light')
})

test('the header button cycles dark → light → system → dark', () => {
  assert.equal(nextThemePreference('dark'), 'light')
  assert.equal(nextThemePreference('light'), 'system')
  assert.equal(nextThemePreference('system'), 'dark')
})

// index.html 的防闪屏脚本在 React 之前执行，必须与 resolveTheme 得出同样的主题，否则首帧会闪一下。
const html = readFileSync(new URL('../index.html', import.meta.url), 'utf8')
const bootScript = /<script id="theme-boot">([\s\S]*?)<\/script>/.exec(html)?.[1]

function runBoot({ stored, systemLight, storageThrows = false, noMatchMedia = false }) {
  const root = { dataset: {}, style: {} }
  const localStorage = { getItem: (key) => { if (storageThrows) throw new Error('denied'); return key === THEME_STORAGE_KEY ? stored : null } }
  const window = noMatchMedia ? {} : { matchMedia: (q) => ({ matches: q === SYSTEM_LIGHT_QUERY && systemLight }) }
  vm.runInNewContext(bootScript, { localStorage, window, document: { documentElement: root } })
  return root
}

test('index.html boot script resolves the same theme as themeMode.ts', () => {
  assert.ok(bootScript, 'index.html keeps a <script id="theme-boot"> block')
  for (const stored of [...THEME_PREFERENCES, null, 'bogus']) {
    for (const systemLight of [true, false]) {
      const root = runBoot({ stored, systemLight })
      const expected = resolveTheme(parseThemePreference(stored), systemLight)
      assert.equal(root.dataset.theme, expected, `stored=${stored} systemLight=${systemLight}`)
      assert.equal(root.style.colorScheme, expected)
    }
  }
  assert.equal(runBoot({ stored: 'light', systemLight: true, storageThrows: true }).dataset.theme, 'dark')
  assert.equal(runBoot({ stored: 'system', systemLight: true, noMatchMedia: true }).dataset.theme, 'dark')
})
