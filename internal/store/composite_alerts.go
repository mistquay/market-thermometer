package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

type CompositeAlert struct {
	ID              int64            `json:"id"`
	Name            string           `json:"name"`
	Logic           string           `json:"logic"` // and | or
	Conditions      []AlertCondition `json:"conditions"`
	Enabled         bool             `json:"enabled"`
	EnabledSet      bool             `json:"-"`
	CooldownMin     int              `json:"cooldownMin"`
	MuteStart       string           `json:"muteStart,omitempty"`
	MuteEnd         string           `json:"muteEnd,omitempty"`
	LastTriggeredAt int64            `json:"lastTriggeredAt"`
	LastEvalDate    string           `json:"-"`
	CreatedAt       int64            `json:"createdAt"`
	DailyNote       string           `json:"dailyNote,omitempty"`
}
type AlertCondition struct {
	Kind      string  `json:"kind"`
	Code      string  `json:"code"`
	Metric    string  `json:"metric"`
	Op        string  `json:"op"`
	Threshold float64 `json:"threshold"`
	RankN     int     `json:"rankN,omitempty"`
	// WindowHours 是 news_important 的回看窗口（小时，默认 24，1–168）。
	WindowHours int `json:"windowHours,omitempty"`
	// Venue 是永续指标条件的交易所（okx / binance），空为永续配置中的第一个交易所。
	Venue string `json:"venue,omitempty"`
}

// IsPerpMetric 判断是否为加密永续衍生品指标（只读本地永续数据、周期评估）。
// funding_annual 资金费率年化 %；oi_growth_24h 持仓量 24 小时增幅 %；basis_pct 期现基差 %；
// perp_signal 杠杆共振状态：1 = 过热（用 ≥1）、-1 = 冰点（用 ≤-1）、0 = 无信号。
func IsPerpMetric(metric string) bool {
	switch metric {
	case "funding_annual", "oi_growth_24h", "basis_pct", "perp_signal":
		return true
	}
	return false
}

// HasPerpMetric 判断规则是否为永续指标规则（校验保证永续规则只含永续条件）。
func (a CompositeAlert) HasPerpMetric() bool {
	for _, c := range a.Conditions {
		if IsPerpMetric(c.Metric) {
			return true
		}
	}
	return false
}

// PerpEvaluationNote 说明永续指标规则的评估方式与降级行为。
const PerpEvaluationNote = "永续指标每 5 分钟用本地永续数据评估；永续未启用、交易对未配置或数据过期时按不满足处理"

// DefaultNewsWindowHours 是新闻排雷条件的默认回看窗口。
const DefaultNewsWindowHours = 24

var muteTimePattern = regexp.MustCompile(`^(?:[01][0-9]|2[0-3]):[0-5][0-9]$`)

