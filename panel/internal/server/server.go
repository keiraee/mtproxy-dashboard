// Package server 是面板的 HTTP 层：路由、Basic Auth、JSON API、静态资源。
// 监听 127.0.0.1:8098，公网访问一律走 Nginx 反代 + HTTPS。
package server

import (
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/keiraee/mtproxy-dashboard/panel/internal/config"
	"github.com/keiraee/mtproxy-dashboard/panel/internal/metrics"
	"github.com/keiraee/mtproxy-dashboard/panel/internal/service"
	"github.com/keiraee/mtproxy-dashboard/panel/internal/telego"
)

// Server 聚合所有依赖。所有字段在 Run 前就绪，运行期只读
// （每次请求重新从磁盘 LoadConfig，天然支持外部修改 + 面板多进程安全）。
type Server struct {
	cfg     *config.PanelConfig
	scraper *metrics.Scraper
	mux     *http.ServeMux
	session string // 登录会话 token，New 时生成
}

func New(cfg *config.PanelConfig) *Server {
	s := &Server{
		cfg:     cfg,
		scraper: metrics.New(cfg.MetricsURL),
		mux:     http.NewServeMux(),
		session: newSessionToken(),
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("/api/login", s.handleLogin)
	s.mux.HandleFunc("/api/logout", s.handleLogout)
	s.mux.HandleFunc("/api/state", s.withAuth(s.handleState))
	s.mux.HandleFunc("/api/users/add", s.withAuth(s.handleUserAdd))
	s.mux.HandleFunc("/api/users/", s.withAuth(s.handleUserSub))
	s.mux.HandleFunc("/assets/", s.handleAssets)
	s.mux.HandleFunc("/login", s.handleLoginPage)
	s.mux.HandleFunc("/", s.withAuth(s.handleIndex))
}

// Run 启动 HTTP 服务（阻塞）。
func (s *Server) Run() error {
	log.Printf("panel listening on %s", s.cfg.Listen)
	return http.ListenAndServe(s.cfg.Listen, s.mux)
}

// ---- 中间件 ----

// withAuth 双通道认证：
//   - 浏览器：登录会话 cookie（/api/login 签发）
//   - 脚本/curl：HTTP Basic（面板 user + 明文密码，适配自动化）
//     API 返回 JSON 401 而不是 WWW-Authenticate，避免浏览器弹原生登录框
//     与自绘登录页打架。
func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.sessionOK(r) {
			next(w, r)
			return
		}
		u, p, ok := r.BasicAuth()
		userOK := ok && subtle.ConstantTimeCompare([]byte(u), []byte(s.cfg.Auth.User)) == 1
		if userOK && s.cfg.Auth.BcryptHash != "" && checkPassword(p, s.cfg.Auth.BcryptHash) {
			next(w, r)
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
	}
}

// ---- API ----

// apiState 是 GET /api/state 的响应体。
type apiState struct {
	Service *service.Status              `json:"service,omitempty"`
	Config  map[string]any               `json:"config"`
	Users   []apiUser                    `json:"users"`
	Metrics map[string]metrics.UserStats `json:"metrics"`
	Totals  metrics.Totals               `json:"totals"`
}

type apiUser struct {
	Name string `json:"name"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	resp := apiState{
		Metrics: map[string]metrics.UserStats{},
		Config:  map[string]any{},
	}

	cfg, err := telego.LoadConfig(s.cfg.TelegoConfigPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	resp.Config["publicHost"] = s.cfg.PublicHost
	resp.Config["publicPort"] = s.cfg.PublicPort
	resp.Config["maskHost"] = cfg.TLSFronting.MaskHost
	resp.Config["bindTo"] = cfg.General.BindTo

	for _, name := range cfg.Users() {
		resp.Users = append(resp.Users, apiUser{Name: name})
	}

	if snap, err := s.scraper.Scrape(); err == nil {
		resp.Totals = snap.Totals
		resp.Metrics = snap.PerUser
	} // 刮取失败不阻塞页面，指标留空

	if st, err := service.Query(); err == nil {
		resp.Service = st
	}

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleUserAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	cfg, err := telego.LoadConfig(s.cfg.TelegoConfigPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	sec, err := cfg.AddUser(strings.TrimSpace(req.Name))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := cfg.Save(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := reloadTelego(); err != nil {
		// 配置已写但热重载失败：明确告知，链接可能还不能用
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "saved but reload failed: " + err.Error(), "link": s.buildLink(cfg, req.Name),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"link":   s.buildLink(cfg, req.Name),
		"secret": sec, // 仅添加响应里返回一次，不做持久明文存储
	})
}

// handleUserSub 处理 /api/users/{name}/link 与 /delete。
func (s *Server) handleUserSub(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/users/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	name, action := parts[0], parts[1]
	cfg, err := telego.LoadConfig(s.cfg.TelegoConfigPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	switch action {
	case "link":
		link, err := s.buildLinkE(cfg, name)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"link": link})
	case "delete":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := cfg.RemoveUser(name); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		if err := cfg.Save(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := reloadTelego(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "saved but reload failed: " + err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"ok": "1"})
	default:
		http.NotFound(w, r)
	}
}

// handleLoginPage 返回登录页（未登录时 index 的 JS 会跳转过来）。
func (s *Server) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if s.sessionOK(r) {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	b, err := webFS.ReadFile("web/login.html")
	if err != nil {
		http.Error(w, "login page missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

// ---- 静态资源 ----

func (s *Server) handleAssets(w http.ResponseWriter, r *http.Request) {
	sub, err := webSub()
	if err != nil {
		http.Error(w, "embed broken", http.StatusInternalServerError)
		return
	}
	http.FileServer(http.FS(sub)).ServeHTTP(w, r)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	b, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "index missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

// ---- helpers ----

func (s *Server) buildLink(cfg *telego.TelegoConfig, name string) string {
	link, err := s.buildLinkE(cfg, name)
	if err != nil {
		return ""
	}
	return link
}

func (s *Server) buildLinkE(cfg *telego.TelegoConfig, name string) (string, error) {
	return cfg.Link(name, s.cfg.PublicHost, s.cfg.PublicPort)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
