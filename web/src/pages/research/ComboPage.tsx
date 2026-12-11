import ComboWorkbench from '../../ComboWorkbench'
import { pageHref } from '../../navigationModel'

/**
 * V16：研究区“多策略母组合”（#/research/combo），母组合工作台只在这里。V14 后续把它从策略回测的工作台里移出：
 * 目标用户（持有几只 A 股和 ETF 的个人投资者）不需要它回答“该加仓还是减仓”，方案 6.1 把它归在研究区；
 * 回测页旧链接 ?workbench=combo 由 navigationModel 改去这里。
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
