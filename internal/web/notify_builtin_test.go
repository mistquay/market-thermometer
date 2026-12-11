package web

import (
	"testing"

	"market-thermometer/internal/notify"
	"market-thermometer/internal/plugin"
)

// v4 P7：插件市场为空时，设置页也能直接添加钉钉、飞书、企业微信、Telegram 机器人。
// 四个渠道以内置插件身份登记（Builtin），插件市场的“内置优先”规则因此生效：同名外部插件不会被安装或挂载。
func TestBuiltinNotifyKindsAreLinked(t *testing.T) {
	for _, name := range []string{"dingtalk", "feishu", "telegram", "wecom"} {
		k, ok := notify.Lookup(name)
		if !ok {
			t.Fatalf("内置推送渠道 %s 没有链接进来，设置页将无法添加该机器人", name)
		}
		if k.External || k.New == nil || len(k.Fields) == 0 {
			t.Fatalf("内置推送渠道 %s 登记不完整：%+v", name, k)
		}
		mf, ok := plugin.Get(plugin.KindNotifier, name)
		if !ok || !mf.Builtin {
			t.Fatalf("内置推送渠道 %s 应以内置插件登记（插件市场按内置优先处理同名插件），实际 %+v", name, mf)
		}
	}
	seen := map[string]int{}
	for _, k := range notify.Kinds() {
		seen[k.Name]++
	}
	for name, n := range seen {
		if n != 1 {
			t.Fatalf("渠道 %s 出现 %d 次", name, n)
		}
	}
}
