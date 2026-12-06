"""可选示例外部插件：baostock 历史估值 / 换手率 / 停牌 / ST 与上市退市日期（P10-A3）。

接口用法参考 simonlin1212/a-stock-data (Apache-2.0) SKILL.md §6.5「baostock 估值历史」与 §6.6「baostock 标的基本信息」：
  - bs.login() / bs.logout() 会话，error_code != "0" 视为失败；
  - bs.query_history_k_data_plus(code, "date,code,close,peTTM,pbMRQ,psTTM,pcfNcfTTM,turn,tradestatus,isST",
    start_date, end_date, frequency="d", adjustflag="3")  —— 3=不复权；turn 为百分数；tradestatus 1=交易 0=停牌；isST 1=ST；
  - bs.query_stock_basic(code=...) —— ipoDate / outDate（在市为空）/ status（1 上市 0 退市）；
  - 代码格式 sh.600519 / sz.000001；北交所（4/8/92/920 号段）服务端会拒绝，登录前就拦掉。

协议（docs/plugin-protocol.md Protocol v2）：
  - stocks.ext（stock_source 可选方法）：{code, from} → {rows: [{date, close, turnover, peTtm, pb, ps, pcf, suspended, isST}]}；
  - stocks.list / stocks.bars：本示例不提供（返回「不支持」），请勿把本插件放进日线数据源链前列；
  - baostock.basic：本示例的扩展方法（不属于 Protocol v2 方法表，宿主当前不会调用），供二次开发与自测演示。
baostock 延迟导入：未安装时返回清晰的 JSON-RPC 错误，不影响宿主与其他插件。
"""

import datetime as _dt
import os
import re
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "sdk"))
from mtplugin import Plugin, PluginError  # noqa: E402

plugin = Plugin()

NOT_SUPPORTED = -32004  # 宿主把 -32004 / 「不支持」映射为 ErrNotSupported
VALUATION_FIELDS = "date,code,close,peTTM,pbMRQ,psTTM,pcfNcfTTM,turn,tradestatus,isST"


def bs_code(code):
    """6 位代码 → baostock 格式；北交所与非法代码直接拒绝（参考 SKILL §6.5 _bs_code）。"""
    code = str(code or "").strip()
    if not re.fullmatch(r"[0-9]{6}", code):
        raise PluginError("代码必须是 6 位数字：%r" % code, code=-32602)
    if code[:2] in ("60", "68", "90"):
        return "sh." + code
    if code[:2] in ("00", "30", "20"):
        return "sz." + code
    raise PluginError("baostock 不支持该代码：%s（北交所 4/8/92/920 号段会被服务端拒绝）" % code, code=-32602)


def load_baostock():
    try:
        import baostock  # noqa: WPS433 —— 延迟导入：核心与其他插件都不依赖它
    except ImportError:
        raise PluginError("未安装 baostock，请在插件使用的 Python 环境中执行：pip install baostock")
    return baostock


class Session:
    """baostock 登录会话：异常路径也保证 logout。"""

    def __init__(self, bs):
        self.bs = bs

    def __enter__(self):
        lg = self.bs.login()
        if getattr(lg, "error_code", "1") != "0":
            raise PluginError("baostock 登录失败：%s %s" % (getattr(lg, "error_code", ""), getattr(lg, "error_msg", "")))
        return self.bs

    def __exit__(self, *exc):
        try:
            self.bs.logout()
        except Exception:  # noqa: BLE001 —— 登出失败不覆盖原始错误
            pass
        return False


def rows_of(rs):
    """ResultData → [dict]；错误码转异常，绝不静默返回空表。"""
    if getattr(rs, "error_code", "1") != "0":
        raise PluginError("baostock 查询失败：%s %s" % (getattr(rs, "error_code", ""), getattr(rs, "error_msg", "")))
    out = []
    while rs.next():
        out.append(dict(zip(rs.fields, rs.get_row_data())))
    return out


def num(value):
    try:
        v = float(value)
    except (TypeError, ValueError):
        return None
    return v if v == v and v not in (float("inf"), float("-inf")) else None


def check_date(value, name):
    try:
        _dt.date.fromisoformat(value)
    except (TypeError, ValueError):
        raise PluginError("%s 须为 YYYY-MM-DD：%r" % (name, value), code=-32602)
    return value


@plugin.method("stocks.list")
def stocks_list():
    raise PluginError("baostock 示例插件不支持证券清单", code=NOT_SUPPORTED)


@plugin.method("stocks.bars")
def stocks_bars(code, from_="", to=""):
    raise PluginError("baostock 示例插件不提供日线（不含除权乘数），不支持", code=NOT_SUPPORTED)


@plugin.method("stocks.ext")
def stocks_ext(code, from_="", to=None):
    """历史估值、换手率、停牌、ST（不复权收盘价口径）。"""
    target = bs_code(code)
    start = check_date(from_ or "2016-01-01", "from")
    end = check_date(to or _dt.date.today().isoformat(), "to")
    if start > end:
        raise PluginError("from 不能晚于 to", code=-32602)
    bs = load_baostock()
    with Session(bs):
        raw = rows_of(bs.query_history_k_data_plus(target, VALUATION_FIELDS, start_date=start, end_date=end, frequency="d", adjustflag="3"))
    rows = []
    for r in raw:
        if r.get("code") != target:
            raise PluginError("baostock 返回了其他代码 %r，结果不可信" % r.get("code"))
        rows.append({
            "date": r.get("date"),
            "close": num(r.get("close")),
            "turnover": num(r.get("turn")),  # 百分数
            "peTtm": num(r.get("peTTM")),
            "pb": num(r.get("pbMRQ")),
            "ps": num(r.get("psTTM")),
            "pcf": num(r.get("pcfNcfTTM")),
            "suspended": r.get("tradestatus") == "0",
            "isST": r.get("isST") == "1",
        })
    return {"rows": rows}


@plugin.method("baostock.basic")
def basic(code):
    """扩展方法（非 Protocol v2）：上市日 / 退市日 / 状态。"""
    target = bs_code(code)
    bs = load_baostock()
    with Session(bs):
        raw = rows_of(bs.query_stock_basic(code=target))
    if not raw:
        return {"found": False}
    r = raw[0]
    return {"found": True, "code": code, "name": r.get("code_name", ""), "ipoDate": r.get("ipoDate", ""),
            "outDate": r.get("outDate", ""), "listed": r.get("status") == "1", "type": r.get("type", "")}


if __name__ == "__main__":
    plugin.run()
