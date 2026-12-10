// WP-10：横向 tablist 的方向键导航（参照 Overview 的做法，抽成共享函数）。
// ←/→ 循环移动，Home/End 跳到首尾；禁用的 tab 跳过。

/** 计算按键后应落到的 tab 下标；不是导航键或没有 tab 时返回 -1。当前下标为 -1 时 → 进第一个、← 进最后一个。 */
export function nextTabIndex(key: string, current: number, count: number): number {
  if (count <= 0) return -1
  const last = count - 1
  switch (key) {
    case 'ArrowRight': return current < 0 ? 0 : (current + 1) % count
    case 'ArrowLeft': return current < 0 ? last : (current + last) % count
    case 'Home': return 0
    case 'End': return last
    default: return -1
  }
}

type TabElement = { focus(): void; click(): void }
type TabListKeyEvent = {
  key: string
  target: unknown
  currentTarget: { querySelectorAll(selector: string): ArrayLike<unknown> }
  preventDefault(): void
}

/**
 * tablist 的 onKeyDown。
 * - activate=true（自动激活）：移动焦点的同时点击该 tab，选中逻辑仍走各 tab 原有的 onClick（含写回 hash）。
 * - activate=false（手动激活）：只移动焦点，按 Enter / 空格再选中。点击 tab 会触发重计算时用这种。
 */
export function onTabListKeyDown(event: TabListKeyEvent, activate = true) {
  const tabs = Array.from(event.currentTarget.querySelectorAll('[role="tab"]:not([disabled])')) as TabElement[]
  const next = nextTabIndex(event.key, tabs.indexOf(event.target as TabElement), tabs.length)
  if (next < 0) return
  event.preventDefault()
  const tab = tabs[next]
  tab.focus()
  if (activate) tab.click()
}
