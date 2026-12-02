package store

import (
	"context"
	"encoding/json"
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
	CooldownMin     int              `json:"cooldownMin"`
	MuteStart       string           `json:"muteStart,omitempty"`
	MuteEnd         string           `json:"muteEnd,omitempty"`
	LastTriggeredAt int64            `json:"lastTriggeredAt"`
	CreatedAt       int64            `json:"createdAt"`
}
type AlertCondition struct {
	Kind      string  `json:"kind"`
	Code      string  `json:"code"`
	Metric    string  `json:"metric"`
	Op        string  `json:"op"`
	Threshold float64 `json:"threshold"`
	RankN     int     `json:"rankN,omitempty"`
}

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
	for _, c := range a.Conditions {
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
		case "price", "change_pct", "ma20", "rsi14", "valuation_pct", "thermo_tier", "factor_rank":
		default:
			return fmt.Errorf("条件指标无效")
		}
		if math.IsNaN(c.Threshold) || math.IsInf(c.Threshold, 0) {
			return fmt.Errorf("条件阈值须为有限数字")
		}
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

func (s *Store) migrateCompositeAlerts() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS composite_alert (id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT NOT NULL,logic TEXT NOT NULL,conditions_json TEXT NOT NULL,enabled INTEGER NOT NULL DEFAULT 1,cooldown_min INTEGER NOT NULL DEFAULT 60,mute_start TEXT NOT NULL DEFAULT '',mute_end TEXT NOT NULL DEFAULT '',last_triggered_at INTEGER NOT NULL DEFAULT 0,created_at INTEGER NOT NULL)`)
	return err
}
func scanComposite(row interface{ Scan(...any) error }) (CompositeAlert, error) {
	var a CompositeAlert
	var encoded string
	if err := row.Scan(&a.ID, &a.Name, &a.Logic, &encoded, &a.Enabled, &a.CooldownMin, &a.MuteStart, &a.MuteEnd, &a.LastTriggeredAt, &a.CreatedAt); err != nil {
		return a, err
	}
	if err := json.Unmarshal([]byte(encoded), &a.Conditions); err != nil {
		return a, err
	}
	return a, nil
}
func (s *Store) CompositeAlerts(ctx context.Context) ([]CompositeAlert, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,logic,conditions_json,enabled,cooldown_min,mute_start,mute_end,last_triggered_at,created_at FROM composite_alert ORDER BY id DESC`)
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
func (s *Store) SaveCompositeAlert(ctx context.Context, a CompositeAlert, now time.Time) (CompositeAlert, error) {
	if a.ID == 0 && !a.Enabled {
		a.Enabled = true
	}
	if err := a.Validate(); err != nil {
		return a, err
	}
	encoded, _ := json.Marshal(a.Conditions)
	if a.ID == 0 {
		return scanComposite(s.db.QueryRowContext(ctx, `INSERT INTO composite_alert(name,logic,conditions_json,enabled,cooldown_min,mute_start,mute_end,created_at) VALUES(?,?,?,?,?,?,?,?) RETURNING id,name,logic,conditions_json,enabled,cooldown_min,mute_start,mute_end,last_triggered_at,created_at`, a.Name, a.Logic, encoded, a.Enabled, a.CooldownMin, a.MuteStart, a.MuteEnd, now.UnixMilli()))
	}
	return scanComposite(s.db.QueryRowContext(ctx, `UPDATE composite_alert SET name=?,logic=?,conditions_json=?,enabled=?,cooldown_min=?,mute_start=?,mute_end=? WHERE id=? RETURNING id,name,logic,conditions_json,enabled,cooldown_min,mute_start,mute_end,last_triggered_at,created_at`, a.Name, a.Logic, encoded, a.Enabled, a.CooldownMin, a.MuteStart, a.MuteEnd, a.ID))
}
func (s *Store) DeleteCompositeAlert(ctx context.Context, id int64) error {
	var n int64
	return s.db.QueryRowContext(ctx, `DELETE FROM composite_alert WHERE id=? RETURNING id`, id).Scan(&n)
}
func (s *Store) TouchCompositeAlert(ctx context.Context, id int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE composite_alert SET last_triggered_at=? WHERE id=?`, now.UnixMilli(), id)
	return err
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
