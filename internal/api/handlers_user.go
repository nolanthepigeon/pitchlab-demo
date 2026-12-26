package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"pitchlab/internal/db"
	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

func (s *Server) handleGetMe(w http.ResponseWriter, r *http.Request, uid string) {
	u, err := s.Eng.GetUserState(r.Context(), uid)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	orders, _ := s.Eng.ListUserOrders(r.Context(), uid)
	notifs, _ := s.Eng.ListNotifications(r.Context(), uid)
	tiers, _ := s.Eng.ListTiers(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.accountView(r, u), "orders": orders, "notifications": notifs, "tiers": tiers})
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request, uid string) {
	var req struct {
		Profile json.RawMessage `json:"profile"`
		Risk    string          `json:"risk"`
		Limit   json.RawMessage `json:"limit"`
		Restore json.RawMessage `json:"restore"`
		UserID  string          `json:"userId"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	if req.UserID != "" && req.UserID != uid {
		writeErr(w, http.StatusForbidden, "当前账户已变化，请刷新档案")
		return
	}
	var u *service.UserState
	var err error
	switch {
	case req.Profile != nil && req.Risk == "" && req.Limit == nil && req.Restore == nil:
		profile := quant.Profile{Family: -1}
		if err := json.Unmarshal(req.Profile, &profile); err != nil {
			writeErr(w, http.StatusBadRequest, "请检查测评填写内容")
			return
		}
		u, err = s.Eng.UpdateProfile(r.Context(), uid, profile)
	case req.Profile == nil && req.Risk != "" && (req.Limit != nil) != (req.Restore != nil):
		// Only the legacy client sends a complete replacement. The restore
		// request echoes the read-only pair for comparison inside the transaction.
		raw := req.Limit
		if req.Restore != nil {
			raw = req.Restore
		}
		var limit *quant.RiskLimit
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&limit); err != nil || limit == nil || bytes.Contains(raw, []byte("null")) {
			writeErr(w, http.StatusBadRequest, "历史风险设置无效")
			return
		}
		if req.Restore != nil {
			if req.UserID != uid {
				writeErr(w, http.StatusForbidden, "请核对当前账户")
				return
			}
			u, err = s.Eng.RestoreRiskLimit(r.Context(), uid, req.Risk, *limit)
		} else {
			u, err = s.Eng.SetRiskLimit(r.Context(), uid, req.Risk, *limit)
		}
	default:
		writeErr(w, http.StatusBadRequest, "请分别保存测评和风险设置")
		return
	}
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.accountView(r, u)})
}

func (s *Server) handleUnlockDay(w http.ResponseWriter, r *http.Request, uid string) {
	var req struct {
		Date    string `json:"date"`
		DayCost int    `json:"dayCost"`
	}
	if r.ContentLength != 0 && decodeJSON(r, &req) != nil {
		writeErr(w, http.StatusBadRequest, "请刷新后重新选择比赛日")
		return
	}
	u, err := s.Eng.UnlockDate(r.Context(), uid, req.Date, req.DayCost)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.accountView(r, u)})
}

func (s *Server) handleSettleDay(w http.ResponseWriter, r *http.Request, uid string) {
	u, err := s.Eng.SettleUserMatches(r.Context(), uid, nil, false)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.accountView(r, u)})
}

func (s *Server) handleAdvanceDay(w http.ResponseWriter, r *http.Request, uid string) {
	u, err := s.Eng.SettleUserMatches(r.Context(), uid, nil, true)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.accountView(r, u)})
}

func (s *Server) handlePlacePlan(w http.ResponseWriter, r *http.Request, uid string) {
	var req struct {
		Legs           []quant.Leg   `json:"legs"`
		Passes         []string      `json:"passes"`
		Multiple       int           `json:"multiple"`
		IsPriority     bool          `json:"isPriority"`
		Source         string        `json:"source"`
		ReportVersions map[int]int64 `json:"reportVersions"`
		RequestID      string        `json:"requestId"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "投注参数格式错误")
		return
	}
	u, bet, err := s.Eng.ConfirmPlanFrom(r.Context(), uid, req.Legs, req.Passes, req.Multiple, req.IsPriority, req.RequestID, req.Source, req.ReportVersions)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.accountView(r, u), "bet": bet, "count": bet.Count, "total": bet.Stake})
}

func (s *Server) handleDeletePlans(w http.ResponseWriter, r *http.Request, uid string) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "删除参数格式错误")
		return
	}
	u, count, refunded, err := s.Eng.DeletePlans(r.Context(), uid, req.IDs)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.accountView(r, u), "count": count, "refunded": refunded})
}

