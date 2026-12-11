package config

import (
	"strings"
	"testing"
)

// v4 决策 D3：只做通用 OpenAI 兼容接口，不预置厂商。旧版本存下的服务商标识读入时归为 custom，乱填的值仍报错。
func TestAIProviderIsGenericOpenAICompatible(t *testing.T) {
	for _, p := range AIProviders {
		if p != "" && p != "custom" {
			t.Fatalf("AIProviders 不能再预置厂商：%q", p)
		}
	}
	for in, want := range map[string]string{"": "", "custom": "custom", "CUSTOM": "custom", "legacy-vendor": "custom", "old_preset1": "custom"} {
		a := AI{Provider: in, BaseURL: "https://example.com/v1"}
		if err := a.Normalize(); err != nil || a.Provider != want {
			t.Errorf("provider %q → %q, %v；想要 %q", in, a.Provider, err, want)
		}
	}
	for _, bad := range []string{"not a provider!", strings.Repeat("x", 40), "a/b"} {
		a := AI{Provider: bad}
		if err := a.Normalize(); err == nil {
			t.Errorf("provider %q 应被拒绝", bad)
		}
	}
	err := ValidateAIBaseURL("ftp://x")
	if err == nil || !strings.Contains(err.Error(), "https://example.com/v1") {
		t.Errorf("地址错误提示应是通用示例：%v", err)
	}
}
