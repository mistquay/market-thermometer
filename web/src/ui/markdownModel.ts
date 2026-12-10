// P10-C1：轻量安全 Markdown 解析器。只产出结构化 AST，由 SafeMarkdown.tsx 映射为 React 节点（文本一律作为
// React 子节点转义输出，全程不使用 dangerouslySetInnerHTML）。原始 HTML 不解析、原样当文本显示；
// 链接只放行 http/https 绝对地址，其余协议（javascript:/data:/vbscript:/相对路径等）降级为纯文本。
// 支持：标题、无序/有序列表、粗体、行内代码、代码块、简易表格、引用、分隔线、裸 http(s) 链接。

// 显式写 .ts 扩展名：node --test 直接加载本模块时需要真实路径；tsc 的 rewriteRelativeImportExtensions 会在产出时改写为 .js。
import { safeHref } from '../researchExtView.ts'

export { safeHref }

export type MdInline =
  | { type: 'text'; text: string }
  | { type: 'code'; text: string }
  | { type: 'strong'; children: MdInline[] }
  | { type: 'link'; href: string; text: string }

export type MdBlock =
  | { type: 'heading'; level: number; children: MdInline[] }
  | { type: 'paragraph'; lines: MdInline[][] }
  | { type: 'list'; ordered: boolean; start: number; items: MdInline[][] }
  | { type: 'code'; lang: string; text: string }
  | { type: 'table'; header: MdInline[][]; rows: MdInline[][][] }
  | { type: 'quote'; lines: MdInline[][] }
  | { type: 'hr' }

export const MAX_MARKDOWN_CHARS: number = 200_000
const MAX_TABLE_COLS = 20
const MAX_TABLE_ROWS = 300

// 依次匹配：行内代码、粗体、[文本](链接)、裸 http(s) 链接
const INLINE_SOURCE = /(`([^`\n]+)`)|(\*\*([^\n]+?)\*\*)|(\[([^\]\n]{1,300})\]\(([^()\s]{1,2000})\))|(https?:\/\/[^\s<>"'`()（）【】[\]{}，。；、！？]+)/g
const TRAILING_PUNCT = /[.,;:!?]+$/

/** 解析行内元素。bold 内部不再嵌套 bold。 */
export function parseInline(text: string, depth = 0): MdInline[] {
  const out: MdInline[] = []
  const src = String(text ?? '')
  let last = 0
  const INLINE = new RegExp(INLINE_SOURCE) // 每次调用独立的正则（递归解析粗体时不共享 lastIndex）
  const pushText = (value: string) => {
    if (!value) return
    const prev = out[out.length - 1]
    if (prev && prev.type === 'text') prev.text += value
    else out.push({ type: 'text', text: value })
  }
  for (let m = INLINE.exec(src); m; m = INLINE.exec(src)) {
    pushText(src.slice(last, m.index))
    last = m.index + m[0].length
    if (m[1]) {
      out.push({ type: 'code', text: m[2] })
    } else if (m[3]) {
      if (depth > 0) pushText(m[4])
      else out.push({ type: 'strong', children: parseInline(m[4], depth + 1) })
    } else if (m[5]) {
      const href = safeHref(m[7])
      if (href) out.push({ type: 'link', href, text: m[6] })
      else pushText(m[6])
    } else if (m[8]) {
      let raw = m[8]
      const trail = raw.match(TRAILING_PUNCT)?.[0] ?? ''
      if (trail) {
        raw = raw.slice(0, -trail.length)
        last -= trail.length
        INLINE.lastIndex = last
      }
      const href = safeHref(raw)
      if (href) out.push({ type: 'link', href, text: raw })
      else pushText(raw)
    }
  }
  pushText(src.slice(last))
  return out
}

