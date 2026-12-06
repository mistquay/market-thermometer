"""离线自测：注入假的 baostock 模块，经 stdin/stdout JSON-RPC 驱动 main.py（不联网、不需要真实 baostock）。

用法：python examples/plugins/baostock_source/selftest.py
"""

import json
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))

FAKE_BAOSTOCK = '''
class _R:
    def __init__(self, fields, rows, code="0", msg=""):
        self.fields, self._rows, self.error_code, self.error_msg, self._i = fields, rows, code, msg, -1
    def next(self):
        self._i += 1
        return self._i < len(self._rows)
    def get_row_data(self):
        return self._rows[self._i]

class _L:
    error_code, error_msg = "0", "success"

def login():
    return _L()

def logout():
    return _L()

def query_history_k_data_plus(code, fields, start_date, end_date, frequency, adjustflag):
    assert adjustflag == "3" and frequency == "d"
    f = fields.split(",")
    return _R(f, [
        ["2026-08-17", code, "1290.00", "19.80", "6.40", "9.30", "25.1", "0.2950", "1", "0"],
        ["2026-08-18", code, "1297.99", "19.93", "6.46", "9.37", "25.3", "0.3098", "1", "0"],
    ])

def query_stock_basic(code):
    return _R(["code", "code_name", "ipoDate", "outDate", "type", "status"], [[code, "示例", "2001-08-27", "", "1", "1"]])
'''


def run(requests, with_fake=True):
    env = dict(os.environ)
    with tempfile.TemporaryDirectory() as tmp:
        if with_fake:
            with open(os.path.join(tmp, "baostock.py"), "w", encoding="utf-8") as f:
                f.write(FAKE_BAOSTOCK)
            env["PYTHONPATH"] = tmp
        else:
            env.pop("PYTHONPATH", None)
            # 屏蔽可能已安装的真实 baostock：在临时目录放一个导入即失败的同名模块
            with open(os.path.join(tmp, "baostock.py"), "w", encoding="utf-8") as f:
                f.write("raise ImportError('blocked for selftest')\n")
            env["PYTHONPATH"] = tmp
        payload = "".join(json.dumps(r, ensure_ascii=False) + "\n" for r in requests).encode("utf-8")
        proc = subprocess.run([sys.executable, os.path.join(HERE, "main.py")], input=payload, capture_output=True, env=env, timeout=30)
    lines = [json.loads(x) for x in proc.stdout.decode("utf-8").splitlines() if x.strip()]
    return {m["id"]: m for m in lines}


def main():
    reqs = [
        {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocol": 2, "config": {}}},
        {"jsonrpc": "2.0", "id": 2, "method": "stocks.ext", "params": {"code": "600519", "from": "2026-08-17", "to": "2026-08-18"}},
        {"jsonrpc": "2.0", "id": 3, "method": "stocks.ext", "params": {"code": "920001", "from": "2026-08-17"}},
        {"jsonrpc": "2.0", "id": 4, "method": "baostock.basic", "params": {"code": "600519"}},
        {"jsonrpc": "2.0", "id": 5, "method": "stocks.list", "params": {}},
        {"jsonrpc": "2.0", "id": 6, "method": "stocks.ext", "params": {"code": "600519", "from": "2026/08/17"}},
        {"jsonrpc": "2.0", "id": 7, "method": "shutdown", "params": {}},
    ]
    out = run(reqs)
    assert out[1]["result"] == {}, out[1]
    rows = out[2]["result"]["rows"]
    assert len(rows) == 2 and rows[1]["date"] == "2026-08-18" and rows[1]["peTtm"] == 19.93 and rows[1]["turnover"] == 0.3098, rows
    assert rows[1]["suspended"] is False and rows[1]["isST"] is False
    assert out[3]["error"]["code"] == -32602 and "北交所" in out[3]["error"]["message"], out[3]
    assert out[4]["result"]["found"] and out[4]["result"]["ipoDate"] == "2001-08-27" and out[4]["result"]["listed"], out[4]
    assert out[5]["error"]["code"] == -32004, out[5]
    assert out[6]["error"]["code"] == -32602, out[6]
    assert out[7]["result"] == {}, out[7]
    missing = run(reqs[:2], with_fake=False)
    assert "未安装 baostock" in missing[2]["error"]["message"], missing[2]
    print("baostock_source selftest OK：handshake / stocks.ext / 北交所拒绝 / basic / 不支持方法 / 参数校验 / 缺少 baostock 均符合预期")


if __name__ == "__main__":
    main()
