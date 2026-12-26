package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"pitchlab/internal/auth"
	"pitchlab/internal/defense"
	"pitchlab/internal/service"
	"pitchlab/internal/web"
)

type Server struct {
	Eng               *service.Engine
	Sched             *service.Scheduler
	Mux               *http.ServeMux
	RequireGuardGrant bool
	limiter           *ipWindowLimiter
}

func NewServer(eng *service.Engine, sched *service.Scheduler) *Server {
	if sched == nil {
		sched = &service.Scheduler{Eng: eng}
	}
	s := &Server{Eng: eng, Sched: sched, Mux: http.NewServeMux(), limiter: newIPWindowLimiter()}
	s.routes()
	return s
}

// BindExecutionGuard couples api.Server and service.Engine directly to the
// startup defense.Guard instance so requests bypassing Guard fail closed.
func (s *Server) BindExecutionGuard(g *defense.Guard) {
	if g == nil {
		return
	}
	s.RequireGuardGrant = true
	if s.Eng != nil {
		s.Eng.BindExecutionEpoch(g.ExecutionEpoch())
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w, r)
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Cache-Control", "private, no-store")
	}
	epoch, err := s.resolveExecutionEpoch(r)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok": false, "code": "EXECUTION_GRANT_REQUIRED",
			"msg": "运行期安全授权或参数密封校验未通过，服务已进入保护状态",
		})
		return
	}
	w.Header().Set(HeaderExecutionEpoch, epoch)
	w.Header().Set(HeaderRouteToken, s.computeRouteToken(epoch))
	if !s.inspectInboundSecurity(w, r) {
		return
	}
	s.Mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	m := s.Mux

	// Public & Auth
	m.HandleFunc("POST /api/v1/frame", s.handleUnifiedFrame)
	m.HandleFunc("GET /api/bootstrap", s.handleBootstrap)
	m.HandleFunc("GET /api/packages", s.handleListPackages)
	m.HandleFunc("GET /api/tiers", s.handleListTiers)
	m.HandleFunc("GET /api/matches", s.handleListMatches)
	m.HandleFunc("GET /api/matches/status", s.handleCalendarStatus)
	m.HandleFunc("GET /api/matches/{id}/bias", s.requireUser(s.handleMatchBias))
	m.HandleFunc("GET /api/matches/{id}/intel", s.requireUser(s.handleMatchIntel))
	m.HandleFunc("GET /api/matches/{id}/article/{cardKey}", s.requireUser(s.handleMatchCardArticle))
	m.HandleFunc("POST /api/auth/sms/send", s.handleSendSMS)
	m.HandleFunc("POST /api/auth/login", s.handleSMSLogin)
	m.HandleFunc("POST /api/auth/register", s.handleRegister)
	m.HandleFunc("POST /api/auth/demo", s.handleDemoLogin)
	m.HandleFunc("POST /api/auth/logout", s.handleUserLogout)

	// Authenticated User Endpoints
	m.HandleFunc("GET /api/me", s.requireUser(s.handleGetMe))
	m.HandleFunc("PUT /api/profile", s.requireUser(s.handleUpdateProfile))
	m.HandleFunc("POST /api/day/unlock", s.requireUser(s.handleUnlockDay))
	m.HandleFunc("POST /api/day/settle", s.requireUser(s.handleSettleDay))
	m.HandleFunc("POST /api/day/advance", s.requireUser(s.handleAdvanceDay))
	m.HandleFunc("POST /api/plans/place", s.requireUser(s.handlePlacePlan))
	m.HandleFunc("POST /api/plans/delete", s.requireUser(s.handleDeletePlans))
	m.HandleFunc("POST /api/plans/evaluate", s.requireUser(s.handleEvaluatePlan))
	m.HandleFunc("GET /api/plans/evaluations", s.requireUser(s.handleListPlanEvaluations))
	m.HandleFunc("POST /api/breaker", s.requireUser(s.handleBreaker))
	m.HandleFunc("POST /api/inbox/pop", s.requireUser(s.handlePopInbox))
	m.HandleFunc("POST /api/trial/claim-grant", s.requireUser(s.handleClaimTrialGrant))
	m.HandleFunc("POST /api/pay/orders", s.requireUser(s.handleCreateOrder))
	m.HandleFunc("POST /api/orders", s.requireUser(s.handleCreateOrder))
	m.HandleFunc("GET /api/orders", s.requireUser(s.handleListUserOrders))
	m.HandleFunc("POST /api/orders/{id}/resume", s.requireUser(s.handleResumeOrder))
	m.HandleFunc("POST /api/orders/{id}/review", s.requireUser(s.handleReviewOrder))
	m.HandleFunc("POST /api/orders/{id}/confirm", s.requireUser(s.handleMockConfirmOrder))
	m.HandleFunc("POST /api/pay/orders/{id}/confirm", s.requireUser(s.handleMockConfirmOrder))
	m.HandleFunc("GET /api/me/archive", s.requireUser(s.handleArchive))
	m.HandleFunc("GET /api/me/archive.csv", s.requireUser(s.handleArchiveCSV))
	m.HandleFunc("GET /api/me/follows", s.requireUser(s.handleFollows))
	m.HandleFunc("POST /api/me/follows", s.requireUser(s.handleFollows))
	m.HandleFunc("POST /api/notifications/read", s.requireUser(s.handleNotificationRead))
	m.HandleFunc("GET /api/notifications", s.requireUser(s.handleListNotifications))

	// Payment Provider Webhooks
	m.HandleFunc("POST /api/pay/callback/{provider}", s.handlePayCallback)
	m.HandleFunc("GET /api/pay/callback/{provider}", s.handlePayCallback)

	// Independent Admin Auth & Operations
	m.HandleFunc("POST /api/admin/login", s.handleAdminLogin)
	m.HandleFunc("POST /api/admin/logout", s.handleAdminLogout)
	m.HandleFunc("GET /api/admin/me", s.handleAdminMe)
	m.HandleFunc("GET /api/admin/state", s.requireAdmin(s.handleAdminState))
	m.HandleFunc("PUT /api/admin/config", s.requireAdmin(s.handleAdminSaveConfig))
	m.HandleFunc("POST /api/admin/config/reset", s.requireAdmin(s.handleAdminResetConfig))
	m.HandleFunc("GET /api/admin/packages", s.requireAdmin(s.handleAdminListPackages))
	m.HandleFunc("POST /api/admin/packages", s.requireAdmin(s.handleAdminCreatePackage))
	m.HandleFunc("PUT /api/admin/packages/{id}", s.requireAdmin(s.handleAdminUpdatePackage))
	m.HandleFunc("POST /api/admin/packages/{id}/move", s.requireAdmin(s.handleAdminMovePackage))
	m.HandleFunc("DELETE /api/admin/packages/{id}", s.requireAdmin(s.handleAdminDeletePackage))
	m.HandleFunc("GET /api/admin/tiers", s.requireAdmin(s.handleAdminListTiers))
	m.HandleFunc("POST /api/admin/tiers", s.requireAdmin(s.handleAdminCreateTier))
	m.HandleFunc("PUT /api/admin/tiers/{id}", s.requireAdmin(s.handleAdminUpdateTier))
	m.HandleFunc("DELETE /api/admin/tiers/{id}", s.requireAdmin(s.handleAdminDeleteTier))
	m.HandleFunc("PUT /api/admin/users/{id}/tier", s.requireAdmin(s.handleAdminSetUserTier))
	m.HandleFunc("GET /api/admin/intel/sources", s.requireAdmin(s.handleAdminListIntelSources))
	m.HandleFunc("POST /api/admin/intel/sources", s.requireAdmin(s.handleAdminCreateIntelSource))
	m.HandleFunc("PUT /api/admin/intel/sources/{id}", s.requireAdmin(s.handleAdminUpdateIntelSource))
	m.HandleFunc("DELETE /api/admin/intel/sources/{id}", s.requireAdmin(s.handleAdminDeleteIntelSource))
	m.HandleFunc("POST /api/admin/intel/refresh", s.requireAdmin(s.handleAdminRefreshIntel))
	m.HandleFunc("POST /api/admin/users/{id}/grant", s.requireAdmin(s.handleAdminGrantPoints))
	m.HandleFunc("POST /api/admin/users/{id}/crm", s.requireAdmin(s.handleAdminUpdateCRM))
	m.HandleFunc("POST /api/admin/users/{id}/settle", s.requireAdmin(s.handleAdminSettleUser))
	m.HandleFunc("POST /api/admin/users/{id}/advance", s.requireAdmin(s.handleAdminAdvanceUser))
	m.HandleFunc("PUT /api/admin/matches/{id}/result", s.requireAdmin(s.handleAdminCalibrateMatch))
	m.HandleFunc("POST /api/admin/matches/cleanup-demo", s.requireAdmin(s.handleAdminCleanupDemoMatches))
	m.HandleFunc("POST /api/admin/orders/{id}/approve", s.requireAdmin(s.handleAdminApproveOrder))
	m.HandleFunc("POST /api/admin/orders/{id}/reject", s.requireAdmin(s.handleAdminRejectOrder))
	m.HandleFunc("POST /api/admin/sync", s.requireAdmin(s.handleAdminSync))
	m.HandleFunc("POST /api/admin/sports/sync", s.requireAdmin(s.handleAdminSportsSync))
	m.HandleFunc("POST /api/admin/llm/test", s.requireAdmin(s.handleAdminLLMTest))
	m.HandleFunc("POST /api/admin/llm/generate", s.requireAdmin(s.handleAdminLLMGenerate))
	m.HandleFunc("GET /api/admin/experiments", s.requireAdmin(s.handleExperiments))
	m.HandleFunc("PUT /api/admin/experiments", s.requireAdmin(s.switchForecast))

	// Static SPA Assets (prefers --static-dir when set, otherwise serves embedded production bundle)
	m.Handle("/", s.staticHandler())
}

