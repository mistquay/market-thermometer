// Package ai 是投研模型（OpenAI 兼容 /chat/completions）的最小客户端。
// 配置只读环境变量 MT_RESEARCH_AI_BASE_URL / MT_RESEARCH_AI_MODEL / MT_RESEARCH_AI_API_KEY，
// 由盘后简报、自然语言建策略与新闻 LLM 标签共用；不依赖 Web 层，job 与 cmd 可直接引用。
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	envBaseURL = "MT_RESEARCH_AI_BASE_URL"
	envModel   = "MT_RESEARCH_AI_MODEL"
	envAPIKey  = "MT_RESEARCH_AI_API_KEY"

	requestTimeout = 25 * time.Second
	maxResponse    = 256 << 10
)

// ErrNotConfigured 表示未配置或配置了不安全的模型地址。
var ErrNotConfigured = errors.New("请先配置投研模型地址和模型名")

type settings struct {
	endpoint, model, key string
}

// load 读取并校验配置：地址必须是不带账号口令的 http/https URL，模型名非空。
func load() (settings, bool) {
	endpoint := strings.TrimRight(strings.TrimSpace(os.Getenv(envBaseURL)), "/")
	model := strings.TrimSpace(os.Getenv(envModel))
	if endpoint == "" || model == "" {
		return settings{}, false
	}
	base, err := url.Parse(endpoint)
	if err != nil || base.Host == "" || base.User != nil || (base.Scheme != "http" && base.Scheme != "https") {
		return settings{}, false
	}
	return settings{endpoint: endpoint, model: model, key: os.Getenv(envAPIKey)}, true
}

// Configured 报告投研模型地址与模型名是否已配置且有效。
func Configured() bool {
	_, ok := load()
	return ok
}

// Complete 以 system=instruction、user=input 调用投研模型，返回去掉 Markdown 代码围栏的文本。
// 错误信息不含地址、密钥或上游响应正文，可直接返回给前端。
func Complete(ctx context.Context, instruction, input string) (string, error) {
	cfg, ok := load()
	if !ok {
		return "", ErrNotConfigured
	}
	payload, _ := json.Marshal(map[string]any{
		"model":       cfg.model,
		"messages":    []map[string]string{{"role": "system", "content": instruction}, {"role": "user", "content": input}},
		"temperature": 0.2,
	})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.endpoint+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", errors.New("投研模型地址无效")
	}
	request.Header.Set("Content-Type", "application/json")
	if cfg.key != "" {
		request.Header.Set("Authorization", "Bearer "+cfg.key)
	}
	// 不跟随重定向：避免把 Authorization 带到别的主机。
	client := &http.Client{Timeout: requestTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return "", errors.New("投研模型请求失败")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("投研模型返回 HTTP %d", response.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResponse)).Decode(&out); err != nil || len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", errors.New("投研模型未返回有效内容")
	}
	return StripCodeFence(out.Choices[0].Message.Content), nil
}

var codeFence = regexp.MustCompile("(?s)^```[a-zA-Z0-9_-]*\r?\n(.*)\r?\n```$")

// StripCodeFence 去掉模型常包在整段输出外的 ``` 代码围栏。
func StripCodeFence(text string) string {
	text = strings.TrimSpace(text)
	if match := codeFence.FindStringSubmatch(text); match != nil {
		return strings.TrimSpace(match[1])
	}
	return text
}
