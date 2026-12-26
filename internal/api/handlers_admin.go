package api

import (
	"context"
	"net/http"
	"strconv"

	"pitchlab/internal/auth"
	"pitchlab/internal/db"
	"pitchlab/internal/providers"
	"pitchlab/internal/service"
)

func (s *Server) handleExperiments(w http.ResponseWriter, r *http.Request, _, _ string) {
	report, err := s.Eng.ExperimentReport(r.Context(), r.URL.Query().Get("slot"))
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "report": report})
}

func (s *Server) switchForecast(w http.ResponseWriter, r *http.Request, _, operator string) {
	var req struct{ Model, Reason, Expected string }
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "请核对模型和切换依据")
		return
	}
	if err := s.Eng.SwitchForecast(r.Context(), req.Model, req.Expected, req.Reason, operator); err != nil {
		handleSvcErr(w, err)
		return
	}
	if req.Model != req.Expected && s.Eng.EffectiveLLMConfig(r.Context()).Ready() {
		go s.Sched.RefreshReports(context.WithoutCancel(r.Context()))
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请输入管理员账号与密码")
		return
	}
	id, name, err := s.Eng.VerifyAdminLogin(r.Context(), req.Username, req.Password)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	if _, err := s.issueAdminSession(w, id, name); err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "admin": map[string]string{"id": id, "name": name}})
}

func (s *Server) handleAdminLogout(w http.ResponseWriter, _ *http.Request) {
	auth.ClearTokenCookie(w, auth.AdminCookieName, s.Eng.Cfg.CookieSecure)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminMe(w http.ResponseWriter, r *http.Request) {
	id, name, ok := s.currentAdmin(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "authenticated": true, "admin": map[string]string{"id": id, "name": name}})
}

func (s *Server) handleAdminState(w http.ResponseWriter, r *http.Request, _ string, adminName string) {
	ctx := r.Context()
	sysCfg, err := s.Eng.GetSystemConfig(ctx)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	users, err := s.Eng.AdminListUsers(ctx)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	orders, err := s.Eng.AdminListOrders(ctx)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	matches, err := s.Eng.ListMatches(ctx)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	pkgs, err := s.Eng.ListPackages(ctx, false)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	tiers, _ := s.Eng.ListTiers(ctx)
	intelSources, _ := s.Eng.ListIntelSources(ctx, false)
	demoMatchCount, _ := s.Eng.CountDemoMatches(ctx)
	results := make(map[int]map[string][2]int)
	for _, m := range matches {
		if m.ResultCalibrated {
			results[m.ID] = map[string][2]int{"ft": m.FT, "ht": m.HT}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"adminName": adminName,
		"cfg":       service.SanitizeConfigForAdmin(sysCfg, s.Eng.LLM.FallbackSettings()),
		"llmDefaults": map[string]string{
			"llmPromptMatch": providers.DefaultMatchInsightsPrompt,
			"llmPromptEval":  providers.DefaultPlanEvalPrompt,
			"llmPromptIntel": providers.DefaultLiveIntelPrompt,
		},
		"packages":       pkgs,
		"tiers":          tiers,
		"intelSources":   intelSources,
		"demoMatchCount": demoMatchCount,
		"days":           s.Eng.DynamicDays(),
		"users":          users,
		"orders":         orders,
		"matches":        matches,
		"results":        results,
		"payProvider":    s.Eng.Pay.Name(),
		"smsProvider":    s.Eng.SMS.Name(),
		"llmEnabled":     s.Eng.EffectiveLLMConfig(ctx).Ready(),
		"sportsStatus":   s.Eng.SportsSyncStatusSummary(ctx),
	})
}

func (s *Server) handleAdminSaveConfig(w http.ResponseWriter, r *http.Request, _, _ string) {
	var cfg db.SystemConfig
	if err := decodeJSON(r, &cfg); err != nil {
		writeErr(w, http.StatusBadRequest, "配置格式错误")
		return
	}
	saved, err := s.Eng.SaveSystemConfig(r.Context(), cfg)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cfg": service.SanitizeConfigForAdmin(saved, s.Eng.LLM.FallbackSettings())})
}

func (s *Server) handleAdminResetConfig(w http.ResponseWriter, r *http.Request, _, _ string) {
	saved, err := s.Eng.ResetSystemConfig(r.Context())
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cfg": service.SanitizeConfigForAdmin(saved, s.Eng.LLM.FallbackSettings())})
}

func (s *Server) handleAdminListPackages(w http.ResponseWriter, r *http.Request, _, _ string) {
	pkgs, err := s.Eng.ListPackages(r.Context(), false)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "packages": pkgs})
}

func (s *Server) handleAdminCreatePackage(w http.ResponseWriter, r *http.Request, _, _ string) {
	var p db.Package
	if err := decodeJSON(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "套餐数据格式错误")
		return
	}
	created, err := s.Eng.CreatePackage(r.Context(), p)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "package": created})
}

