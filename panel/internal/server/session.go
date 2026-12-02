package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
)

// session 是面板的登录会话凭据。
// 服务启动时生成一次随机 token，进程内有效；重启后面板要求重新登录（可接受）。
// Cookie 属性：HttpOnly（JS 不可读）+ SameSite=Lax（防跨站 POST）+ Path=/。
const sessionCookie = "mtpdash_session"

func newSessionToken() string {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		// crypto/rand 失败基本等于系统熵源坏了，直接 panic 合理
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf[:])
}

// sessionOK 常量时间比较 cookie 值。
func (s *Server) sessionOK(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.session)) == 1
}

// setSessionCookie 下发会话 cookie，24h 有效。
func (s *Server) setSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    s.session,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int((24 * time.Hour).Seconds()),
	})
}

// clearSessionCookie 注销。
func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// loginBody 是 POST /api/login 的请求体。
type loginBody struct {
	User     string `json:"user"`
	Password string `json:"password"`
}

// handleLogin 校验用户名密码，成功则下发会话 cookie。
// 失败统一返回 401 + 固定延迟（防暴力枚举的最小措施；公网侧由 Nginx 层可再加限速）。
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body loginBody
	if err := jsonDecode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	userOK := subtle.ConstantTimeCompare([]byte(strings.TrimSpace(body.User)), []byte(s.cfg.Auth.User)) == 1
	passOK := s.cfg.Auth.BcryptHash != "" && checkPassword(body.Password, s.cfg.Auth.BcryptHash)
	if !userOK || !passOK {
		time.Sleep(300 * time.Millisecond)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "用户名或密码错误"})
		return
	}
	s.setSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"ok": "1"})
}

// handleLogout 清除会话。
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"ok": "1"})
}
