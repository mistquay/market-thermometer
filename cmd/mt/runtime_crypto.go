package main

import (
	"net/http"
	"time"

	"market-thermometer/internal/config"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/plugin"
)

func (a *app) applyRuntimeCrypto(cfg *config.Config) []string {
	cryptoNames := activePluginsOfKind(plugin.KindCrypto, cfg.Crypto.Sources)
	var klineSrcs []ds.KlineSource
	if tr, err := outboundTransport(cfg, cfg.Crypto.Proxy); err == nil {
		for _, name := range cryptoNames {
			if src, buildErr := ds.BuildKline(name, ds.Env{
				HTTP: &http.Client{Timeout: 30 * time.Second, Transport: tr},
				Now:  time.Now, Options: cfg.Crypto.Options[name],
			}); buildErr == nil {
				klineSrcs = append(klineSrcs, src)
			}
		}
	}
	cryptoSyms := cfg.Crypto.Symbols
	if len(klineSrcs) > 0 && len(cryptoSyms) == 0 {
		cryptoSyms = []string{"BTCUSDT", "ETHUSDT"}
	}
	a.crypto.Reconfigure(klineSrcs, cryptoSyms, cfg.Crypto.History, time.Duration(cfg.Crypto.EveryMin)*time.Minute)
	a.crypto.SetPrimary(cfg.Crypto.Primary)
	a.store.SetCryptoPrimary(cfg.Crypto.Primary)
	var perpSrcs []ds.KlineSource
	if cfg.Crypto.Perp.Enabled {
		if tr, err := outboundTransport(cfg, cfg.Crypto.Proxy); err == nil {
			for _, name := range activePluginsOfKind(plugin.KindCrypto, cfg.Crypto.Perp.Venues) {
				if src, buildErr := ds.BuildKline(name, ds.Env{
					HTTP: &http.Client{Timeout: 30 * time.Second, Transport: tr},
					Now:  time.Now, Options: cfg.Crypto.Options[name],
				}); buildErr == nil {
					perpSrcs = append(perpSrcs, src)
				}
			}
		}
	}
	a.crypto.ReconfigurePerp(cfg.Crypto.Perp, perpSrcs)
	return cryptoNames
}
