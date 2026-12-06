package store

import (
	"strings"
	"testing"
	"time"

	"market-thermometer/internal/config"
)

// P10-B1：AI 密钥单独存储，主配置 JSON 永不含密钥；普通保存不清除，精确保存才删除。
func TestAIKeyStoredSeparatelyFromMainConfig(t *testing.T) {
	st := openTestStore(t)
	ctx, now := t.Context(), time.Now()
	cfg := config.Default()
	cfg.AI.Enabled, cfg.AI.BaseURL, cfg.AI.Model, cfg.AI.APIKey = true, "https://api.example.com/v1", "m", "sk-store-secret-123456"
	if err := st.SaveAppConfig(ctx, cfg, "db", now); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := st.db.QueryRowContext(ctx, `SELECT value_json FROM app_config WHERE key='main'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "sk-store-secret") || !strings.Contains(raw, `"baseUrl":"https://api.example.com/v1"`) {
		t.Fatalf("main config json = %s", raw)
	}
	loaded, _, _, _, err := st.LoadAppConfig(ctx)
	if err != nil || loaded.AI.APIKey != "sk-store-secret-123456" || loaded.Clone().AI.APIKey != loaded.AI.APIKey {
		t.Fatalf("key not loaded or not cloned: %v", err)
	}
	// 未加载密钥的配置（如默认配置）普通保存：保留原密钥。
	if err := st.SaveAppConfig(ctx, config.Default(), "default", now); err != nil {
		t.Fatal(err)
	}
	if key, _ := st.LoadAIAPIKey(ctx); key != "sk-store-secret-123456" {
		t.Fatal("plain save must not wipe the stored key")
	}
	if err := st.SaveAppConfigWithAIKey(ctx, config.Default(), "db", now); err != nil {
		t.Fatal(err)
	}
	if key, _ := st.LoadAIAPIKey(ctx); key != "" {
		t.Fatal("exact save with empty key should clear it")
	}
}

func TestLegacyConfigWithoutAISectionGetsDefaults(t *testing.T) {
	st := openTestStore(t)
	ctx := t.Context()
	if _, err := st.db.ExecContext(ctx, `INSERT INTO app_config(key,value_json,source,updated_at) VALUES('main','{"listen":"127.0.0.1:8080"}','db','2026-12-01')`); err != nil {
		t.Fatal(err)
	}
	cfg, _, _, ok, err := st.LoadAppConfig(ctx)
	if err != nil || !ok || cfg.AI != config.DefaultAI() || cfg.AI.Temperature != 0.2 {
		t.Fatalf("legacy ai = %+v err=%v", cfg.AI, err)
	}
}
