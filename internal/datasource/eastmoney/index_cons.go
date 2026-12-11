package eastmoney

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	ds "market-thermometer/internal/datasource"
)

// v4 P4：指数成分名单的备用来源——东财数据中心报表 RPT_INDEX_TS_COMPONENT。
// 报表用 TYPE 区分指数，2026-12-11 实测与中证官网成分文件逐只比对一致：TYPE=1 沪深300（300 只）、TYPE=6 中证A500（500 只）。
// 请求走进程级东财限速器（ds.Eastmoney，含 10 分钟封禁冷却）。

// IndexComponentTypes 是指数代码 → 报表 TYPE 值；不在表里的指数没有备用来源。
var IndexComponentTypes = map[string]string{"000300": "1", "000510": "6"}

// FetchIndexComponents 分页取指数成分代码（每页 500 条）。
func FetchIndexComponents(ctx context.Context, client *http.Client, indexCode string) ([]string, error) {
	typ, ok := IndexComponentTypes[indexCode]
	if !ok {
		return nil, fmt.Errorf("东财数据中心没有指数 %s 的成分报表", indexCode)
	}
	var out []string
	seen := map[string]bool{}
	for page := 1; page <= 10; page++ {
		q := url.Values{
			"reportName":  {"RPT_INDEX_TS_COMPONENT"},
			"columns":     {"SECURITY_CODE,TYPE"},
			"filter":      {fmt.Sprintf(`(TYPE="%s")`, typ)},
			"sortColumns": {"SECURITY_CODE"},
			"sortTypes":   {"1"},
			"pageSize":    {"500"},
			"pageNumber":  {strconv.Itoa(page)},
		}
		if err := ds.Eastmoney.Wait(ctx); err != nil {
			return nil, err
		}
		body, err := ds.GetBodyOnce(ctx, client, datacenterURL+"?"+q.Encode(), nil)
		ds.Eastmoney.Observe(err)
		if err != nil {
			return nil, fmt.Errorf("东财指数成分 %s：%w", indexCode, err)
		}
		codes, pages, err := ParseIndexComponents(body, typ)
		if err != nil {
			return nil, fmt.Errorf("东财指数成分 %s：%w", indexCode, err)
		}
		for _, c := range codes {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
		if page >= pages {
			break
		}
	}
	return out, nil
}

// ParseIndexComponents 解析一页报表，只收 TYPE 与请求一致的六位代码；返回代码与总页数。
func ParseIndexComponents(body []byte, typ string) ([]string, int, error) {
	var r struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Result  *struct {
			Pages int `json:"pages"`
			Data  []struct {
				Code string `json:"SECURITY_CODE"`
				Type string `json:"TYPE"`
			} `json:"data"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, 0, err
	}
	if !r.Success || r.Result == nil {
		return nil, 0, fmt.Errorf("报表返回失败：%s", r.Message)
	}
	out := make([]string, 0, len(r.Result.Data))
	for _, d := range r.Result.Data {
		if d.Type != typ || len(d.Code) != 6 {
			continue
		}
		if _, err := strconv.Atoi(d.Code); err != nil {
			continue
		}
		out = append(out, d.Code)
	}
	return out, r.Result.Pages, nil
}
