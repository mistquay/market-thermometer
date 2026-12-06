// Package ai 是投研模型（OpenAI 兼容 /chat/completions）的客户端与运行时配置。
//
// 配置来源（P10-B1）：优先使用数据库 app_config 中的 AI 配置（Web 设置页「AI 投研配置」维护，保存即热生效）；
// 数据库未填写地址与模型时，向下兼容回退旧环境变量 MT_RESEARCH_AI_BASE_URL / MT_RESEARCH_AI_MODEL / MT_RESEARCH_AI_API_KEY。
// 盘后简报、自然语言建策略与新闻 LLM 标签共用同一个 Runtime；不依赖 Web 层，job 与 cmd 可直接引用。
//
// 密钥安全：Runtime 永不在错误、状态或日志中输出密钥；状态只给出是否已设置与脱敏掩码。
// 已保存的密钥只会发往保存它时的同一主机（scheme+host），更换地址须重新填写，防止被转发到其他服务。
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"market-thermometer/internal/config"
)

const (
	envBaseURL = "MT_RESEARCH_AI_BASE_URL"
	envModel   = "MT_RESEARCH_AI_MODEL"
	envAPIKey  = "MT_RESEARCH_AI_API_KEY"

	maxResponse  = 256 << 10
	probeTimeout = 30 * time.Second
)

// 配置来源。
const (
	SourceDB   = "db"
	SourceEnv  = "env"
	SourceNone = "none"
)

// ErrNotConfigured 表示未配置或配置了不安全的模型地址。
var ErrNotConfigured = errors.New("请先在「系统设置 → AI 投研配置」中配置模型地址和模型名")

// Settings 是一次调用实际使用的模型参数（已解析来源与密钥）。不得序列化输出。
type Settings struct {
	BaseURL      string
	Model        string
	APIKey       string
	Timeout      time.Duration
	Temperature  float64
	MaxToolSteps int
	DailyLimit   int
	UseProxy     bool
	Proxy        string // 设置页 http_proxy；为空且 UseProxy 时读系统代理环境变量
	Source       string
}

// Status 是给前端展示的脱敏状态。
type Status struct {
	Source              string `json:"source"` // db | env | none
	EffectiveConfigured bool   `json:"effectiveConfigured"`
	EffectiveBaseURL    string `json:"effectiveBaseUrl,omitempty"`
	EffectiveModel      string `json:"effectiveModel,omitempty"`
	APIKeySet           bool   `json:"apiKeySet"` // 数据库已保存密钥
	APIKeyMask          string `json:"apiKeyMask,omitempty"`
	EnvConfigured       bool   `json:"envConfigured"`
	EnvAPIKeySet        bool   `json:"envApiKeySet"`
	Reason              string `json:"reason,omitempty"`
}

// Runtime 持有热更新的 AI 配置；并发安全。
type Runtime struct {
	mu        sync.RWMutex
	cfg       config.AI
	httpProxy string
	getenv    func(string) string
	transport *http.Transport // 按代理缓存的连接池
	transKey  string
	usage     UsageCounter     // 每日对话配额计数（P10-B2）；nil 时不限
	now       func() time.Time // 测试注入
}

// NewRuntime 返回使用默认配置（关闭、回退环境变量）的运行时。
func NewRuntime() *Runtime {
	return &Runtime{cfg: config.DefaultAI(), getenv: os.Getenv}
}

// fallbackRuntime 供 nil *Runtime 调用时使用（只读环境变量），避免未注入运行时的调用方空指针。
var fallbackRuntime = NewRuntime()

func (r *Runtime) self() *Runtime {
	if r == nil {
		return fallbackRuntime
	}
	return r
}

