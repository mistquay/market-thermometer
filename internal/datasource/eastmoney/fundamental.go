package eastmoney

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
)

type FundamentalSource struct {
	Client   *http.Client
	Endpoint string
	Codes    []string
	// Pacer 是限速与熔断，nil 时用进程级共享的 ds.Eastmoney：与事件、研报、datacenter 指标共用同一风控面。
	Pacer *ds.Pacer
}

type pageReply[T any] struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Result  struct {
		Pages int `json:"pages"`
		Data  []T `json:"data"`
	} `json:"result"`
}

func fundamentalPages[T any](ctx context.Context, source *FundamentalSource, report, fields, sortColumns, filter string) ([]T, error) {
	if len(source.Codes) == 0 || len(source.Codes) > 50 {
		return nil, fmt.Errorf("东财财报单批须指定 1–50 只股票")
	}
	codes := make([]string, 0, len(source.Codes))
	for _, code := range source.Codes {
		if ds.KindOf(code) != ds.KindStock || strings.Trim(code, "0123456789") != "" {
			return nil, fmt.Errorf("无效的股票代码 %q", code)
		}
		codes = append(codes, strconv.Quote(code))
	}
	filter += "(SECURITY_CODE in (" + strings.Join(codes, ",") + "))"
	client := source.Client
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	pacer := source.Pacer
	if pacer == nil {
		pacer = ds.Eastmoney
	}
	endpoint := source.Endpoint
	if endpoint == "" {
		endpoint = datacenterURL
	}
	q := url.Values{"reportName": {report}, "columns": {fields}, "sortColumns": {sortColumns}, "filter": {filter}, "pageSize": {"500"}, "source": {"WEB"}, "client": {"WEB"}}
	var out []T
	const maxPages = 100
	for page := 1; page <= maxPages; page++ {
		if err := pacer.Wait(ctx); err != nil {
			return nil, err
		}
		q.Set("pageNumber", strconv.Itoa(page))
		body, err := ds.GetBodyOnce(ctx, client, endpoint+"?"+q.Encode(), nil)
		pacer.Observe(err)
		if err != nil {
			return nil, err
		}
		var reply pageReply[T]
		if err := json.Unmarshal(body, &reply); err != nil {
			return nil, err
		}
		if !reply.Success {
			return nil, fmt.Errorf("东财 %s: %s", report, reply.Message)
		}
		out = append(out, reply.Result.Data...)
		if len(reply.Result.Data) == 0 || page >= reply.Result.Pages {
			return out, nil
		}
	}
	return nil, fmt.Errorf("东财 %s: 分页超过 %d 页", report, maxPages)
}

func (s *FundamentalSource) Quarter(ctx context.Context, date string) ([]ds.Fundamental, error) {
	type earnings struct {
		Code    string   `json:"SECURITY_CODE"`
		Notice  string   `json:"NOTICE_DATE"`
		ROE     *float64 `json:"WEIGHTAVG_ROE"`
		Profit  *float64 `json:"SJLTZ"`
		Revenue *float64 `json:"YSTZ"`
	}
	type balance struct {
		Code      string   `json:"SECURITY_CODE"`
		Notice    string   `json:"NOTICE_DATE"`
		DebtRatio *float64 `json:"DEBT_ASSET_RATIO"`
	}
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return nil, err
	}
	earn, err := fundamentalPages[earnings](ctx, s, "RPT_LICO_FN_CPD", "SECURITY_CODE,NOTICE_DATE,WEIGHTAVG_ROE,SJLTZ,YSTZ", "SECURITY_CODE", fmt.Sprintf("(REPORTDATE='%s')", date))
	if err != nil {
		return nil, err
	}
	if len(earn) == 0 {
		return nil, nil
	}
	balanceRows, err := fundamentalPages[balance](ctx, s, "RPT_DMSK_FN_BALANCE", "SECURITY_CODE,NOTICE_DATE,DEBT_ASSET_RATIO", "SECURITY_CODE", fmt.Sprintf("(REPORT_DATE='%s')", date))
	if err != nil {
		return nil, err
	}
	byCode := map[string]balance{}
	for _, row := range balanceRows {
		if row.DebtRatio != nil {
			byCode[row.Code] = row
		}
	}
	var out []ds.Fundamental
	for _, row := range earn {
		if !slices.Contains(s.Codes, row.Code) || len(row.Notice) < 10 {
			continue
		}
		f := ds.Fundamental{Code: row.Code, ReportDate: date, Published: row.Notice[:10], ROE: row.ROE, ProfitYoY: row.Profit, RevenueYoY: row.Revenue}
		if x := byCode[row.Code]; x.DebtRatio != nil && len(x.Notice) >= 10 {
			f.DebtRatio = x.DebtRatio
			f.Published = max(f.Published, x.Notice[:10])
		}
		out = append(out, f)
	}
	return out, nil
}

func (s *FundamentalSource) Dividends(ctx context.Context, from, to string) ([]ds.CashDividend, error) {
	type dividend struct {
		Code       string  `json:"SECURITY_CODE"`
		ExDate     string  `json:"EX_DIVIDEND_DATE"`
		ReportDate string  `json:"REPORT_DATE"`
		Cash       float64 `json:"PRETAX_BONUS_RMB"`
	}
	for _, date := range []string{from, to} {
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return nil, err
		}
	}
	rows, err := fundamentalPages[dividend](ctx, s, "RPT_SHAREBONUS_DET", "SECURITY_CODE,EX_DIVIDEND_DATE,REPORT_DATE,PRETAX_BONUS_RMB", "EX_DIVIDEND_DATE,SECURITY_CODE", fmt.Sprintf("(EX_DIVIDEND_DATE>='%s')(EX_DIVIDEND_DATE<='%s')", from, to))
	if err != nil {
		return nil, err
	}
	var out []ds.CashDividend
	for _, r := range rows {
		if len(r.ExDate) >= 10 && len(r.ReportDate) >= 10 && r.Cash > 0 && slices.Contains(s.Codes, r.Code) {
			out = append(out, ds.CashDividend{Code: r.Code, ExDate: r.ExDate[:10], ReportDate: r.ReportDate[:10], CashPerShare: r.Cash / 10})
		}
	}
	return out, nil
}
