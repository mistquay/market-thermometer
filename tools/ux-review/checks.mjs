// V0 产品体验评审：自动检查的纯函数（不依赖 playwright 与 DOM）。
// 浏览器端（extract.mjs）只负责把页面上的表格、列表、标题和首屏区块提取成纯数据，
// 判定逻辑全部放在这里，由 web/src/uxReviewChecks.test.mjs 在 CI 中覆盖。
// 规则口径见 docs/ux-review/README.md 第 5 节。

// ---------------------------------------------------------------------------
// 裸代码：表格或列表行里出现 6 位证券代码，但同一处没有中文名称。
// ---------------------------------------------------------------------------

// 6 位代码：前后不能紧挨数字、小数点、冒号、斜杠、连字符、逗号或百分号（排除 338812.00、19.81/338812、日期与时间）。
// 允许 sh/sz/bj 前缀与 .SH/.SZ/.BJ 后缀。
export const CODE_SOURCE = String.raw`(?<![\d.:/\-,%A-Za-z])(?:sh|sz|bj|SH|SZ|BJ)?([0-9]{6})(?:\.(?:SH|SZ|BJ|sh|sz|bj))?(?![\d.:/\-,%])`

// A 股、场内基金、北交所与常见指数的首位：0/1/2/3/4/5/6/8/9 都可能出现，7 开头的 6 位数在 A 股不是证券代码。
const VALID_FIRST_DIGIT = /^[012345689]/

export function findCodes(text) {
  const out = []
  const re = new RegExp(CODE_SOURCE, 'g')
  let m
  while ((m = re.exec(String(text ?? ''))) !== null) {
    if (VALID_FIRST_DIGIT.test(m[1])) out.push(m[1])
  }
  return out
}

// 不算“名称”的中文词：证券类别、操作按钮、列名和状态词。
const NOT_NAME_WORDS = [
  '场外基金', '场内基金', '可转债', '股票', '指数', '基金', '债券', '港股', '美股',
  '加入自选', '取消自选', '自选', '持仓', '查看', '详情', '看盘', '模拟盘', '带入', '删除', '移除', '添加', '分时', '日线', 'K线', 'K 线',
  '名称', '代码', '简称', '证券', '标的', '品种', '同步中', '待同步',
]

/** 名称是否同步中（V1 约定的“代码（名称同步中）”过渡态）。 */
export function isPendingName(text) {
  return /名称\s*(?:同步|待同步|获取|补齐)中|名称待同步/.test(String(text ?? ''))
}

/** 去掉代码、类别词与操作词后，是否还有至少 2 个连续汉字（视为证券名称）。 */
export function hasNameToken(text, code = '') {
  let s = String(text ?? '')
  if (code) s = s.split(code).join(' ')
  for (const word of NOT_NAME_WORDS) s = s.split(word).join(' ')
  // 至少 2 个连续汉字；或 300ETF、500LOF 这类字母数字组成的基金简称。
  return /\p{Script=Han}{2,}/u.test(s) || /(?<![A-Za-z])\d{0,4}(?:ETF|LOF|REITs?)(?![A-Za-z])/i.test(s)
}

/**
 * 判定一次代码出现是否“裸代码”。
 * occurrence: { code, context, nameCells? }
 *   context   代码所在单元格（或列表里代码所在的最小元素及其父级短文本）
 *   nameCells 同一行中表头为“名称/简称/证券/股票…”的单元格文本（可为空）
 * 返回 'named' | 'pending' | 'bare'。
 */
export function classifyCodeOccurrence({ code, context, nameCells = [] }) {
  const texts = [context, ...nameCells]
  if (texts.some((text) => hasNameToken(text, code))) return 'named'
  if (texts.some(isPendingName)) return 'pending'
  return 'bare'
}

/** 汇总：输入 extract 得到的 occurrences，输出裸代码与名称同步中的明细（同一 where+code 去重）。 */
export function findBareCodes(occurrences) {
  const bare = []
  const pending = []
  const seen = new Set()
  for (const occ of occurrences ?? []) {
    const key = `${occ.where ?? ''}|${occ.code}`
    if (seen.has(key)) continue
    const verdict = classifyCodeOccurrence(occ)
    if (verdict === 'named') continue
    seen.add(key)
    const item = { where: occ.where ?? '', code: occ.code, sample: truncate(occ.rowText ?? occ.context, 80) }
    ;(verdict === 'bare' ? bare : pending).push(item)
  }
  return { bare, pending }
}

// ---------------------------------------------------------------------------
// 0 墙：一个表格里超过 50% 的数值单元格是 0、0.0%、0.000、0/0 或“—”。
// ---------------------------------------------------------------------------

