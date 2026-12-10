// V7 顶栏的纯逻辑（可被 node --test 直接导入）：市场状态时钟、键盘精灵按键过滤（数据状态点见 dataHealthModel.ts）。

/** 服务端时间换算出的北京时间 HH:MM:SS（与本机时区无关）。 */
export function beijingClock(epochMs: number): string {
  if (!Number.isFinite(epochMs)) return '--:--:--'
  return new Date(epochMs + 8 * 3600_000).toISOString().slice(11, 19)
}

/** 下一次重新拉取市场状态的等待时长：到状态切换点（多等 1 秒），最短 1 秒、最长 5 分钟。 */
export function marketStatusRefreshDelay(nextChange: string, serverNow: string): number {
  const next = Date.parse(nextChange)
  const now = Date.parse(serverNow)
  const fallback = 5 * 60_000
  if (!Number.isFinite(next) || !Number.isFinite(now)) return fallback
  return Math.min(fallback, Math.max(1_000, next - now + 1_000))
}

export type SpriteKeyEvent = {
  key: string
  ctrlKey?: boolean
  metaKey?: boolean
  altKey?: boolean
  isComposing?: boolean
  defaultPrevented?: boolean
  /** 焦点在输入框、文本域、下拉框或可编辑区域里。 */
  editable?: boolean
  /** 页面上有打开的对话框（命令面板、确认框、抽屉等）。 */
  dialogOpen?: boolean
  /** 当前页面声明了自己的字母快捷键（data-letter-hotkeys），字母键让给页面，数字仍打开键盘精灵。 */
  pageOwnsLetters?: boolean
}

/**
 * 键盘精灵：在页面任意位置（不在输入框里）直接敲代码或拼音首字母，打开全局搜索并带上这个字符。
 * 返回要写进搜索框的字符；不该触发时返回 null。
 */
export function spriteKey(event: SpriteKeyEvent): string | null {
  if (event.ctrlKey || event.metaKey || event.altKey || event.isComposing || event.defaultPrevented) return null
  if (event.editable || event.dialogOpen) return null
  if (event.key.length !== 1) return null
  if (/^[0-9]$/.test(event.key)) return event.key
  if (/^[a-zA-Z]$/.test(event.key) && !event.pageOwnsLetters) return event.key.toLowerCase()
  return null
}
