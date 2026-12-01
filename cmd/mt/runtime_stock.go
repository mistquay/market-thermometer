package main

import (
	"log"
	"net/http"
	"slices"
	"time"

	"market-thermometer/internal/config"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/plugin"
)

func (a *app) applyRuntimeStock(env ds.Env, cfg *config.Config) ([]ds.StockSource, []ds.StockSource) {
	built := map[string]ds.StockSource{}
	buildStockList := func(names []string) []ds.StockSource {
		var out []ds.StockSource
		for _, name := range names {
			if !isPluginActive(plugin.KindStock, name) {
				continue
			}
			if src, ok := built[name]; ok {
				out = append(out, src)
				continue
			}
			e := env
			e.Options = cfg.Stocks.Options[name]
			e.HTTP = &http.Client{Timeout: 5 * time.Minute, Transport: &http.Transport{Proxy: nil}}
			src, err := ds.BuildStock(name, e)
			if err != nil {
				log.Printf("跳过未就绪个股数据源 %s: %v", name, err)
				continue
			}
			built[name] = src
			out = append(out, src)
		}
		return out
	}

	stockPref := cfg.Stocks.SourceList()
	if len(stockPref) == 0 {
		stockPref = activePluginsOfKind(plugin.KindStock, nil)
	} else {
		for _, extra := range activePluginsOfKind(plugin.KindStock, nil) {
			if !slices.Contains(stockPref, extra) && extra != "stockdb" {
				stockPref = append(stockPref, extra)
			}
		}
	}
	stockSrcs := buildStockList(stockPref)
	fundStockSrcs := buildStockList(cfg.Stocks.FundSources)

	fundNames := activePluginsOfKind(plugin.KindFund, cfg.Funds.Sources)
	var fundNAVSrcs []ds.FundSource
	for _, name := range fundNames {
		if src, err := ds.BuildFund(name, env); err == nil {
			fundNAVSrcs = append(fundNAVSrcs, src)
		}
	}
	a.runner.ConfigureRuntime(a.hub, cfg.BackfillStartTime(), stockSrcs, fundStockSrcs, cfg.Stocks.Concurrency, cfg.Stocks.SkipFunds, fundNAVSrcs)
	return stockSrcs, fundStockSrcs
}

func (a *app) applyRuntimeNotify(cfg *config.Config) {
	if a.pusher == nil {
		return
	}
	if penv, err := buildNotifyEnv(cfg.HTTPProxy); err == nil {
		a.pusher.SetEnv(penv)
	}
}
