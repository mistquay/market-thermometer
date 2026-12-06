package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"time"

	"market-thermometer/internal/config"
)

// app_config 保存数据库化的全部应用配置与管理员口令哈希，使服务可以脱离 config.yaml 零配置启动。
func (s *Store) migrateAppConfig() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS app_config (
		key        TEXT PRIMARY KEY,
		value_json TEXT NOT NULL,
		source     TEXT NOT NULL DEFAULT 'db',
		updated_at TEXT NOT NULL
	)`)
	return err
}

// LoadAppConfig 读取持久化在数据库中的主配置；若尚无记录则 exists=false。
func (s *Store) LoadAppConfig(ctx context.Context) (cfg *config.Config, source, updatedAt string, exists bool, err error) {
	var raw string
	err = s.db.QueryRowContext(ctx, `SELECT value_json, source, updated_at FROM app_config WHERE key='main'`).Scan(&raw, &source, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", "", false, nil
	}
	if err != nil {
		return nil, "", "", false, err
	}
	cfg = &config.Config{}
	if err := json.Unmarshal([]byte(raw), cfg); err != nil {
		return nil, "", "", false, err
	}
	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &rawFields); err == nil {
		if _, ok := rawFields["news"]; ok {
			cfg.MarkNewsConfigured()
		}
		if _, ok := rawFields["ai"]; !ok {
			cfg.AI = config.DefaultAI()
		}
	}
	if err := cfg.Normalize(); err != nil {
		return nil, "", "", false, err
	}
	if hash, herr := s.LoadAdminPasswordHash(ctx); herr == nil && hash != "" {
		cfg.AdminPasswordHash = hash
	}
	// 密钥行损坏或读取失败时按未设置处理（不含内容的日志），不影响服务启动。
	if key, kerr := s.LoadAIAPIKey(ctx); kerr == nil {
		cfg.AI.APIKey = key
	} else {
		log.Printf("读取 AI 密钥失败，按未设置处理")
	}
	return cfg, source, updatedAt, true, nil
}

// SaveAppConfig 将完整配置持久化到数据库（不含密码哈希，密码哈希由 SaveAdminPasswordHash 单独存储）。
// AI 密钥单独存放：cfg.AI.APIKey 非空时写入，为空时保留库中已有密钥（清空须用 SaveAppConfigWithAIKey）。
func (s *Store) SaveAppConfig(ctx context.Context, cfg *config.Config, source string, now time.Time) error {
	return s.saveAppConfig(ctx, cfg, source, now, false)
}

// SaveAppConfigWithAIKey 与 SaveAppConfig 相同，但把 cfg.AI.APIKey 精确写入（为空即删除已存密钥），同一事务完成。
func (s *Store) SaveAppConfigWithAIKey(ctx context.Context, cfg *config.Config, source string, now time.Time) error {
	return s.saveAppConfig(ctx, cfg, source, now, true)
}

func (s *Store) saveAppConfig(ctx context.Context, cfg *config.Config, source string, now time.Time, exactKey bool) error {
	if err := cfg.Normalize(); err != nil {
		return err
	}
	if source == "" {
		source = "db"
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO app_config(key, value_json, source, updated_at) VALUES('main', ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, source=excluded.source, updated_at=excluded.updated_at`,
		string(b), source, ts(now)); err != nil {
		return err
	}
	switch key := cfg.AI.APIKey; {
	case key != "":
		raw, _ := json.Marshal(map[string]string{"apiKey": key})
		if _, err := tx.ExecContext(ctx, `INSERT INTO app_config(key, value_json, source, updated_at) VALUES('ai_secret', ?, 'db', ?)
			ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at`, string(raw), ts(now)); err != nil {
			return err
		}
	case exactKey:
		if _, err := tx.ExecContext(ctx, `DELETE FROM app_config WHERE key='ai_secret'`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LoadAIAPIKey 读取单独保存的 AI 密钥；未设置时返回空字符串。调用方不得把它写入日志或响应。
func (s *Store) LoadAIAPIKey(ctx context.Context) (string, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value_json FROM app_config WHERE key='ai_secret'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var doc struct {
		APIKey string `json:"apiKey"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return "", errors.New("AI 密钥记录损坏")
	}
	return doc.APIKey, nil
}

// LoadAdminPasswordHash 读取库内保存的管理员 bcrypt 口令哈希；未设置时返回空字符串。
func (s *Store) LoadAdminPasswordHash(ctx context.Context) (string, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value_json FROM app_config WHERE key='auth'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var doc struct {
		PasswordHash string `json:"passwordHash"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return "", err
	}
	return doc.PasswordHash, nil
}

// SaveAdminPasswordHash 保存管理员 bcrypt 口令哈希到数据库。
func (s *Store) SaveAdminPasswordHash(ctx context.Context, hash string, now time.Time) error {
	b, err := json.Marshal(map[string]string{"passwordHash": hash})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO app_config(key, value_json, source, updated_at) VALUES('auth', ?, 'db', ?)
		ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at`,
		string(b), ts(now))
	return err
}

// SetAdminPasswordSession 写入口令哈希、撤销旧会话并建立当前会话，全部在同一事务内完成。
// initialize 为 true 时只允许首次初始化，已存在口令时返回 sql.ErrNoRows。
func (s *Store) SetAdminPasswordSession(ctx context.Context, hash, token string, now time.Time, ttl time.Duration, initialize bool) error {
	b, err := json.Marshal(map[string]string{"passwordHash": hash})
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if initialize {
		result, err := tx.ExecContext(ctx, `INSERT INTO app_config(key,value_json,source,updated_at)
			SELECT 'auth', ?, 'db', ? WHERE NOT EXISTS (SELECT 1 FROM app_config WHERE key='auth')`, string(b), ts(now))
		if err != nil {
			return err
		}
		if count, err := result.RowsAffected(); err != nil {
			return err
		} else if count == 0 {
			return sql.ErrNoRows
		}
	} else if _, err := tx.ExecContext(ctx, `INSERT INTO app_config(key,value_json,source,updated_at) VALUES('auth', ?, 'db', ?)
		ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json,updated_at=excluded.updated_at`, string(b), ts(now)); err != nil {
		return err
	}
	if err := deleteAllSessions(ctx, tx); err != nil {
		return err
	}
	if err := insertSession(ctx, tx, token, now, ttl); err != nil {
		return err
	}
	return tx.Commit()
}
