import test from 'node:test'
import assert from 'node:assert/strict'
import { PAGE_FIRST_API, createLinkPlanner, idleCandidates, pageFiles, pageFromHref } from './prefetchCore.ts'
import { PAGE_META } from '../navigationModel.ts'

const table = { f: ['/assets/Sim-a.js', '/assets/Sim-a.css', '/assets/fmt-b.js', '/assets/News-c.js'], p: { sim: [0, 1, 2], news: [3, 2] }, r: {} }

test('pageFiles 读预加载表；表缺失或形状不对时返回空', () => {
  assert.deepEqual(pageFiles(table, 'sim'), ['/assets/Sim-a.js', '/assets/Sim-a.css', '/assets/fmt-b.js'])
  assert.deepEqual(pageFiles(table, 'nope'), [])
  assert.deepEqual(pageFiles(undefined, 'sim'), [])
  assert.deepEqual(pageFiles({ f: 'x', p: {} }, 'sim'), [])
  assert.deepEqual(pageFiles({ f: ['https://evil.example/x.js'], p: { sim: [0, 9] } }, 'sim'), [], '只接受站内绝对路径')
})

test('预取去重：同一文件同一种方式只插一次，空闲预取过的悬停时仍可升级', () => {
  const planner = createLinkPlanner()
  const idle = planner.plan(pageFiles(table, 'sim'), 'prefetch')
  assert.deepEqual(idle, [
    { href: '/assets/Sim-a.js', rel: 'prefetch', as: 'script' },
    { href: '/assets/Sim-a.css', rel: 'prefetch', as: 'style' },
    { href: '/assets/fmt-b.js', rel: 'prefetch', as: 'script' },
  ])
  assert.deepEqual(planner.plan(pageFiles(table, 'sim'), 'prefetch'), [], '重复的空闲预取不再插')
  const hover = planner.plan(pageFiles(table, 'news'), 'modulepreload')
  assert.deepEqual(hover, [{ href: '/assets/News-c.js', rel: 'modulepreload' }, { href: '/assets/fmt-b.js', rel: 'modulepreload' }])
  assert.deepEqual(planner.plan(pageFiles(table, 'news'), 'modulepreload'), [])
  assert.deepEqual(planner.plan(['/assets/Sim-a.css'], 'modulepreload'), [{ href: '/assets/Sim-a.css', rel: 'preload', as: 'style' }])
})

test('pageFromHref 与导航解析一致，非站内页面链接返回 null', () => {
  assert.equal(pageFromHref('#/portfolio'), 'sim')
  assert.equal(pageFromHref('#/today'), 'overview')
  assert.equal(pageFromHref('#/watch/stock/600519'), 'quote')
  assert.equal(pageFromHref('https://example.com'), null)
  assert.equal(pageFromHref(null), null)
})

test('空闲候选去掉当前页与重复，按顶栏顺序限量', () => {
  assert.deepEqual(idleCandidates(['overview', 'cloud', 'quote', 'cloud', 'news'], 'quote'), ['overview', 'cloud', 'news'])
  assert.deepEqual(idleCandidates(['a', 'b', 'c', 'd'], 'x', 2), ['a', 'b'])
})

test('首个接口表只列已知页面、只用 GET 地址', () => {
  const pages = new Set(PAGE_META.map((p) => p.path))
  for (const [page, paths] of Object.entries(PAGE_FIRST_API)) {
    assert.ok(pages.has(page), `${page} 是已知页面`)
    for (const path of paths) assert.match(path, /^\/api\/[a-z0-9/_-]+(\?[a-zA-Z0-9=&_.-]*)?$/, path)
    assert.ok(!paths.some((p) => p.startsWith('/api/scores')), '不预取几百 KB 的全量接口')
  }
})
