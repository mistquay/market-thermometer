// 产品体验评审：场景 S1–S10（v3 V0）与 S11–S19（v4 P0）的操作脚本。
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
// v4 场景用到的定位与常量
const NAV_LINK = (label) => [`[data-ux-block="top-nav"] a:has-text("${label}")`, `nav[aria-label="一级导航"] a:has-text("${label}")`, `header a:has-text("${label}")`]
const CLOUD_ROOT = ['[data-ux-block="cloud"]', '[data-ux-block="cloud-map"]']
const AI_CITES = ':is([data-ux-block="ai-insight"]) :is([data-cite],[data-citation],[data-ux-block="ai-cite"],sup,button[aria-describedby])'
const AI_VERDICT = { cited: '带引用', rule: '规则摘要', unmarked: '未标注' }
const NL_SCREEN = '市值 100 亿以上、股息率 3% 以上、近 20 天没怎么跌的银行股'
const PALETTE_QUERIES = [
  { q: '通知阈值', expect: /通知|阈值/, want: '设置项，直达通知阈值那一行' },
  { q: '回测这只', expect: /回测/, want: '动作，回测当前个股' },
  { q: '问 AI 这只为什么跌', expect: /问\s*AI|AI/, want: '问 AI，带当前页面上下文打开抽屉' },
]