const PLACEHOLDER = /^(?:—|－|-|--|–|——|N\/A|n\/a|NaN|暂无|无数据)$/
// 复合单元格里的标签：Q1…Q5、1M:…12M:、5日:、20D 等，先去掉再取数字。
const CELL_LABEL = /(?:\bQ\d{1,2}\b|\b\d{1,3}[MDWY]\b|\d{1,3}(?:日|月|周|年))\s*[:：]?/g
const NUMBER = /[+\-−]?\d+(?:,\d{3})*(?:\.\d+)?/g
const UNIT = /[%‰亿万元手股倍次只天个bpBP×x°]|bp/g
const DATE_OR_TIME = /\d{4}-\d{1,2}-\d{1,2}|\d{4}\/\d{1,2}\/\d{1,2}|\b\d{1,2}:\d{2}(?::\d{2})?\b/

/**
 * 单元格分类：'zero'（数值 0，如 0、0.0%、0.000、0/0）、'placeholder'（“—”“暂无”等占位符）、
 * 'number'（非零数值）、'text'（文字、日期、时间、证券代码，不是数值单元格）。
 */
export function classifyCell(raw) {
  const text = String(raw ?? '').replace(/\s+/g, ' ').trim()
  if (!text) return 'text'
  if (PLACEHOLDER.test(text)) return 'placeholder'
  if (DATE_OR_TIME.test(text)) return 'text'
  const stripped = text.replace(CELL_LABEL, ' ')
  const numbers = stripped.match(NUMBER)
  if (!numbers) return 'text'
  // 去掉数字、单位与分隔符后还剩文字，说明是文本单元格（名称、说明等）。
  const rest = stripped.replace(NUMBER, ' ').replace(UNIT, ' ').replace(/[\s/·,，()（）~～:：|+\-−—]/g, '')
  if (rest.length > 0) return 'text'
  // 单独一个 6 位整数多半是证券代码，不算数值。
  if (numbers.length === 1 && /^\d{6}$/.test(numbers[0])) return 'text'
  return numbers.every((n) => Number(n.replace(/[,+]/g, '').replace('−', '-')) === 0) ? 'zero' : 'number'
}

/**
 * table: { where, rows: [[{ text, header }]] }
 * 返回 { where, numericCells, zeroCells, ratio, isWall, zeroRows }。
 * - 行表头（th）不计入。
 * - 按列判断：一列里只要有文字单元格（名称、来源、日期等），这一列就是文字列，其中的“—”不计入；
 *   只有数值与占位符的列才计入，因此整列都是“—”的数值表（如 ETF 热度）仍会被判为 0 墙。
 * - 数值单元格少于 minCells 的小表不判墙。
 * - zeroRows：至少 3 个数值单元格且全部为 0 或“—”的行数（如回测对比表里整行为 0 的策略）。
 */
export function zeroWallStats(table, { minCells = 6, threshold = 0.5 } = {}) {
  const rows = (table?.rows ?? []).map((row) => row.map((cell) => (cell.header ? 'header' : classifyCell(cell.text))))
  const textColumns = new Set()
  for (const row of rows) row.forEach((kind, i) => { if (kind === 'text') textColumns.add(i) })
  let numericCells = 0
  let zeroCells = 0
  let zeroRows = 0
  for (const row of rows) {
    let rowNumeric = 0
    let rowZero = 0
    row.forEach((kind, i) => {
      if (kind === 'header' || kind === 'text' || textColumns.has(i)) return
      rowNumeric += 1
      if (kind !== 'number') rowZero += 1
    })
    numericCells += rowNumeric
    zeroCells += rowZero
    if (rowNumeric >= 3 && rowZero === rowNumeric) zeroRows += 1
  }
  const ratio = numericCells ? zeroCells / numericCells : 0
  return { where: table?.where ?? '', numericCells, zeroCells, ratio: Math.round(ratio * 1000) / 1000, isWall: numericCells >= minCells && ratio > threshold, zeroRows }
}

export function findZeroWalls(tables, options) {
  return (tables ?? []).map((table) => zeroWallStats(table, options)).filter((stats) => stats.isWall)
}

/** 不构成 0 墙、但有整行为 0 的表格（P2，提示“这一行是真 0 还是缺数据”）。 */
export function findZeroRows(tables, options) {
  return (tables ?? []).map((table) => zeroWallStats(table, options)).filter((stats) => !stats.isWall && stats.zeroRows > 0)
}

// ---------------------------------------------------------------------------
// 原始错误串：页面可见文本里出现程序内部的错误或空值。
// ---------------------------------------------------------------------------

