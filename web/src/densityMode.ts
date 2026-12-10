// WP-9：界面密度（舒适 / 紧凑）的纯逻辑。index.html 的防闪屏脚本必须与这里保持同一套规则：
// 存储里是 'compact' 就用紧凑，其余（缺失、非法、存储不可用）一律按舒适（决策 D10：默认舒适）。
export type Density = 'comfortable' | 'compact'

export const DENSITY_STORAGE_KEY = 'mt-density'
export const DENSITIES: readonly Density[] = ['comfortable', 'compact']
export const DEFAULT_DENSITY: Density = 'comfortable'

export const DENSITY_LABEL: Record<Density, string> = { comfortable: '舒适', compact: '紧凑' }

/** 与 styles.css 里 --density-row 一致的表格行高（px），供虚拟滚动估算行位置。 */
export const DENSITY_ROW_PX: Record<Density, number> = { comfortable: 42, compact: 32 }

export function parseDensity(raw: unknown): Density {
  return raw === 'compact' ? 'compact' : DEFAULT_DENSITY
}