func (a *CompositeAlert) Validate() error {
	a.Name = strings.TrimSpace(a.Name)
	a.Logic = strings.ToLower(strings.TrimSpace(a.Logic))
	if a.Logic == "" {
		a.Logic = "and"
	}
	if a.Name == "" || len([]rune(a.Name)) > 80 {
		return fmt.Errorf("复合告警名称须为 1–80 个字符")
	}
	if a.Logic != "and" && a.Logic != "or" {
		return fmt.Errorf("逻辑只支持 and 或 or")
	}
	if len(a.Conditions) < 2 || len(a.Conditions) > 8 {
		return fmt.Errorf("复合告警须包含 2–8 个条件")
	}
	if a.CooldownMin == 0 {
		a.CooldownMin = 60
	}
	if a.CooldownMin < 1 || a.CooldownMin > 10080 {
		return fmt.Errorf("静默时间须为 1–10080 分钟")
	}
	hasCloseMetric := false
	hasRealtimeOnlyPrice := false
	perpCount := 0
	for i := range a.Conditions {
		c := &a.Conditions[i]
		if c.Kind != "stock" && c.Kind != "fund" && c.Kind != "crypto" && c.Kind != "index" {
			return fmt.Errorf("条件标的类别无效")
		}
		if strings.TrimSpace(c.Code) == "" {
			return fmt.Errorf("条件代码不能为空")
		}
		if c.Op != "gte" && c.Op != "lte" && c.Op != "gt" && c.Op != "lt" && c.Op != "cross_up" && c.Op != "cross_down" {
			return fmt.Errorf("条件比较符无效")
		}
		switch c.Metric {
		case "price", "change_pct":
		case "ma20", "rsi14", "valuation_pct", "thermo_tier":
			hasCloseMetric = true
		case "factor_rank":
			hasCloseMetric = true
			if c.Kind != "stock" {
				return fmt.Errorf("因子排名仅适用于股票")
			}
		case "funding_annual", "oi_growth_24h", "basis_pct", "perp_signal":
			perpCount++
			if c.Kind != "crypto" {
				return fmt.Errorf("永续指标条件仅适用于加密交易对")
			}
			if c.Op == "cross_up" || c.Op == "cross_down" {
				return fmt.Errorf("永续指标条件不支持上穿/下穿")
			}
			c.Code = strings.NewReplacer("-", "", "/", "").Replace(strings.ToUpper(strings.TrimSpace(c.Code)))
			c.Venue = strings.ToLower(strings.TrimSpace(c.Venue))
			if c.Venue != "" && c.Venue != "okx" && c.Venue != "binance" {
				return fmt.Errorf("永续交易所须为 okx 或 binance")
			}
			if c.Metric == "perp_signal" && !((c.Threshold == 1 && c.Op == "gte") || (c.Threshold == -1 && c.Op == "lte")) {
				return fmt.Errorf("杠杆共振条件须为「≥ 1 过热」或「≤ -1 冰点」")
			}
		case "news_important":
			hasCloseMetric = true
			if c.Kind != "stock" && c.Kind != "fund" {
				return fmt.Errorf("新闻排雷条件仅适用于 A 股股票或场内基金")
			}
			if c.Op != "gte" {
				return fmt.Errorf("新闻排雷条件只支持「≥」比较")
			}
			if c.Threshold != 1 && c.Threshold != 2 && c.Threshold != 3 {
				return fmt.Errorf("新闻重要度阈值须为 1、2 或 3")
			}
			if c.WindowHours == 0 {
				c.WindowHours = DefaultNewsWindowHours
			}
			if c.WindowHours < 1 || c.WindowHours > 168 {
				return fmt.Errorf("新闻回看窗口须为 1–168 小时")
			}
		default:
			return fmt.Errorf("条件指标无效")
		}
		if (c.Metric == "price" || c.Metric == "change_pct") && (c.Op == "cross_up" || c.Op == "cross_down") {
			return fmt.Errorf("价格和涨跌幅的上穿/下穿仅支持收盘评估")
		}
		if c.Kind == "crypto" && hasCloseMetricForCondition(c.Metric) {
			return fmt.Errorf("加密条件不支持收盘指标")
		}
		if c.Kind == "index" && hasCloseMetricForCondition(c.Metric) && c.Metric != "thermo_tier" {
			return fmt.Errorf("指数条件仅支持温度计档位收盘指标")
		}
		if (c.Kind == "crypto" || c.Kind == "index") && (c.Metric == "price" || c.Metric == "change_pct") {
			hasRealtimeOnlyPrice = true
		}
		if math.IsNaN(c.Threshold) || math.IsInf(c.Threshold, 0) {
			return fmt.Errorf("条件阈值须为有限数字")
		}
	}
	if hasCloseMetric && hasRealtimeOnlyPrice {
		return fmt.Errorf("收盘指标不能与加密或指数价格条件混用")
	}
	if perpCount > 0 && perpCount != len(a.Conditions) {
		return fmt.Errorf("永续指标条件只能与其他永续指标条件组合（周期评估，不与价格或收盘指标混用）")
	}
	for _, mute := range []string{a.MuteStart, a.MuteEnd} {
		if mute == "" {
			continue
		}
		if !muteTimePattern.MatchString(mute) {
			return fmt.Errorf("静默时间须为 HH:MM")
		}
	}
	return nil
}