func (s *Server) staticHandler() http.Handler {
	var fileSys fs.FS
	if dir := strings.TrimSpace(s.Eng.Cfg.StaticDir); dir != "" {
		fileSys = os.DirFS(dir)
	} else if emb, err := web.FS(); err == nil {
		if _, err := fs.Stat(emb, "index.html"); err == nil {
			fileSys = emb
		}
	}
	if fileSys == nil {
		// Graceful local dev fallback to ./dist if binary wasn't built with embedded prod bundle yet.
		if _, err := os.Stat("dist/index.html"); err == nil {
			fileSys = os.DirFS("dist")
		}
	}
	if fileSys == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "frontend assets not found; run build script or pass --static-dir", http.StatusNotFound)
		})
	}
	if _, err := web.VerifySurfaceReadback(fileSys); err != nil {
		log.Printf("[Web] surface readback verification failed: %v", err)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"ok": false, "code": "SURFACE_READBACK_MISMATCH",
				"msg": "静态页面构建读回校验未通过，请重新执行标准构建部署",
			})
		})
	}
	fsrv := http.FileServer(http.FS(fileSys))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusNotFound, "接口不存在")
			return
		}
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if p == "." || p == "" {
			p = "index.html"
		}
		// Never expose source maps even if somehow present.
		if strings.HasSuffix(strings.ToLower(p), ".map") {
			http.NotFound(w, r)
			return
		}
		if _, err := fs.Stat(fileSys, p); err != nil {
			// SPA fallback to index.html for unknown non-API routes
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			w.Header().Set("Cache-Control", "no-cache")
			fsrv.ServeHTTP(w, r2)
			return
		}
		if strings.HasSuffix(p, ".html") {
			w.Header().Set("Cache-Control", "no-cache")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		fsrv.ServeHTTP(w, r)
	})
}

