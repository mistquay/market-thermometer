package tdxpack

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

var miniMin = Options{MinPriced: map[string]int{"sh": 4, "sz": 3, "bj": 2}}

// 夹具：2026-12-02 官网盘后包按代码抽取的子集（公开行情数据，行情块序号已重排）。
func TestParseRealMiniFixture(t *testing.T) {
	content, err := os.ReadFile("testdata/20261202-mini.zip")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Parse(content, "20261202", miniMin)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Row{}
	for _, r := range rows {
		by[r.Market+r.Code] = r
		if r.Date != "2026-12-02" {
			t.Fatalf("date=%s", r.Date)
		}
	}
	if len(rows) != 9 {
		t.Fatalf("rows=%d（880 板块指数无价应跳过）", len(rows))
	}
	if _, ok := by["sh880641"]; ok {
		t.Fatal("无价板块指数应跳过")
	}
	mt, ok := by["sh600519"]
	if !ok || mt.Name == "" || mt.Close != 1481.78 {
		t.Fatalf("600519=%+v", mt)
	}
	for _, key := range []string{"sh600519", "sh688981", "sz300750", "sz002653"} {
		r := by[key]
		if r.Volume <= 0 || r.Amount <= 0 {
			t.Fatalf("%s 缺量额 %+v", key, r)
		}
		// 个股成交量单位为股：成交额 / 成交量 应落在当日高低价之间
		if avg := r.Amount / r.Volume; avg < r.Low*0.999 || avg > r.High*1.001 {
			t.Fatalf("%s 均价 %.4f 不在 [%.4f, %.4f]，成交量口径不是股", key, avg, r.Low, r.High)
		}
		if r.High < r.Low || r.PrevClose <= 0 {
			t.Fatalf("%s 价格异常 %+v", key, r)
		}
	}
	if by["sh000001"].Market != "sh" || by["sz000001"].Market != "sz" || by["sh000001"].Close == by["sz000001"].Close {
		t.Fatal("sh000001（上证指数）与 sz000001（平安银行）必须按市场区分")
	}
	if !strings.Contains(by["sz000001"].Name, "平安") {
		t.Fatalf("GBK 名称解码异常: %q", by["sz000001"].Name)
	}
	// 默认实测下限下，子集应被判为残缺
	if _, err := Parse(content, "20261202", Options{}); err == nil || !strings.Contains(err.Error(), "残缺") {
		t.Fatalf("默认下限应拒绝残缺包，got %v", err)
	}
}

type rec struct {
	code  string
	name  string
	seq   int
	px    [5]float64 // prev, open, high, low, close
	vol   uint64
	amt   float64
	nameB []byte // 覆盖 GBK 编码后的名称
}

func encodeMarket(t *testing.T, recs []rec, blocks int) (cod, md1 []byte) {
	t.Helper()
	md1 = make([]byte, blocks*md1Block)
	for _, r := range recs {
		c := make([]byte, codRecord)
		copy(c[0:6], r.code)
		binary.LittleEndian.PutUint16(c[32:34], uint16(r.seq))
		name := r.nameB
		if name == nil {
			var err error
			name, err = simplifiedchinese.GBK.NewEncoder().Bytes([]byte(r.name))
			if err != nil {
				t.Fatal(err)
			}
		}
		copy(c[40:72], name)
		cod = append(cod, c...)
		if r.seq < blocks {
			b := md1[r.seq*md1Block : (r.seq+1)*md1Block]
			for i, v := range r.px {
				binary.LittleEndian.PutUint64(b[4+i*8:12+i*8], math.Float64bits(v))
			}
			binary.LittleEndian.PutUint64(b[56:64], r.vol)
			binary.LittleEndian.PutUint64(b[72:80], math.Float64bits(r.amt))
		}
	}
	return cod, md1
}

func goodRecs() []rec {
	return []rec{
		{code: "600000", name: "浦发银行", seq: 0, px: [5]float64{10, 10.1, 10.3, 9.9, 10.2}, vol: 1000000, amt: 10.15e6},
		{code: "880001", name: "板块", seq: 1}, // 无价，跳过
	}
}