func hasCloseMetricForCondition(metric string) bool {
	switch metric {
	case "ma20", "rsi14", "valuation_pct", "factor_rank", "thermo_tier", "news_important":
		return true
	default:
		return false
	}
}

// DailyEvaluationNote explains legacy rules that contain a condition without
// a local daily-series definition.
func (a CompositeAlert) DailyEvaluationNote() string {
	if a.HasPerpMetric() {
		return PerpEvaluationNote
	}
	hasCloseMetric := false
	for _, c := range a.Conditions {
		if hasCloseMetricForCondition(c.Metric) {
			hasCloseMetric = true
			break
		}
	}
	if !hasCloseMetric {
		return ""
	}
	for _, c := range a.Conditions {
		if c.Kind == "crypto" || (c.Kind == "index" && c.Metric != "thermo_tier") {
			return "含加密或指数条件但没有本地日线口径，收盘评估按 false 处理"
		}
	}
	return ""
}

func (s *Store) migrateCompositeAlerts() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS composite_alert (id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT NOT NULL,logic TEXT NOT NULL,conditions_json TEXT NOT NULL,enabled INTEGER NOT NULL DEFAULT 1,cooldown_min INTEGER NOT NULL DEFAULT 60,mute_start TEXT NOT NULL DEFAULT '',mute_end TEXT NOT NULL DEFAULT '',last_triggered_at INTEGER NOT NULL DEFAULT 0,last_eval_date TEXT NOT NULL DEFAULT '',created_at INTEGER NOT NULL)`); err != nil {
		return err
	}
	rows, err := s.db.Query(`PRAGMA table_info(composite_alert)`)
	if err != nil {
		return err
	}
	hasEvalDate := false
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "last_eval_date" {
			hasEvalDate = true
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !hasEvalDate {
		_, err = s.db.Exec(`ALTER TABLE composite_alert ADD COLUMN last_eval_date TEXT NOT NULL DEFAULT ''`)
	}
	return err
}
func scanComposite(row interface{ Scan(...any) error }) (CompositeAlert, error) {
	var a CompositeAlert
	var encoded string
	if err := row.Scan(&a.ID, &a.Name, &a.Logic, &encoded, &a.Enabled, &a.CooldownMin, &a.MuteStart, &a.MuteEnd, &a.LastTriggeredAt, &a.LastEvalDate, &a.CreatedAt); err != nil {
		return a, err
	}
	if err := json.Unmarshal([]byte(encoded), &a.Conditions); err != nil {
		return a, err
	}
	return a, nil
}
func (s *Store) CompositeAlerts(ctx context.Context) ([]CompositeAlert, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,logic,conditions_json,enabled,cooldown_min,mute_start,mute_end,last_triggered_at,last_eval_date,created_at FROM composite_alert ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CompositeAlert
	for rows.Next() {
		a, e := scanComposite(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) CompositeAlert(ctx context.Context, id int64) (CompositeAlert, error) {
	return scanComposite(s.db.QueryRowContext(ctx, `SELECT id,name,logic,conditions_json,enabled,cooldown_min,mute_start,mute_end,last_triggered_at,last_eval_date,created_at FROM composite_alert WHERE id=?`, id))
}

func (s *Store) SaveCompositeAlert(ctx context.Context, a CompositeAlert, now time.Time) (CompositeAlert, error) {
	if a.ID == 0 && !a.Enabled && !a.EnabledSet {
		a.Enabled = true
	}
	if err := a.Validate(); err != nil {
		return a, err
	}
	encoded, _ := json.Marshal(a.Conditions)
	if a.ID == 0 {
		return scanComposite(s.db.QueryRowContext(ctx, `INSERT INTO composite_alert(name,logic,conditions_json,enabled,cooldown_min,mute_start,mute_end,created_at) VALUES(?,?,?,?,?,?,?,?) RETURNING id,name,logic,conditions_json,enabled,cooldown_min,mute_start,mute_end,last_triggered_at,last_eval_date,created_at`, a.Name, a.Logic, encoded, a.Enabled, a.CooldownMin, a.MuteStart, a.MuteEnd, now.UnixMilli()))
	}
	var enabled any
	if a.EnabledSet {
		enabled = a.Enabled
	}
	return scanComposite(s.db.QueryRowContext(ctx, `UPDATE composite_alert SET name=?,logic=?,conditions_json=?,enabled=COALESCE(?,enabled),cooldown_min=?,mute_start=?,mute_end=?,last_eval_date='' WHERE id=? RETURNING id,name,logic,conditions_json,enabled,cooldown_min,mute_start,mute_end,last_triggered_at,last_eval_date,created_at`, a.Name, a.Logic, encoded, enabled, a.CooldownMin, a.MuteStart, a.MuteEnd, a.ID))
}
func (s *Store) DeleteCompositeAlert(ctx context.Context, id int64) error {
	var n int64
	return s.db.QueryRowContext(ctx, `DELETE FROM composite_alert WHERE id=? RETURNING id`, id).Scan(&n)
}
func (s *Store) TouchCompositeAlert(ctx context.Context, id int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE composite_alert SET last_triggered_at=? WHERE id=?`, now.UnixMilli(), id)
	return err
}

