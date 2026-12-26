package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"pitchlab/internal/auth"
	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

func dateUnlocked(u *service.UserState, date string) bool {
	if u == nil {
		return false
	}
	return u.FullSubscription || slices.Contains(u.UnlockedDates, date)
}

func dataSubUnlocked(u *service.UserState, date string) bool {
	if u == nil {
		return false
	}
	return u.DataSubscription || slices.Contains(u.UnlockedDates, date)
}

func premiumDay(u *service.UserState, date string) bool {
	if !dataSubUnlocked(u, date) {
		return false
	}
	if u.SubUntil != "" {
		// Legacy accounts without a tier have no resolved subscription flags.
		return u.Level > 0 && u.SubUntil > time.Now().UTC().Add(8*time.Hour).Format(time.DateOnly)
	}
	return u.Level > 0 || (len(u.UnlockedDates) == 1 && date == u.CurrentDate)
}

func isFirstDayTrialPreview(u *service.UserState, date string) bool {
	return u != nil && u.TierID == "tier_trial" && u.SubUntil == "" && len(u.UnlockedDates) == 1 && date == u.CurrentDate
}

// The public calendar includes fixture facts and calculator inputs. Never
// include paid/RBAC-gated editorial content just because it is hidden by a browser tab.
func readerReport(report json.RawMessage) json.RawMessage {
	if len(report) == 0 {
		return nil
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(report, &doc) != nil {
		return nil
	}
	for _, key := range []string{"facts", "model", "recovered"} {
		delete(doc, key)
	}
	raw, _ := json.Marshal(doc)
	return raw
}
func filterAnalysis(matches []service.MatchRecord, u *service.UserState) {
	for i := range matches {
		m := &matches[i]
		m.ProjectSaleStatus(time.Now())
		unlocked := dateUnlocked(u, m.MatchDate)
		dataOpen := dataSubUnlocked(u, m.MatchDate)
		var allowAI, allowGossip, allowIntel bool
		if u != nil && u.TierID == "" {
			if unlocked {
				allowAI = true
				allowGossip = premiumDay(u, m.MatchDate)
				allowIntel = allowGossip
			}
		} else if u != nil {
			if unlocked {
				allowAI = u.Permissions.CanViewAiAnalysis
			}
			if dataOpen {
				allowGossip = u.Permissions.CanViewGossip || isFirstDayTrialPreview(u, m.MatchDate)
				allowIntel = u.Permissions.CanUseLiveIntel
			}
		}
		stale := m.OutdatedColumn()
		if !stale && (allowAI || allowGossip) {
			m.Gossip, m.Meta = service.FormatPublishedChange(m.Gossip, m.Meta)
		}
		var previous json.RawMessage
		if stale {
			if allowGossip {
				previous = m.PreviousSP()
			}
			m.LLMGenerated = false
		}
		if stale || !allowGossip {
			m.Gossip = nil
		} else {
			m.Gossip = readerReport(m.Gossip)
		}
		if !allowIntel {
			m.LiveIntel = nil
		}
		if stale || !allowAI {
			var meta map[string]json.RawMessage
			if json.Unmarshal(m.Meta, &meta) == nil {
				delete(meta, "note")
				if previous != nil {
					meta["previousQuote"] = previous
				}
				if !allowAI && !m.Settled && !m.Voided {
					delete(meta, "recommendation")
				}
				if !allowAI && !allowGossip && !m.Settled && !m.Voided && meta["analysis"] != nil {
					var preview struct {
						Featured bool `json:"featured"`
					}
					_ = json.Unmarshal(meta["analysis"], &preview)
					meta["analysis"], _ = json.Marshal(preview)
				}
				m.Meta, _ = json.Marshal(meta)
			} else {
				m.Meta = nil
			}
		}
	}
}

func (s *Server) handleCalendarStatus(w http.ResponseWriter, r *http.Request) {
	feed, err := s.Sched.CalendarStatus(r.Context())
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "feed": feed})
}

