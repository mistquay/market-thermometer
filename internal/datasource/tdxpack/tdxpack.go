// Package tdxpack 下载并解析通达信官网每日盘后增量包（g4day/{YYYYMMDD}.zip，P10-A1）。
//
// 接口与二进制布局参考 simonlin1212/a-stock-data (Apache-2.0) SKILL.md §1.3「通达信官网盘后包」
// （其布局又参考 jing2uo/tdx2db，MIT）：
//   - URL：https://www.tdx.com.cn/products/data/data/g4day/{YYYYMMDD}.zip，非交易日 / 未发布返回 404；
//   - 每个市场（sh/sz/bj）一对文件 {mkt}{YYMMDD}.cod（代码表，150 字节/条）与 .md1（行情块，512 字节/块）；
//   - .cod：[0:6] 代码（6 位 ASCII 数字）、[32:34] 行情块序号 uint16 LE、[40:72] GBK 名称（\x00 结尾）；
//   - .md1 块：[4:12] 昨收、[12:44] 开高低收（4×float64 LE）、[56:64] 成交量 uint64（个股为股）、[72:80] 成交额 float64（元）；
//   - close<=0 的块（880/881 等通达信自编板块指数）跳过；北交所文件 20220506 起才有；
//   - 校验：整块长度、条数一致、代码 6 位数字且不重复、序号不重复不越界、数值有限、名称为合法 GBK 且非空、
//     每个市场有价记录不少于实测下限（沪 10000 / 深 3000 / 京 50），任一不符按文件残缺报错，不把部分市场当全市场。
package tdxpack

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"

	ds "market-thermometer/internal/datasource"
)

const (
	packageURL = "https://www.tdx.com.cn/products/data/data/g4day/%s.zip"
	// BJFirstDay：盘后包从这一天起带北交所文件（参考 SKILL 2026-09-20 二分实测）。
	BJFirstDay = "20220506"

	codRecord = 150
	md1Block  = 512
	// maxEntry 单个解压文件上限（真实包解压后约 10–20MB），防压缩炸弹。
	maxEntry = 64 << 20
)

// DefaultMinPriced 是每个市场有价记录的最少行数（参考 SKILL 实测下限）。
var DefaultMinPriced = map[string]int{"sh": 10000, "sz": 3000, "bj": 50}

// ErrNotPublished 表示该日没有盘后包（非交易日、当日包尚未发布或早于官网保留范围），不是接口故障。
var ErrNotPublished = errors.New("通达信盘后包不存在：非交易日、当日包尚未发布（通常收盘后数小时）或早于官网保留范围")

// Row 是盘后包中某证券当日日线。
type Row struct {
	Date      string  `json:"date"`   // YYYY-MM-DD
	Market    string  `json:"market"` // sh / sz / bj
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	PrevClose float64 `json:"prevClose"`
	Open      float64 `json:"open"`
	High      float64 `json:"high"`
	Low       float64 `json:"low"`
	Close     float64 `json:"close"`
	Volume    float64 `json:"volume"` // 个股为股（指数等特殊代码为通达信原值）
	Amount    float64 `json:"amount"` // 元
}

// Options 控制解析下限（测试可注入小值）。
type Options struct {
	MinPriced map[string]int
}

// Client 下载盘后包。
type Client struct {
	HTTP    *http.Client
	URLFmt  string // 测试可替换，含一个 %s（YYYYMMDD）
	Options Options
}

func New(c *http.Client) *Client {
	if c == nil {
		c = &http.Client{Timeout: 120 * time.Second}
	}
	return &Client{HTTP: c, URLFmt: packageURL}
}

// Fetch 下载并解析 date（YYYY-MM-DD 或 YYYYMMDD）当日盘后包。
func (c *Client) Fetch(ctx context.Context, date string) ([]Row, error) {
	ymd, err := normalizeYMD(date)
	if err != nil {
		return nil, err
	}
	format := c.URLFmt
	if format == "" {
		format = packageURL
	}
	u := fmt.Sprintf(format, ymd)
	body, err := ds.GetBodyOnce(ctx, c.HTTP, u, nil)
	if err != nil {
		var he *ds.HTTPError
		if errors.As(err, &he) && he.Status == http.StatusNotFound {
			return nil, fmt.Errorf("%s: %w", ymd, ErrNotPublished)
		}
		return nil, fmt.Errorf("tdxpack %s: %w", ymd, err)
	}
	return Parse(body, ymd, c.Options)
}

func normalizeYMD(date string) (string, error) {
	date = strings.TrimSpace(date)
	for _, layout := range []string{"20060102", time.DateOnly} {
		if t, err := time.Parse(layout, date); err == nil {
			return t.Format("20060102"), nil
		}
	}
	return "", fmt.Errorf("tdxpack: 非法日期 %q", date)
}

