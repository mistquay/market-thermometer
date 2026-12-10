import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useDensity } from '../density'
import { DENSITY_ROW_PX } from '../densityMode'
import { displayColumns, legacyColumnsKey, hiddenColumnsKey, readHiddenColumns, readLegacyVisibleColumns, withLegacyHidden } from './dataTableColumns'

export type DataColumn<T> = { key: string; label: string; render: (row: T) => ReactNode; sortValue?: (row: T) => string | number | null | undefined; className?: string; width?: number; sortable?: boolean; title?: string }
type SortDirection = 'asc' | 'desc'
type Props<T> = {
  rows: readonly T[]
  columns: readonly DataColumn<T>[]
  rowKey: (row: T, index: number) => string | number
  storageKey: string
  empty?: ReactNode
  onRowClick?: (row: T) => void
  sortKey?: string
  sortDir?: SortDirection
  onSortChange?: (key: string) => void
}

export default function DataTable<T>({ rows, columns, rowKey, storageKey, empty = '暂无数据', onRowClick, sortKey, sortDir = 'asc', onSortChange }: Props<T>) {
  const [sort, setSort] = useState<{ key: string; direction: 'asc' | 'desc' }>()
  const legacyVisible = useRef<string[] | undefined>(undefined)
  const [hidden, setHidden] = useState(() => readHiddenColumns(storageKey))
  const [scrollTop, setScrollTop] = useState(0)
  // 虚拟滚动按当前界面密度估算行高（与 styles.css 的 --density-row 一致）。
  const rowHeight = DENSITY_ROW_PX[useDensity()]
  const visibleColumns = displayColumns(columns, hidden)
  const controlled = Boolean(onSortChange)
  const activeSort = controlled ? (sortKey ? { key: sortKey, direction: sortDir } : undefined) : sort
  const sorted = useMemo(() => {
    if (controlled) return [...rows]
    if (!sort) return [...rows]
    const column = columns.find((item) => item.key === sort.key)
    if (!column?.sortValue) return [...rows]
    return [...rows].sort((left, right) => {
      const a = column.sortValue!(left), b = column.sortValue!(right)
      const result = a == null ? (b == null ? 0 : -1) : b == null ? 1 : a < b ? -1 : a > b ? 1 : 0
      return sort.direction === 'asc' ? result : -result
    })
  }, [columns, controlled, rows, sort])
  useEffect(() => {
    legacyVisible.current = readLegacyVisibleColumns(storageKey)
    setHidden(readHiddenColumns(storageKey))
  }, [storageKey])
  useEffect(() => {
    const visible = legacyVisible.current
    if (!visible || columns.length === 0) return
    setHidden((current) => withLegacyHidden(current, columns.map((column) => column.key), visible))
    legacyVisible.current = undefined
    try { localStorage.removeItem(legacyColumnsKey(storageKey)) } catch { /* optional */ }
  }, [columns, storageKey])
  useEffect(() => { try { localStorage.setItem(hiddenColumnsKey(storageKey), JSON.stringify([...hidden])) } catch { /* optional */ } }, [storageKey, hidden])
  const toggleColumn = (key: string) => setHidden((current) => {
    const next = new Set(current)
    if (next.has(key)) next.delete(key)
    else if (visibleColumns.length > 1) next.add(key)
    return next
  })
  const sortColumn = (key: string) => {
    if (onSortChange) {
      onSortChange(key)
      return
    }
    setSort((current) => current?.key === key ? { key, direction: current.direction === 'asc' ? 'desc' : 'asc' } : { key, direction: 'asc' })
  }
  const virtual = sorted.length > 500
  const first = virtual ? Math.max(0, Math.floor(scrollTop / rowHeight) - 5) : 0
  const shown = sorted.slice(first, virtual ? Math.min(sorted.length, first + 26) : sorted.length)
  const header = <thead><tr>{visibleColumns.map((column) => <th key={column.key} className={column.className} title={column.title} style={{ width: column.width }}>{column.sortable === false ? <span>{column.label}</span> : <button type="button" className="btn btn-ghost" aria-sort={activeSort?.key === column.key ? activeSort.direction === 'asc' ? 'ascending' : 'descending' : 'none'} onClick={() => sortColumn(column.key)}>{column.label}</button>}</th>)}</tr></thead>
  const body = <tbody>{shown.map((row, index) => <tr key={rowKey(row, first + index)} onClick={() => onRowClick?.(row)}>{visibleColumns.map((column) => <td key={column.key} className={column.className}>{column.render(row)}</td>)}</tr>)}</tbody>
  return <div className="grid gap-2"><details className="text-xs"><summary className="cursor-pointer text-[var(--ink-2)]">列显示</summary><div className="mt-1 flex flex-wrap gap-2">{columns.map((column) => <label key={column.key} className="inline-flex items-center gap-1"><input type="checkbox" checked={!hidden.has(column.key)} onChange={() => toggleColumn(column.key)} />{column.label}</label>)}</div></details>{sorted.length === 0 ? <div className="empty">{empty}</div> : <div className="table-scroll" onScroll={virtual ? (event) => setScrollTop(event.currentTarget.scrollTop) : undefined} style={virtual ? { maxHeight: 620, overflowY: 'auto' } : undefined}>{virtual ? <div style={{ height: sorted.length * rowHeight, position: 'relative' }}><table className="table" style={{ position: 'absolute', top: first * rowHeight, left: 0, right: 0 }}>{header}{body}</table></div> : <table className="table">{header}{body}</table>}</div>}</div>
}