// Only account responses need a new decision. Internal user reads (admin,
// scheduler, notifications) never run a ticket search.
func (s *Server) accountView(r *http.Request, u *service.UserState) *service.UserState {
	if u != nil {
		if ms, err := s.Eng.ListMatches(r.Context()); err == nil {
			s.Eng.PublishDaily(r.Context(), u, ms)
		}
	}
	return u
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	if !s.requireFrameGatewayForBrowser(w, r) {
		return
	}
	ctx := r.Context()
	// Read the revision first so a concurrent write causes at most one extra refresh.
	feed, err := s.Sched.CalendarStatus(ctx)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	sysCfg, err := s.Eng.GetSystemConfig(ctx)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	matches, err := s.Eng.ListMatches(ctx)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	pkgs, _ := s.Eng.ListPackages(ctx, true)
	tiers, _ := s.Eng.ListTiers(ctx)
	demos, _ := s.Eng.ListDemoUsers(ctx)
	var me *service.UserState
	var orders any = []any{}
	var notifs any = []any{}
	if uid, ok := s.currentUserID(r); ok {
		if u, err := s.Eng.GetUserState(ctx, uid); err == nil {
			me = u
			if ords, err := s.Eng.ListUserOrders(ctx, uid); err == nil {
				orders = ords
			}
			if nfs, err := s.Eng.ListNotifications(ctx, uid); err == nil {
				notifs = nfs
			}
		}
	} else {
		if nfs, err := s.Eng.ListNotifications(ctx, ""); err == nil {
			notifs = nfs
		}
	}
	_, adminName, isAdmin := s.currentAdmin(r)

	if me != nil {
		s.Eng.PublishDaily(ctx, me, matches)
	}
	filterAnalysis(matches, me)
	// Collect calibrated results map { [matchId]: {ft, ht} }
	results := make(map[int]map[string][2]int)
	for _, m := range matches {
		if m.ResultCalibrated {
			results[m.ID] = map[string][2]int{"ft": m.FT}
			if m.HTKnown {
				results[m.ID]["ht"] = m.HT
			}
		}
	}

	epoch, err := s.resolveExecutionEpoch(r)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok": false, "code": "EXECUTION_GRANT_REQUIRED", "msg": "运行期授权校验未通过",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"executionEpoch": epoch,
		"routeToken":     s.computeRouteToken(epoch),
		"feed":           feed,
		"cfg":            service.SanitizeConfigForPublic(sysCfg),
		"packages":       pkgs,
		"tiers":          tiers,
		"days":           s.Eng.DynamicDays(),
		"matches":        matches,
		"results":        results,
		"me":             me,
		"orders":         orders,
		"notifications":  notifs,
		"demoUsers":      demos,
		"allowDemoUsers": s.Eng.Cfg.AllowDemoUsers,
		"smsProvider":    s.Eng.SMS.Name(),
		"payProvider":    s.Eng.Pay.Name(),
		"isAdmin":        isAdmin,
		"adminName":      adminName,
		"frameSeal":      s.computeResponseFrameSeal(r, "bootstrap", len(matches)),
	})
}

func (s *Server) handleListPackages(w http.ResponseWriter, r *http.Request) {
	if !s.requireFrameGatewayForBrowser(w, r) {
		return
	}
	pkgs, err := s.Eng.ListPackages(r.Context(), true)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	cfg, err := s.Eng.GetSystemConfig(r.Context())
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "packages": pkgs, "dayCost": cfg.DayCost, "singleEvalPrice": cfg.SingleEvalPrice, "frameSeal": s.computeResponseFrameSeal(r, "packages", len(pkgs))})
}

func (s *Server) handleListTiers(w http.ResponseWriter, r *http.Request) {
	if !s.requireFrameGatewayForBrowser(w, r) {
		return
	}
	tiers, err := s.Eng.ListTiers(r.Context())
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tiers": tiers})
}

func (s *Server) handleListMatches(w http.ResponseWriter, r *http.Request) {
	if !s.requireFrameGatewayForBrowser(w, r) {
		return
	}
	matches, err := s.Eng.ListMatches(r.Context())
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	var me *service.UserState
	if uid, ok := s.currentUserID(r); ok {
		me, err = s.Eng.GetUserState(r.Context(), uid)
		if err != nil {
			handleSvcErr(w, err)
			return
		}
	}
	filterAnalysis(matches, me)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "days": s.Eng.DynamicDays(), "matches": matches, "frameSeal": s.computeResponseFrameSeal(r, "matches", len(matches))})
}