// Apply 热更新配置（保存设置或热重载时调用）。httpProxy 为系统设置中的出站代理。
func (r *Runtime) Apply(cfg config.AI, httpProxy string) {
	if err := cfg.Normalize(); err != nil {
		cfg = config.DefaultAI() // 非法配置不会通过保存校验；这里兜底为关闭，避免使用半截配置
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cfg = cfg
	r.httpProxy = strings.TrimSpace(httpProxy)
}

// Config 返回当前生效的（含密钥的）配置副本，仅供服务端合并保存使用。
func (r *Runtime) Config() config.AI {
	r = r.self()
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.cfg
}

type envSettings struct{ base, model, key string }

func (r *Runtime) env() (envSettings, bool) {
	get := r.getenv
	if get == nil {
		get = os.Getenv
	}
	e := envSettings{
		base:  strings.TrimRight(strings.TrimSpace(get(envBaseURL)), "/"),
		model: strings.TrimSpace(get(envModel)),
		key:   strings.TrimSpace(get(envAPIKey)),
	}
	if e.base == "" || e.model == "" || config.ValidateAIBaseURL(e.base) != nil {
		return e, false
	}
	return e, true
}

// Resolve 返回当前生效的调用参数：数据库已填写地址与模型且开启时用数据库，
// 数据库地址与模型均未填写时回退环境变量；数据库已填写但关闭时视为关闭。
func (r *Runtime) Resolve() (Settings, Status) {
	r = r.self()
	r.mu.RLock()
	cfg, proxy := r.cfg, r.httpProxy
	r.mu.RUnlock()
	env, envOK := r.env()
	st := Status{Source: SourceNone, APIKeySet: cfg.APIKey != "", APIKeyMask: MaskKey(cfg.APIKey), EnvConfigured: envOK, EnvAPIKeySet: env.key != ""}
	s := Settings{
		Timeout: time.Duration(cfg.TimeoutSec) * time.Second, Temperature: cfg.Temperature,
		MaxToolSteps: cfg.MaxToolSteps, DailyLimit: cfg.DailyLimit, UseProxy: cfg.UseProxy, Proxy: proxy, Source: SourceNone,
	}
	dbFilled := cfg.BaseURL != "" && cfg.Model != ""
	switch {
	case dbFilled && cfg.Enabled:
		s.BaseURL, s.Model, s.APIKey, s.Source = cfg.BaseURL, cfg.Model, cfg.APIKey, SourceDB
		if s.APIKey == "" && envOK && SameHost(env.base, cfg.BaseURL) {
			s.APIKey = env.key
		}
	case dbFilled:
		st.Reason = "AI 投研已在设置页关闭"
		return s, st
	case envOK:
		s.BaseURL, s.Model, s.APIKey, s.Source = env.base, env.model, env.key, SourceEnv
	default:
		st.Reason = "未配置模型地址与模型名"
		return s, st
	}
	st.Source, st.EffectiveConfigured, st.EffectiveBaseURL, st.EffectiveModel = s.Source, true, s.BaseURL, s.Model
	return s, st
}

// Status 返回脱敏状态。
func (r *Runtime) Status() Status {
	r = r.self()
	_, st := r.Resolve()
	return st
}

// Configured 报告是否有可用的模型配置。
func (r *Runtime) Configured() bool {
	r = r.self()
	return r.Status().EffectiveConfigured
}

// LeaksKey 报告文本是否包含已配置的任一密钥（模型输出写库或返回前的兜底检查）。
func (r *Runtime) LeaksKey(text string) bool {
	r = r.self()
	r.mu.RLock()
	dbKey := r.cfg.APIKey
	r.mu.RUnlock()
	env, _ := r.env()
	for _, key := range []string{dbKey, env.key} {
		if key != "" && strings.Contains(text, key) {
			return true
		}
	}
	return false
}

// MaskKey 生成脱敏掩码（如 sk-***1234）；短密钥只显示 ***。空串返回空串。
func MaskKey(key string) string {
	switch n := len(key); {
	case n == 0:
		return ""
	case n >= 16:
		return key[:3] + "***" + key[n-4:]
	case n >= 8:
		return "***" + key[n-2:]
	default:
		return "***"
	}
}

// IsMasked 报告提交的密钥是否只是掩码（含 ***），掩码永不作为新密钥保存。
func IsMasked(key string) bool { return strings.Contains(key, "***") }

// SameHost 比较两个地址的 scheme 与 host:port（不区分大小写）。
func SameHost(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil || ua.Host == "" {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host)
}

// MergeKey 计算保存时的密钥：显式清空 → 空；提交了非掩码新值 → 新值；否则保留原密钥。
// 原密钥只在地址主机未变时保留；地址主机改变而未填写新密钥时返回错误，防止旧密钥被发往新主机。
func MergeKey(prev config.AI, nextBaseURL, submitted string, clear bool) (string, error) {
	submitted = strings.TrimSpace(submitted)
	switch {
	case clear:
		return "", nil
	case submitted != "" && !IsMasked(submitted):
		return submitted, nil
	case prev.APIKey == "":
		return "", nil
	case nextBaseURL != "" && !SameHost(prev.BaseURL, nextBaseURL):
		return "", errors.New("更换模型服务地址时请重新填写 API Key（或点击「清空」后保存），已保存的密钥不会发往新地址")
	default:
		return prev.APIKey, nil
	}
}

// ProbeRequest 是「测试连接」的临时表单；字段为空时取已保存配置。
type ProbeRequest struct {
	BaseURL  string `json:"baseUrl"`
	Model    string `json:"model"`
	APIKey   string `json:"apiKey"`
	UseProxy *bool  `json:"useProxy"`
}

// ProbeSettings 用临时表单合并当前配置得到测试参数。表单未填密钥时，
// 仅当地址与已保存（或环境变量）地址同主机才复用对应密钥。
func (r *Runtime) ProbeSettings(req ProbeRequest) (Settings, error) {
	r = r.self()
	current, _ := r.Resolve()
	r.mu.RLock()
	cfg := r.cfg
	r.mu.RUnlock()
	base := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	model := strings.TrimSpace(req.Model)
	s := current
	if base == "" && model == "" {
		if current.Source == SourceNone {
			return Settings{}, ErrNotConfigured
		}
	} else {
		if base == "" || model == "" {
			return Settings{}, errors.New("请同时填写模型地址与模型名")
		}
		if err := config.ValidateAIBaseURL(base); err != nil {
			return Settings{}, err
		}
		s.BaseURL, s.Model, s.APIKey, s.Source = base, model, "", "form"
		env, _ := r.env()
		switch {
		case cfg.APIKey != "" && SameHost(base, cfg.BaseURL):
			s.APIKey = cfg.APIKey
		case env.key != "" && env.base != "" && SameHost(base, env.base):
			s.APIKey = env.key
		}
	}
	if key := strings.TrimSpace(req.APIKey); key != "" && !IsMasked(key) {
		s.APIKey = key
	}
	if req.UseProxy != nil {
		s.UseProxy = *req.UseProxy
	}
	if s.Timeout <= 0 || s.Timeout > probeTimeout {
		s.Timeout = probeTimeout
	}
	return s, nil
}

// ProbeResult 是连通性测试结果；Error 与 ReplyPreview 均已脱敏。
type ProbeResult struct {
	OK           bool   `json:"ok"`
	LatencyMs    int64  `json:"latencyMs"`
	Model        string `json:"model"`
	ReplyPreview string `json:"replyPreview,omitempty"`
	Error        string `json:"error,omitempty"`
}

// Probe 发送一次最小化 chat/completions 请求。
func (r *Runtime) Probe(ctx context.Context, s Settings) ProbeResult {
	r = r.self()
	began := time.Now()
	content, err := r.chatText(ctx, s, []Message{{Role: "user", Content: "连通性测试：请只回复 OK"}}, 16)
	out := ProbeResult{LatencyMs: time.Since(began).Milliseconds(), Model: s.Model}
	if err != nil {
		out.Error = err.Error()
		return out
	}
	preview := []rune(strings.TrimSpace(content))
	if len(preview) > 80 {
		preview = preview[:80]
	}
	out.OK, out.ReplyPreview = true, scrubKey(string(preview), s.APIKey)
	return out
}

func scrubKey(text, key string) string {
	if key == "" {
		return text
	}
	return strings.ReplaceAll(text, key, "***")
}

// Message 是一条 OpenAI 兼容聊天消息。
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

// ToolCall 是模型返回的一次函数调用。
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

// ToolFunction 是函数调用的名称与 JSON 参数串。
type ToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// Complete 以 system=instruction、user=input 调用投研模型，返回去掉 Markdown 代码围栏的文本。
// 错误信息不含地址、密钥或上游响应正文，可直接返回给前端。
func (r *Runtime) Complete(ctx context.Context, instruction, input string) (string, error) {
	r = r.self()
	s, _ := r.Resolve()
	if s.Source == SourceNone {
		return "", ErrNotConfigured
	}
	content, err := r.chatText(ctx, s, []Message{{Role: "system", Content: instruction}, {Role: "user", Content: input}}, 0)
	if err != nil {
		return "", err
	}
	return StripCodeFence(content), nil
}

func (r *Runtime) chatText(ctx context.Context, s Settings, messages []Message, maxTokens int) (string, error) {
	body := map[string]any{"model": s.Model, "messages": messages, "temperature": s.Temperature}
	if maxTokens > 0 {
		body["max_tokens"] = maxTokens
	}
	c, err := r.post(ctx, s, body)
	if err != nil {
		return "", err
	}
	defer c.close()
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(c.body, maxResponse)).Decode(&out); err != nil {
		if c.timedOut() {
			return "", errTimeout
		}
		return "", errors.New("投研模型未返回有效内容")
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", errors.New("投研模型未返回有效内容")
	}
	return out.Choices[0].Message.Content, nil
}

