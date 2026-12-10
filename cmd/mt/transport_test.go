package main

import (
	"net/url"
	"testing"

	"market-thermometer/internal/config"
)

// 配置热重载多次也复用同一个 Transport，并且空闲连接有超时；直连不读取环境变量代理。
func TestSharedTransportReusedAcrossReloads(t *testing.T) {
	first, second := directTransport(), directTransport()
	if first != second {
		t.Fatal("direct transport must be reused across reloads")
	}
	if first.IdleConnTimeout <= 0 {
		t.Fatalf("IdleConnTimeout = %v, want > 0", first.IdleConnTimeout)
	}
	if first.Proxy != nil {
		t.Fatal("direct transport must not use environment proxies")
	}
	if c := directHTTP(0); c.Transport != first {
		t.Fatal("directHTTP must share the direct transport")
	}

	proxy, _ := url.Parse("http://127.0.0.1:7890")
	proxied := sharedTransport(proxy)
	if proxied == first || proxied.Proxy == nil {
		t.Fatal("proxied transport must be separate and use the proxy")
	}
	again, _ := url.Parse("http://127.0.0.1:7890")
	if sharedTransport(again) != proxied {
		t.Fatal("same proxy must reuse its transport")
	}

	cfg := config.Default()
	cfg.HTTPProxy = "http://127.0.0.1:7890"
	for range 2 { // 模拟两次热重载
		tr, err := outboundTransport(cfg, true)
		if err != nil || tr != proxied {
			t.Fatalf("outboundTransport proxied = %p %v, want %p", tr, err, proxied)
		}
		if tr, _ := outboundTransport(cfg, false); tr != first {
			t.Fatal("outboundTransport direct must reuse the direct transport")
		}
		env, err := buildNotifyEnv(cfg.HTTPProxy)
		if err != nil {
			t.Fatal(err)
		}
		if env.HTTP.Transport != first || env.Proxy.Transport != proxied {
			t.Fatal("notify clients must reuse shared transports")
		}
	}
}
