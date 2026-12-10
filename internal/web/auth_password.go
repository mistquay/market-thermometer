package web

import (
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// bcrypt 只处理前 72 字节，超出时 GenerateFromPassword 直接报错；统一在入口拦截并给出明确提示。
const maxPasswordBytes = 72

const passwordTooLongMsg = "口令不能超过 72 字节（约 24 个汉字）"

// normalizePassword 与初始化保持一致：去掉首尾空白；超过 72 字节返回 400。
func normalizePassword(w http.ResponseWriter, raw string) (string, bool) {
	pw := strings.TrimSpace(raw)
	if len(pw) > maxPasswordBytes {
		writeErr(w, http.StatusBadRequest, passwordTooLongMsg)
		return "", false
	}
	return pw, true
}

// newPasswordOK 校验待设置的新口令（初始化 / 修改口令）。
func newPasswordOK(w http.ResponseWriter, raw, tooShortMsg string) (string, bool) {
	pw, ok := normalizePassword(w, raw)
	if !ok {
		return "", false
	}
	if len(pw) < 8 {
		writeErr(w, http.StatusBadRequest, tooShortMsg)
		return "", false
	}
	return pw, true
}

// reauthText 是各口令校验入口的提示语。
type reauthText struct {
	empty       string
	blocked     string
	wrong       string
	wrongStatus int
}

var (
	loginText    = reauthText{empty: "请输入管理员口令", blocked: "登录失败次数过多，请稍后再试", wrong: "口令错误", wrongStatus: http.StatusUnauthorized}
	reauthPrompt = reauthText{empty: "请重新输入管理员口令", blocked: "口令尝试次数过多，请稍后再试", wrong: "管理员口令错误", wrongStatus: http.StatusForbidden}
)

// verifyAdminPassword 是登录、修改口令、安装插件、添加插件源、备份元数据库共用的口令校验：
// TrimSpace + 72 字节上限 → 读取哈希 → 原子地检查锁定并预记一次失败 → bcrypt → 成功则撤销预记。
// 校验失败时已写出响应，调用方直接 return。
func (s *Server) verifyAdminPassword(w http.ResponseWriter, r *http.Request, raw string, text reauthText) bool {
	pw, ok := normalizePassword(w, raw)
	if !ok {
		return false
	}
	if pw == "" {
		writeErr(w, http.StatusBadRequest, text.empty)
		return false
	}
	hash, err := s.passwordHash(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return false
	}
	if hash == "" {
		writeErr(w, http.StatusPreconditionRequired, "尚未初始化管理员口令，请先设置口令")
		return false
	}
	c := s.clientAddr(r)
	if ok, left := s.limiter.Reserve(c.ip, c.loopback, s.now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(left.Seconds())+1))
		writeErr(w, http.StatusTooManyRequests, text.blocked)
		return false
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) != nil {
		writeErr(w, text.wrongStatus, text.wrong)
		return false
	}
	s.limiter.Release(c.ip, c.loopback)
	return true
}

// setupLoopbackBypass 判断本次初始化请求是否可免 setup token：
// 需开启 SetupAllowLoopback、未开启 -trust-proxy，且真实 RemoteAddr 为回环并且没有任何代理转发头。
func (s *Server) setupLoopbackBypass(r *http.Request) bool {
	return s.opt.SetupAllowLoopback && !s.opt.TrustProxy && s.clientAddr(r).loopback
}

// setupTokenOK 校验初始化令牌（常量时间比较）；服务端未生成令牌时一律拒绝（回环放行除外）。
func (s *Server) setupTokenOK(r *http.Request, token string) bool {
	if s.setupLoopbackBypass(r) {
		return true
	}
	want := s.opt.SetupToken
	token = strings.TrimSpace(token)
	return want != "" && token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(want)) == 1
}