// Parse 解析盘后包 zip 内容。ymd 为 YYYYMMDD。
func Parse(content []byte, ymd string, opt Options) ([]Row, error) {
	if _, err := time.Parse("20060102", ymd); err != nil {
		return nil, fmt.Errorf("tdxpack: 非法日期 %q", ymd)
	}
	if !bytes.HasPrefix(content, []byte("PK")) {
		return nil, errors.New("tdxpack: 盘后包不是 zip 文件，可能是错误页")
	}
	zr, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, fmt.Errorf("tdxpack: 无法解压: %w", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}
	minPriced := opt.MinPriced
	if minPriced == nil {
		minPriced = DefaultMinPriced
	}
	date := ymd[:4] + "-" + ymd[4:6] + "-" + ymd[6:]
	var rows []Row
	for _, market := range []string{"sh", "sz", "bj"} {
		codName, mdName := market+ymd[2:]+".cod", market+ymd[2:]+".md1"
		codF, mdF := files[codName], files[mdName]
		if market == "bj" && ymd < BJFirstDay && codF == nil && mdF == nil {
			continue // 这天之前的包还没有北交所文件
		}
		if codF == nil || mdF == nil {
			return nil, fmt.Errorf("tdxpack: 盘后包缺少 %s/%s，格式可能已变", codName, mdName)
		}
		cod, err := readEntry(codF)
		if err != nil {
			return nil, err
		}
		md1, err := readEntry(mdF)
		if err != nil {
			return nil, err
		}
		got, err := parseMarket(market, date, cod, md1)
		if err != nil {
			return nil, err
		}
		if len(got) < minPriced[market] {
			return nil, fmt.Errorf("tdxpack: %s 市场只有 %d 条有价记录（实测下限 %d），文件可能残缺或格式已变", market, len(got), minPriced[market])
		}
		rows = append(rows, got...)
	}
	return rows, nil
}

func readEntry(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxEntry {
		return nil, fmt.Errorf("tdxpack: %s 解压后过大（%d 字节）", f.Name, f.UncompressedSize64)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("tdxpack: 无法打开 %s: %w", f.Name, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxEntry+1))
	if err != nil {
		return nil, fmt.Errorf("tdxpack: 无法解压 %s: %w", f.Name, err)
	}
	if len(data) > maxEntry {
		return nil, fmt.Errorf("tdxpack: %s 解压后过大", f.Name)
	}
	return data, nil
}

func parseMarket(market, date string, cod, md1 []byte) ([]Row, error) {
	if len(cod)%codRecord != 0 || len(md1)%md1Block != 0 {
		return nil, fmt.Errorf("tdxpack: %s 代码表或行情块长度不是整块，文件可能被截断", market)
	}
	if len(cod)/codRecord != len(md1)/md1Block {
		return nil, fmt.Errorf("tdxpack: %s 代码表 %d 条、行情块 %d 块，对不上", market, len(cod)/codRecord, len(md1)/md1Block)
	}
	decoder := simplifiedchinese.GBK.NewDecoder()
	codes := make(map[string]bool, len(cod)/codRecord)
	seqs := make(map[uint16]bool, len(cod)/codRecord)
	var rows []Row
	for off := 0; off < len(cod); off += codRecord {
		rec := cod[off : off+codRecord]
		code := strings.TrimRight(string(rec[0:6]), "\x00 ")
		if !isSixDigits(code) {
			return nil, fmt.Errorf("tdxpack: %s 代码表出现非 6 位数字代码 %q，格式可能已变", market, code)
		}
		seq := binary.LittleEndian.Uint16(rec[32:34])
		if codes[code] || seqs[seq] {
			return nil, fmt.Errorf("tdxpack: %s 代码表有重复的代码 / 行情块序号（%s, seq=%d）", market, code, seq)
		}
		codes[code], seqs[seq] = true, true
		start := int(seq) * md1Block
		if start+md1Block > len(md1) {
			return nil, fmt.Errorf("tdxpack: %s%s 行情块越界（seq=%d）", market, code, seq)
		}
		block := md1[start : start+md1Block]
		f64 := func(at int) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(block[at : at+8])) }
		prevClose, open, high, low, closePx, amount := f64(4), f64(12), f64(20), f64(28), f64(36), f64(72)
		for _, v := range []float64{prevClose, open, high, low, closePx, amount} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("tdxpack: %s%s 行情块出现非有限数值，文件可能已损坏", market, code)
			}
		}
		if closePx <= 0 {
			continue // 880/881 等自编板块指数当日无价，整块为 0，不是证券
		}
		volume := binary.LittleEndian.Uint64(block[56:64])
		rawName := rec[40:72]
		if i := bytes.IndexByte(rawName, 0); i >= 0 {
			rawName = rawName[:i]
		}
		nameBytes, err := decoder.Bytes(rawName)
		name := strings.TrimSpace(string(nameBytes))
		if err != nil || strings.ContainsRune(name, '�') {
			return nil, fmt.Errorf("tdxpack: %s%s 的名称不是 GBK，文件可能已损坏", market, code)
		}
		if name == "" {
			return nil, fmt.Errorf("tdxpack: %s%s 有价格却没有名称，文件可能已损坏", market, code)
		}
		rows = append(rows, Row{
			Date: date, Market: market, Code: code, Name: name,
			PrevClose: round(prevClose, 4), Open: round(open, 4), High: round(high, 4), Low: round(low, 4),
			Close: round(closePx, 4), Volume: float64(volume), Amount: round(amount, 2),
		})
	}
	return rows, nil
}

func isSixDigits(s string) bool {
	if len(s) != 6 {
		return false
	}
	for i := 0; i < 6; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func round(v float64, places int) float64 {
	p := math.Pow10(places)
	return math.Round(v*p) / p
}