// ClaimCompositeDailyEvaluation atomically reserves one evaluation per trading date.
func (s *Store) ClaimCompositeDailyEvaluation(ctx context.Context, id int64, date string) (bool, error) {
	var claimed int64
	err := s.db.QueryRowContext(ctx, `UPDATE composite_alert SET last_eval_date=?
		WHERE id=? AND enabled=1 AND (last_eval_date IS NULL OR last_eval_date<?) RETURNING id`, date, id, date).Scan(&claimed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && claimed > 0, err
}

// ObserveComposite atomically applies cooldown and silent-window checks for a satisfied rule.
func (s *Store) ObserveComposite(ctx context.Context, a CompositeAlert, satisfied bool, now time.Time) (bool, error) {
	if !satisfied || !a.CanTrigger(now) {
		return false, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var last int64
	if err := tx.QueryRowContext(ctx, `SELECT last_triggered_at FROM composite_alert WHERE id=? AND enabled=1`, a.ID).Scan(&last); err != nil {
		return false, err
	}
	if last > 0 && now.UnixMilli()-last < int64(a.CooldownMin)*time.Minute.Milliseconds() {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE composite_alert SET last_triggered_at=? WHERE id=?`, now.UnixMilli(), a.ID); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *Store) RecordCompositeAlert(ctx context.Context, a CompositeAlert, now time.Time) (PriceAlertLog, error) {
	entry := PriceAlertLog{AlertID: -a.ID, Kind: "composite", Code: a.Name, Name: a.Name, Metric: a.Logic, Value: 1, Message: fmt.Sprintf("复合告警：%s", a.Name), TriggeredAt: now.UnixMilli()}
	err := s.db.QueryRowContext(ctx, `INSERT INTO price_alert_log(alert_id,kind,code,name,metric,value,message,triggered_at) VALUES(?,?,?,?,?,?,?,?) RETURNING id`, entry.AlertID, entry.Kind, entry.Code, entry.Name, entry.Metric, entry.Value, entry.Message, entry.TriggeredAt).Scan(&entry.ID)
	return entry, err
}
func compositeMuted(a CompositeAlert, now time.Time) bool {
	if a.MuteStart == "" || a.MuteEnd == "" {
		return false
	}
	clock := now.Format("15:04")
	if a.MuteStart <= a.MuteEnd {
		return clock >= a.MuteStart && clock < a.MuteEnd
	}
	return clock >= a.MuteStart || clock < a.MuteEnd
}
func (a CompositeAlert) CanTrigger(now time.Time) bool {
	return a.Enabled && !compositeMuted(a, now) && (a.LastTriggeredAt == 0 || now.UnixMilli()-a.LastTriggeredAt >= int64(a.CooldownMin)*time.Minute.Milliseconds())
}
