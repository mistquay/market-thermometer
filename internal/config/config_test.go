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