export const SCENARIOS = [
  {
    id: 'S1',
    dims: ['A', 'B', 'C', 'E', 'F'],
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
    dims: ['A', 'B', 'C', 'D', 'G'],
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
    dims: ['A', 'B', 'F', 'G'],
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
    dims: ['A', 'B', 'D'],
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
          if (await all.nth(i).locator(SEC_LINK).first().isVisible().catch(() => false)) {
            if (i > 0) h.note(`共 ${n} 条通知，选第 ${i + 1} 条带相关股票的通知`)
            toast = all.nth(i)
            break
          }
        }
        await h.shot('notification')
        const link = toast.locator(SEC_LINK).first()
        // 一行的紧凑通知（窄屏、首页右上角）不显示关联证券，点通知本身直达
        if (await link.isVisible().catch(() => false)) await h.click(link, '点击通知里的相关股票')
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
    dims: ['A', 'B', 'C', 'E'],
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
    dims: ['A', 'B', 'C', 'E', 'F'],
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
    dims: ['A', 'B', 'F'],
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
    dims: ['A', 'B', 'C', 'D'],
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
        if (!(await fix.count())) h.note('弹层里没有一键修复按钮')
        else if (!h.allowWrite) h.note('找到一键修复按钮（只读模式未点击；按 2 次点击计）')
        else {
          await h.click(fix, '点一键修复')
          await h.shot('after-fix')
        }
      } else {
        h.note('顶栏没有数据状态点；改走「系统 → 数据健康」')
      }
      // v4 P0：无论状态点是否存在，都打开数据健康页做一遍整页检查（当前任务日志里的英文错误串在这里，方案 11.4）。
      await h.goto('#/system/data')
      await h.page.waitForFunction(() => !/正在检查各项数据/.test(document.body.innerText), null, { timeout: 30000 }).catch(() => h.note('数据健康页 30 秒内没有检查完'))
      await h.settle()
      await h.shot('data-page')
      await h.check('数据健康页')
      await h.shot('data-full', { fullPage: true })
      if (!dot) h.note('现状至少需要 2 次导航点击才能看到问题，修复还要在页面里找对应按钮')
    },
  },
  {
    id: 'S9',
    dims: ['A', 'B', 'C', 'F'],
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
    dims: ['A', 'B', 'D', 'F'],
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
  // -------------------------------------------------------------------------
  // v4 场景 S11–S19（方案第 11.3 节）。新页面没上线时记“页面尚未上线”，不让场景失败；
  // AI 场景读 /api/ai/config 的 effectiveConfigured，没配模型时记“未配置模型”并按规则版验收。
  // -------------------------------------------------------------------------
  {
    id: 'S11',
    dims: ['A', 'B', 'F', 'G', 'H'],
    title: '打开云图，10 秒内说出今天钱往哪去、哪个行业拖累最大',
    phase: 'both',
    pass: '一屏不滚动；左栏有涨平跌、成交额与较昨日；能答出领涨 / 领跌一级行业及其涨跌',
    async run(h) {
      const root = await h.gotoFeature('#/cloud', CLOUD_ROOT, '云图一级页（P6）')
      const entry = await h.find(NAV_LINK('云图'), { timeout: 2000 })
      h.clue('H', entry ? '顶栏有“云图”一级入口（1 次点击可达）' : '顶栏没有“云图”一级入口')
      if (!root) return
      await h.shot('first-screen')
      const overflow = await h.page.evaluate(() => document.documentElement.scrollHeight - window.innerHeight)
      h.note(overflow > 8 ? `页面需要滚动（比视口高 ${overflow}px）` : '一屏不滚动')
      const side = (await h.blockText('cloud-sidebar')) ?? (await h.page.locator('main').innerText().catch(() => ''))
      h.note(`左栏涨平跌：${/涨\s*[\d,]+[\s\S]{0,12}平\s*[\d,]+[\s\S]{0,12}跌\s*[\d,]+/.test(side) ? '可见' : '不可见'}`)
      h.note(`成交额：${/成交[^\n]{0,10}?[\d.]+\s*(?:万亿|亿)/.test(side) ? '可见' : '不可见'}；较昨日：${/较昨日|放量|缩量/.test(side) ? '可见' : '不可见'}`)
      h.note(`刷新状态：${/最近刷新|每分钟|已收盘|定格/.test(side) ? '可见' : '不可见'}`)
      const leaders = await h.blockText('cloud-leaders')
      h.note(leaders ? `领涨 / 领跌：${leaders.slice(0, 120)}` : '没有 data-ux-block=cloud-leaders；评审者看截图里的一级行业标题行回答“钱往哪去、谁拖累最大”')
      await h.check('云图首屏', root)
    },
  },
  {
    id: 'S12',
    dims: ['A', 'B', 'D', 'G', 'H'],
    title: '在云图里看一只个股：悬停看日 K 和子行业排行，切换排序，固定浮窗，进看盘',
    phase: 'both',
    pass: '浮窗 ≤800ms 出现；S 切排序、Space 固定可用；Enter 或点击 1 次进看盘；浮窗内全部名称 + 代码',
    async run(h) {
      const root = await h.gotoFeature('#/cloud', CLOUD_ROOT, '云图一级页（P6）')
      if (!root) return
      const map = (await h.find(['[data-ux-block="cloud-map"]'], { timeout: 3000 })) ?? root
      const box = await map.boundingBox()
      const tile = h.page.locator('[data-ux-block="cloud-tile"]').first()
      const tip = h.page.locator('[data-ux-block="cloud-tooltip"]').first()
      const t0 = Date.now()
      // DOM 实现时悬停第一个个股格；canvas 实现时移到图的左上部（大市值行业通常在那里）。
      if (await tile.count()) await tile.hover()
      else if (box) await h.page.mouse.move(box.x + box.width * 0.25, box.y + box.height * 0.35, { steps: 4 })
      const shown = await tip.waitFor({ state: 'visible', timeout: 3000 }).then(() => true).catch(() => false)
      const ms = Date.now() - t0
      if (!shown) return h.note('悬停 3 秒内没有出现浮窗（data-ux-block=cloud-tooltip）')
      h.note(`悬停浮窗 ${ms}ms 出现（目标 ≤800ms；含脚本移动鼠标的开销）`)
      await h.shot('tooltip')
      await h.check('悬停浮窗', tip)
      const text = async () => (await tip.innerText().catch(() => '')).replace(/\s+/g, ' ').trim()
      h.note(`浮窗：日 K ${/日K|日 K|MA5|均线/.test(await text()) ? '可见' : '不可见'}；子行业 ${/子行业|所属/.test(await text()) ? '可见' : '不可见'}`)
      const sortBefore = (await tip.getAttribute('data-sort')) ?? (await text())
      await h.page.keyboard.press('s')
      await h.page.waitForTimeout(500)
      const sortAfter = (await tip.getAttribute('data-sort')) ?? (await text())
      h.note(`按 S 切排序：${sortBefore !== sortAfter ? '浮窗排行有变化' : '浮窗没有变化'}`)
      const pinnedText = await text()
      const pinnedLabel = (await tip.getAttribute('aria-label').catch(() => null)) ?? ''
      await h.page.keyboard.press('Space')
      await h.page.waitForTimeout(300)
      if (box) await h.page.mouse.move(box.x + box.width * 0.8, box.y + box.height * 0.8, { steps: 4 })
      await h.page.waitForTimeout(500)
      // v4 P17：优先读浮窗的 data-pinned 与证券名（浮窗里的日 K 异步加载，整段文字会变，只比文字会误判“没有固定”）。
      const pinnedAttr = await tip.getAttribute('data-pinned').catch(() => null)
      const label = async () => (await tip.getAttribute('aria-label').catch(() => null)) ?? ''
      const stillSame = (await tip.isVisible().catch(() => false)) && (pinnedAttr != null ? pinnedAttr === 'true' && (await label()) === pinnedLabel : (await text()) === pinnedText)
      h.note(`按 Space 固定后移开鼠标：浮窗${stillSame ? '保持不变（已固定）' : '跟着变了或消失（没有固定）'}`)
      await h.shot('pinned')
      await h.press('Enter', '进看盘')
      const landed = await h.page.evaluate(() => location.hash)
      const ok = /^#\/(watch|quote)\//.test(landed)
      h.note(ok ? `Enter 进看盘：${landed}` : `Enter 没有进看盘（当前 ${landed}）`)
      h.clue('D', ok ? '悬停 → Enter 1 步进看盘' : '没能 1 步进看盘')
    },
  },
  {
    id: 'S13',
    dims: ['A', 'C', 'H'],
    title: '新用户 10 分钟上手',
    phase: 'any',
    pass: '上手清单可见；按清单走完 5 项不迷路；每个首页面板都有 ⓘ 且说清“怎么帮你买卖”',
    async run(h) {
      await h.goto('#/today')
      await h.shot('first-screen')
      const list = await h.find(['[data-ux-block="onboarding"]', '[aria-label*="上手"]', 'section:has-text("上手清单")'], { timeout: 3000 })
      if (!list) h.markStatus('not-live', '上手清单（P14）：首页没有找到')
      else {
        const text = (await list.innerText().catch(() => '')).replace(/\s+/g, ' ')
        const progress = text.match(/(\d+)\s*\/\s*(\d+)/)
        h.note(`上手清单：${progress ? `进度 ${progress[1]}/${progress[2]}` : '没有进度'}；${text.slice(0, 120)}`)
        await h.shot('onboarding', { locator: list })
      }
      const result = await h.check('首页整页')
      const help = result.help
      h.clue('H', help.status === 'not-wired' ? '首页还没有接入就地帮助（没有任何 data-help-key）'
        : `首页面板帮助条目 ${help.covered}/${help.total}${help.missing.length ? `，缺：${help.missing.join('、')}` : ''}`)
      const trigger = h.page.locator('main button[data-help-key], main [data-help-key] button[aria-label*="帮助"], main [data-help-key] button[aria-label*="说明"], main [data-help-key] button[aria-label*="什么"]').first()
      if (!(await trigger.count())) {
        if (help.status === 'not-wired') h.markStatus('not-live', '就地帮助 ⓘ（P3 组件，各页面包挂载）：首页没有 data-help-key')
      } else {
        await h.click(trigger, '点开第一个面板的 ⓘ')
        // P3：ⓘ 按钮的 aria-controls 指向它的浮层（role=dialog）。
        const popId = await trigger.getAttribute('aria-controls').catch(() => null)
        const pop = await h.find([...(popId ? [`[id="${popId}"]`] : []), '[data-ux-block="help-tip"]', '[role=dialog]:not(dialog[aria-label="投研命令面板"])', '[role=tooltip]'], { timeout: 2000 })
        const text = pop ? (await pop.innerText().catch(() => '')).replace(/\s+/g, ' ') : ''
        h.note(pop ? `ⓘ 内容：${/怎么帮你买卖|帮你买卖|怎么用/.test(text) ? '有' : '没有'}“怎么帮你买卖”；${text.slice(0, 100)}` : 'ⓘ 点开后没有浮层')
        if (pop) await h.shot('help-tip')
        await h.page.keyboard.press('Escape')
      }
      const pageHelp = await h.find(['[data-page-help]', '[data-ux-block="page-help"]', 'main button:has-text("这页怎么用")'], { timeout: 1000 })
      h.note(`页面标题旁“这页怎么用”：${pageHelp ? '有' : '没有'}`)
    },
  },
  {
    id: 'S14',
    dims: ['A', 'C', 'D', 'H'],
    title: '改两个设置：关掉一个资讯源、把“行业”资讯阈值改为“≥重要”',
    phase: 'any',
    pass: '每项 ≤3 次点击；不需要找“保存”；有撤销；刷新后仍生效；操作记录是白话',
    async run(h) {
      await h.goto('#/today')
      // 从顶栏进入设置：系统菜单 → 系统设置。
      const sys = await h.find(['[data-ux-block="nav-settings"]', 'header button[aria-label^="系统"]', 'header a[href*="system/settings"]'], { timeout: 3000 })
      if (sys) {
        await h.click(sys, '点顶栏“系统”')
        const item = await h.find(['[role=menuitem]:has-text("系统设置")', 'a[href*="system/settings"]'], { timeout: 2000 })
        if (item && !/system\/settings/.test(await h.page.evaluate(() => location.hash))) await h.click(item, '点“系统设置”')
      } else {
        h.note('顶栏找不到系统设置入口，直接打开设置页')
        await h.goto('#/system/settings')
      }
      const entryClicks = h.clicks
      const tabs = h.page.locator('[data-ux-block="settings-group"]')
      const n = await tabs.count()
      const groups = []
      for (let i = 0; i < n; i++) {
        const tab = tabs.nth(i)
        const label = (await tab.innerText().catch(() => '')).replace(/\s+/g, ' ').trim() || `分组 ${i + 1}`
        const selected = (await tab.getAttribute('aria-selected')) === 'true' || (await tab.getAttribute('aria-pressed')) === 'true'
        if (!selected) await h.click(tab, `切到设置分组「${label}」`)
        const text = await h.page.locator('main').innerText().catch(() => '')
        await h.shot(`group-${i + 1}`)
        const result = await h.check(`设置 · ${label}`, undefined, { settingsGroup: label })
        groups.push({ label, saves: result.saveButtons, source: /新闻源|资讯源/.test(text), threshold: /行业/.test(text) && /重要|阈值|级别/.test(text) })
      }
      if (!n) h.note('设置页没有分组标记（data-ux-block=settings-group）')
      h.note(`各分组“保存”按钮：${groups.map((g) => `${g.label} ${g.saves}`).join('，') || '—'}（目标每组 ≤1，开关与选项改了即生效）`)
      for (const [what, key] of [['关掉一个资讯源', 'source'], ['“行业”资讯阈值', 'threshold']]) {
        const g = groups.find((x) => x[key])
        if (!g) { h.note(`${what}：设置页里没找到`); continue }
        // 进入设置的点击 + 切分组 1 次（默认分组为 0）+ 改控件 1 次 + 需要保存时再 1 次。
        const tabClick = groups.indexOf(g) === 0 ? 0 : 1
        const total = entryClicks + tabClick + 1 + (g.saves > 0 ? 1 : 0)
        h.note(`${what}：在「${g.label}」，估计 ${total} 次点击${g.saves > 0 ? '（含 1 次“保存”）' : ''}`)
        h.clue('D', `${what} ${total} 次点击（目标 ≤3）`)
      }
      if (!h.allowWrite) {
        h.note('只读模式：未改设置，撤销与刷新后生效未验证（UX_ALLOW_WRITE=1 时在临时实例上验证）')
        return
      }
      // v4 P17：上面逐个分组走完停在最后一个分组，先回到资讯源所在分组；P7 起每个来源一行（data-setting-key="news.sources.<来源>"）。
      await h.goto('#/system/settings?tab=data')
      const firstSource = await h.find(['[data-setting-key^="news.sources."] [role=switch][aria-checked="true"]'], { timeout: 3000 })
      const sourceKey = firstSource ? await firstSource.evaluate((el) => el.closest('[data-setting-key]')?.getAttribute('data-setting-key') ?? '') : ''
      const SOURCE_SWITCH = [
        ...(sourceKey ? [`[data-setting-key="${sourceKey}"] [role=switch]`] : []),
        '[data-setting-key]:has-text("资讯源") [role=switch]', '[data-setting-key]:has-text("新闻源") [role=switch]', '[data-ux-block="setting-row"]:has-text("资讯源") [role=switch]',
      ]
      const sw = await h.find(SOURCE_SWITCH, { timeout: 2000 })
      if (!sw) return h.note('没有找到资讯源开关（P7 的设置行与开关尚未上线）')
      const before = await sw.getAttribute('aria-checked')
      await h.click(sw, `关掉一个资讯源${sourceKey ? `（${sourceKey}）` : ''}`)
      const undo = await h.find(['[data-ux-block="undo"]', 'button:has-text("撤销")'], { timeout: 3000 })
      h.note(`改完后撤销入口：${undo ? '有' : '没有'}`)
      await h.page.waitForTimeout(6000) // 等 5 秒撤销窗口过去，改动才算落定
      await h.page.reload({ waitUntil: 'domcontentloaded' })
      await h.settle()
      const again = await h.find(SOURCE_SWITCH, { timeout: 5000 })
      const after = again ? await again.getAttribute('aria-checked') : null
      h.note(`刷新后：${after != null && after !== before ? '仍生效' : '没有生效或找不到开关'}`)
      if (again && after !== before) await again.click() // 还原
    },
  },
  {
    id: 'S15',
    dims: ['A', 'B', 'C', 'I'],
    title: '用一句话选股：“市值 100 亿以上、股息率 3% 以上、近 20 天没怎么跌的银行股”',
    phase: 'post',
    pass: '生成的条件片与原话一致、可删改；不支持的说法有提示；结果全部名称 + 代码；没配模型时规则解析仍能处理这句',
    async run(h) {
      await h.goto('#/screener')
      const input = await h.find(['[data-ux-block="nl-screener"] textarea', '[data-ux-block="nl-screener"] input', 'main textarea[placeholder*="一句话"]', 'main input[placeholder*="一句话"]'], { timeout: 3000 })
      if (!input) {
        h.markStatus('not-live', '一句话选股（P11）：选股页没有一句话输入框')
        await h.shot('screener')
        return
      }
      const ai = await h.apiJSON('/api/ai/config')
      if (ai && ai.effectiveConfigured !== true) h.markStatus('no-model', '未配置模型：按规则解析验收')
      await input.fill(NL_SCREEN)
      await h.press('Enter', '提交一句话选股')
      await h.page.waitForTimeout(1500)
      await h.settle()
      const chips = (await h.page.locator('[data-ux-block="condition-chip"]').allInnerTexts().catch(() => [])).map((t) => t.replace(/\s+/g, ' ').trim())
      h.note(`条件片：${chips.join(' | ') || '没有'}`)
      for (const [label, re] of [['市值 ≥100 亿', /市值/], ['股息率 ≥3%', /股息/], ['近 20 天', /20\s*(?:天|日)/], ['银行', /银行/]]) {
        h.note(`${label}：${chips.some((c) => re.test(c)) ? '已转成条件' : '没有对应条件'}`)
      }
      const hint = await h.find(['[data-ux-block="nl-unsupported"]'], { timeout: 1000 })
      h.note(`不支持说法的提示：${hint ? (await hint.innerText()).replace(/\s+/g, ' ').slice(0, 80) : '没有（这句全部支持时可以没有）'}`)
      await h.shot('result')
      await h.check('一句话选股结果')
    },
  },
  {
    id: 'S16',
    dims: ['A', 'B', 'E', 'I'],
    title: '核对 AI 解读：首页今日一句话、个股“今天发生了什么”、一条资讯摘要',
    phase: 'both',
    pass: '维度 I ≥4；方向判断旁有战绩或“尚无战绩”；关闭 AI 后三处都显示规则摘要',
    async run(h) {
      const ai = await h.apiJSON('/api/ai/config')
      const configured = ai?.effectiveConfigured === true
      if (!configured) h.markStatus('no-model', '实例未配置模型：三处应显示“规则摘要”，不是空白或报错')
      const places = [
        { label: '首页今日一句话', hash: '#/today' },
        { label: '个股“今天发生了什么”', hash: `#/quote/stock/${h.code}` },
        { label: '资讯摘要', hash: '#/news', item: true },
      ]
      let cardsSeen = 0
      let hovered = 0
      for (const place of places) {
        await h.goto(place.hash)
        if (place.item) {
          const item = await h.find(['[data-ux-block="news-item"]'], { timeout: 8000 })
          if (item) await h.click(item, '点开第一条资讯')
        }
        const result = await h.check(place.label)
        await h.shot(`ai-${places.indexOf(place) + 1}`)
        const cards = result.aiCards
        if (!cards.length) {
          h.markStatus('not-live', `${place.label}：页面上没有 AI 卡片（对应页面包尚未接入）`)
          continue
        }
        cardsSeen += cards.length
        h.note(`${place.label}：AI 卡片 ${cards.length} 张（${cards.map((c) => AI_VERDICT[c.verdict]).join('、')}）`)
        const cites = h.page.locator(AI_CITES)
        const count = Math.min(3, await cites.count())
        for (let i = 0; i < count; i++) {
          const cite = cites.nth(i)
          await cite.scrollIntoViewIfNeeded().catch(() => {})
          await cite.hover().catch(() => {})
          await h.page.waitForTimeout(400)
          // P2：引用按钮的 aria-describedby 指向它自己的 role=tooltip；没有时取可见的 tooltip 或 title。
          const tipId = await cite.getAttribute('aria-describedby')
          const tip = tipId ? h.page.locator(`[id="${tipId}"]`) : h.page.locator('[role=tooltip]:visible').first()
          const tipText = (await tip.isVisible().catch(() => false)) ? await tip.innerText() : (await cite.getAttribute('title')) ?? ''
          h.note(`引用 ${i + 1}「${(await cite.innerText().catch(() => '')).trim().slice(0, 20)}」悬停：${tipText.replace(/\s+/g, ' ').slice(0, 80) || '没有原值与来源'}`)
          if (tipText) hovered += 1
        }
        const texts = cards.map((c) => c.text).join(' ')
        if (/利好|利空|偏多|偏空|看多|看空/.test(texts)) h.note(`方向判断旁：${/战绩|尚无战绩|命中率/.test(texts) ? '有战绩或“尚无战绩”' : '没有战绩'}`)
        if (count) await h.shot(`ai-${places.indexOf(place) + 1}-cites`)
      }
      h.clue('I', cardsSeen ? `${cardsSeen} 张 AI 卡片，${hovered} 个引用悬停能看到原值与来源` : '三处都没有 AI 卡片')
    },
  },
  {
    id: 'S17',
    dims: ['A', 'B', 'D', 'H'],
    title: '看加密和 Polymarket',
    phase: 'any',
    pass: '顶栏 1 次点击到“加密与预测”；Polymarket 不是空页（有事件列表，或写清缺什么并能一键补）',
    async run(h) {
      await h.goto('#/today')
      let entry = await h.find(NAV_LINK('加密与预测'), { timeout: 3000 })
      if (!entry) {
        // P5：宽度不到 1440 时“加密与预测”折进“更多 ▾”（data-ux-block=top-nav-more）。
        const more = await h.find(['[data-ux-block="top-nav-more"] button', 'nav[aria-label="一级导航"] button:has-text("更多")'], { timeout: 1000 })
        if (more) {
          await h.click(more, '点顶栏“更多 ▾”')
          entry = await h.find(['[role=menu] a[href*="#/markets/"]', '[role=menuitem]:has-text("加密")'], { timeout: 2000 })
        }
      }
      if (entry) {
        await h.click(entry, '点顶栏“加密与预测”')
        h.clue('H', `顶栏 ${h.clicks} 次点击到“加密与预测”`)
        await h.shot('markets')
        await h.check('加密与预测落地页')
      } else {
        h.markStatus('not-live', '顶栏“加密与预测”一级入口（P5）')
        h.clue('H', '顶栏没有“加密与预测”；现状在“研究 ▾”菜单里（2 次点击）')
      }
      const tab = entry ? await h.find(['[role=tab]:has-text("Polymarket")', 'main a:has-text("Polymarket")'], { timeout: 2000 }) : null
      if (tab) await h.click(tab, '切到 Polymarket')
      else await h.goto(entry ? '#/markets/predict' : '#/research/predict')
      await h.shot('predict')
      const text = await h.page.locator('main').innerText().catch(() => '')
      const events = await h.page.locator('[data-ux-block="predict-event"], [data-ux-block="predict-events"] li').count()
      if (events) h.note(`Polymarket 事件 ${events} 条`)
      else if (/插件商店|一键安装|尚未安装或启用/.test(text)) {
        const plugins = await h.apiJSON('/api/plugins')
        const count = (x) => (Array.isArray(x) ? x.length : 0)
        h.note(`Polymarket 页让用户去插件商店安装；插件页现有插件 ${count(plugins?.items)} 个、插件源 ${count(plugins?.sources)} 个${count(plugins?.items) ? '' : '（死路）'}`)
      } else h.note(`没有事件列表；页面写的是：${text.replace(/\s+/g, ' ').slice(0, 100)}`)
      await h.check('Polymarket 页')
    },
  },
  {
    id: 'S18',
    dims: ['A', 'G'],
    title: '性能',
    phase: 'any',
    pass: 'tools/ux-review/perf.mjs 达到方案 10.4 的目标值（5 轮中位数与 P75）',
    async run(h) {
      h.note('完整口径用 perf.mjs（公网域名、已登录，冷 / 热各 5 轮，中位数与 P75，TLS 握手）；这里只记单次导航的请求数作线索')
      for (const hash of ['#/today', `#/quote/stock/${h.code}`]) {
        await h.page.goto('about:blank') // 每页都整页加载，DOMContentLoaded 与外壳请求才是这一页的
        await h.goto(hash)
        const nav = await h.page.evaluate(() => {
          const e = performance.getEntriesByType('navigation')[0]
          return e ? { dcl: Math.round(e.domContentLoadedEventEnd), proto: e.nextHopProtocol } : null
        })
        const req = h.requests[h.requests.length - 1]
        h.note(`${hash}：DOMContentLoaded ${nav?.dcl ?? '—'}ms（${nav?.proto || '—'}）；外壳请求 ${req?.shell ?? '—'}、API ${req?.api ?? '—'}、长连接 ${req?.stream ?? '—'}`)
      }
      if (h.perf) {
        for (const t of h.perf) h.note(`${t.pass ? '达标' : '未达标'}：${t.text}`)
      } else h.note('没有提供 perf.mjs 结果（UX_PERF_JSON），S18 以 perf 报告为准')
    },
  },
  {
    id: 'S19',
    dims: ['A', 'D', 'H'],
    title: '用 ⌘K 找功能：“通知阈值”“回测这只”“问 AI 这只为什么跌”',
    phase: 'any',
    pass: '每项 1 次搜索命中，回车直达或执行',
    async run(h) {
      const home = `#/quote/stock/${h.code}`
      let hits = 0
      for (const [i, item] of PALETTE_QUERIES.entries()) {
        await h.goto(home)
        const PALETTE = ['dialog[aria-label="投研命令面板"] [role=combobox]', '[role=dialog] [role=combobox]', 'dialog[open] input']
        await h.page.keyboard.press('Control+k')
        let input = await h.find(PALETTE, { timeout: 4000 })
        if (!input) { // 命令面板是懒加载分块，第一次按可能还没挂上监听，再按一次
          await h.page.keyboard.press('Control+k')
          input = await h.find(PALETTE, { timeout: 4000 })
        }
        if (!input) { h.note('Ctrl+K 没有打开命令面板'); break }
        // 结果只在命令面板里找：看盘页左栏自选也是 role=option。
        // has 里要用相对定位器：input 本身是从页面起算、以 dialog 开头的选择器，放进 has 永远匹配不到（v4 P13 修正）。
        const dialog = h.page.locator('dialog[open], [role=dialog]').filter({ has: h.page.locator('[role=combobox]') }).first()
        await input.fill(item.q)
        // 等搜索结束（有防抖与远程拼音查询）：不再显示“正在搜索…”，且有结果或“暂无匹配结果”，最多 8 秒。
        await dialog.evaluate((root) => new Promise((done) => {
          const t0 = Date.now()
          const tick = () => {
            const text = root.innerText
            if ((!/正在搜索/.test(text) && (root.querySelector('[role=option]') || /暂无匹配结果/.test(text))) || Date.now() - t0 > 8000) done()
            else setTimeout(tick, 150)
          }
          tick()
        })).catch(() => {})
        await h.page.waitForTimeout(300)
        const options = (await dialog.locator('[role=option]').allInnerTexts().catch(() => [])).map((t) => t.replace(/\s+/g, ' ').trim())
        const top = options[0] ?? ''
        const hit = item.expect.test(top)
        if (hit) hits += 1
        h.note(`⌘K「${item.q}」（期望：${item.want}）：首条「${top.slice(0, 40) || '暂无匹配结果'}」${hit ? '命中' : '未命中'}${options.length > 1 ? `；其后：${options.slice(1, 3).map((o) => o.slice(0, 20)).join(' / ')}` : ''}`)
        await h.shot(`palette-${i + 1}`)
        if (!hit) { await h.page.keyboard.press('Escape'); continue }
        await h.press('Enter', `执行「${top.slice(0, 20)}」`)
        const drawer = await h.find(['[data-ux-block="ai-drawer"]', 'aside[aria-label*="AI"]', '[role=dialog][aria-label*="AI"]'], { timeout: 1500 })
        h.note(`回车后：${await h.page.evaluate(() => location.hash)}${drawer ? '，AI 抽屉已打开' : ''}`)
        await h.shot(`palette-${i + 1}-after`)
      }
      h.clue('H', `${hits}/${PALETTE_QUERIES.length} 项 1 次搜索命中`)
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
