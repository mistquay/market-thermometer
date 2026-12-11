#!/usr/bin/env node
// V9a：在看盘页录一段盘中视频，同时记录现有 SSE 链路每条报价的“报价时间 → 浏览器收到 → 下一帧绘制”延迟。
//
// 环境变量：
//   PLAYWRIGHT_DIR  必填，playwright 的临时安装目录（其中有 node_modules/playwright），不进仓库依赖
//   MT_URL          必填，实例地址（例如经 SSH 隧道转发的本地地址）
//   MT_PASSWORD     必填，登录口令（只在内存中使用，不落盘）
//   RT_CODE         看盘标的，默认 600519
//   RT_SECONDS      录制秒数，默认 60
//   RT_OUT_DIR      输出目录（视频、连续截图、samples.json），默认系统临时目录
//   RT_SHOT_EVERY   连续截图间隔秒数，默认 5（0 表示不截图）
//   RT_CLICK        可选：打开页面后点击的文字（例如 1分，切到 1 分钟 K 线）
//   RT_ASSETS_FROM  可选：页面与静态资源改从这个同版本实例取（被测实例的二进制没有打包前端时用），接口仍走 MT_URL
//
// 说明：报价时间来自报价里的 time 字段（上游快照时间，北京时间，精确到秒），浏览器收到时间取
// performance.timeOrigin + performance.now()；两者相减即“快照 → 浏览器”的延迟，含上游发布、
// 服务端 3 秒轮询相位、SSE 推送与网络。本机时钟偏差需要另行测量并写进报告。
import { createRequire } from 'node:module'
import { mkdirSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

const env = process.env
const need = (k) => {
  if (!env[k]) throw new Error(`缺少环境变量 ${k}`)
  return env[k]
}
const require = createRequire(join(resolve(need('PLAYWRIGHT_DIR')), 'package.json'))
const { chromium } = require('playwright')

const BASE = need('MT_URL').replace(/\/+$/, '')
const PASSWORD = need('MT_PASSWORD')
const CODE = env.RT_CODE || '600519'
const SECONDS = Number(env.RT_SECONDS || 60)
const SHOT_EVERY = Number(env.RT_SHOT_EVERY ?? 5)
const ASSETS_FROM = (env.RT_ASSETS_FROM || '').replace(/\/+$/, '')
const OUT = resolve(env.RT_OUT_DIR || join(tmpdir(), `mt-rt-probe-${Date.now()}`))
mkdirSync(OUT, { recursive: true })

// 注入页面：包一层 EventSource，记录每条消息的收到时间与下一帧绘制时间。
const INIT = () => {
  const Native = window.EventSource
  window.__rt = []
  window.__rtUrls = []
  window.EventSource = class extends Native {
    constructor(url, opts) {
      super(url, opts)
      window.__rtUrls.push({ url: String(url), at: performance.timeOrigin + performance.now() })
    }
    addEventListener(type, listener, opts) {
      const wrapped = (message) => {
        const recv = performance.timeOrigin + performance.now()
        const row = { type, recv, len: (message.data || '').length }
        try {
          const env = JSON.parse(message.data)
          row.topic = env.topic
          const d = env.data || {}
          if (d && typeof d === 'object') {
            row.time = d.time
            row.price = d.price
            row.volume = d.volume
            row.source = d.source
            row.trading = d.trading
          }
        } catch { /* 心跳等非 JSON */ }
        window.__rt.push(row)
        listener.call(this, message)
        requestAnimationFrame(() => requestAnimationFrame(() => { row.paint = performance.timeOrigin + performance.now() }))
      }
      return super.addEventListener(type, wrapped, opts)
    }
  }
}

// 报价 time 字段是北京时间 "YYYY-MM-DD HH:MM:SS"。
const shanghaiMs = (s) => {
  const m = /^(\d{4})-(\d{2})-(\d{2}) (\d{2}):(\d{2}):(\d{2})/.exec(s || '')
  if (!m) return NaN
  return Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4] - 8, +m[5], +m[6])
}
const pct = (xs, p) => {
  if (!xs.length) return null
  const s = [...xs].sort((a, b) => a - b)
  return s[Math.min(s.length - 1, Math.ceil((p / 100) * s.length) - 1)]
}
const summary = (xs) => ({ n: xs.length, min: xs.length ? Math.min(...xs) : null, p50: pct(xs, 50), p95: pct(xs, 95), max: xs.length ? Math.max(...xs) : null })

