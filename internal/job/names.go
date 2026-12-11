package job

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/tencent"
	"market-thermometer/internal/store"
)

const (
	// SettingNamesAt：最近一次完整取到证券名称的时间（RFC3339）。
	SettingNamesAt = "names.updated_at"
	// SettingNamesTried：每日同步中最近一次尝试取名称的日期（YYYY-MM-DD），一天最多尝试一次（失败也算），
	// 避免调度在 17:30–22:00 每 30 分钟重试时反复请求东财（push2 会封 IP）。只约束东财兜底。
	SettingNamesTried = "names.tried"
	// SettingNamesCursor：名称列表分批拉取的游标（未取完时下次从这里继续）。
	SettingNamesCursor = "names.cursor"
	// namesMaxAge：东财兜底时，证券名称完整取到后过这么久才再刷新（push2 会封 IP，名称变化很少）。
	namesMaxAge = 7 * 24 * time.Hour
	// namesFreshFor：完整名称在这段时间内视为新鲜，非强制刷新直接跳过（盘前刷新一次即可覆盖当日 ST 与更名）。
	namesFreshFor = 20 * time.Hour
)

// refreshNames 更新证券名称。来源顺序：
//  1. 能一次列出全部名称的个股数据源（ds.NameLister，如通达信深、沪、北三市场证券清单，约 10 秒）；
//  2. 东财 push2 名称列表（ds.NameSource，分批 + 游标，一天最多尝试一次）；
//  3. 腾讯报价单只兜底由 NameKeeper 在后台补（见 name_keeper.go）。
//
// force=true 时忽略“最近已更新”的判断（手动触发、首次启动名称不足时）。
func (r *Runner) refreshNames(ctx context.Context, force bool) error {
	err := r.refreshNamesWith(ctx, force, false)
	r.noteDomainResult(ctx, HealthDomainNames, err)
	return err
}

// refreshNamesScheduled 是 NameKeeper 的启动检查与盘前刷新：清单源（约 10 秒、无日限）总是重新拉，
// 不受“20 小时内已更新”约束（否则前一天收盘后同步过，次日盘前就会被跳过，ST 与更名要到收盘后才生效）；
// 清单源失败时东财兜底仍受“一天一次、7 天有效”约束，force=true 时才放开。
func (r *Runner) refreshNamesScheduled(ctx context.Context, force bool) error {
	err := r.refreshNamesWith(ctx, force, true)
	r.noteDomainResult(ctx, HealthDomainNames, err)
	return err
}

func (r *Runner) refreshNamesWith(ctx context.Context, force, listAlways bool) error {
	cursor, err := r.store.Setting(ctx, SettingNamesCursor)
	if err != nil {
		return err
	}
	if !force && !listAlways && cursor == "" {
		at, err := r.store.Setting(ctx, SettingNamesAt)
		if err != nil {
			return err
		}
		if t, err := time.Parse(time.RFC3339, at); err == nil && r.now().Sub(t) < namesFreshFor {
			return nil
		}
	}
	listed, lerr := r.refreshNamesFromListers(ctx)
	if listed {
		return lerr
	}
	if lerr != nil {
		r.logf("✗ 证券名称（证券清单）：%v，改用东财", lerr)
	}
	var sources []ds.NameSource
	if cfg := r.runtime(ctx); cfg != nil && cfg.hub != nil {
		sources = cfg.hub.NameSources()
	}
	if len(sources) == 0 {
		if lerr != nil {
			return lerr
		}
		return errors.New("没有能提供证券名称的数据源（需启用通达信或东财）")
	}
	if !force {
		today := r.now().In(ds.Shanghai).Format("2006-01-02")
		if tried, err := r.store.Setting(ctx, SettingNamesTried); err != nil || tried == today {
			return err
		}
		if cursor == "" {
			at, err := r.store.Setting(ctx, SettingNamesAt)
			if err != nil {
				return err
			}
			if t, err := time.Parse(time.RFC3339, at); err == nil && r.now().Sub(t) < namesMaxAge {
				return nil
			}
		}
		if err := r.store.SetSetting(ctx, SettingNamesTried, today); err != nil {
			return err
		}
	}
	names, next, ferr := sources[0].SecurityNames(ctx, cursor)
	if len(names) > 0 {
		if err := r.store.SaveNames(ctx, names, r.now()); err != nil {
			return err
		}
	}
	if err := r.store.SetSetting(ctx, SettingNamesCursor, next); err != nil {
		return err
	}
	switch {
	case ferr != nil:
		return fmt.Errorf("本次取到 %d 条，下次从 %s 继续：%w", len(names), next, ferr)
	case next != "":
		r.logf("证券名称：本次取到 %d 条，未取完，下次同步从 %s 继续", len(names), next)
		return nil
	}
	r.logf("✓ 证券名称已全部更新（本次 %d 条）", len(names))
	return r.store.SetSetting(ctx, SettingNamesAt, r.now().UTC().Format(time.RFC3339))
}

