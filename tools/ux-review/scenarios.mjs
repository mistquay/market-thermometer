// V0 产品体验评审：场景 S1–S10 的操作脚本。
// 每个场景只通过 h（run.mjs 里的 Session）操作页面：goto / click / shot / check / firstScreen / note / find。
// 定位优先用 data-ux-block 标记（新界面约定，见 docs/ux-review/README.md 第 6 节），其次按现有界面的文字兜底，
// 因此同一份脚本既能评审当前 main，也能评审 V7/V8 之后的新界面。
// 默认只读：不下模拟单、不点修复与同步按钮、不改配置；需要写入的步骤只在 UX_ALLOW_WRITE=1 时执行。

const UNUSUAL = ['[data-ux-block="unusual"]', 'section:has-text("盘中异动")', '.panel:has-text("盘中异动")']
const NEWS_BELL = ['[data-ux-block="news-bell"]', 'header button:has-text("资讯")', 'header button:has-text("快讯")', 'header button[aria-label*="通知"]']
const HEALTH_DOT = ['[data-ux-block="health-dot"]', 'header [aria-label*="数据状态"]', 'header [aria-label*="数据健康"]']
const POSITION = ['[data-ux-block="position"]', 'section[aria-label="市场概况"]', 'section:has-text("仓位")']
const TRACK_RECORD = /战绩|跑输|跑赢|基线|回测年化|上线以来/
const PRESET = ['[data-ux-block="preset"]', 'section:has-text("选股方案") button[aria-pressed]']
const RUN_BACKTEST = ['[data-ux-block="run-backtest"]', 'button:has-text("运行回测")', 'button:has-text("开始回测")']
const SEC_LINK = 'a[href*="#/quote"],a[href*="#/watch"]'

