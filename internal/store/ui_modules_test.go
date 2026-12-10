package store

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// V3：前端模块清单的 defaultOn 必须与后端默认值逐键一致（以后端为准），
// 否则前端以为默认开启、后端却是关闭，直接打开深链会被当成“模块已关闭”。
func TestUIModuleDefaultsMatchFrontendCatalog(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "moduleCatalog.ts"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`\{ key: '(\w+)',[^}]*?defaultOn: (true|false)`)
	matches := re.FindAllStringSubmatch(string(src), -1)
	backend := DefaultUIModules()
	if len(matches) != len(backend) {
		t.Fatalf("frontend declares %d modules, backend %d: %v", len(matches), len(backend), matches)
	}
	for _, m := range matches {
		want, ok := backend[m[1]]
		if !ok {
			t.Errorf("module %s missing from store.DefaultUIModules", m[1])
			continue
		}
		if got := m[2] == "true"; got != want {
			t.Errorf("module %s: frontend defaultOn=%v, backend %v", m[1], got, want)
		}
	}
}
