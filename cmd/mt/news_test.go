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

func TestNewsCollectionModeFollowsScheduleByDefault(t *testing.T) {
	cfg := config.Default()
	if newsCollectionEnabled(cfg, false, "auto", true) {
		t.Fatal("auto mode must stay off when schedule is disabled")
	}
	if !newsCollectionEnabled(cfg, false, "on", true) {
		t.Fatal("on mode must collect without schedule")
	}
	if newsCollectionEnabled(cfg, true, "off", true) {
		t.Fatal("off mode must always disable collection")
	}
	cfg.News.Enabled = false
	if newsCollectionEnabled(cfg, true, "on", true) {
		t.Fatal("explicit config disable must override on mode")
	}
}