// nameListers 返回已启用个股 / 场内基金数据源中能一次列出全部名称的（去重，保持配置顺序）。
func (r *Runner) nameListers(ctx context.Context) []ds.NameLister {
	cfg := r.runtime(ctx)
	if cfg == nil {
		return nil
	}
	var out []ds.NameLister
	seen := map[ds.StockSource]bool{}
	for _, s := range append(append([]ds.StockSource{}, cfg.stocks...), cfg.funds...) {
		if nl, ok := s.(ds.NameLister); ok && !seen[s] {
			seen[s] = true
			out = append(out, nl)
		}
	}
	return out
}

// refreshNamesFromListers 依次尝试清单源，第一个成功的写入名称并记下完成时间；都失败时返回最后一个错误。
func (r *Runner) refreshNamesFromListers(ctx context.Context) (bool, error) {
	var lastErr error
	for _, nl := range r.nameListers(ctx) {
		names, err := nl.ListNames(ctx)
		if err != nil {
			lastErr = err
			continue
		}
		if n := r.expandTruncatedNames(ctx, names); n > 0 {
			r.logf("✓ 证券名称：%d 只被清单截断的名称已换成全称", n)
		}
		if err := r.store.SaveNames(ctx, names, r.now()); err != nil {
			return false, err
		}
		r.logf("✓ 证券名称已从证券清单更新（%d 条，含北交所）", len(names))
		// 清单已是全量：东财分批游标作废，否则残留游标会让“20 小时内不重复刷新”的判断失效
		if err := r.store.SetSetting(ctx, SettingNamesCursor, ""); err != nil {
			return true, err
		}
		return true, r.store.SetSetting(ctx, SettingNamesAt, r.now().UTC().Format(time.RFC3339))
	}
	return false, lastErr
}

// tdxNameBytes 是通达信证券清单名称字段的长度（GBK 字节）；正好占满时名称多半被截断（如“沪深300ETF华泰柏”）。
const tdxNameBytes = 16

func gbkLen(s string) int {
	n := 0
	for _, r := range s {
		if r < 0x80 {
			n++
		} else {
			n += 2
		}
	}
	return n
}

// expandTruncatedNames 把清单里占满 16 字节、可能被截断的名称换成全称：库里已有以它开头的更长名称就沿用，
// 否则用腾讯报价批量查（每批 60 只，失败只记日志，保留清单名称）。返回换成全称的个数。
func (r *Runner) expandTruncatedNames(ctx context.Context, names map[string]string) int {
	var codes []string
	for code, name := range names {
		if gbkLen(name) == tdxNameBytes {
			codes = append(codes, code)
		}
	}
	if len(codes) == 0 {
		return 0
	}
	slices.Sort(codes)
	longer := func(code, full string) bool {
		return len(full) > len(names[code]) && strings.HasPrefix(full, names[code])
	}
	expanded := 0
	items := make([]store.Security, len(codes))
	for i, c := range codes {
		items[i] = store.Security{Kind: store.SecStock, Code: c}
	}
	have, _ := r.store.SecurityNames(ctx, items)
	var ask []string
	for _, c := range codes {
		if full := have[store.SecStock+":"+c]; longer(c, full) {
			names[c] = full
			expanded++
		} else {
			ask = append(ask, c)
		}
	}
	fetch := r.fullNames
	if fetch == nil {
		client := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: nil}}
		fetch = func(ctx context.Context, codes []string) (map[string]string, error) {
			return tencent.QuoteNames(ctx, client, codes)
		}
	}
	for start := 0; start < len(ask) && ctx.Err() == nil; start += tencent.QuoteNamesBatch {
		batch := ask[start:min(start+tencent.QuoteNamesBatch, len(ask))]
		got, err := fetch(ctx, batch)
		if err != nil {
			r.logf("✗ 证券名称：查截断名称的全称失败（%d 只，保留清单名称）：%v", len(batch), err)
		}
		for _, c := range batch {
			if full := strings.TrimSpace(got[c]); longer(c, full) {
				names[c] = full
				expanded++
			}
		}
	}
	return expanded
}

// StartNames 在后台立即取一批证券名称。
func (r *Runner) StartNames() (*Status, error) {
	ctx, id, err := r.begin(context.Background(), "names")
	if err != nil {
		return nil, err
	}
	initial := r.Current()
	go func() {
		state, detail := "done", "证券名称已更新"
		if err := r.refreshNames(ctx, true); err != nil {
			state, detail = "failed", fmt.Sprintf("证券名称：%v", err)
			r.logf("✗ %v", err)
		}
		r.finish(id, state, detail)
	}()
	return initial, nil
}

// collectNames 保存个股数据源在拉取日线时顺带记下的证券名称（如 stockdb 日 K 每行带名称，离线、无需额外请求）。
func (r *Runner) collectNames(ctx context.Context) {
	for _, s := range append(append([]ds.StockSource{}, r.runtime(ctx).stocks...), r.runtime(ctx).funds...) {
		nc, ok := s.(ds.NameCollector)
		if !ok {
			continue
		}
		if names := nc.TakeNames(); len(names) > 0 {
			if err := r.store.SaveNames(ctx, names, r.now()); err != nil {
				r.logf("✗ 保存证券名称：%v", err)
				continue
			}
			r.logf("✓ 证券名称：从 %s 更新 %d 只", s.Name(), len(names))
		}
	}
}