// ---------- Auth & JSON Helpers ----------

type userHandler func(w http.ResponseWriter, r *http.Request, uid string)
type adminHandler func(w http.ResponseWriter, r *http.Request, adminID, adminName string)

func (s *Server) currentUserID(r *http.Request) (string, bool) {
	tok := auth.ExtractToken(r, auth.UserCookieName)
	if tok == "" {
		return "", false
	}
	cl, err := auth.Verify(s.Eng.Cfg.JWTSecret, tok)
	if err != nil || cl.Role != "user" || cl.Sub == "" {
		return "", false
	}
	if !s.Eng.Cfg.AllowDemoUsers {
		var enabled bool
		if err := s.Eng.Store.DB.QueryRowContext(r.Context(), `SELECT is_demo=0 FROM users WHERE id=? AND role='user'`, cl.Sub).Scan(&enabled); err != nil || !enabled {
			return "", false
		}
	}
	return cl.Sub, true
}

func (s *Server) currentAdmin(r *http.Request) (string, string, bool) {
	tok := auth.ExtractToken(r, auth.AdminCookieName)
	if tok == "" {
		return "", "", false
	}
	cl, err := auth.Verify(s.Eng.Cfg.AdminSessionKey(), tok)
	if err != nil || cl.Role != "admin" || cl.Sub == "" {
		return "", "", false
	}
	return cl.Sub, cl.Name, true
}

