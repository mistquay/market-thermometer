package config

import (
	"net/url"
	"regexp"
	"strings"
)

// SecretMask 是接口响应中替代敏感值的占位符；回写时等于（或以其开头）该占位符的值视为「保持原值」。
const SecretMask = "••••"

// secretKeyPattern 判断插件/数据源 options 的键名是否像密钥（大小写不敏感）。
var secretKeyPattern = regexp.MustCompile(`(?i)(secret|token|passw|pwd|api[_-]?key|access[_-]?key|private[_-]?key|credential|cookie|webhook|signature|auth)`)

// IsSecretKey 判断配置键名是否看起来像密钥字段。
func IsSecretKey(key string) bool { return secretKeyPattern.MatchString(key) }

// IsMasked 判断取值是否为接口下发的掩码占位（前端未修改即原样回传）。
func IsMasked(v string) bool { return strings.HasPrefix(v, SecretMask) }

// RedactURL 去掉 URL 中的用户名、口令、查询串与片段（审计日志用）；无法解析时返回 ok=false。
func RedactURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", false
	}
	u.User, u.RawQuery, u.Fragment, u.ForceQuery = nil, "", "", false
	return u.String(), true
}

// MaskURLUserinfo 把代理地址中的用户名与口令替换为掩码，保留协议、主机与路径；
// 无凭据或无法解析时原样返回（无法解析且含 @ 时整体掩码，避免泄露）。
func MaskURLUserinfo(raw string) string {
	if raw == "" || !strings.Contains(raw, "@") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return SecretMask
	}
	if u.User == nil {
		return raw
	}
	u.User = nil
	plain := u.String()
	prefix := u.Scheme + "://"
	return prefix + SecretMask + "@" + strings.TrimPrefix(plain, prefix)
}

// StripURLUserinfo 删除 URL 中的用户名与口令（备份脱敏用）；无凭据或无法解析时原样/置空返回。
func StripURLUserinfo(raw string) string {
	if raw == "" || !strings.Contains(raw, "@") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	u.User = nil
	return u.String()
}

// restoreMaskedURL：提交值的用户信息仍是掩码时，用库内原值的用户信息拼回（允许只改主机/端口）。
func restoreMaskedURL(submitted, prev string) string {
	if submitted == SecretMask {
		return prev
	}
	if !strings.Contains(submitted, SecretMask+"@") {
		return submitted
	}
	pu, err := url.Parse(prev)
	if err != nil || pu.User == nil {
		return "" // 原值没有凭据却收到掩码：丢弃，避免把占位符写进库
	}
	prefix, rest, ok := strings.Cut(submitted, SecretMask+"@")
	if !ok {
		return submitted
	}
	su, err := url.Parse(prefix + rest)
	if err != nil || su.Host == "" {
		return ""
	}
	su.User = pu.User
	return su.String()
}

// RestoreMaskedURL 是 restoreMaskedURL 的导出版本，供只提交单个代理地址的接口（代理检测）复用。
func RestoreMaskedURL(submitted, prev string) string { return restoreMaskedURL(submitted, prev) }

func maskOptions(in map[string]map[string]any) map[string]map[string]any {
	for _, opts := range in {
		for k, v := range opts {
			if s, ok := v.(string); ok && s != "" && IsSecretKey(k) {
				opts[k] = SecretMask
			}
		}
	}
	return in
}

func restoreOptions(next, prev map[string]map[string]any) {
	for name, opts := range next {
		for k, v := range opts {
			s, ok := v.(string)
			if !ok || !IsMasked(s) {
				continue
			}
			if pv, ok := prev[name][k]; ok {
				opts[k] = pv
			} else {
				delete(opts, k)
			}
		}
	}
}

// Masked 返回用于接口响应的副本：代理凭据、options 与外部插件 config 中像密钥的字段均替换为掩码。
func (c *Config) Masked() *Config {
	out := c.Clone()
	out.AdminPasswordHash = ""
	out.AI.APIKey = ""
	out.HTTPProxy = MaskURLUserinfo(out.HTTPProxy)
	maskOptions(out.Sources.Options)
	maskOptions(out.Stocks.Options)
	maskOptions(out.Crypto.Options)
	for i := range out.Plugins {
		for k, v := range out.Plugins[i].Config {
			if v != "" && IsSecretKey(k) {
				out.Plugins[i].Config[k] = SecretMask
			}
		}
	}
	return out
}

// RestoreMasked 把前端原样回传的掩码值还原为 prev 中的真实值（prev 为空时丢弃掩码值）。
func (c *Config) RestoreMasked(prev *Config) {
	if prev == nil {
		prev = &Config{}
	}
	c.HTTPProxy = restoreMaskedURL(c.HTTPProxy, prev.HTTPProxy)
	restoreOptions(c.Sources.Options, prev.Sources.Options)
	restoreOptions(c.Stocks.Options, prev.Stocks.Options)
	restoreOptions(c.Crypto.Options, prev.Crypto.Options)
}