export const RAW_ERROR_PATTERNS = [
  { key: 'undefined', re: /(?<![A-Za-z_])undefined(?![A-Za-z_])/g },
  { key: 'NaN', re: /(?<![A-Za-z_])NaN(?![A-Za-z_])/g },
  { key: '[object Object]', re: /\[object Object\]/g },
  { key: 'context deadline exceeded', re: /context deadline exceeded/gi },
  { key: 'context canceled', re: /context canceled/gi },
  { key: 'i/o timeout', re: /i\/o timeout/gi },
  { key: 'connection refused', re: /connection refused/gi },
  { key: 'connection reset', re: /connection reset by peer/gi },
  { key: 'no such host', re: /no such host/gi },
  { key: 'unexpected EOF', re: /unexpected EOF/g },
  { key: 'panic', re: /\bpanic:/g },
  { key: 'Infinity', re: /(?<![A-Za-z_])-?Infinity(?![A-Za-z_])/g },
]

export function findRawErrors(text) {
  const source = String(text ?? '')
  const hits = []
  for (const { key, re } of RAW_ERROR_PATTERNS) {
    re.lastIndex = 0
    let m
    while ((m = re.exec(source)) !== null) {
      const start = Math.max(0, m.index - 24)
      const end = Math.min(source.length, m.index + m[0].length + 24)
      hits.push({ key, snippet: source.slice(start, end).replace(/\s+/g, ' ').trim() })
      if (hits.filter((hit) => hit.key === key).length >= 5) break
    }
  }
  return hits
}

// ---------------------------------------------------------------------------
// 首屏四块：首页 1440×900 不滚动时，市场带、我的今天、仓位建议、数据状态是否同时可见。
// ---------------------------------------------------------------------------

export const FIRST_SCREEN_BLOCKS = [
  { key: 'market-strip', label: '市场带' },
  { key: 'my-day', label: '我的今天' },
  { key: 'position', label: '仓位建议' },
  { key: 'data-status', label: '数据状态' },
]

/**
 * blocks: { [key]: { found, top, bottom, via } }，top/bottom 为滚动到顶部时相对视口的像素位置。
 * 区块顶部必须落在视口内（至少露出 24px）才算“首屏可见”。
 */
export function evaluateFirstScreen(blocks, viewportHeight) {
  const items = FIRST_SCREEN_BLOCKS.map(({ key, label }) => {
    const block = blocks?.[key]
    const visible = !!block?.found && block.top < viewportHeight - 24 && block.bottom > 0
    return { key, label, found: !!block?.found, visible, via: block?.via ?? '', top: block?.top ?? null }
  })
  return { pass: items.every((item) => item.visible), missing: items.filter((item) => !item.visible).map((item) => item.label), items }
}

// ---------------------------------------------------------------------------
// 时间与时段（一律按北京时间；开发机时区可能不是东八区）
// ---------------------------------------------------------------------------
export function shanghaiParts(date = new Date()) {
  const parts = Object.fromEntries(new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', weekday: 'short', hourCycle: 'h23',
  }).formatToParts(date).map((p) => [p.type, p.value]))
  return parts
}
export function shanghaiStamp(date = new Date()) {
  const p = shanghaiParts(date)
  return `${p.year}${p.month}${p.day}-${p.hour}${p.minute}`
}
export function marketPhase(date = new Date()) {
  const p = shanghaiParts(date)
  if (p.weekday === 'Sat' || p.weekday === 'Sun') return 'closed'
  const hm = Number(p.hour) * 60 + Number(p.minute)
  if (hm < 9 * 60 + 15) return 'pre'
  if (hm < 11 * 60 + 30 || (hm >= 13 * 60 && hm < 15 * 60)) return 'intraday'
  if (hm < 13 * 60) return 'midday'
  return 'post'
}

// ---------------------------------------------------------------------------
// 汇总一页的自动检查结果。
// ---------------------------------------------------------------------------

/** snapshot: extract.mjs 的 extractPage 输出。 */
export function runPageChecks(snapshot, options = {}) {
  const { bare, pending } = findBareCodes(snapshot?.codeOccurrences)
  const zeroWalls = findZeroWalls(snapshot?.tables, options.zeroWall)
  const zeroRows = findZeroRows(snapshot?.tables, options.zeroWall)
  const rawErrors = findRawErrors(snapshot?.visibleText)
  return { bareCodes: bare, pendingNames: pending, zeroWalls, zeroRows, rawErrors }
}

/** 自动检查发现对应的问题级别（README 第 5 节）。 */
export function autoFindingSeverity(kind) {
  return { rawError: 'P1', bareCode: 'P1', zeroWall: 'P1', firstScreen: 'P0', pendingName: 'P2', zeroRow: 'P2' }[kind] ?? 'P2'
}

function truncate(text, max) {
  const s = String(text ?? '').replace(/\s+/g, ' ').trim()
  return s.length > max ? `${s.slice(0, max - 1)}…` : s
}
