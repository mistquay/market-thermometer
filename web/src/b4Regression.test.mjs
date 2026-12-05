import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile, access } from 'node:fs/promises'

const read = name => readFile(new URL(`./${name}`, import.meta.url), 'utf8')

test('background polling goes through useVisibilityPoll on every migrated page', async () => {
  for (const name of ['DataPage.tsx', 'PMArbQueue.tsx', 'PMSim.tsx', 'Crypto.tsx', 'CryptoDashboard.tsx', 'CryptoPerpPanel.tsx', 'PredictHome.tsx', 'Funds.tsx', 'Quality.tsx', 'Portfolio.tsx', 'DataFreshness.tsx']) {
    const source = await read(name)
    assert.doesNotMatch(source, /\bsetInterval\(/, `${name} still uses a raw setInterval`)
    assert.match(source, /useVisibilityPoll\(/, `${name} uses useVisibilityPoll`)
  }
  const detail = await read('PredictEventDetail.tsx')
  assert.match(detail, /startVisibilityPoll\(get, 5000/)
  assert.doesNotMatch(detail, /window\.setTimeout\(get/)
})

test('dead hooks are removed and duplicated helpers are shared', async () => {
  await assert.rejects(access(new URL('./hooks/useAsync.ts', import.meta.url)))
  await assert.rejects(access(new URL('./hooks/useJobPoll.ts', import.meta.url)))
  for (const name of ['Portfolio.tsx', 'Robustness.tsx', 'Sim.tsx']) assert.doesNotMatch(await read(name), /^function dir\(/m, name)
  for (const name of ['PMEval.tsx', 'StrategyDiagnostics.tsx']) assert.doesNotMatch(await read(name), /^const pct = /m, name)
  for (const name of ['Portfolio.tsx', 'Quote.tsx']) assert.match(await read(name), /const KIND_TEXT = SECURITY_KIND_TEXT/, name)
})

test('chart pages use useChartTheme instead of exhaustive-deps suppressions for theme', async () => {
  for (const name of ['Backtest.tsx', 'Overview.tsx', 'PMEval.tsx', 'Portfolio.tsx', 'PredictEventDetail.tsx', 'Quote.tsx', 'Sim.tsx', 'BacktestVisuals.tsx', 'ERPChart.tsx', 'CustomStrategy.tsx']) {
    const source = await read(name)
    assert.match(source, /useChartTheme\(\)/, name)
    assert.doesNotMatch(source, /\[[^\]]*\btheme\b[^\]]*\]\)\s*$/m, `${name} still keys a memo on raw theme`)
  }
  const perp = await read('CryptoPerpPanel.tsx')
  const detail = await read('PredictEventDetail.tsx')
  assert.doesNotMatch(perp + detail, /'#[0-9a-fA-F]{3,8}'/, 'no hard-coded hex colours')
  const hook = await read('hooks/useChartTheme.ts')
  assert.doesNotMatch(hook, /from '\.\.\/EChart'/, 'useChartTheme must not pull echarts into the main bundle')
})

test('Predict sub panels, CommandPalette and OnboardingModal are lazy loaded', async () => {
  const predict = await read('Predict.tsx')
  const home = await read('PredictHome.tsx')
  const app = await read('App.tsx')
  assert.match(predict, /lazy\(\(\) => import\('\.\/PredictHome'\)\)/)
  assert.match(predict, /lazy\(\(\) => import\('\.\/PredictEventDetail'\)\)/)
  for (const mod of ['PMSim', 'PMEval', 'PMArbQueue']) assert.ok(home.includes(`lazy(() => import('./${mod}')`), mod)
  assert.doesNotMatch(home, /^import .* from '\.\/(PMSim|PMEval|PMArbQueue)'/m)
  assert.match(app, /const CommandPalette = lazy\(/)
  assert.match(app, /const OnboardingModal = lazy\(/)
  assert.doesNotMatch(app, /^import CommandPalette/m)
})

test('requests carry default timeouts and loading older K lines can be retried after failure', async () => {
  const endpoints = await read('api/endpoints.ts')
  assert.match(endpoints, /withTimeout\(signal, timeoutMs\)/)
  assert.match(endpoints, /new ApiError\(408/)
  const quote = await read('Quote.tsx')
  assert.match(quote, /olderRetryAtRef\.current = Date\.now\(\) \+ 3000/)
  assert.doesNotMatch(quote, /if \(seriesRequest\.current === request\) hasMoreRef\.current = false/)
  assert.doesNotMatch(quote, /if \(intradayRequest\.current === request\) intradayHasMoreRef\.current = false/)
})
