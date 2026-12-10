package main

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"market-thermometer/internal/config"
	"market-thermometer/internal/job"
	"market-thermometer/internal/plugin/ext"
)

func cmdNews(args []string) error {
	fs := flag.NewFlagSet("news", flag.ContinueOnError)
	db := fs.String("db", "", "SQLite 主数据库路径")
	filtered := make([]string, 0, len(args))
	found := false
	for _, arg := range args {
		if arg == "fetch" && !found {
			found = true
			continue
		}
		filtered = append(filtered, arg)
	}
	if !found {
		return errors.New("用法：mt news fetch -db <path>")
	}
	if err := fs.Parse(filtered); err != nil {
		return err
	}
	a, err := setup(flag.NewFlagSet("news-fetch", flag.ContinueOnError), []string{"-db", *db})
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	a.enableNewsOnce()
	pusher, err := a.newPusher()
	if err != nil {
		return err
	}
	newsPush := job.NewNewsPusher(a.store, pusher)
	newsPush.SetConfig(func() config.NewsPush { return a.currentCfg().News.Push })
	newsPush.SetNotify(func() config.NewsNotify { return a.currentCfg().News.Notify })
	a.news.SetPusher(newsPush)
	newsTagger := job.NewNewsTagger(a.store, a.ai.Complete)
	newsTagger.SetEnabled(func() bool { return a.currentCfg().News.LLMTags && a.ai.Configured() })
	a.news.SetTagger(newsTagger)
	reports, err := a.news.FetchOnce(context.Background())
	for _, report := range reports {
		fmt.Printf("%s fetched=%d saved=%d", report.Source, report.Fetched, report.Saved)
		if report.Error != "" {
			fmt.Printf(" error=%s", report.Error)
		}
		fmt.Println()
	}
	newsPush.Drain(context.Background())
	newsTagger.Drain(context.Background())
	if a.currentCfg().News.LLMTags {
		s := newsTagger.Stats()
		fmt.Printf("news-llm submitted=%d tagged=%d skipped=%d dropped=%d quotaHit=%d invalid=%d failed=%d\n",
			s.Submitted, s.Tagged, s.Skipped, s.Dropped, s.QuotaHit, s.Invalid, s.Failed)
	}
	if a.currentCfg().News.Push.Enabled {
		s := newsPush.Stats()
		fmt.Printf("news-push triggered=%d pushed=%d queued=%d summarized=%d deduped=%d muted=%d dropped=%d dryRun=%v\n",
			s.Triggered, s.Pushed, s.Queued, s.Summarized, s.Deduped, s.Muted, s.Dropped, a.currentCfg().News.Push.DryRun)
	}
	return err
}