func buildZip(t *testing.T, ymd string, markets map[string][2][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for m, files := range markets {
		for i, ext := range []string{".cod", ".md1"} {
			if files[i] == nil {
				continue
			}
			w, err := zw.Create(m + ymd[2:] + ext)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write(files[i])
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func marketFiles(t *testing.T, recs []rec, blocks int) [2][]byte {
	cod, md1 := encodeMarket(t, recs, blocks)
	return [2][]byte{cod, md1}
}

var oneEach = Options{MinPriced: map[string]int{"sh": 1, "sz": 1, "bj": 1}}

func TestParseSyntheticValidation(t *testing.T) {
	good := marketFiles(t, goodRecs(), 2)
	ok := buildZip(t, "20260105", map[string][2][]byte{"sh": good, "sz": good, "bj": good})
	rows, err := Parse(ok, "20260105", oneEach)
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	// 2022-05-06 之前没有北交所文件可以接受
	early := buildZip(t, "20220104", map[string][2][]byte{"sh": good, "sz": good})
	if rows, err := Parse(early, "20220104", oneEach); err != nil || len(rows) != 2 {
		t.Fatalf("early rows=%d err=%v", len(rows), err)
	}
	cases := map[string][]byte{
		"缺北交所文件": buildZip(t, "20260105", map[string][2][]byte{"sh": good, "sz": good}),
		"缺行情块":   buildZip(t, "20260105", map[string][2][]byte{"sh": {good[0], nil}, "sz": good, "bj": good}),
		"截断":     buildZip(t, "20260105", map[string][2][]byte{"sh": {good[0][:149], good[1]}, "sz": good, "bj": good}),
		"条数不一致":  buildZip(t, "20260105", map[string][2][]byte{"sh": marketFiles(t, goodRecs(), 3), "sz": good, "bj": good}),
		"非数字代码":  buildZip(t, "20260105", map[string][2][]byte{"sh": marketFiles(t, []rec{{code: "60000A", name: "x", seq: 0, px: [5]float64{1, 1, 1, 1, 1}, vol: 1}}, 1), "sz": good, "bj": good}),
		"重复代码":   buildZip(t, "20260105", map[string][2][]byte{"sh": marketFiles(t, []rec{goodRecs()[0], {code: "600000", name: "y", seq: 1}}, 2), "sz": good, "bj": good}),
		"重复序号":   buildZip(t, "20260105", map[string][2][]byte{"sh": marketFiles(t, []rec{goodRecs()[0], {code: "600001", name: "y", seq: 0}}, 2), "sz": good, "bj": good}),
		"序号越界":   buildZip(t, "20260105", map[string][2][]byte{"sh": marketFiles(t, []rec{goodRecs()[0], {code: "600001", name: "y", seq: 5}}, 2), "sz": good, "bj": good}),
		"非有限值":   buildZip(t, "20260105", map[string][2][]byte{"sh": marketFiles(t, []rec{{code: "600000", name: "x", seq: 0, px: [5]float64{math.NaN(), 1, 1, 1, 1}, vol: 1}}, 1), "sz": good, "bj": good}),
		"空名称":    buildZip(t, "20260105", map[string][2][]byte{"sh": marketFiles(t, []rec{{code: "600000", name: "", seq: 0, px: [5]float64{1, 1, 1, 1, 1}, vol: 1}}, 1), "sz": good, "bj": good}),
		"坏GBK":   buildZip(t, "20260105", map[string][2][]byte{"sh": marketFiles(t, []rec{{code: "600000", nameB: []byte{0x81, 0x20}, seq: 0, px: [5]float64{1, 1, 1, 1, 1}, vol: 1}}, 1), "sz": good, "bj": good}),
		"不是zip":  []byte("<html>404</html>"),
		"坏zip":   append([]byte("PK\x03\x04"), bytes.Repeat([]byte{0}, 40)...),
	}
	for name, content := range cases {
		if _, err := Parse(content, "20260105", oneEach); err == nil {
			t.Errorf("%s: 应报错", name)
		}
	}
	if _, err := Parse(ok, "2026-01-05", oneEach); err == nil {
		t.Error("ymd 格式错误应报错")
	}
}

func TestClientFetch(t *testing.T) {
	content, err := os.ReadFile("testdata/20261202-mini.zip")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if strings.Contains(r.URL.Path, "20261202") {
			_, _ = w.Write(content)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	c := New(srv.Client())
	c.URLFmt = srv.URL + "/products/data/data/g4day/%s.zip"
	c.Options = miniMin
	rows, err := c.Fetch(context.Background(), "2026-12-02")
	if err != nil || len(rows) != 9 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	if _, err := c.Fetch(context.Background(), "2026-12-05"); !errors.Is(err, ErrNotPublished) {
		t.Fatalf("404 应映射为未发布，got %v", err)
	}
	if _, err := c.Fetch(context.Background(), "12/05"); err == nil {
		t.Fatal("非法日期应报错")
	}
	if paths[0] != "/products/data/data/g4day/20261202.zip" {
		t.Fatalf("path=%v", paths)
	}
}