export const SCENARIOS = [
  {
    id: 'S1',
    title: '开盘前 1 分钟：今天市场和我的股票怎么样',
    phase: 'pre',
    pass: '不滚动、10 秒内答出 4 个问题（市场怎么样、我的股票有没有事、该加仓还是减仓、建议靠不靠谱）',
    async run(h) {
      await h.goto('#/today')
      await h.firstScreen()
      await h.shot('first-screen')
      await h.check('首页整页')
      await h.shot('full', { fullPage: true })
      h.note('10 秒测试：评审者只看 first-screen 截图，回答 4 个问题并记录答不出的项。')
    },
  },
  {
    id: 'S2',
    title: '盘中发现一只自选异动，弄清原因',
    phase: 'intraday',
    pass: '从首页 ≤2 次点击到原因和相关资讯',
    async run(h) {
      await h.goto('#/today')
      const card = await h.find(UNUSUAL, { scroll: true, timeout: 20000 })
      if (!card) return h.note('首页找不到盘中异动区块')
      await h.waitLoaded(card, 20000)
      await h.shot('unusual', { locator: card })
      await h.check('盘中异动区块', card)
      const link = card.locator(SEC_LINK).first()
      if (!(await link.count())) return h.note('异动区块没有可点击的证券')
      const rowText = await h.itemText(link)
      // 异动描述（如“大单压盘”）：行里除证券名称以外的中文词。
      const linkText = (await link.innerText().catch(() => '')).trim()
      const reasons = (rowText.match(/\p{Script=Han}{2,}/gu) ?? []).filter((w) => !linkText.includes(w))
      await h.click(link, '点击第一条异动的证券')
      await h.shot('target')
      const seen = await h.textVisible(new RegExp(reasons.map(escapeRe).join('|') || '异动'))
      h.note(`落地页${seen ? '能' : '不能'}看到这条异动（${reasons.join('、') || '无描述'}）`)
      h.note(`落地页${(await h.textVisible(/公告|资讯|新闻/)) ? '有' : '没有'}可见的资讯或公告区块`)
      await h.check('异动落地页')
    },
  },
  {
    id: 'S3',
    title: '看一只股票的分时、五档和逐笔',
    phase: 'intraday',
    pass: '当前价与当前这根 K 每个快照都在动；延迟显示在 3 秒以内',
    async run(h) {
      await h.goto(`#/quote/stock/${h.code}`)
      await h.shot('t0')
      const t0 = await h.blockText('last-price')
      await h.page.waitForTimeout(6000)
      await h.shot('t1')
      const t1 = await h.blockText('last-price')
      h.note(`现价区块（data-ux-block=last-price）：${t0 == null ? '未标记' : `6 秒前「${t0}」→ 现在「${t1}」，${t0 === t1 ? '未变化' : '有变化'}`}`)
      const status = await h.blockText('quote-status')
      if (status != null) h.note(`价格旁状态（data-ux-block=quote-status）：「${status}」`)
      for (const [label, re] of [['分时', /分时/], ['五档', /五档|盘口/], ['逐笔', /逐笔/], ['延迟或数据时间', /延迟|已收盘|交易中|数据时间/]]) {
        h.note(`${label}：${(await h.textVisible(re)) ? '可见' : '首屏不可见'}`)
      }
      await h.check('看盘页')
    },
  },
  {
    id: 'S4',
    title: '收到一条重要公告通知，跳到相关股票',
    phase: 'intraday',
    pass: '1 次点击到看盘页，并显示该公告',
    async run(h) {
      await h.goto('#/today')
      let toast = await h.find(['[data-ux-block="notification"]'], { timeout: 3000 })
      if (toast) {
        // 同时弹出多条时，优先点带相关股票的那条（“未读汇总”没有关联证券，点了只会去资讯页，测不到本场景）
        const all = h.page.locator('[data-ux-block="notification"]')
        for (let i = 0, n = await all.count(); i < n; i++) {
          if (await all.nth(i).locator(SEC_LINK).count()) {
            if (i > 0) h.note(`共 ${n} 条通知，选第 ${i + 1} 条带相关股票的通知`)
            toast = all.nth(i)
            break
          }
        }
        await h.shot('notification')
        const link = toast.locator(SEC_LINK).first()
        if (await link.count()) await h.click(link, '点击通知里的相关股票')
        else await h.click(toast, '点击通知')
        await h.shot('target')
        const focused = await h.find(['[data-ux-block="focused-news"]'], { timeout: 5000 })
        h.note(`落地页${focused ? '显示' : '没有显示'}这条资讯（data-ux-block=focused-news）`)
        return
      }
      h.note('评审期间没有弹出通知；改从资讯入口找一条带相关股票的资讯')
      const bell = await h.find(NEWS_BELL, { timeout: 5000 })
      if (!bell) return h.note('顶栏没有资讯或通知入口')
      await h.click(bell, '打开资讯入口')
      await h.shot('news-panel')
      const panel = await h.find(['[data-ux-block="news-panel"]', 'aside[aria-label*="快讯"]', 'aside[aria-label*="资讯"]', '[role=dialog]'], { timeout: 3000 })
      await h.check('资讯面板', panel ?? undefined)
      const link = (panel ? panel.locator(SEC_LINK) : h.page.locator(`aside ${SEC_LINK}, [role=dialog] ${SEC_LINK}`)).first()
      if (!(await link.count())) return h.note('资讯条目没有关联证券链接，无法一步跳到相关股票')
      const title = newsTitle(await h.itemText(link))
      await h.click(link, '点击资讯里的相关股票')
      await h.shot('target')
      h.note(`落地页主体${title && (await h.textVisible(new RegExp(escapeRe(title)))) ? '能' : '不能'}看到这条资讯（「${title}」）`)
      if (panel && (await panel.isVisible().catch(() => false))) h.note('跳转后资讯面板仍盖在落地页上')
    },
  },
  {
    id: 'S5',
    title: '判断首页的仓位建议该不该信',
    phase: 'any',
    pass: '不离开首页就能看到回测与上线战绩，以及和基线的对比',
    async run(h) {
      await h.goto('#/today')
      const block = await h.find(POSITION, { timeout: 10000 })
      if (!block) return h.note('首页找不到仓位建议')
      await h.shot('position', { locator: block })
      const marked = await h.find(['[data-ux-block="track-record"]'], { timeout: 1000 })
      const nearby = await block.innerText().catch(() => '')
      h.note(`战绩条：${marked ? 'data-ux-block=track-record 可见' : TRACK_RECORD.test(nearby) ? '仓位区块里有战绩相关文字' : '仓位区块旁没有战绩与基线对比'}`)
      h.note(`仓位区块文字：${nearby.replace(/\s+/g, ' ').slice(0, 160)}`)
    },
  },
  {
    id: 'S6',
    title: '用一个选股方案找候选，并看这个方案过去的表现',
    phase: 'post',
    pass: '结果全部是名称加代码；方案卡片有战绩',
    async run(h) {
      await h.goto('#/screener')
      const preset = await h.find(PRESET, { timeout: 10000 })
      if (!preset) {
        h.note('找不到选股方案入口')
      } else {
        const cardText = await preset.innerText().catch(() => '')
        h.note(`第一个方案：「${cardText.replace(/\s+/g, ' ').slice(0, 60)}」，${TRACK_RECORD.test(cardText) ? '带战绩' : '没有战绩'}`)
        await h.click(preset, '点开第一个选股方案')
      }
      await h.shot('result')
      await h.check('选股结果')
      await h.shot('result-full', { fullPage: true })
      // 因子研究：现状是选股页的第二个 tab，V13 之后移到 #/research/factors。
      const tab = await h.find(['[data-ux-block="factor-research-tab"]', '[role=tab]:has-text("因子研究")'], { timeout: 3000 })
      if (tab) await h.click(tab, '切到因子研究')
      else await h.goto('#/research/factors')
      await h.page.waitForFunction(() => !/因子研究计算中/.test(document.body.innerText), null, { timeout: 120000 }).catch(() => h.note('因子研究 120 秒内没有算完'))
      await h.settle()
      await h.shot('factor-research')
      const conclusion = await h.find(['[data-ux-block="factor-conclusion"]'], { timeout: 3000 })
      h.note(conclusion ? `因子研究结论：${(await conclusion.innerText().catch(() => '')).replace(/\s+/g, ' ').slice(0, 120)}` : '因子研究没有一句话结论（数据不足时应显示缺什么、怎么补）')
      await h.check('因子研究')
    },
  },
  {
    id: 'S7',
    title: '全新部署，第一次打开',
    phase: 'any',
    pass: '不需要点任何同步按钮；5 分钟内首页核心区可用，其余区块显示进度而不是 0',
    fresh: true,
    allThemes: true, // 首次打开只有一次，同一次观察里截深浅两套
    async run(h) {
      if (!h.fresh) return h.note('S7 需要空库实例：设置 UX_FRESH=1 并指向临时实例后单独运行')
      const minutes = h.s7Minutes
      await h.goto('#/today')
      await h.shot('t0')
      if (await h.find(['[role=dialog]', 'dialog[open]'], { timeout: 2000 })) {
        h.note('首次打开弹出新手引导；按 Esc 关闭（不点其中任何同步按钮）')
        await h.page.keyboard.press('Escape')
      }
      const marks = [1, 3, minutes].filter((m, i, a) => m <= minutes && a.indexOf(m) === i)
      let ready = null
      const start = Date.now()
      for (const m of marks) {
        await h.page.waitForTimeout(Math.max(0, start + m * 60000 - Date.now()))
        await h.goto('#/today')
        const text = await h.page.locator('main').innerText().catch(() => '')
        const temp = /\d+(?:\.\d+)?\s*°/.test(text)
        const pos = /仓位[^\n]{0,12}?\d{1,3}\s*%/.test(text)
        h.note(`${m} 分钟：温度${temp ? '有值' : '无值'}、仓位${pos ? '有值' : '无值'}、初始化进度${/初始化|正在准备|进度/.test(text) ? '可见' : '不可见'}`)
        await h.shotThemes(`t${m}m`)
        if (temp && pos && ready == null) ready = m
      }
      await h.check(`首页（第 ${minutes} 分钟）`)
      h.note(ready == null ? `${minutes} 分钟内首页没有同时出现温度与仓位` : `第 ${ready} 分钟时首页已同时出现温度与仓位`)
    },
  },
  {
    id: 'S8',
    title: '某项数据坏了，发现并修好',
    phase: 'any',
    pass: '顶栏状态点变色；≤2 次点击完成一键修复',
    async run(h) {
      await h.goto('#/today')
      const dot = await h.find(HEALTH_DOT, { timeout: 5000 })
      if (dot) {
        h.note(`顶栏数据状态点：${(await dot.getAttribute('data-status')) || (await dot.getAttribute('aria-label')) || '可见'}`)
        await h.click(dot, '点开数据状态点')
        await h.shot('health-popover')
        await h.check('数据状态弹层')
        const fix = h.page.locator('[data-ux-block="health-fix"], button:has-text("修复"), button:has-text("补齐")').first()
        if (!(await fix.count())) return h.note('弹层里没有一键修复按钮')
        if (!h.allowWrite) return h.note('找到一键修复按钮（只读模式未点击；按 2 次点击计）')
        await h.click(fix, '点一键修复')
        await h.shot('after-fix')
        return
      }
      h.note('顶栏没有数据状态点；改走「系统 → 数据健康」')
      await h.goto('#/system/data')
      await h.shot('data-page')
      await h.check('数据健康页')
      await h.shot('data-full', { fullPage: true })
      h.note('现状至少需要 2 次导航点击才能看到问题，修复还要在页面里找对应按钮')
    },
  },
  {
    id: 'S9',
    title: '回测一个策略并读懂结论',
    phase: 'any',
    pass: '结果第一行是白话结论',
    async run(h) {
      await h.goto('#/strategy')
      const run = await h.find(RUN_BACKTEST, { timeout: 10000 })
      if (!run) return h.note('找不到运行回测按钮')
      await h.click(run, '点运行回测')
      await h.page.waitForFunction(() => !/计算中…/.test(document.body.innerText), null, { timeout: 120000 }).catch(() => h.note('回测 120 秒内没有算完'))
      await h.settle()
      const conclusion = await h.blockText('conclusion')
      h.note(conclusion == null ? '结果区没有 data-ux-block=conclusion 的白话结论' : `白话结论：${conclusion.slice(0, 120)}`)
      await h.shot('result')
      await h.check('回测结果')
      await h.shot('result-full', { fullPage: true })
    },
  },
  {
    id: 'S10',
    title: '在模拟盘按建议调仓并看风控占用',
    phase: 'post',
    pass: '下单有反馈；风控额度用进度条显示',
    async run(h) {
      await h.goto('#/portfolio')
      await h.shot('portfolio')
      await h.goto('#/sim')
      await h.shot('sim')
      const bars = await h.page.locator('[data-ux-block="risk-quota"], [role=progressbar], progress').count()
      h.note(`风控额度进度条：${bars ? `${bars} 个` : '没有'}`)
      await h.check('模拟盘')
      if (!h.allowWrite) h.note('只读模式：未执行下单步骤（UX_ALLOW_WRITE=1 时才会尝试“按建议调仓”）')
      else {
        const rebalance = await h.find(['[data-ux-block="rebalance"]', 'a:has-text("模拟盘调仓")', 'button:has-text("按建议调仓")'], { timeout: 5000 })
        if (!rebalance) return h.note('找不到“按建议调仓”入口')
        await h.click(rebalance, '按建议调仓')
        await h.shot('rebalance')
      }
    },
  },
]

function escapeRe(text) {
  return String(text).replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

// 资讯条目的标题片段：去掉开头的时间，取前 12 个字符用于在落地页上查找。
function newsTitle(text) {
  return String(text ?? '').replace(/^\s*\d{1,2}:\d{2}(?::\d{2})?\s*/, '').replace(/^[【\[]/, '').trim().slice(0, 12)
}
