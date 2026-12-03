package main

import (
	"testing"

	"market-thermometer/internal/config"
)

func TestBuildNewsSourcesDisabledDoesNotCreateHTTPSources(t *testing.T) {
	cfg := config.Default()
	cfg.News.Enabled = false
	cfg.News.Sources = []string{"eastmoney_101"}
	if sources := buildNewsSources(cfg); len(sources) != 0 {
		t.Fatalf("disabled news created %d sources", len(sources))
	}
}