func (s *Server) handleMatchBias(w http.ResponseWriter, r *http.Request, uid string) {
	mid, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "赛事 ID 无效")
		return
	}
	me, err := s.Eng.GetUserState(r.Context(), uid)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	matches, err := s.Eng.ListMatches(r.Context())
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	var matchDate string
	found := false
	for _, m := range matches {
		if m.ID == mid {
			matchDate = m.MatchDate
			found = true
			break
		}
	}
	if !found || !dataSubUnlocked(me, matchDate) {
		writeErr(w, http.StatusForbidden, "请先开启该比赛日分析后查看受注倾向")
		return
	}
	allowBias := me.Permissions.CanViewBias || isFirstDayTrialPreview(me, matchDate)
	if me.TierID == "" {
		allowBias = premiumDay(me, matchDate)
	}
	if !allowBias {
		writeErr(w, http.StatusForbidden, "当前会员等级未开通「受注倾向」权限，请升级对应会员等级解锁")
		return
	}
	play := r.URL.Query().Get("play")
	bias, err := s.Eng.GetMatchBias(r.Context(), mid, play)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bias": bias})
}

func (s *Server) handleMatchIntel(w http.ResponseWriter, r *http.Request, uid string) {
	mid, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "赛事 ID 无效")
		return
	}
	me, err := s.Eng.GetUserState(r.Context(), uid)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	if !me.Permissions.CanUseLiveIntel {
		writeErr(w, http.StatusForbidden, "当前会员等级未开通「外部实时情报」权限，请升级对应会员等级解锁")
		return
	}
	if !me.DataSubscription {
		matches, err := s.Eng.ListMatches(r.Context())
		if err != nil {
			handleSvcErr(w, err)
			return
		}
		if !slices.ContainsFunc(matches, func(m service.MatchRecord) bool {
			return m.ID == mid && dataSubUnlocked(me, m.MatchDate)
		}) {
			writeErr(w, http.StatusForbidden, "请先开启该竞彩日再查看实时情报")
			return
		}
	}
	rep, err := s.Eng.GetCachedMatchLiveIntel(r.Context(), mid, "")
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "intel": rep})
}

func (s *Server) handleMatchCardArticle(w http.ResponseWriter, r *http.Request, uid string) {
	mid, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "赛事 ID 无效")
		return
	}
	cardKey := strings.TrimSpace(r.PathValue("cardKey"))
	me, err := s.Eng.GetUserState(r.Context(), uid)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	matches, err := s.Eng.ListMatches(r.Context())
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	var matchDate string
	found := false
	for _, m := range matches {
		if m.ID == mid {
			matchDate = m.MatchDate
			found = true
			break
		}
	}
	if !found || !dataSubUnlocked(me, matchDate) {
		writeErr(w, http.StatusForbidden, "请先开启该比赛日分析后阅读专栏全文")
		return
	}
	allowGossip := me.Permissions.CanViewGossip || isFirstDayTrialPreview(me, matchDate)
	if me.TierID == "" {
		allowGossip = premiumDay(me, matchDate)
	}
	if !allowGossip {
		writeErr(w, http.StatusForbidden, "当前会员等级未开通「AI 解读」专栏全文权限，请升级对应会员等级解锁")
		return
	}
	if cardKey == "history" {
		reports, err := s.Eng.ColumnHistory(r.Context(), mid)
		if err != nil {
			handleSvcErr(w, err)
			return
		}
		for i := range reports {
			reports[i] = readerReport(reports[i])
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reports": reports})
		return
	}
	art, err := s.Eng.GetOrGenerateCardArticle(r.Context(), mid, cardKey)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "article": art})
}