func (s *Server) requireUser(fn userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uid, ok := s.currentUserID(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "请先登录账户")
			return
		}
		if !s.verifyUserStateEnvelope(w, r, uid) {
			return
		}
		fn(w, r, uid)
	}
}

func (s *Server) requireAdmin(fn adminHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, name, ok := s.currentAdmin(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "请先登录管理后台")
			return
		}
		fn(w, r, id, name)
	}
}

func (s *Server) issueUserSession(w http.ResponseWriter, uid, name string, remember bool) (string, error) {
	ttl := 7 * 24 * time.Hour
	tok, err := auth.Sign(s.Eng.Cfg.JWTSecret, auth.Claims{Sub: uid, Role: "user", Name: name}, ttl)
	if err != nil {
		return "", err
	}
	if !remember {
		ttl = 0 // session cookie; the signed token still expires in seven days
	}
	auth.ClearTokenCookie(w, signupCookieName, s.Eng.Cfg.CookieSecure)
	auth.SetTokenCookie(w, auth.UserCookieName, tok, ttl, s.Eng.Cfg.CookieSecure)
	return tok, nil
}

func (s *Server) issueAdminSession(w http.ResponseWriter, aid, name string) (string, error) {
	ttl := 24 * time.Hour
	tok, err := auth.Sign(s.Eng.Cfg.AdminSessionKey(), auth.Claims{Sub: aid, Role: "admin", Name: name}, ttl)
	if err != nil {
		return "", err
	}
	auth.SetTokenCookie(w, auth.AdminCookieName, tok, ttl, s.Eng.Cfg.CookieSecure)
	return tok, nil
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "msg": msg})
}

func handleSvcErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrUnauthorized):
		writeErr(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, service.ErrForbidden):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, service.ErrQuoteChanged):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrRecordFencedUnknown), errors.Is(err, service.ErrStaleExpectedState):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrBadRequest):
		writeErr(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), service.ErrBadRequest.Error()+": "))
	default:
		log.Printf("[API] internal error: %v", err)
		writeErr(w, http.StatusInternalServerError, "服务器处理失败，请稍后重试")
	}
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20))
	return dec.Decode(dst)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	// The packaged Caddy proxy connects over loopback and appends the peer.
	if net.ParseIP(host).IsLoopback() {
		xff := r.Header.Get("X-Forwarded-For")
		if ip := net.ParseIP(strings.TrimSpace(xff[strings.LastIndex(xff, ",")+1:])); ip != nil {
			return ip.String()
		}
	}
	return host
}
