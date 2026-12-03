package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPreservesExplicitNewsDisabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("news:\n  enabled: false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.News.Enabled {
		t.Fatalf("explicit news.enabled=false was overwritten: %+v", c.News)
	}
}

func TestClonePreservesNewsConfigurationMarker(t *testing.T) {
	c := Default()
	c.News.Enabled = false
	c.News.Sources = nil
	c.MarkNewsConfigured()
	clone := c.Clone()
	if err := clone.Normalize(); err != nil {
		t.Fatal(err)
	}
	if clone.News.Enabled || clone.News.Sources != nil {
		t.Fatalf("clone changed explicit disabled news config: %+v", clone.News)
	}
}

func TestNormalizeDefaultsNewsWhenLegacyConfigHasNoNewsKey(t *testing.T) {
	c := &Config{}
	if err := c.Normalize(); err != nil {
		t.Fatal(err)
	}
	if !c.News.Enabled || len(c.News.Sources) == 0 {
		t.Fatalf("legacy config did not receive news defaults: %+v", c.News)
	}
}

func TestNormalizeNewsPushDefaultsKeepDisabled(t *testing.T) {
	c := &Config{}
	if err := c.Normalize(); err != nil {
		t.Fatal(err)
	}
	if c.News.Push.Enabled {
		t.Fatal("旧配置缺 news.push 键时不得开启推送")
	}
	if c.News.Push.MinImportance != 3 || c.News.Push.WatchedMinImportance != 2 {
		t.Fatalf("news.push 阈值默认值错误：%+v", c.News.Push)
	}
}

func TestNormalizeNewsPushOldAppConfigStaysDisabled(t *testing.T) {
	var c Config
	if err := json.Unmarshal([]byte(`{"listen":"127.0.0.1:8080","news":{"enabled":false,"sources":[]}}`), &c); err != nil {
		t.Fatal(err)
	}
	if err := c.Normalize(); err != nil {
		t.Fatal(err)
	}
	if c.News.Push.Enabled || c.News.Push.MinImportance != 3 || c.News.Push.WatchedMinImportance != 2 {
		t.Fatalf("旧 app_config 的 news.push 应按默认值处理且保持关闭：%+v", c.News.Push)
	}
}

func TestNormalizeNewsPushClampsThresholds(t *testing.T) {
	c := Default()
	c.News.Push.MinImportance = 9
	c.News.Push.WatchedMinImportance = -1
	if err := c.Normalize(); err != nil {
		t.Fatal(err)
	}
	if c.News.Push.MinImportance != 3 || c.News.Push.WatchedMinImportance != 2 {
		t.Fatalf("阈值越界应回到默认值：%+v", c.News.Push)
	}
}

func TestNormalizeNewsPushRejectsBadQuiet(t *testing.T) {
	c := Default()
	c.News.Push.QuietStart = "25:00"
	if err := c.Normalize(); err == nil {
		t.Fatal("非法静默时间应报错")
	}
	c.News.Push.QuietStart = "23:00"
	c.News.Push.QuietEnd = "07:30"
	if err := c.Normalize(); err != nil {
		t.Fatalf("合法跨午夜静默时段不应报错：%v", err)
	}
}

// N8：news.llmTags 默认关闭，Normalize 不开启，YAML 显式 true 可解析。
func TestNewsLLMTagsDefaultsOffAndParsesYaml(t *testing.T) {
	c := Default()
	if c.News.LLMTags {
		t.Fatal("llmTags 默认应为关闭")
	}
	if err := c.Normalize(); err != nil || c.News.LLMTags {
		t.Fatalf("Normalize 不应开启 llmTags：%v %+v", err, c.News)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("news:\n  llmTags: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c2, err := Load(path)
	if err != nil || !c2.News.LLMTags {
		t.Fatalf("yaml llmTags 未解析：%+v %v", c2.News, err)
	}
}
