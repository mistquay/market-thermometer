package tdxfin

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type stock struct {
	code   string
	fields map[int]float32
}

// buildDat 按通达信财务文件布局拼一个 .dat：20 字节头、11 字节索引、float32 记录。
func buildDat(period uint32, fields int, stocks []stock) []byte {
	recSize := fields * 4
	var b bytes.Buffer
	head := make([]byte, headerSize)
	binary.LittleEndian.PutUint16(head[0:2], 1)
	binary.LittleEndian.PutUint32(head[2:6], period)
	binary.LittleEndian.PutUint16(head[6:8], uint16(len(stocks)))
	binary.LittleEndian.PutUint32(head[12:16], uint32(recSize))
	b.Write(head)
	base := headerSize + len(stocks)*indexSize
	for i, s := range stocks {
		idx := make([]byte, indexSize)
		copy(idx[0:6], s.code)
		binary.LittleEndian.PutUint32(idx[7:11], uint32(base+i*recSize))
		b.Write(idx)
	}
	for _, s := range stocks {
		rec := make([]byte, recSize)
		for n, v := range s.fields {
			binary.LittleEndian.PutUint32(rec[(n-1)*4:], math.Float32bits(v))
		}
		b.Write(rec)
	}
	return b.Bytes()
}

func zipOf(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sampleZip(t *testing.T) []byte {
	return zipOf(t, "gpcw20231231.dat", buildDat(20231231, 658, []stock{
		{"600519", map[int]float32{96: 7.4734e10, 271: 2.1567e11, 238: 1.2562e9, 314: 240403, 281: 34.19, 184: 19.16, 183: 18.04, 210: 17.98}},
		{"600519", map[int]float32{96: 1, 271: 1, 314: 240403}},                                                       // A+H 重复：取第一条
		{"000001", map[int]float32{96: 4.6455e10, 72: 4.7233e11, 69: 0, 299: 6.9944e10, 238: 1.9406e10, 314: 240315}}, // 其他权益工具（优先股、永续债）要扣除
		{"601318", map[int]float32{96: 8.5665e10, 72: 1.2290e12, 69: 3.2995e11, 314: 0}},
		{"880001", map[int]float32{96: 5, 271: 5}}, // 不是股票
		{"920001", map[int]float32{96: 1e8, 271: 1e9, 314: 240420}},
		{"300001", map[int]float32{314: 240420}}, // 没有利润与净资产：跳过
	}))
}

func TestParse(t *testing.T) {
	reports, err := Parse(sampleZip(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 4 {
		t.Fatalf("reports = %d: %+v", len(reports), reports)
	}
	mt := reports[0]
	if mt.Code != "600519" || mt.Period != "2023-12-31" || mt.Published != "2024-04-03" ||
		math.Abs(*mt.NetProfitParent/7.4734e10-1) > 1e-6 || math.Abs(*mt.EquityParent/2.1567e11-1) > 1e-6 || *mt.TotalShares != float64(float32(1.2562e9)) {
		t.Fatalf("600519: %+v", mt)
	}
	if mt.ROE == nil || math.Abs(*mt.ROE-34.19) > 1e-4 || math.Abs(*mt.ProfitYoY-19.16) > 1e-4 || math.Abs(*mt.RevenueYoY-18.04) > 1e-4 || math.Abs(*mt.DebtRatio-17.98) > 1e-4 {
		t.Fatalf("600519 ratios: %+v", mt)
	}
	pa := reports[1]
	if pa.Code != "000001" || pa.Published != "2024-03-15" || math.Abs(*pa.EquityParent/(4.7233e11-6.9944e10)-1) > 1e-5 {
		t.Fatalf("000001 common equity from 072−069−299: %+v", pa)
	}
	pingan := reports[2]
	if pingan.ROE != nil || pingan.DebtRatio != nil { // 文件里为 0 的指标视为缺失
		t.Fatalf("601318 ratios must be empty: %+v", pingan)
	}
	if pingan.Published != "" || math.Abs(*pingan.EquityParent/(1.2290e12-3.2995e11)-1) > 1e-5 || pingan.TotalShares != nil {
		t.Fatalf("601318: %+v %v", pingan, *pingan.EquityParent)
	}
	if reports[3].Code != "920001" {
		t.Fatalf("beijing share: %+v", reports[3])
	}
}

func TestParseRejectsBrokenFiles(t *testing.T) {
	if _, err := Parse([]byte("<html>404</html>")); err == nil {
		t.Fatal("html must fail")
	}
	if _, err := Parse(zipOf(t, "x.dat", buildDat(20231231, 100, []stock{{"600519", nil}}))); err == nil || !strings.Contains(err.Error(), "少于用到的字段") {
		t.Fatalf("short record: %v", err)
	}
	dat := buildDat(20231231, 658, []stock{{"600519", map[int]float32{96: 1}}})
	if _, err := Parse(zipOf(t, "x.dat", dat[:len(dat)-10])); err == nil {
		t.Fatal("truncated record must fail")
	}
}

func TestParseList(t *testing.T) {
	files, err := ParseList([]byte("gpcw20261231.zip,ae51408d,164\r\ngpcw20230930.zip,AB12,5495706\ngpcw.txt,x,1\ngpcw20230931.zip,x,1\ngpcw20231231.zip,cd34,6030798\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files[0].Period != "2023-09-30" || files[0].MD5 != "ab12" || files[2].Period != "2026-12-31" || files[2].HasData() || !files[1].HasData() {
		t.Fatalf("files: %+v", files)
	}
	if _, err := ParseList([]byte("<html>")); err == nil {
		t.Fatal("empty list must fail")
	}
}

func TestPublishedDate(t *testing.T) {
	for in, want := range map[float64]string{240403: "2024-04-03", 991231: "1999-12-31", 0: "", 240230: "", 1240403: ""} {
		if got := publishedDate(in); got != want {
			t.Fatalf("%v → %q, want %q", in, got, want)
		}
	}
}

// 服务器挂起（响应头已到、正文传一半不再动）时，看门狗断开，用 Range 从断点续传；MD5 校验通过后解析。
func TestFetchResumesStalledDownload(t *testing.T) {
	body := sampleZip(t)
	sum := md5.Sum(body)
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" || strings.HasPrefix(r.Header.Get("User-Agent"), "Go-http-client") {
			http.Error(w, "no ua", http.StatusForbidden)
			return
		}
		n := requests.Add(1)
		start := 0
		if rg := r.Header.Get("Range"); rg != "" {
			start, _ = strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(rg, "bytes="), "-"))
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(body)-1, len(body)))
			w.Header().Set("Content-Length", strconv.Itoa(len(body)-start))
			w.WriteHeader(http.StatusPartialContent)
		} else {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.WriteHeader(http.StatusOK)
		}
		if n == 1 { // 第一次只给一半，然后挂起
			_, _ = w.Write(body[:len(body)/2])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		_, _ = w.Write(body[start:])
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), BaseURL: srv.URL + "/", IdleTimeout: 200 * time.Millisecond, Backoff: time.Millisecond}
	reports, err := c.Fetch(context.Background(), File{Name: "gpcw20231231.zip", Period: "2023-12-31", MD5: hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 4 || requests.Load() != 2 {
		t.Fatalf("reports=%d requests=%d", len(reports), requests.Load())
	}
}

func TestFetchRejectsMD5Mismatch(t *testing.T) {
	body := sampleZip(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(body) }))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), BaseURL: srv.URL + "/", Backoff: time.Millisecond}
	if _, err := c.Fetch(context.Background(), File{Name: "gpcw20231231.zip", MD5: "00"}); err == nil || !strings.Contains(err.Error(), "MD5") {
		t.Fatalf("want md5 error: %v", err)
	}
}

func TestListStopsOnClientError(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.NotFound(w, r)
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), BaseURL: srv.URL + "/", Backoff: time.Millisecond}
	if _, err := c.List(context.Background()); err == nil || requests.Load() != 1 {
		t.Fatalf("404 must not retry: %v requests=%d", err, requests.Load())
	}
}
