/** 迷你走势线（纯 SVG，不引入 ECharts）。points 少于 5 个时不画，不拿两三个点冒充走势。 */
export function Sparkline({ points, base, tone, label, className = 'today-spark' }: {
  points: number[]
  /** 参考线（昨收）；给了就画一条虚线，并按它定颜色。 */
  base?: number
  tone?: 'up' | 'down' | 'flat' | 'accent'
  label?: string
  className?: string
}) {
  const pts = points.filter((x) => Number.isFinite(x))
  if (pts.length < 5) return null
  const lo = Math.min(...pts, base ?? Infinity)
  const hi = Math.max(...pts, base ?? -Infinity)
  const span = hi - lo || 1
  const w = 100
  const h = 20
  const x = (i: number) => (i / (pts.length - 1)) * w
  const y = (v: number) => h - 1 - ((v - lo) / span) * (h - 2)
  const d = pts.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(2)},${y(v).toFixed(2)}`).join('')
  const color = tone === 'up' ? 'var(--cn-up)' : tone === 'down' ? 'var(--cn-down)' : tone === 'accent' ? 'var(--accent)' : 'var(--ink-3)'
  return (
    <svg className={className} viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" role={label ? 'img' : undefined} aria-label={label} aria-hidden={label ? undefined : true}>
      {base != null && Number.isFinite(base) && <line x1="0" x2={w} y1={y(base)} y2={y(base)} stroke="var(--line-strong)" strokeDasharray="2 2" strokeWidth="1" vectorEffect="non-scaling-stroke" />}
      <path d={d} fill="none" stroke={color} strokeWidth="1.4" vectorEffect="non-scaling-stroke" />
    </svg>
  )
}
