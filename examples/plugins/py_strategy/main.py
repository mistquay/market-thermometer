"""用截至当天的收盘价计算均线仓位，返回逐日收盘后目标。"""

from collections import deque
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent.parent / "sdk"))
from mtplugin import Plugin, PluginError

plugin = Plugin()


@plugin.method("strategy.run")
def run_strategy(bars, settings):
    window = int((settings or {}).get("window", plugin.config.get("window", 20)))
    if not 2 <= window <= 500:
        raise PluginError("均线周期须为 2–500")

    history = deque()
    total = 0.0
    positions = []
    for bar in bars:
        close = float(bar["close"])
        history.append(close)
        total += close
        if len(history) > window:
            total -= history.popleft()
        holding = len(history) == window and close > total / window
        reason = "尚无足够样本" if len(history) < window else (
            f"收盘站上 MA{window}" if holding else f"收盘不高于 MA{window}"
        )
        positions.append({"date": bar["date"], "weight": 1.0 if holding else 0.0, "reason": reason})
    return {"positions": positions}


if __name__ == "__main__":
    plugin.run()
