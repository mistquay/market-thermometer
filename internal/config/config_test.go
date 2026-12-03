package config

import (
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