var errTimeout = errors.New("投研模型请求超时")

// modelCall 是一次进行中的模型请求。body 每读到数据就重置空闲计时器：
// Settings.Timeout 是「无数据空闲超时」，流式长回答只要持续输出就不会被截断。
type modelCall struct {
	resp     *http.Response
	body     io.Reader
	timedOut func() bool
	close    func()
}

type watchedBody struct {
	r     io.Reader
	touch func()
}

func (w watchedBody) Read(p []byte) (int, error) {
	n, err := w.r.Read(p)
	if n > 0 {
		w.touch()
	}
	return n, err
}

// readErr 把读取响应体时的错误转换为不含上游细节的提示。
func (c *modelCall) readErr(ctx context.Context, err error) error {
	switch {
	case c.timedOut():
		return errTimeout
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return errors.New("投研模型响应中断")
	default:
		return nil
	}
}

// post 发送 chat/completions 请求并检查状态码；成功时调用方负责 close。
func (r *Runtime) post(ctx context.Context, s Settings, body map[string]any) (*modelCall, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, errors.New("投研模型请求构造失败")
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithCancel(ctx)
	var fired atomic.Bool
	timer := time.AfterFunc(timeout, func() { fired.Store(true); cancel() })
	stop := func() { timer.Stop(); cancel() }
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		stop()
		return nil, errors.New("投研模型地址无效")
	}
	request.Header.Set("Content-Type", "application/json")
	if s.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+s.APIKey)
	}
	response, err := r.client(s).Do(request)
	if err != nil {
		stop()
		var netErr net.Error
		if fired.Load() || errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
			return nil, errTimeout
		}
		if errors.Is(err, context.Canceled) {
			return nil, context.Canceled
		}
		return nil, errors.New("投研模型请求失败（网络不可达或地址错误）")
	}
	c := &modelCall{resp: response, timedOut: fired.Load, close: func() { response.Body.Close(); stop() }}
	c.body = watchedBody{r: response.Body, touch: func() { timer.Reset(timeout) }}
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		c.close()
		return nil, statusError(response.StatusCode)
	}
	return c, nil
}