const browser = await chromium.launch()
try {
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, colorScheme: 'dark', timezoneId: 'Asia/Shanghai', locale: 'zh-CN', recordVideo: { dir: OUT, size: { width: 1440, height: 900 } } })
  const res = await context.request.post(`${BASE}/api/auth/login`, { data: { password: PASSWORD } })
  if (!res.ok()) throw new Error(`登录失败：HTTP ${res.status()}（429 表示失败次数过多，不要重复尝试）`)
  await context.addInitScript(INIT)
  if (ASSETS_FROM) {
    // 临时实例的二进制不带前端产物时：非 /api 的请求（页面与静态资源）改从同版本实例取，接口仍走临时实例
    await context.route((url) => url.origin === new URL(BASE).origin && !url.pathname.startsWith('/api/'), async (route) => {
      const u = new URL(route.request().url())
      const res = await route.fetch({ url: ASSETS_FROM + u.pathname + u.search })
      await route.fulfill({ response: res })
    })
  }
  const page = await context.newPage()
  await page.goto(`${BASE}/#/watch/stock/${CODE}`, { waitUntil: 'domcontentloaded' })
  if (env.RT_CLICK) {
    await page.waitForTimeout(3000)
    await page.getByText(env.RT_CLICK, { exact: true }).first().click()
  }
  const started = Date.now()
  let shot = 0
  while (Date.now() - started < SECONDS * 1000) {
    if (SHOT_EVERY > 0) {
      await page.screenshot({ path: join(OUT, `shot-${String(shot).padStart(2, '0')}.png`) })
      shot++
    }
    await page.waitForTimeout(SHOT_EVERY > 0 ? SHOT_EVERY * 1000 : 1000)
  }
  const rows = await page.evaluate(() => window.__rt)
  const urls = await page.evaluate(() => window.__rtUrls)
  const video = page.video()
  await context.close()
  const quotes = rows.filter((r) => r.type === 'stock_quote' && r.time)
  const lag = quotes.map((r) => Math.round(r.recv - shanghaiMs(r.time))).filter(Number.isFinite)
  const paint = quotes.filter((r) => r.paint).map((r) => Math.round(r.paint - r.recv))
  const gaps = []
  for (let i = 1; i < quotes.length; i++) gaps.push(Math.round(quotes[i].recv - quotes[i - 1].recv))
  // 去重：同一快照（time+volume 相同）只算第一次到达
  const seen = new Set()
  const firstLag = []
  for (const r of quotes) {
    const k = `${r.topic}|${r.time}|${r.volume}`
    if (seen.has(k)) continue
    seen.add(k)
    firstLag.push(Math.round(r.recv - shanghaiMs(r.time)))
  }
  const out = {
    code: CODE,
    seconds: SECONDS,
    startedAt: new Date(started).toISOString(),
    events: rows.length,
    eventTypes: rows.reduce((m, r) => ({ ...m, [r.type]: (m[r.type] || 0) + 1 }), {}),
    streamUrls: urls.map((u) => ({ ...u, url: u.url.replace(/^https?:\/\/[^/]+/, '') })),
    topics: [...new Set(rows.map((r) => r.topic).filter(Boolean))],
    quoteEvents: quotes.length,
    distinctSnapshots: seen.size,
    snapshotToBrowserMs: summary(lag),
    distinctSnapshotToBrowserMs: summary(firstLag),
    receiveToPaintMs: summary(paint),
    interArrivalMs: summary(gaps),
    sample: quotes.slice(0, 40),
    video: video ? await video.path() : null,
  }
  writeFileSync(join(OUT, 'samples.json'), JSON.stringify(out, null, 2))
  console.log(JSON.stringify({ ...out, sample: undefined }, null, 2))
  console.log(`输出目录：${OUT}`)
} finally {
  await browser.close()
}
