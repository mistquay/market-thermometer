package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"market-thermometer/internal/quote/probe"
)

// cmdProbe 只读实测命令（V9a）：mt probe realtime [-focus 600519] [-codes …] [-rounds 60] [-reps 30] [-skip …] [-out report.json]。
// 不打开数据库、不写库、不记录源健康，只对外发请求并输出报告；只应在交易时段手动运行，频率有下限保护。
func cmdProbe(args []string) error {
	if len(args) == 0 || args[0] != "realtime" {
		return errors.New("用法：mt probe realtime [-focus 600519] [-codes 600519,000001,…] [-rounds 60] [-reps 30] [-skip list,batch,minute,ticks,tencent,fresh,mac] [-out report.json]")
	}
	fs := flag.NewFlagSet("probe realtime", flag.ExitOnError)
	cfg := probe.DefaultConfig()
	focus := fs.String("focus", cfg.Focus.Code, "焦点个股（分时、逐笔、单只报价）")
	codes := fs.String("codes", "", "新鲜度轮询的标的，逗号分隔（默认 6 只：个股、科创板、指数、ETF）")
	fs.IntVar(&cfg.Rounds, "rounds", cfg.Rounds, "新鲜度轮询次数（每秒一次）")
	fs.IntVar(&cfg.Reps, "reps", cfg.Reps, "单项耗时样本数")
	fs.IntVar(&cfg.ListSweeps, "list-sweeps", cfg.ListSweeps, "排序行情列表全市场翻页次数")
	fs.IntVar(&cfg.MaxHosts, "hosts", cfg.MaxHosts, "最多比较几台通达信行情主站")
	skip := fs.String("skip", "", "跳过的项目：list,batch,minute,ticks,tencent,fresh,mac")
	out := fs.String("out", "", "JSON 报告输出路径（空则输出到标准输出）")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	f, err := parseProbeSec(*focus)
	if err != nil {
		return err
	}
	cfg.Focus = f
	if *codes != "" {
		cfg.Fresh = nil
		for c := range strings.SplitSeq(*codes, ",") {
			s, err := parseProbeSec(strings.TrimSpace(c))
			if err != nil {
				return err
			}
			cfg.Fresh = append(cfg.Fresh, s)
		}
	}
	if cfg.Rounds < 1 || cfg.Rounds > 600 || cfg.Reps < 3 || cfg.Reps > 200 || cfg.ListSweeps < 1 || cfg.ListSweeps > 5 {
		return errors.New("参数超出范围：rounds 1–600、reps 3–200、list-sweeps 1–5")
	}
	cfg.Skip = map[string]bool{}
	for s := range strings.SplitSeq(*skip, ",") {
		if s = strings.TrimSpace(s); s != "" {
			cfg.Skip[s] = true
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	rep := probe.Run(ctx, cfg, probe.Deps{
		Hosts:   probe.TDXHosts(),
		DialTDX: probe.DialTDX,
		DialMAC: probe.DialMAC,
		Get:     probe.NewHTTPGet(),
		Now:     time.Now,
		Log:     os.Stderr,
	})
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	if *out == "" {
		_, err = fmt.Println(string(b))
		return err
	}
	return os.WriteFile(*out, append(b, '\n'), 0o644)
}

// parseProbeSec 把 6 位代码（可带 sh/sz/bj 前缀）换成通达信市场编号与代码；
// 无前缀时按 A 股号段推断（6/9/5 开头为沪、92/4/8 开头为北、其余为深），指数请带前缀（如 sh000001）。
func parseProbeSec(s string) (probe.Sec, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	market := -1
	switch {
	case strings.HasPrefix(s, "sz"):
		market, s = 0, s[2:]
	case strings.HasPrefix(s, "sh"):
		market, s = 1, s[2:]
	case strings.HasPrefix(s, "bj"):
		market, s = 2, s[2:]
	}
	if len(s) != 6 || strings.Trim(s, "0123456789") != "" {
		return probe.Sec{}, fmt.Errorf("无效代码 %q", s)
	}
	if market < 0 {
		switch {
		case strings.HasPrefix(s, "92"), s[0] == '4', s[0] == '8':
			market = 2
		case s[0] == '6', s[0] == '9', s[0] == '5':
			market = 1
		default:
			market = 0
		}
	}
	return probe.Sec{Market: uint8(market), Code: s}, nil
}
