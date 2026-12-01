package main

import (
	"net/http"
	"time"

	"market-thermometer/internal/config"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/plugin"
)

func (a *app) applyRuntimePM(cfg *config.Config) {
	pmCandidates := activePluginsOfKind(plugin.KindPrediction, []string{cfg.Polymarket.Source})
	var pmSrc ds.PredictionSource
	if len(pmCandidates) > 0 {
		if tr, err := outboundTransport(cfg, cfg.Polymarket.Proxy); err == nil {
			pmSrc, _ = ds.BuildPrediction(pmCandidates[0], ds.Env{
				HTTP: &http.Client{Timeout: 30 * time.Second, Transport: tr},
				Now:  time.Now,
			})
		}
	}
	pmSeries := cfg.Polymarket.Series
	if pmSrc != nil && len(pmSeries) == 0 {
		pmSeries = []string{"btc-up-or-down-15m"}
	}
	a.pm.Reconfigure(pmSrc, pmSeries, cfg.Polymarket.HistoryDays, time.Duration(cfg.Polymarket.EveryMin)*time.Minute)
}
