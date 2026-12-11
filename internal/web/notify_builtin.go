package web

// v4 P7：插件市场为空时的内置推送渠道兜底。
//
// a023295 把插件拆成插件市场子进程后，cmd/mt 不再 import internal/notify 下的四个内置渠道，
// 推送渠道类型只能由插件市场的插件登记（ext adapters 的 notify.Upsert）。插件市场没有插件源时，
// /api/notify 的 kinds 为空，设置页根本加不了机器人。这里把钉钉、飞书、企业微信、Telegram 四个内置渠道
// 重新链接进来，设置页“通知”里就能直接添加与测试。
//
// 优先顺序沿用插件市场已有的“内置优先”规则（internal/plugin/market：同名插件安装时报“与内置插件重名”，
// 已安装的同名插件挂载时跳过），见 notify_builtin_test.go。日后插件拆到独立仓库并有官方插件源后，可以再评估去掉这份兜底。
import (
	_ "market-thermometer/internal/notify/dingtalk"
	_ "market-thermometer/internal/notify/feishu"
	_ "market-thermometer/internal/notify/telegram"
	_ "market-thermometer/internal/notify/wecom"
)
