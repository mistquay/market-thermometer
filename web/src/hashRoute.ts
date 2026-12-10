// WP-8 U9：页面内状态（tab、工作台、选中的组合等）写回 hash 查询串，刷新后可恢复。
// 用 history.replaceState 改写当前记录：不新增历史条目，也不触发 hashchange，
// 因此“后退”回到上一个页面，而不是在同一页面的 tab 之间来回跳。
import { canonicalPath } from './navigationModel.ts'

export type HashPatch = Record<string, string | null | undefined>

/** hash 首段（规范化后，含旧别名与空 hash → overview）。 */
export function hashPage(hash: string): string {
  return canonicalPath(hash.replace(/^#\/?/, '').split(/[/?]/)[0])
}

/**
 * 在 page 的 hash 上应用查询参数补丁：值为 null / undefined / '' 时删除该参数，其余覆盖；
 * 未提及的参数保留。当前 hash 不属于该页时从空查询串开始。
 */
export function patchHashQuery(hash: string, page: string, patch: HashPatch): string {
  const samePage = hashPage(hash) === page
  const query = samePage ? hash.slice(hash.indexOf('?') + 1 || hash.length) : ''
  const params = new URLSearchParams(query)
  for (const [key, value] of Object.entries(patch)) {
    if (value == null || value === '') params.delete(key)
    else params.set(key, value)
  }
  const next = params.toString()
  return next ? `#/${page}?${next}` : `#/${page}`
}

/** 仅当当前页面就是 page 时改写地址栏（页面卸载中的迟到调用不会改写别的页面）。 */
export function replaceHashQuery(page: string, patch: HashPatch): void {
  if (typeof location === 'undefined' || hashPage(location.hash) !== page) return
  const next = patchHashQuery(location.hash, page, patch)
  if (next === location.hash) return
  try {
    history.replaceState(history.state, '', next)
  } catch {
    // 个别嵌入环境禁止改写历史，状态仍保留在页面内存中
  }
}