func (s *Server) handleAdminUpdatePackage(w http.ResponseWriter, r *http.Request, _, _ string) {
	id := r.PathValue("id")
	var p db.Package
	if err := decodeJSON(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "套餐数据格式错误")
		return
	}
	updated, err := s.Eng.UpdatePackage(r.Context(), id, p)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "package": updated})
}

func (s *Server) handleAdminMovePackage(w http.ResponseWriter, r *http.Request, _, _ string) {
	var req struct {
		Direction int `json:"direction"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请选择移动方向")
		return
	}
	if err := s.Eng.MovePackage(r.Context(), r.PathValue("id"), req.Direction); err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminDeletePackage(w http.ResponseWriter, r *http.Request, _, _ string) {
	id := r.PathValue("id")
	if err := s.Eng.DeletePackage(r.Context(), id); err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminGrantPoints(w http.ResponseWriter, r *http.Request, _, _ string) {
	uid := r.PathValue("id")
	var req struct {
		Delta int    `json:"delta"`
		Note  string `json:"note"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "积分参数错误")
		return
	}
	u, err := s.Eng.AdminGrantPoints(r.Context(), uid, req.Delta, req.Note)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": u})
}

func (s *Server) handleAdminUpdateCRM(w http.ResponseWriter, r *http.Request, _, adminName string) {
	uid := r.PathValue("id")
	var req struct {
		Sales *string `json:"sales"`
		Note  string  `json:"note"`
		By    string  `json:"by"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "CRM 参数错误")
		return
	}
	sales := "__keep__"
	if req.Sales != nil {
		sales = *req.Sales
	}
	var addNote *service.CRMNote
	if req.Note != "" {
		by := req.By
		if by == "" {
			by = adminName
		}
		addNote = &service.CRMNote{By: by, Text: req.Note}
	}
	if err := s.Eng.AdminUpdateCRM(r.Context(), uid, sales, addNote); err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminSettleUser(w http.ResponseWriter, r *http.Request, _, _ string) {
	uid := r.PathValue("id")
	var req struct {
		MatchIDs []int `json:"matchIds"`
	}
	_ = decodeJSON(r, &req)
	u, err := s.Eng.SettleUserMatches(r.Context(), uid, req.MatchIDs, false)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": u})
}

func (s *Server) handleAdminAdvanceUser(w http.ResponseWriter, r *http.Request, _, _ string) {
	uid := r.PathValue("id")
	u, err := s.Eng.SettleUserMatches(r.Context(), uid, nil, true)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": u})
}

func (s *Server) handleAdminCalibrateMatch(w http.ResponseWriter, r *http.Request, _, _ string) {
	mid, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "赛事 ID 无效")
		return
	}
	var req struct {
		FT     []*int `json:"ft"`
		HT     []*int `json:"ht"`
		Voided bool   `json:"voided"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "赛果格式无效")
		return
	}
	if req.Voided {
		if req.FT != nil || req.HT != nil {
			writeErr(w, http.StatusBadRequest, "确认取消时请勿填写比分")
			return
		}
		if err := s.Eng.ConfirmMatchVoid(r.Context(), mid); err != nil {
			handleSvcErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "voided": true})
		return
	}
	if len(req.FT) != 2 || len(req.HT) != 2 ||
		req.FT[0] == nil || req.FT[1] == nil || req.HT[0] == nil || req.HT[1] == nil {
		writeErr(w, http.StatusBadRequest, "请完整填写半场及全场比分")
		return
	}
	ft, ht := [2]int{*req.FT[0], *req.FT[1]}, [2]int{*req.HT[0], *req.HT[1]}
	for i := range ft {
		if ht[i] < 0 || ht[i] > ft[i] || ft[i] > 99 {
			writeErr(w, http.StatusBadRequest, "比分无效，半场进球不能超过全场")
			return
		}
	}
	if err := s.Eng.CalibrateMatchResult(r.Context(), mid, ft, ht); err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminApproveOrder(w http.ResponseWriter, r *http.Request, _, adminName string) {
	oid := r.PathValue("id")
	already, uid, err := s.Eng.CompleteOrderIdempotent(r.Context(), oid, `{"approvedBy":"`+adminName+`"}`)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "alreadyProcessed": already, "uid": uid})
}

func (s *Server) handleAdminRejectOrder(w http.ResponseWriter, r *http.Request, _, _ string) {
	oid := r.PathValue("id")
	if err := s.Eng.RejectOrder(r.Context(), oid); err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminSync(w http.ResponseWriter, r *http.Request, _, _ string) {
	stats := s.Sched.SyncOnce(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stats": stats})
}

func (s *Server) handleAdminCleanupDemoMatches(w http.ResponseWriter, r *http.Request, _, _ string) {
	deleted, err := s.Eng.CleanupDemoMatches(r.Context())
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": deleted})
}

func (s *Server) handleAdminLLMTest(w http.ResponseWriter, r *http.Request, _, _ string) {
	var req struct {
		Provider string `json:"provider"`
		BaseURL  string `json:"baseUrl"`
		APIKey   string `json:"apiKey"`
		Model    string `json:"model"`
	}
	_ = decodeJSON(r, &req)
	res, err := s.Eng.TestLLMConnection(r.Context(), providers.LLMSettings{
		Provider: req.Provider,
		BaseURL:  req.BaseURL,
		APIKey:   req.APIKey,
		Model:    req.Model,
	})
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        false,
			"model":     res.Model,
			"latencyMs": res.LatencyMs,
			"msg":       err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"model":     res.Model,
		"latencyMs": res.LatencyMs,
		"reply":     res.Reply,
	})
}

