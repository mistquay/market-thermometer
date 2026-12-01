package ext

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestStockBatchRPCAndLegacyFallback(t *testing.T) {
	py, err := exec.LookPath("python")
	if err != nil {
		t.Skip("python not in PATH")
	}
	dir := t.TempDir()
	manifest := `{"name":"batch_test","kind":"stock_source","version":"1.0.0","label":"Batch Mock"}`
	script := `import sys, json
attempts = 0
for line in sys.stdin:
    req = json.loads(line)
    method = req['method']
    reply = {'jsonrpc':'2.0','id':req['id'],'result':{}}
    if method == 'stocks.barsBatch':
        attempts += 1
        if req['params']['to'] == '2026-11-30':
            reply['result'] = {'items': {'600000': {'bars':[{'date':'2026-11-30','close':10,'mult':1}], 'ext':[{'date':'2026-11-30','open':9}], 'name':'样本'}, '600001':{'error':'down'}}}
        else:
            del reply['result']
            reply['error'] = {'code':-32601, 'message':'unknown'}
    elif method == 'stocks.bars':
        reply['result'] = {'bars':[{'date':'2026-11-30','close':attempts,'mult':1}]}
    print(json.dumps(reply), flush=True)
    if method == 'shutdown': break
`
	for name, data := range map[string]string{"plugin.json": manifest, "main.py": script} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := load(Spec{Dir: dir, Command: []string{py, "-u", "main.py"}, PoolSize: 1, Timeout: 10 * time.Second}, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	src := &batchStockSource{stockSource: &stockSource{p: p}}
	req := []ds.StockBarRequest{{Code: "600000", From: "2026-11-15"}, {Code: "600001", From: "2026-11-20"}}
	bars, err := src.BarsBatch(t.Context(), req, "2026-11-30")
	if err != nil || len(bars) != 1 || len(bars["600000"]) != 1 || bars["600000"][0].Close != 10 || src.TakeNames()["600000"] != "样本" || len(src.TakeExt()["600000"]) != 1 {
		t.Fatalf("batch result %+v err=%v", bars, err)
	}
	for range 2 {
		if _, err := src.BarsBatch(t.Context(), req, "2026-11-29"); !errors.Is(err, ds.ErrNotSupported) {
			t.Fatalf("legacy detection err=%v", err)
		}
	}
	single, err := src.Bars(t.Context(), "600000", "2026-11-15", "2026-11-30")
	if err != nil || len(single) != 1 || single[0].Close != 2 {
		t.Fatalf("legacy probe was repeated or single call failed: %+v err=%v", single, err)
	}
}
