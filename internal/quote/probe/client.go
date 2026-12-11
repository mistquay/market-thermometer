package probe

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/bensema/gotdx"
	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

// Quoter 是实测用到的通达信行情主站接口（单连接串行），抽出来便于用假实现测试。
type Quoter interface {
	Quotes(markets []uint8, codes []string) ([]proto.SecurityQuote, error)
	Minute(market uint8, code string) ([]proto.MinuteTimeData, error)
	Ticks(market uint8, code string, start, count uint16) ([]proto.TransactionData, error)
	List(start, count uint16) ([]proto.QuoteListItem, error)
	Close() error
}

// MAC 是实测用到的通达信 MAC 主站接口（异动监控、行业板块行情、板块成分报价）。
type MAC interface {
	Monitor(market uint8, start, count uint16) ([]proto.MACMarketMonitorItem, error)
	Boards(start, size uint16) ([]proto.MACBoardListItem, error)
	Members(board string, start uint32, size uint8) ([]proto.MACBoardMemberQuoteItem, uint32, error)
	Close() error
}

// HTTPGet 取一个 URL 的响应体（腾讯批量报价）。
type HTTPGet func(ctx context.Context, url string) ([]byte, error)

// tdxQuoter 是真实实现：一台主站、一条连接。
type tdxQuoter struct{ c *gotdx.Client }

// DialTDX 连接指定的通达信行情主站（不使用地址池，便于逐台比较），返回连接耗时。
func DialTDX(host string) (Quoter, time.Duration, error) {
	c := gotdx.New(gotdx.WithTCPAddress(host), gotdx.WithSingleConnectionMode(), gotdx.WithTimeoutSec(5))
	t0 := time.Now()
	if _, err := c.Connect(); err != nil {
		_ = c.Disconnect()
		return nil, time.Since(t0), err
	}
	return &tdxQuoter{c: c}, time.Since(t0), nil
}

// TDXHosts 返回内置的通达信行情主站地址。
func TDXHosts() []string { return gotdx.MainHostAddresses() }

func (q *tdxQuoter) Quotes(markets []uint8, codes []string) ([]proto.SecurityQuote, error) {
	r, err := q.c.GetSecurityQuotes(markets, codes)
	if err != nil {
		return nil, err
	}
	return r.List, nil
}

func (q *tdxQuoter) Minute(market uint8, code string) ([]proto.MinuteTimeData, error) {
	r, err := q.c.GetMinuteTimeData(market, code)
	if err != nil {
		return nil, err
	}
	return r.List, nil
}

func (q *tdxQuoter) Ticks(market uint8, code string, start, count uint16) ([]proto.TransactionData, error) {
	r, err := q.c.GetTransactionData(market, code, start, count)
	if err != nil {
		return nil, err
	}
	return r.List, nil
}

// List 按代码排序取全部 A 股（types.CategoryA）的排序行情列表一页。
func (q *tdxQuoter) List(start, count uint16) ([]proto.QuoteListItem, error) {
	r, err := q.c.GetQuotesList(types.CategoryA, start, count, types.SortCode, false, 0)
	if err != nil {
		return nil, err
	}
	return r.List, nil
}

func (q *tdxQuoter) Close() error { return q.c.Disconnect() }

// macClient 是真实 MAC 主站实现。
type macClient struct{ c *gotdx.Client }

// DialMAC 逐台尝试 MAC 主站（拨号成功不代表协议可用，用一次板块列表确认），返回第几台与连接耗时。
func DialMAC() (MAC, int, time.Duration, error) {
	addrs := gotdx.MACHostAddresses()
	var lastErr error = fmt.Errorf("没有 MAC 主站地址")
	for i, addr := range addrs {
		c := gotdx.NewMAC(gotdx.WithMacTCPAddress(addr), gotdx.WithSingleConnectionMode(), gotdx.WithTimeoutSec(8))
		t0 := time.Now()
		if err := c.ConnectMAC(); err != nil {
			lastErr = err
			_ = c.Disconnect()
			continue
		}
		if _, err := c.GetMACBoardList(types.BoardTypeHY, 0, 1); err != nil {
			lastErr = err
			_ = c.Disconnect()
			continue
		}
		return &macClient{c: c}, i + 1, time.Since(t0), nil
	}
	return nil, 0, 0, lastErr
}

func (m *macClient) Monitor(market uint8, start, count uint16) ([]proto.MACMarketMonitorItem, error) {
	r, err := m.c.GetMACMarketMonitor(market, start, count)
	if err != nil {
		return nil, err
	}
	return r.List, nil
}

// Boards 取通达信行业板块（自身行情：价、昨收、涨速，以及领涨代表股）。
func (m *macClient) Boards(start, size uint16) ([]proto.MACBoardListItem, error) {
	r, err := m.c.GetMACBoardList(types.BoardTypeHY, start, size)
	if err != nil {
		return nil, err
	}
	return r.List, nil
}

func (m *macClient) Members(board string, start uint32, size uint8) ([]proto.MACBoardMemberQuoteItem, uint32, error) {
	r, err := m.c.GetMACBoardMembersQuotes(board, 0, start, size, 0)
	if err != nil {
		return nil, 0, err
	}
	return r.Stocks, r.Total, nil
}

func (m *macClient) Close() error { return m.c.Disconnect() }

// NewHTTPGet 返回一个只读 GET（5 秒超时、非 2xx 视为失败）。
func NewHTTPGet() HTTPGet {
	hc := &http.Client{Timeout: 5 * time.Second}
	return func(ctx context.Context, url string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		resp, err := hc.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return io.ReadAll(resp.Body)
	}
}