func (s *Server) handleAdminLLMGenerate(w http.ResponseWriter, r *http.Request, _, _ string) {
	var req struct {
		MatchID *int `json:"matchId"`
		Force   bool `json:"force"`
	}
	_ = decodeJSON(r, &req)
	summary, err := s.Eng.GenerateLLMReports(r.Context(), req.MatchID, req.Force)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"generated": summary.Generated,
		"skipped":   summary.Skipped,
		"failed":    summary.Failed,
		"errors":    summary.Errors,
	})
}

// ---------- Admin Membership Tiers (RBAC) ----------

func (s *Server) handleAdminListTiers(w http.ResponseWriter, r *http.Request, _, _ string) {
	tiers, err := s.Eng.ListTiers(r.Context())
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tiers": tiers})
}

func (s *Server) handleAdminCreateTier(w http.ResponseWriter, r *http.Request, _, _ string) {
	var t db.MembershipTier
	if err := decodeJSON(r, &t); err != nil {
		writeErr(w, http.StatusBadRequest, "会员等级数据格式错误")
		return
	}
	created, err := s.Eng.CreateTier(r.Context(), t)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tier": created})
}

func (s *Server) handleAdminUpdateTier(w http.ResponseWriter, r *http.Request, _, _ string) {
	id := r.PathValue("id")
	var t db.MembershipTier
	if err := decodeJSON(r, &t); err != nil {
		writeErr(w, http.StatusBadRequest, "会员等级数据格式错误")
		return
	}
	updated, err := s.Eng.UpdateTier(r.Context(), id, t)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tier": updated})
}

func (s *Server) handleAdminDeleteTier(w http.ResponseWriter, r *http.Request, _, _ string) {
	id := r.PathValue("id")
	if err := s.Eng.DeleteTier(r.Context(), id); err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminSetUserTier(w http.ResponseWriter, r *http.Request, _, _ string) {
	uid := r.PathValue("id")
	var req struct {
		TierID      string  `json:"tierId"`
		SubUntil    *string `json:"subUntil"`
		EvalCredits *int    `json:"evalCredits"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "会员等级参数错误")
		return
	}
	sub := "__keep__"
	if req.SubUntil != nil {
		sub = *req.SubUntil
	}
	u, err := s.Eng.AdminSetUserTier(r.Context(), uid, req.TierID, sub, req.EvalCredits)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": u})
}

// ---------- Admin Custom Intel Sources & Live Intel Refresh ----------

func (s *Server) handleAdminListIntelSources(w http.ResponseWriter, r *http.Request, _, _ string) {
	list, err := s.Eng.ListIntelSources(r.Context(), false)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sources": list})
}

func (s *Server) handleAdminCreateIntelSource(w http.ResponseWriter, r *http.Request, _, _ string) {
	var src db.IntelSource
	if err := decodeJSON(r, &src); err != nil {
		writeErr(w, http.StatusBadRequest, "信息源格式错误")
		return
	}
	created, err := s.Eng.CreateIntelSource(r.Context(), src)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "source": created})
}

func (s *Server) handleAdminUpdateIntelSource(w http.ResponseWriter, r *http.Request, _, _ string) {
	id := r.PathValue("id")
	var src db.IntelSource
	if err := decodeJSON(r, &src); err != nil {
		writeErr(w, http.StatusBadRequest, "信息源格式错误")
		return
	}
	updated, err := s.Eng.UpdateIntelSource(r.Context(), id, src)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "source": updated})
}

func (s *Server) handleAdminDeleteIntelSource(w http.ResponseWriter, r *http.Request, _, _ string) {
	id := r.PathValue("id")
	if err := s.Eng.DeleteIntelSource(r.Context(), id); err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminRefreshIntel(w http.ResponseWriter, r *http.Request, _, _ string) {
	var req struct {
		MatchID *int `json:"matchId"`
		Force   bool `json:"force"`
	}
	_ = decodeJSON(r, &req)
	sum, err := s.Eng.RefreshLiveIntel(r.Context(), req.MatchID, req.Force, nil)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"refreshed": sum.Refreshed,
		"cached":    sum.Cached,
		"failed":    sum.Failed,
		"provider":  sum.Provider,
		"errors":    sum.Errors,
	})
}

func (s *Server) handleAdminSportsSync(w http.ResponseWriter, r *http.Request, _, _ string) {
	var req struct {
		Force bool `json:"force"`
	}
	_ = decodeJSON(r, &req)
	st, err := s.Eng.SyncSportsData(r.Context(), req.Force)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"stats":  st,
		"status": s.Eng.SportsSyncStatusSummary(r.Context()),
	})
}
