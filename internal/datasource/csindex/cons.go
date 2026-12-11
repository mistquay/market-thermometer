package csindex

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	ds "market-thermometer/internal/datasource"
)

// v4 P4：指数成分名单（云图左栏“沪深300”“中证A500”范围）。
// 来源是中证官网每天生成的成分文件 <代码>cons.xls（境内外实测 oss-ch 域名可直接下载，旧的 csi-web-dev 域名 403）。
// 请求经 PaceCSIndex 限速、只请求一次不重试；403 等封禁错误原样返回，由调用方决定保留上次名单（不缓存失败）。

const consURL = "https://oss-ch.csindex.com.cn/static/html/csindex/public/uploads/file/autofile/cons/%scons.xls"

// FetchConstituents 下载并解析指数成分文件，返回六位成分代码（去重、保持文件顺序）。
func FetchConstituents(ctx context.Context, client *http.Client, indexCode string) ([]string, error) {
	if err := ds.PaceCSIndex(ctx); err != nil {
		return nil, err
	}
	body, err := ds.GetBodyOnce(ctx, client, fmt.Sprintf(consURL, indexCode), nil)
	if err != nil {
		return nil, fmt.Errorf("中证官网成分文件 %s：%w", indexCode, err)
	}
	return ParseConstituents(body, indexCode)
}

// ParseConstituents 从成分文件的第一个工作表里取“成份券代码”列；文件里的指数代码列与请求不符时报错（防止拿错文件）。
func ParseConstituents(body []byte, indexCode string) ([]string, error) {
	grid, err := ReadXLSFirstSheet(body)
	if err != nil {
		return nil, err
	}
	if len(grid) < 2 {
		return nil, fmt.Errorf("成分文件 %s 没有数据行", indexCode)
	}
	codeCol, indexCol := -1, -1
	for i, h := range grid[0] {
		switch {
		case strings.Contains(h, "成份券代码") || strings.Contains(h, "成分券代码") || strings.Contains(strings.ToLower(h), "constituent code"):
			codeCol = i
		case strings.Contains(h, "指数代码") || strings.Contains(strings.ToLower(h), "index code"):
			indexCol = i
		}
	}
	if codeCol < 0 {
		return nil, fmt.Errorf("成分文件 %s 找不到成份券代码列", indexCode)
	}
	seen := map[string]bool{}
	var out []string
	for _, row := range grid[1:] {
		if codeCol >= len(row) {
			continue
		}
		if indexCol >= 0 && indexCol < len(row) && row[indexCol] != "" && padCode(row[indexCol]) != indexCode {
			return nil, fmt.Errorf("成分文件指数代码是 %s，不是 %s", row[indexCol], indexCode)
		}
		code := padCode(row[codeCol])
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out, nil
}

// padCode 把单元格里的代码规整为六位数字（数字单元格会丢掉前导 0）；不是纯数字返回空。
func padCode(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 6 {
		return ""
	}
	for _, r := range v {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return strings.Repeat("0", 6-len(v)) + v
}
