package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

const pluginStoreSchema = `
CREATE TABLE IF NOT EXISTS plugin_source (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL,
  url         TEXT NOT NULL,
  builtin     INT NOT NULL DEFAULT 0,
  cached_json TEXT NOT NULL DEFAULT '',
  updated_at  TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS installed_plugin (
  id           TEXT PRIMARY KEY,
  source_id    TEXT NOT NULL,
  version      TEXT NOT NULL,
  install_dir  TEXT NOT NULL,
  runtime      TEXT NOT NULL,
  command_json TEXT NOT NULL,
  enabled      INT NOT NULL DEFAULT 1,
  config_json  TEXT NOT NULL DEFAULT '{}',
  installed_at TEXT NOT NULL,
  updated_at   TEXT NOT NULL
);
`

func (s *Store) migratePlugins() error {
	_, err := s.db.Exec(pluginStoreSchema)
	return err
}

// PluginSourceRecord 是已登记的一个插件市场源（官方源或第三方 Git / HTTPS 源）。
type PluginSourceRecord struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Builtin    bool   `json:"builtin"`
	CachedJSON string `json:"-"`
	UpdatedAt  string `json:"updatedAt"`
}

func (s *Store) ListPluginSources(ctx context.Context) ([]PluginSourceRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, url, builtin, cached_json, updated_at FROM plugin_source ORDER BY builtin DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PluginSourceRecord{}
	for rows.Next() {
		var r PluginSourceRecord
		var b int
		if err := rows.Scan(&r.ID, &r.Name, &r.URL, &b, &r.CachedJSON, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Builtin = b != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) SavePluginSource(ctx context.Context, r PluginSourceRecord) error {
	b := 0
	if r.Builtin {
		b = 1
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO plugin_source(id, name, url, builtin, cached_json, updated_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, url=excluded.url, builtin=excluded.builtin,
		cached_json=CASE WHEN excluded.cached_json<>'' THEN excluded.cached_json ELSE plugin_source.cached_json END,
		updated_at=CASE WHEN excluded.updated_at<>'' THEN excluded.updated_at ELSE plugin_source.updated_at END`,
		r.ID, r.Name, r.URL, b, r.CachedJSON, r.UpdatedAt)
	return err
}

func (s *Store) DeletePluginSource(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM plugin_source WHERE id=? AND builtin=0`, id)
	return err
}

// DeleteBuiltinPluginSource 只删除命中旧版默认地址的内置源，保留手动修改及安装记录。
func (s *Store) DeleteBuiltinPluginSource(ctx context.Context, id, url string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM plugin_source WHERE id=? AND builtin=1 AND url=?`, id, url)
	return err
}

// InstalledPluginRecord 是本地已安装的一个独立插件记录。
type InstalledPluginRecord struct {
	ID          string            `json:"id"`
	SourceID    string            `json:"sourceId"`
	Version     string            `json:"version"`
	InstallDir  string            `json:"installDir"`
	Runtime     string            `json:"runtime"`
	Command     []string          `json:"command"`
	Enabled     bool              `json:"enabled"`
	Config      map[string]string `json:"config"`
	InstalledAt string            `json:"installedAt"`
	UpdatedAt   string            `json:"updatedAt"`
}

func (s *Store) ListInstalledPlugins(ctx context.Context) ([]InstalledPluginRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, source_id, version, install_dir, runtime, command_json, enabled, config_json, installed_at, updated_at
		FROM installed_plugin ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InstalledPluginRecord{}
	for rows.Next() {
		var r InstalledPluginRecord
		var cmdJS, cfgJS string
		var en int
		if err := rows.Scan(&r.ID, &r.SourceID, &r.Version, &r.InstallDir, &r.Runtime, &cmdJS, &en, &cfgJS, &r.InstalledAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Enabled = en != 0
		_ = json.Unmarshal([]byte(cmdJS), &r.Command)
		r.Config = map[string]string{}
		_ = json.Unmarshal([]byte(cfgJS), &r.Config)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetInstalledPlugin(ctx context.Context, id string) (InstalledPluginRecord, bool, error) {
	var r InstalledPluginRecord
	var cmdJS, cfgJS string
	var en int
	err := s.db.QueryRowContext(ctx, `SELECT id, source_id, version, install_dir, runtime, command_json, enabled, config_json, installed_at, updated_at
		FROM installed_plugin WHERE id=?`, id).
		Scan(&r.ID, &r.SourceID, &r.Version, &r.InstallDir, &r.Runtime, &cmdJS, &en, &cfgJS, &r.InstalledAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, false, nil
	}
	if err != nil {
		return r, false, err
	}
	r.Enabled = en != 0
	_ = json.Unmarshal([]byte(cmdJS), &r.Command)
	r.Config = map[string]string{}
	_ = json.Unmarshal([]byte(cfgJS), &r.Config)
	return r, true, nil
}

func (s *Store) SaveInstalledPlugin(ctx context.Context, r InstalledPluginRecord, now time.Time) error {
	cmdB, _ := json.Marshal(r.Command)
	if r.Config == nil {
		r.Config = map[string]string{}
	}
	cfgB, _ := json.Marshal(r.Config)
	en := 0
	if r.Enabled {
		en = 1
	}
	instAt := r.InstalledAt
	if instAt == "" {
		instAt = ts(now)
	}
	updAt := ts(now)
	_, err := s.db.ExecContext(ctx, `INSERT INTO installed_plugin(id, source_id, version, install_dir, runtime, command_json, enabled, config_json, installed_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET source_id=excluded.source_id, version=excluded.version, install_dir=excluded.install_dir,
		runtime=excluded.runtime, command_json=excluded.command_json, enabled=excluded.enabled, config_json=excluded.config_json, updated_at=excluded.updated_at`,
		r.ID, r.SourceID, r.Version, r.InstallDir, r.Runtime, string(cmdB), en, string(cfgB), instAt, updAt)
	return err
}

func (s *Store) DeleteInstalledPlugin(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM installed_plugin WHERE id=?`, id)
	return err
}

// DefaultUIModules 返回可选模块的默认启用状态（极简开箱，进阶模块按需开启）。
// 这是唯一的默认值来源：前端 web/src/moduleCatalog.ts 的 defaultOn 必须与它逐键一致（有测试核对）。
func DefaultUIModules() map[string]bool {
	return map[string]bool{
		"backtest":    true,  // 策略回测
		"portfolio":   false, // 组合与定投（可选）
		"sim":         false, // 模拟交易（可选）
		"notes":       false, // 研究笔记（可选）
		"crypto":      false, // 加密行情（装插件或手动开启）
		"predict":     false, // Polymarket 预测（装插件或手动开启）
		"tdxUnusual":  true,  // 首页盘中异动卡片
		"tdxTopBoard": true,  // 首页涨跌排行卡片
	}
}

func (s *Store) UIModules(ctx context.Context) (map[string]bool, error) {
	out := DefaultUIModules()
	var saved map[string]bool
	if ok, err := s.LoadJSON(ctx, "ui.modules", &saved); err != nil {
		return out, err
	} else if ok {
		for k, v := range saved {
			out[k] = v
		}
	}
	return out, nil
}

func (s *Store) SaveUIModules(ctx context.Context, mods map[string]bool) error {
	cur, _ := s.UIModules(ctx)
	for k, v := range mods {
		cur[k] = v
	}
	return s.SaveJSON(ctx, "ui.modules", cur)
}
