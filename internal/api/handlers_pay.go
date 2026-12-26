package api

import (
	"log"
	"net/http"
	"strings"
)

func (s *Server) handlePayCallback(w http.ResponseWriter, r *http.Request) {
	provName := strings.ToLower(r.PathValue("provider"))
	if provName != s.Eng.Pay.Name() {
		writeErr(w, http.StatusBadRequest, "支付通道与当前配置不匹配")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	payload, err := s.Eng.Pay.VerifyCallback(r)
	if err != nil {
		log.Printf("[PAY:callback:%s] verify failed: %v", provName, err)
		writeErr(w, http.StatusBadRequest, "支付回调校验失败")
		return
	}
	already, _, err := s.Eng.CompletePaymentCallback(r.Context(), payload)
	if err != nil {
		log.Printf("[PAY:callback:%s] settle order %s failed: %v", provName, payload.OrderID, err)
		handleSvcErr(w, err)
		return
	}
	log.Printf("[PAY:callback:%s] order=%s idempotent_dup=%v", provName, payload.OrderID, already)
	if provName == "epay" {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("success"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "code": "SUCCESS", "alreadyProcessed": already})
}
