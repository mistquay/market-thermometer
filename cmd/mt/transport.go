package main

import (
	"net/http"
	"net/url"
	"sync"
	"time"
)

// transportIdleTimeout 让长期不用的空闲连接自动关闭（零值 http.Transport 永不关闭空闲连接）。
const transportIdleTimeout = 90 * time.Second

// 出站连接池按代理地址复用：配置热重载会重建全部数据源，以前每次都 new 一个 http.Transport，
// 旧连接池里的空闲长连接没有超时、也没人关闭，重载几次就积下一批。现在同一代理（"" 为直连）
// 始终共用一个 Transport，各数据源仍各自用自己的 http.Client（超时不同）。
var (
	transportsMu sync.Mutex
	transports   = map[string]*http.Transport{}
)

// sharedTransport 返回 proxy 对应的共享 Transport；proxy 为空表示直连（不读取环境变量代理）。
func sharedTransport(proxy *url.URL) *http.Transport {
	key := ""
	if proxy != nil {
		key = proxy.String()
	}
	transportsMu.Lock()
	defer transportsMu.Unlock()
	if t, ok := transports[key]; ok {
		return t
	}
	t := &http.Transport{Proxy: nil, IdleConnTimeout: transportIdleTimeout}
	if proxy != nil {
		t.Proxy = http.ProxyURL(proxy)
	}
	transports[key] = t
	return t
}

// directTransport 是直连出站请求共用的 Transport。
func directTransport() *http.Transport { return sharedTransport(nil) }