func (s *Server) handleEvaluatePlan(w http.ResponseWriter, r *http.Request, uid string) {
	var req struct {
		Legs     []quant.Leg `json:"legs"`
		Passes   []string    `json:"passes"`
		Multiple int         `json:"multiple"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "方案评估参数格式错误")
		return
	}
	if req.Multiple <= 0 {
		req.Multiple = 1
	}
	rec, u, err := s.Eng.EvaluatePlan(r.Context(), uid, req.Legs, req.Passes, req.Multiple)
	if err != nil {
		if errors.Is(err, service.ErrEvalQuotaExhausted) {
			cfg, _ := s.Eng.GetSystemConfig(r.Context())
			pkgs, _ := s.Eng.ListPackages(r.Context(), true)
			evalPkgs := []db.Package{}
			for _, p := range pkgs {
				if p.CycleType == "eval_pack" {
					evalPkgs = append(evalPkgs, p)
				}
			}
			writeJSON(w, http.StatusPaymentRequired, map[string]any{
				"ok":              false,
				"needPurchase":    true,
				"msg":             err.Error(),
				"singleEvalPrice": cfg.SingleEvalPrice,
				"evalPackages":    evalPkgs,
			})
			return
		}
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "evaluation": rec, "user": s.accountView(r, u)})
}

func (s *Server) handleListPlanEvaluations(w http.ResponseWriter, r *http.Request, uid string) {
	if id := r.URL.Query().Get("id"); id != "" {
		ev, err := s.Eng.GetPlanEvaluation(r.Context(), uid, id)
		if err != nil {
			handleSvcErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "evaluations": []*service.PlanEvaluationRecord{ev}})
		return
	}
	list, err := s.Eng.ListPlanEvaluations(r.Context(), uid, 30)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "evaluations": list})
}

func (s *Server) handleBreaker(w http.ResponseWriter, r *http.Request, uid string) {
	if err := s.Eng.LogBreaker(r.Context(), uid); err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePopInbox(w http.ResponseWriter, r *http.Request, uid string) {
	u, err := s.Eng.PopInbox(r.Context(), uid)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.accountView(r, u)})
}

func (s *Server) handleClaimTrialGrant(w http.ResponseWriter, r *http.Request, uid string) {
	u, pts, count, limit, err := s.Eng.ClaimTrialGrant(r.Context(), uid)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.accountView(r, u), "points": pts, "count": count, "limit": limit})
}

func (s *Server) handleCreateOrder(w http.ResponseWriter, r *http.Request, uid string) {
	var req struct {
		PackageID string              `json:"packageId"`
		Type      string              `json:"type"`    // optional legacy alias (day | week | month | sub)
		Channel   string              `json:"channel"` // wx | ali
		Quote     *service.OrderQuote `json:"quote"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "订单参数格式错误")
		return
	}
	ord, checkout, err := s.Eng.CreateOrder(r.Context(), uid, req.PackageID, req.Type, req.Channel, req.Quote)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "order": ord, "checkout": checkout})
}

func (s *Server) handleResumeOrder(w http.ResponseWriter, r *http.Request, uid string) {
	order, checkout, err := s.Eng.ResumeOrder(r.Context(), uid, r.PathValue("id"), false)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "order": order, "checkout": checkout})
}

func (s *Server) handleReviewOrder(w http.ResponseWriter, r *http.Request, uid string) {
	order, _, err := s.Eng.ResumeOrder(r.Context(), uid, r.PathValue("id"), true)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "order": order})
}

func (s *Server) handleListUserOrders(w http.ResponseWriter, r *http.Request, uid string) {
	orders, err := s.Eng.ListUserOrders(r.Context(), uid)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "orders": orders})
}

// handleMockConfirmOrder lets dev/demo environments complete an order immediately when PAY_ALLOW_MOCK_CONFIRM=true.
// In strict production mode (PAY_ALLOW_MOCK_CONFIRM=false), users wait for real webhook callback or admin manual_qr approval.
func (s *Server) handleMockConfirmOrder(w http.ResponseWriter, r *http.Request, uid string) {
	if !s.Eng.Cfg.PayAllowMockConfirm {
		writeErr(w, http.StatusForbidden, "当前为人工审核/真实回调模式，请联系管理员在后台审核或等待支付回调")
		return
	}
	oid := r.PathValue("id")
	// Verify order belongs to caller.
	orders, err := s.Eng.ListUserOrders(r.Context(), uid)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	owned := false
	for _, o := range orders {
		if o.ID == oid {
			owned = true
			break
		}
	}
	if !owned {
		writeErr(w, http.StatusForbidden, "无权操作此订单")
		return
	}
	already, _, err := s.Eng.CompleteOrderIdempotent(r.Context(), oid, `{"source":"mock_confirm"}`)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	u, err := s.Eng.GetUserState(r.Context(), uid)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	orders, _ = s.Eng.ListUserOrders(r.Context(), uid)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "alreadyProcessed": already, "user": s.accountView(r, u), "orders": orders})
}

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request, uid string) {
	notifs, err := s.Eng.ListNotifications(r.Context(), uid)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "notifications": notifs})
}
