package api

import (
	"net/http"
	"pitchlab/internal/service"
)

func (s *Server) handleFollows(w http.ResponseWriter, r *http.Request, uid string) {
	var change service.FollowChange
	if r.Method == "POST" {
		if decodeJSON(r, &change) != nil || (change.Follow == nil) == (change.PlanAlerts == nil) {
			writeErr(w, 400, "请选择关注赛事或方案提醒")
			return
		}
	}
	mids, enabled, err := s.Eng.Follows(r.Context(), uid, change)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "mids": mids, "planAlerts": enabled})
}
func (s *Server) handleNotificationRead(w http.ResponseWriter, r *http.Request, uid string) {
	var req struct {
		ID  int64 `json:"id"`
		All bool  `json:"all"`
	}
	if decodeJSON(r, &req) != nil || req.All == (req.ID > 0) || req.ID < 0 {
		writeErr(w, 400, "请选择消息")
		return
	}
	if err := s.Eng.ReadNotifications(r.Context(), uid, req.ID); err != nil {
		handleSvcErr(w, err)
		return
	}
	s.handleListNotifications(w, r, uid)
}
