import type { IChartApi, IPrimitivePaneView, ISeriesPrimitive, Time } from 'lightweight-charts'
import { tradeFocusBounds, type KlineData } from './kline'

export function priceOverlays(chart: IChartApi, priceY: (price: number) => number | null, latest: () => KlineData, timeAt: (data: KlineData, i: number) => Time, accent: string): ISeriesPrimitive<Time> {
  const view: IPrimitivePaneView = {
    zOrder: () => 'bottom',
    renderer: () => ({
      draw(target) {
        const data = latest(), range = chart.timeScale().getVisibleLogicalRange()
        if (!range || (!data.band && !data.tradeFocus)) return
        target.useMediaCoordinateSpace(({ context: ctx, mediaSize }) => {
          const interval = tradeFocusBounds(data)
          if (interval) {
            const left = chart.timeScale().timeToCoordinate(timeAt(data, interval.first))
            const right = chart.timeScale().timeToCoordinate(timeAt(data, interval.last))
            if (left !== null && right !== null) {
              ctx.save()
              ctx.globalAlpha = 0.15
              ctx.fillStyle = accent
              ctx.fillRect(left - 2, 0, Math.max(4, right - left + 4), mediaSize.height)
              ctx.restore()
            }
          }
          if (!data.band) return
          const { color, lower, upper } = data.band
          const first = Math.max(0, Math.floor(range.from) - 1)
          const last = Math.min(data.dates.length - 1, Math.ceil(range.to) + 1)
          ctx.save()
          ctx.globalAlpha = 0.11
          ctx.fillStyle = color
          let points: [number, number, number][] = []
          const fill = () => {
            if (points.length >= 2) {
              ctx.beginPath()
              ctx.moveTo(points[0][0], points[0][1])
              for (let i = 1; i < points.length; i++) ctx.lineTo(points[i][0], points[i][1])
              for (let i = points.length - 1; i >= 0; i--) ctx.lineTo(points[i][0], points[i][2])
              ctx.closePath()
              ctx.fill()
            }
            points = []
          }
          for (let i = first; i <= last; i++) {
            const x = chart.timeScale().timeToCoordinate(timeAt(data, i))
            const h = upper[i], l = lower[i]
            const high = h == null ? null : priceY(h), low = l == null ? null : priceY(l)
            if (x === null || high === null || low === null) fill()
            else points.push([x, high, low])
          }
          fill()
          ctx.restore()
        })
      },
    }),
  }
  const views = [view]
  return { paneViews: () => views }
}