func statusError(code int) error {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("投研模型鉴权失败（HTTP %d），请检查 API Key", code)
	case http.StatusNotFound:
		return fmt.Errorf("投研模型返回 HTTP %d，请检查地址（通常以 /v1 结尾）与模型名", code)
	case http.StatusTooManyRequests:
		return fmt.Errorf("投研模型限流或额度不足（HTTP %d）", code)
	default:
		return fmt.Errorf("投研模型返回 HTTP %d", code)
	}
}

// client 返回按代理设置复用连接池的 HTTP 客户端。不跟随重定向：避免把 Authorization 带到别的主机。
func (r *Runtime) client(s Settings) *http.Client {
	noRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	// 代理语义：开启 → 设置页 http_proxy（未填则系统代理环境变量）；关闭 → 直连。
	// 仅环境变量来源（旧部署）保持原有行为：读系统代理环境变量。
	var proxy func(*http.Request) (*url.URL, error)
	key := "direct"
	switch {
	case s.UseProxy && s.Proxy != "":
		if u, err := url.Parse(s.Proxy); err == nil && u.Host != "" {
			proxy, key = http.ProxyURL(u), "proxy:"+s.Proxy
		} else {
			proxy, key = http.ProxyFromEnvironment, "env"
		}
	case s.UseProxy || s.Source == SourceEnv:
		proxy, key = http.ProxyFromEnvironment, "env"
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.transport == nil || r.transKey != key {
		if r.transport != nil {
			r.transport.CloseIdleConnections()
		}
		base := http.DefaultTransport.(*http.Transport).Clone()
		base.Proxy = proxy
		r.transport, r.transKey = base, key
	}
	return &http.Client{Transport: r.transport, CheckRedirect: noRedirect}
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
