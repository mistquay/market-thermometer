package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"market-thermometer/internal/config"
)

// BackupMetaRedactedTo 生成剔除密钥的元数据库备份（Web 下载默认使用）：
//   - 删除 app_config 中的 ai_secret 行（AI 密钥）；
//   - 清空 notify_channel（推送渠道的 Webhook / Token）与 web_session（会话令牌哈希）；
//   - 去掉主配置 httpProxy 中的用户名与口令。
//
// 删除在 secure_delete 下进行并再次 VACUUM，保证被删内容不残留在空闲页中。
// 插件 config 中的密钥字段不在剔除范围内（需结合插件清单的 secret 标记，后续处理）。
func (s *Store) BackupMetaRedactedTo(ctx context.Context, dstFile string) error {
	if err := s.BackupMetaTo(ctx, dstFile); err != nil {
		return err
	}
	return redactMetaBackup(ctx, dstFile)
}

func redactMetaBackup(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=secure_delete(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, stmt := range []string{
		`DELETE FROM app_config WHERE key='ai_secret'`,
		`DELETE FROM notify_channel`,
		`DELETE FROM web_session`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil && !isNoSuchTable(err) {
			return err
		}
	}
	if err := stripBackupProxyCredentials(ctx, db); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `VACUUM`)
	return err
}

func stripBackupProxyCredentials(ctx context.Context, db *sql.DB) error {
	var raw string
	err := db.QueryRowContext(ctx, `SELECT value_json FROM app_config WHERE key='main'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || isNoSuchTable(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil // 损坏的配置行原样保留，交由恢复后的启动流程处理
	}
	proxy, _ := doc["httpProxy"].(string)
	clean := config.StripURLUserinfo(proxy)
	if clean == proxy {
		return nil
	}
	doc["httpProxy"] = clean
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `UPDATE app_config SET value_json=? WHERE key='main'`, string(b))
	return err
}

func isNoSuchTable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no such table")
}