func (s *Server) handleSendSMS(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone string `json:"phone"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	res, err := s.Eng.SendSMSCode(r.Context(), req.Phone, clientIP(r))
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"provider":        res.Provider,
		"cooldownSeconds": s.Eng.Cfg.SMSRatePhoneSec,
		"mockCode":        res.MockCode, // non-empty ONLY when SMS_PROVIDER=mock
	})
}

const signupCookieName = "gf_signup"

func (s *Server) handleSMSLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone    string `json:"phone"`
		Code     string `json:"code"`
		Remember *bool  `json:"remember"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.Phone = strings.TrimSpace(req.Phone)
	remember := req.Remember == nil || *req.Remember
	if err := s.Eng.VerifySMSCode(r.Context(), req.Phone, req.Code); err != nil {
		handleSvcErr(w, err)
		return
	}
	uid, found, err := s.Eng.FindUserIDByPhone(r.Context(), req.Phone)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	if !found {
		// This proof authorizes creation of the verified phone's account only.
		// It is not a user session, and registration enforces phone uniqueness.
		const ttl = 10 * time.Minute
		claims := auth.Claims{Sub: req.Phone, Role: "signup:" + s.Eng.SMS.Name(), Name: strconv.FormatBool(remember)}
		token, err := auth.Sign(s.Eng.Cfg.JWTSecret, claims, ttl)
		if err != nil {
			handleSvcErr(w, err)
			return
		}
		auth.SetTokenCookie(w, signupCookieName, token, ttl, s.Eng.Cfg.CookieSecure)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "needRegister": true, "phone": req.Phone})
		return
	}
	u, err := s.Eng.GetUserState(r.Context(), uid)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	if _, err := s.issueUserSession(w, u.ID, u.Name, remember); err != nil {
		handleSvcErr(w, err)
		return
	}
	orders, _ := s.Eng.ListUserOrders(r.Context(), u.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "needRegister": false, "user": s.accountView(r, u), "orders": orders})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string        `json:"name"`
		Phone     string        `json:"phone"`
		Code      string        `json:"code"`
		FromLogin bool          `json:"skipSmsOnce"` // legacy client hint, never proof of verification
		Profile   quant.Profile `json:"profile"`
	}
	req.Profile.Family = -1
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.Phone = strings.TrimSpace(req.Phone)
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len([]rune(req.Name)) > 40 {
		writeErr(w, http.StatusBadRequest, "请输入 1 至 40 字的称呼")
		return
	}
	if err := service.ValidateOnboarding(req.Profile); err != nil {
		handleSvcErr(w, err)
		return
	}
	remember := true
	if req.FromLogin {
		token := auth.ExtractToken(r, signupCookieName)
		proof, err := auth.Verify(s.Eng.Cfg.JWTSecret, token)
		if err != nil || proof.Role != "signup:"+s.Eng.SMS.Name() || proof.Sub != req.Phone || s.Eng.SMS.Name() == "disabled" {
			writeErr(w, http.StatusBadRequest, "手机号验证已失效，请重新获取验证码")
			return
		}
		remember = proof.Name == "true"
	} else {
		if err := s.Eng.VerifySMSCode(r.Context(), req.Phone, req.Code); err != nil {
			handleSvcErr(w, err)
			return
		}
	}
	u, err := s.Eng.RegisterUser(r.Context(), req.Name, req.Phone, req.Profile)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	if _, err := s.issueUserSession(w, u.ID, u.Name, remember); err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.accountView(r, u), "orders": []any{}})
}

func (s *Server) handleDemoLogin(w http.ResponseWriter, r *http.Request) {
	if !s.Eng.Cfg.AllowDemoUsers {
		writeErr(w, http.StatusForbidden, "生产环境已关闭演示账户快捷登录")
		return
	}
	var req struct {
		UserID string `json:"userId"`
	}
	_ = decodeJSON(r, &req)
	demos, err := s.Eng.ListDemoUsers(r.Context())
	if err != nil || len(demos) == 0 {
		writeErr(w, http.StatusNotFound, "暂无演示账户")
		return
	}
	target := demos[0]
	for _, d := range demos {
		if d.ID == req.UserID {
			target = d
			break
		}
	}
	if _, err := s.issueUserSession(w, target.ID, target.Name, true); err != nil {
		handleSvcErr(w, err)
		return
	}
	orders, _ := s.Eng.ListUserOrders(r.Context(), target.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.accountView(r, target), "orders": orders})
}

func (s *Server) handleUserLogout(w http.ResponseWriter, _ *http.Request) {
	auth.ClearTokenCookie(w, signupCookieName, s.Eng.Cfg.CookieSecure)
	auth.ClearTokenCookie(w, auth.UserCookieName, s.Eng.Cfg.CookieSecure)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
