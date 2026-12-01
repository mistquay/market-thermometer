export type NavigationEntry = { path: string; moduleKey?: string }

export const HASH_ALIASES: Record<string, string> = {
  market: 'overview',
  watch: 'quote',
  strategy: 'backtest',
  global: 'crypto',
  system: 'data',
}

export function isNavigationEnabled(item: NavigationEntry, modules: Record<string, boolean>) {
  if (!item.moduleKey) return true
  if (item.moduleKey === 'global') return !!(modules.crypto || modules.predict)
  return modules[item.moduleKey] === true
}

export function visibleWorkspaceNavigation<T extends NavigationEntry>(items: T[], modules: Record<string, boolean>) {
  return items.filter((item) => isNavigationEnabled(item, modules))
}
