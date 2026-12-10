import ComboWorkbench from '../../ComboWorkbench'
import { pageHref } from '../../navigationModel'

/**
 * V16：研究区“多策略母组合”（#/research/combo）。复用策略回测里的母组合工作台（同一组件、同一接口），
 * 研究区里直接打开；策略回测的“多策略组合”入口由 V14 统一回测入口时再决定去留。
 */
export default function ComboPage() {
  return (
    <div className="page" data-ux-block="combo-research">
      <div className="page-head">
        <div>
          <h1 className="m-0">多策略母组合</h1>
          <p className="sub mt-1">
            把温度计、估值档、均线择时或你保存的自定义策略按权重拼成一个组合一起回测，看分散以后收益和回撤怎么变。
            逆波动率：波动越大的策略分到的权重越小。
          </p>
        </div>
        <div className="actions">
          <a className="btn btn-ghost no-underline" href={pageHref('backtest', { workbench: 'custom' })}>新建自定义策略</a>
        </div>
      </div>
      <ComboWorkbench />
    </div>
  )
}
