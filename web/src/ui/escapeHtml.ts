// ECharts 会把 tooltip formatter 返回的字符串当作 HTML 渲染。凡是拼进 formatter 的外部文本
// （新闻标题、证券/市场名称、交易账户名等）都必须先经 escapeHtml 转义，杜绝 HTML 注入。
// 本文件保持零依赖、无 JSX，便于 Node 原生测试直接加载。

const HTML_ESCAPES: Record<string, string> = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
}

export function escapeHtml(value: unknown): string {
  if (value === null || value === undefined) return ''
  return String(value).replace(/[&<>"']/g, (ch) => HTML_ESCAPES[ch] ?? ch)
}

/** 标记点 tooltip：只显示转义后的 name。 */
export function markPointNameTooltip(p: { name?: unknown }): string {
  return escapeHtml(p?.name)
}

/** 标记点 tooltip：`日期<sep>名称`，两段都转义。 */
export function markPointDateNameTooltip(sep: string) {
  return (p: { name?: unknown; data?: { coord?: unknown[] } }): string =>
    `${escapeHtml(p?.data?.coord?.[0])}${escapeHtml(sep)}${escapeHtml(p?.name)}`
}
