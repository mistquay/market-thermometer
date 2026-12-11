package tdx

import (
	"fmt"
	"strings"
	"time"

	"github.com/bensema/gotdx"
	"github.com/bensema/gotdx/types"

	ds "market-thermometer/internal/datasource"
)

// T1：通达信 MAC 行业/概念板块接口。必须用 MAC 专用主站（MACHostAddresses + NewMAC），
// 不是普通行情主站（第一轮 spike 连错主站误判不可用，见 docs/tdx-capabilities.md RA4）。
// 单连接串行调用；接口间隔（≥350ms）与单轮调用上限由同步侧（job.TDXBoardSyncer）控制。

// 板块类型（gotdx types.BoardType*）：行业 0、概念 3。
// v4 P4：类型 7 是一级行业（约 30 个，gotdx 没有常量），类型 1 是三级行业（约 345 个，gotdx 称 HY2）；
// 类型 0 是现用的二级行业（128 个）。三类的成分分页接口与类型 0 相同（每页 80 只），2026-12-11 实测一致。
const (
	BoardTypeIndustry   = types.BoardTypeHY
	BoardTypeConcept    = types.BoardTypeGN
	BoardTypeIndustryL1 = uint16(7)
	BoardTypeIndustryL3 = types.BoardTypeHY2
)

// MACBoard 是一个板块条目（代码为通达信板块代码，行业如 881116、概念如 885xxx）。
type MACBoard struct {
	Code string
	Name string
}

// MACMember 是一个板块成分股（六位纯代码 + 市场编号）。
type MACMember struct {
	Code   string
	Market uint16
}

// MACBoardClient 抽象 MAC 板块底层分页接口，供同步逻辑用假实现测试（不真连网络）。
// 空页表示翻页结束；错误由同步侧按「单板块失败跳过 / 列表失败整类保留旧数据」处理。
type MACBoardClient interface {
	BoardListPage(boardType uint16, start, pageSize uint16) ([]MACBoard, error)
	BoardMembersPage(boardCode string, start uint32, pageSize uint8) ([]MACMember, error)
	Close() error
}

// macBoardClient 是真实 MAC 主站客户端：单连接模式（池大小 1、关闭空数据换节点）。
type macBoardClient struct {
	c *gotdx.Client
}

// NewMACBoardClient 构造 MAC 专用主站客户端并连接。逐台尝试内置 MAC 主站：
// 拨号成功不代表协议可用（部分主站接受 TCP 但立即断连），用一页轻量板块列表探测，
// 失败换下一台；全部失败返回错误。探测失败记入源健康（host=tdx-mac）。
func NewMACBoardClient() (MACBoardClient, error) {
	addrs := gotdx.MACHostAddresses()
	if len(addrs) == 0 {
		return nil, fmt.Errorf("tdx: 没有 MAC 主站地址")
	}
	var lastErr error
	for i, addr := range addrs {
		pool := append([]string(nil), addrs[:i]...)
		pool = append(pool, addrs[i+1:]...)
		c := gotdx.NewMAC(
			gotdx.WithMacTCPAddress(addr),
			gotdx.WithMacTCPAddressPool(pool...),
			gotdx.WithSingleConnectionMode(),
			gotdx.WithTimeoutSec(8),
		)
		if err := c.ConnectMAC(); err != nil {
			lastErr = err
			_ = c.Disconnect()
			continue
		}
		t0 := time.Now()
		if _, err := c.GetMACBoardList(BoardTypeIndustry, 0, 1); err != nil {
			ds.RecordSourceHealth("tdx-mac", 0, time.Since(t0), true)
			lastErr = err
			_ = c.Disconnect()
			continue
		}
		ds.RecordSourceHealth("tdx-mac", 200, time.Since(t0), false)
		return &macBoardClient{c: c}, nil
	}
	return nil, fmt.Errorf("tdx MAC 连接：%w", lastErr)
}

func (m *macBoardClient) BoardListPage(boardType uint16, start, pageSize uint16) ([]MACBoard, error) {
	reply, err := m.c.GetMACBoardList(boardType, start, pageSize)
	if err != nil {
		return nil, err
	}
	out := make([]MACBoard, 0, len(reply.List))
	for _, item := range reply.List {
		code := strings.TrimSpace(item.Code)
		if code == "" {
			continue
		}
		out = append(out, MACBoard{Code: code, Name: strings.TrimSpace(item.Name)})
	}
	return out, nil
}

func (m *macBoardClient) BoardMembersPage(boardCode string, start uint32, pageSize uint8) ([]MACMember, error) {
	// 排序参数与 gotdx MACBoardMembers 默认一致（14=涨跌幅、1=降序），只取代码不取行情。
	reply, err := m.c.GetMACBoardMembers(boardCode, 14, start, pageSize, 1)
	if err != nil {
		return nil, err
	}
	out := make([]MACMember, 0, len(reply.Stocks))
	for _, item := range reply.Stocks {
		code := normalizeMemberCode(item.Symbol)
		if code == "" {
			continue
		}
		out = append(out, MACMember{Code: code, Market: item.Market})
	}
	return out, nil
}

func (m *macBoardClient) Close() error { return m.c.Disconnect() }

// normalizeMemberCode 统一成分股代码为六位纯数字：去掉可能的 SH/SZ/BJ 前缀与空白，
// 非六位数字（指数、板块伪代码等）丢弃。外部文本按纯文本处理，不拼 SQL/shell。
func normalizeMemberCode(raw string) string {
	code := strings.TrimSpace(raw)
	for _, prefix := range []string{"SH", "SZ", "BJ", "sh", "sz", "bj"} {
		if strings.HasPrefix(code, prefix) {
			code = code[len(prefix):]
			break
		}
	}
	if len(code) != 6 {
		return ""
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return code
}

// IndustryL1Boards 取全部一级行业板块（类型 7，约 30 个，一页取完）的自身行情（v4 P4 云图一级行业涨跌）。
// 与 IndustryBoards 共用扫描客户端的 MAC 连接；job.HomeMarket 用可选接口调用，假实现不必实现它。
func (m *marketScanClient) IndustryL1Boards() ([]BoardQuote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mac == nil {
		c, err := dialMAC()
		if err != nil {
			return nil, err
		}
		m.mac = c
	}
	t0 := time.Now()
	reply, err := m.mac.GetMACBoardList(BoardTypeIndustryL1, 0, 100)
	if err != nil {
		ds.RecordSourceHealth("tdx-mac", 0, time.Since(t0), true)
		_ = m.mac.Disconnect()
		m.mac = nil
		return nil, err
	}
	ds.RecordSourceHealth("tdx-mac", 200, time.Since(t0), false)
	out := make([]BoardQuote, 0, len(reply.List))
	for _, it := range reply.List {
		code := strings.TrimSpace(it.Code)
		if code == "" {
			continue
		}
		out = append(out, BoardQuote{Code: code, Name: strings.TrimSpace(it.Name), Price: round4(it.Price), PreClose: round4(it.PreClose)})
	}
	return out, nil
}
