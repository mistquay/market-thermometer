package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

// Completion 是一次带用量的补全结果（v4 P2：AI 解读按 kind 记 token 与估算费用）。
type Completion struct {
	Text      string
	Model     string
	TokensIn  int
	TokensOut int
	// Estimated：服务商没有返回 usage，token 数按字数估算。
	Estimated bool
}

// CompleteUsage 以 system / user 两条消息调用投研模型，返回去掉代码围栏的文本与 token 用量。
// maxTokens ≤0 时不限制输出长度。错误信息不含地址、密钥或上游响应正文。
func (r *Runtime) CompleteUsage(ctx context.Context, system, user string, maxTokens int) (Completion, error) {
	r = r.self()
	s, _ := r.Resolve()
	if s.Source == SourceNone {
		return Completion{}, ErrNotConfigured
	}
	body := map[string]any{"model": s.Model, "messages": []Message{{Role: "system", Content: system}, {Role: "user", Content: user}}, "temperature": s.Temperature}
	if maxTokens > 0 {
		body["max_tokens"] = maxTokens
	}
	c, err := r.post(ctx, s, body)
	if err != nil {
		return Completion{}, err
	}
	defer c.close()
	var out struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(io.LimitReader(c.body, maxResponse)).Decode(&out); err != nil {
		if c.timedOut() {
			return Completion{}, errTimeout
		}
		return Completion{}, errors.New("投研模型未返回有效内容")
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return Completion{}, errors.New("投研模型未返回有效内容")
	}
	text := out.Choices[0].Message.Content
	res := Completion{Text: StripCodeFence(strings.TrimSpace(text)), Model: s.Model}
	if out.Usage != nil && (out.Usage.PromptTokens > 0 || out.Usage.CompletionTokens > 0) {
		res.TokensIn, res.TokensOut = out.Usage.PromptTokens, out.Usage.CompletionTokens
	} else {
		res.TokensIn, res.TokensOut, res.Estimated = EstimateTokens(system)+EstimateTokens(user), EstimateTokens(text), true
	}
	return res, nil
}

// EstimateTokens 粗估文本的 token 数（中文约每字 1 个、英文约每 4 字符 1 个，取偏保守的折中）。
func EstimateTokens(text string) int {
	if text == "" {
		return 0
	}
	ascii := 0
	for i := 0; i < len(text); i++ {
		if text[i] < utf8.RuneSelf {
			ascii++
		}
	}
	other := utf8.RuneCountInString(text) - ascii
	return max(1, other+(ascii+3)/4)
}