const FENCE = /^\s*(```|~~~)\s*([\w+#.-]{0,20})\s*$/
const HEADING = /^\s{0,3}(#{1,6})\s+(.+?)\s*#*\s*$/
const HR = /^\s{0,3}([-*_])(\s*\1){2,}\s*$/
const UL = /^\s{0,6}[-*+]\s+(.*)$/
const OL = /^\s{0,6}(\d{1,9})[.)]\s+(.*)$/
const QUOTE = /^\s{0,3}>\s?(.*)$/
const TABLE_SEP = /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/

function splitRow(line: string) {
  let s = line.trim()
  if (s.startsWith('|')) s = s.slice(1)
  if (s.endsWith('|') && !s.endsWith('\\|')) s = s.slice(0, -1)
  const cells: string[] = []
  let cur = ''
  for (let i = 0; i < s.length; i++) {
    if (s[i] === '\\' && s[i + 1] === '|') { cur += '|'; i++; continue }
    if (s[i] === '|') { cells.push(cur.trim()); cur = ''; continue }
    cur += s[i]
  }
  cells.push(cur.trim())
  return cells.slice(0, MAX_TABLE_COLS)
}

function isTableStart(lines: string[], i: number) {
  return lines[i].includes('|') && i + 1 < lines.length && TABLE_SEP.test(lines[i + 1]) && lines[i + 1].includes('-')
}

/** 把 Markdown 文本解析为块级 AST。 */
export function parseMarkdown(input: string | null | undefined): MdBlock[] {
  let text = String(input ?? '')
  if (text.length > MAX_MARKDOWN_CHARS) text = text.slice(0, MAX_MARKDOWN_CHARS) + '\n…（内容过长已截断）'
  const lines = text.replace(/\r\n?/g, '\n').split('\n')
  const blocks: MdBlock[] = []
  let para: string[] = []
  const flush = () => {
    if (para.length) blocks.push({ type: 'paragraph', lines: para.map((line) => parseInline(line)) })
    para = []
  }
  for (let i = 0; i < lines.length; ) {
    const line = lines[i]
    const fence = line.match(FENCE)
    if (fence) {
      flush()
      const body: string[] = []
      i++
      while (i < lines.length && !lines[i].trim().startsWith(fence[1])) body.push(lines[i++])
      i++ // 跳过结束围栏（未闭合则吞到末尾）
      blocks.push({ type: 'code', lang: fence[2] || '', text: body.join('\n') })
      continue
    }
    if (!line.trim()) { flush(); i++; continue }
    const heading = line.match(HEADING)
    if (heading) {
      flush()
      blocks.push({ type: 'heading', level: heading[1].length, children: parseInline(heading[2]) })
      i++
      continue
    }
    if (HR.test(line)) { flush(); blocks.push({ type: 'hr' }); i++; continue }
    if (isTableStart(lines, i)) {
      flush()
      const header = splitRow(lines[i]).map((cell) => parseInline(cell))
      const rows: MdInline[][][] = []
      i += 2
      while (i < lines.length && lines[i].includes('|') && lines[i].trim()) {
        if (rows.length < MAX_TABLE_ROWS) rows.push(splitRow(lines[i]).map((cell) => parseInline(cell)))
        i++
      }
      blocks.push({ type: 'table', header, rows })
      continue
    }
    const ul = line.match(UL)
    const ol = !ul && line.match(OL)
    if (ul || ol) {
      flush()
      const ordered = !!ol
      const start = ol ? Number(ol[1]) : 1
      const items: string[][] = []
      while (i < lines.length) {
        const m = ordered ? lines[i].match(OL) : lines[i].match(UL)
        if (m) {
          items.push([ordered ? m[2] : m[1]])
          i++
        } else if (items.length && lines[i].trim() && /^\s{2,}\S/.test(lines[i]) && !FENCE.test(lines[i])) {
          items[items.length - 1].push(lines[i].trim()) // 缩进续行
          i++
        } else break
      }
      blocks.push({ type: 'list', ordered, start, items: items.map((parts) => parseInline(parts.join(' '))) })
      continue
    }
    const quote = line.match(QUOTE)
    if (quote) {
      flush()
      const quoted: MdInline[][] = []
      while (i < lines.length) {
        const q = lines[i].match(QUOTE)
        if (!q) break
        quoted.push(parseInline(q[1]))
        i++
      }
      blocks.push({ type: 'quote', lines: quoted })
      continue
    }
    para.push(line)
    i++
  }
  flush()
  return blocks
}
