#!/usr/bin/env node
// V0 产品体验评审：场景脚本入口。用法见 docs/ux-review/README.md 第 7 节。
//
// 环境变量：
//   PLAYWRIGHT_DIR   必填，playwright 的临时安装目录（其中有 node_modules/playwright），不进仓库依赖
//   MT_BASE_URL      必填，被评审实例的地址（经 SSH 隧道转发到本机的地址）
//   MT_PASSWORD      必填，登录口令；只在内存中使用，不写入任何输出
//   MT_SETUP_TOKEN   可选，空库实例首次初始化口令时使用（同样不落盘）
//   UX_OUT_DIR       输出目录（默认系统临时目录下的 mt-ux-review-<时间>）
//   UX_SCENARIOS     要跑的场景，逗号分隔（默认 S1–S10，UX_FRESH=1 时默认只跑 S7）
//   UX_THEMES        dark,light（默认两套都跑）
//   UX_VIEWPORT      1440x900（默认）
//   UX_CODE          看盘场景用的证券代码（默认 600519）
//   UX_FRESH         1 表示被评审实例是空库新部署（S7）
//   UX_S7_MINUTES    S7 观察时长，默认 5
//   UX_ALLOW_WRITE   1 时才执行会写入的步骤（一键修复、模拟盘调仓）；默认只读
//   UX_HEADED        1 时显示浏览器窗口
import { createRequire } from 'node:module'
import { mkdirSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { CODE_SOURCE, evaluateFirstScreen, marketPhase, runPageChecks, shanghaiParts, shanghaiStamp } from './checks.mjs'
import { detectFirstScreenBlocks, extractPage } from './extract.mjs'
import { SCENARIOS } from './scenarios.mjs'
import { renderReport } from './report.mjs'

const env = process.env
function required(name) {
  const value = env[name]
  if (!value) {
    console.error(`缺少环境变量 ${name}（见 docs/ux-review/README.md 第 7 节）`)
    process.exit(2)
  }
  return value
}

const PLAYWRIGHT_DIR = resolve(required('PLAYWRIGHT_DIR'))
const BASE = required('MT_BASE_URL').replace(/\/+$/, '')
const PASSWORD = required('MT_PASSWORD')
const FRESH = env.UX_FRESH === '1'
const ALLOW_WRITE = env.UX_ALLOW_WRITE === '1'
const [VW, VH] = (env.UX_VIEWPORT || '1440x900').split('x').map(Number)
const THEMES = (env.UX_THEMES || 'dark,light').split(',').map((s) => s.trim()).filter(Boolean)
const WANTED = (env.UX_SCENARIOS || (FRESH ? 'S7' : SCENARIOS.map((s) => s.id).join(','))).split(',').map((s) => s.trim().toUpperCase())
const OUT = resolve(env.UX_OUT_DIR || join(tmpdir(), `mt-ux-review-${shanghaiStamp()}`))
const CODE = env.UX_CODE || '600519'
const S7_MINUTES = Number(env.UX_S7_MINUTES || 5)

const require = createRequire(join(PLAYWRIGHT_DIR, 'package.json'))
const { chromium } = require('playwright')

// ---------------------------------------------------------------------------
// 每个场景 × 主题一个 Session
// ---------------------------------------------------------------------------
class Session {
  constructor(page, scenario, theme) {
    this.page = page
    this.scenario = scenario
    this.theme = theme
    this.code = CODE
    this.fresh = FRESH
    this.allowWrite = ALLOW_WRITE
    this.s7Minutes = S7_MINUTES
    this.clicks = 0
    this.steps = []
    this.shots = []
    this.checks = []
    this.firstScreenResult = null
    this.seq = 0
  }

  note(text) {
    this.steps.push({ type: 'note', text })
  }

  async goto(hash) {
    await this.page.goto(`${BASE}/${hash}`, { waitUntil: 'domcontentloaded' })
    await this.settle()
    const landed = await this.page.evaluate(() => location.hash)
    this.steps.push({ type: 'goto', text: `打开 ${hash}${landed !== hash ? `，实际落在 ${landed}` : ''}` })
    return landed
  }

  // 不用 networkidle：SSE 长连接会让它永远不触发。等可见文本稳定 1.5 秒且没有加载中标记。
  async settle(maxMs = 20000) {
    const deadline = Date.now() + maxMs
    let last = -1
    let stableSince = Date.now()
    while (Date.now() < deadline) {
      const state = await this.page.evaluate(() => {
        const text = document.body ? document.body.innerText : ''
        // 加载标记：aria-busy、带“加载/验证”标签的 role=status、转圈图标、骨架屏，以及加载中文案。
        const marks = Array.from(document.querySelectorAll('[aria-busy="true"],[role=status][aria-label*="加载"],[role=status][aria-label*="验证"],.animate-spin,[class*="skeleton"],.animate-pulse'))
          .filter((el) => el.getClientRects().length > 0)
        return { len: text.length, busy: marks.length + (/(正在加载|加载中…|计算中…|正在验证登录状态)/.test(text) ? 1 : 0) }
      }).catch(() => ({ len: -2, busy: 1 }))
      if (state.len !== last || state.busy) { last = state.len; stableSince = Date.now() }
      else if (Date.now() - stableSince >= 1500) return
      await this.page.waitForTimeout(300)
    }
  }

  // 依次尝试候选选择器，返回第一个可见的 locator。scroll=true 时先整页滚动一遍触发懒加载。
  async find(selectors, { timeout = 5000, scroll = false } = {}) {
    if (scroll) await this.scrollThrough()
    const deadline = Date.now() + timeout
    do {
      for (const sel of selectors) {
        const loc = this.page.locator(sel).first()
        if (await loc.isVisible().catch(() => false)) return loc
      }
      await this.page.waitForTimeout(300)
    } while (Date.now() < deadline)
    return null
  }

  async waitLoaded(locator, maxMs = 15000) {
    const deadline = Date.now() + maxMs
    while (Date.now() < deadline) {
      const text = await locator.innerText().catch(() => '')
      if (!/加载中|正在加载|采集中|正在获取/.test(text)) return
      await this.page.waitForTimeout(500)
    }
  }

  async click(locator, label) {
    await locator.scrollIntoViewIfNeeded().catch(() => {})
    await locator.click()
    this.clicks += 1
    await this.settle()
    const landed = await this.page.evaluate(() => location.hash)
    this.steps.push({ type: 'click', text: `第 ${this.clicks} 次点击：${label}（当前 ${landed}）` })
  }

  // 页面主体（main）里是否有匹配的可见元素。只看 main：跨页面不关的抽屉、弹层里的同一条文字不算落地页内容。
  async textVisible(re) {
    const loc = this.page.locator('main').getByText(re).first()
    return loc.isVisible().catch(() => false)
  }

  // 链接所在条目（表格行、列表项、卡片）的文本，用于点击后在落地页上核对同一条内容。
  async itemText(locator) {
    return (await locator.evaluate((el) => {
      const item = el.closest('tr,li,[role=listitem],[role=row],article') || el.parentElement || el
      return item.innerText
    }).catch(() => '')).replace(/\s+/g, ' ').trim()
  }

  async blockText(key) {
    const loc = this.page.locator(`[data-ux-block="${key}"]`).first()
    if (!(await loc.count())) return null
    return (await loc.innerText().catch(() => '')).replace(/\s+/g, ' ').trim()
  }

  async scrollThrough() {
    await this.page.evaluate(async () => {
      const step = window.innerHeight * 0.8
      for (let y = 0; y < document.documentElement.scrollHeight; y += step) {
        window.scrollTo(0, y)
        await new Promise((r) => setTimeout(r, 350))
      }
    })
    await this.settle(15000)
  }

  async shot(name, { fullPage = false, locator } = {}) {
    this.seq += 1
    const file = `${this.scenario.id}-${this.theme}-${String(this.seq).padStart(2, '0')}-${name}.png`
    const path = join(OUT, file)
    if (locator) await locator.screenshot({ path }).catch(async () => this.page.screenshot({ path }))
    else {
      if (!fullPage) await this.page.evaluate(() => window.scrollTo(0, 0))
      await this.page.screenshot({ path, fullPage })
    }
    this.shots.push(file)
    return file
  }

  // 依次用每个主题截同一画面（只在 allThemes 场景里用），截完恢复本轮主题。
  async shotThemes(name, options) {
    const files = [await this.shot(name, options)]
    for (const alt of THEMES.filter((t) => t !== this.theme)) {
      await this.page.evaluate((t) => sessionStorage.setItem('mt-ux-theme', t), alt)
      await this.page.reload({ waitUntil: 'domcontentloaded' })
      await this.settle()
      const saved = this.theme
      this.theme = alt
      files.push(await this.shot(name, options))
      this.theme = saved
    }
    if (THEMES.length > 1) {
      await this.page.evaluate(() => sessionStorage.removeItem('mt-ux-theme'))
      await this.page.reload({ waitUntil: 'domcontentloaded' })
      await this.settle()
    }
    return files
  }

  async firstScreen() {
    await this.page.evaluate(() => window.scrollTo(0, 0))
    const blocks = await this.page.evaluate(detectFirstScreenBlocks)
    this.firstScreenResult = evaluateFirstScreen(blocks, VH)
    this.steps.push({ type: 'check', text: `首屏四块：${this.firstScreenResult.pass ? '全部可见' : `缺 ${this.firstScreenResult.missing.join('、')}`}` })
  }

  // 自动检查。scope 为 locator 时只看这一块；否则整页滚动一遍（触发懒加载）后检查整页。
  async check(label, scope) {
    if (!scope) await this.scrollThrough()
    let scopeSelector = ''
    if (scope) {
      await scope.evaluate((root) => root.setAttribute('data-ux-scope-root', '1'))
      scopeSelector = '[data-ux-scope-root="1"]'
    }
    const snapshot = await this.page.evaluate(extractPage, { codeSource: CODE_SOURCE, scopeSelector })
    if (scope) await scope.evaluate((root) => root.removeAttribute('data-ux-scope-root')).catch(() => {})
    const result = runPageChecks(snapshot)
    this.checks.push({ label, hash: await this.page.evaluate(() => location.hash), tables: snapshot.tables.length, ...result })
    const parts = [`裸代码 ${result.bareCodes.length}`, `名称同步中 ${result.pendingNames.length}`, `0 墙 ${result.zeroWalls.length}`, `原始错误串 ${result.rawErrors.length}`]
    this.steps.push({ type: 'check', text: `自动检查「${label}」：${parts.join('，')}` })
  }
}

// ---------------------------------------------------------------------------
// 登录（每次运行只登录一次，会话只保存在内存里）
// ---------------------------------------------------------------------------
async function login(context) {
  const status = await (await context.request.get(`${BASE}/api/auth/status`)).json()
  if (!status.initialized) {
    if (!FRESH) throw new Error('实例尚未初始化口令；空库实例请设置 UX_FRESH=1 与 MT_SETUP_TOKEN')
    const res = await context.request.post(`${BASE}/api/auth/setup`, { data: { password: PASSWORD, setupToken: env.MT_SETUP_TOKEN || '' } })
    if (!res.ok()) throw new Error(`初始化口令失败：HTTP ${res.status()}`)
  }
  const res = await context.request.post(`${BASE}/api/auth/login`, { data: { password: PASSWORD } })
  if (!res.ok()) throw new Error(`登录失败：HTTP ${res.status()}（429 表示失败次数过多，请稍后再试，不要重复尝试）`)
}

async function dataCompleteness(context) {
  const get = async (path) => {
    try {
      const res = await context.request.get(`${BASE}${path}`)
      return res.ok() ? await res.json() : { error: `HTTP ${res.status()}` }
    } catch (err) {
      return { error: String(err?.message || err).slice(0, 80) }
    }
  }
  const [freshness, quality, stats, overview, watch] = await Promise.all([
    get('/api/data/freshness'), get('/api/quality'), get('/api/stocks/stats'), get('/api/overview'), get('/api/stocks/watch'),
  ])
  return {
    domains: (freshness.domains ?? []).map((d) => ({ name: d.name, status: d.status, latest: d.latest, covered: d.covered, total: d.total })),
    coreMetrics: (quality.freshness ?? []).map((f) => ({ name: f.name, last: f.last || '', behind: f.behind })),
    stocks: stats.stats ?? null,
    overview: overview.last ? { date: overview.last.date, tS: overview.last.tS, tier: overview.last.tier, degraded: overview.last.degraded, position: overview.position?.weight ?? null } : null,
    watchCount: Array.isArray(watch) ? watch.length : null,
  }
}

// ---------------------------------------------------------------------------
// 主流程
// ---------------------------------------------------------------------------
function writeOutputs(startedAt, completeness, results) {
  const p = shanghaiParts(startedAt)
  const run = {
    generatedAt: new Date().toISOString(),
    startedAtShanghai: `${p.year}-${p.month}-${p.day} ${p.hour}:${p.minute}`,
    marketPhase: marketPhase(startedAt),
    viewport: `${VW}x${VH}`, themes: THEMES, fresh: FRESH, allowWrite: ALLOW_WRITE,
    completeness, results,
  }
  writeFileSync(join(OUT, 'results.json'), JSON.stringify(run, null, 2))
  writeFileSync(join(OUT, 'report-draft.md'), renderReport(run))
}

async function main() {
  mkdirSync(OUT, { recursive: true })
  const selected = SCENARIOS.filter((s) => WANTED.includes(s.id))
  const startedAt = new Date()
  const browser = await chromium.launch({ headless: env.UX_HEADED !== '1' })
  const results = []
  let authState = null
  let completeness = null
  try {
    for (const theme of THEMES) {
      const context = await browser.newContext({
        viewport: { width: VW, height: VH }, locale: 'zh-CN', timezoneId: 'Asia/Shanghai', colorScheme: theme === 'light' ? 'light' : 'dark',
        ...(authState ? { storageState: authState } : {}),
      })
      await context.addInitScript(({ theme: t, fresh }) => {
        try {
          // 场景内临时切换主题（shotThemes）时用 sessionStorage 覆盖，否则用本轮主题。
          localStorage.setItem('mt-theme', sessionStorage.getItem('mt-ux-theme') || t)
          if (!fresh) localStorage.setItem('mt-onboarded-v1', '1')
        } catch { /* 隐私模式等场景下忽略 */ }
      }, { theme, fresh: FRESH })
      if (!authState) {
        await login(context)
        authState = await context.storageState() // 只在内存里复用，不写文件
        completeness = await dataCompleteness(context)
      }
      for (const scenario of selected) {
        // allThemes 场景（S7）只跑一轮，在同一次观察里自己截所有主题。
        if (scenario.allThemes && theme !== THEMES[0]) continue
        const page = await context.newPage()
        const h = new Session(page, scenario, theme)
        const t0 = Date.now()
        let error = ''
        try {
          await scenario.run(h)
        } catch (err) {
          error = String(err?.message || err).split('\n')[0].slice(0, 200)
          await h.shot('error').catch(() => {})
        }
        results.push({
          id: scenario.id, title: scenario.title, phase: scenario.phase, pass: scenario.pass, theme,
          clicks: h.clicks, seconds: Math.round((Date.now() - t0) / 100) / 10, steps: h.steps, shots: h.shots,
          checks: h.checks, firstScreen: h.firstScreenResult, error,
        })
        console.log(`${scenario.id} ${theme} 完成${error ? `（出错：${error}）` : ''}`)
        writeOutputs(startedAt, completeness, results) // 每个场景结束都落盘，中途被打断也不丢结果
        await page.close()
      }
      await context.close()
    }
  } finally {
    await browser.close()
  }
  writeOutputs(startedAt, completeness, results)
  console.log(`输出目录：${OUT}`)
}

main().catch((err) => {
  console.error(String(err?.message || err).split('\n')[0])
  process.exit(1)
})
