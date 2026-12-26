package api

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"pitchlab/internal/service"
)

func archiveFilter(r *http.Request, all bool) (service.ArchiveFilter, error) {
	q := r.URL.Query()
	f := service.ArchiveFilter{Category: q.Get("category"), View: q.Get("view"), From: q.Get("from"), To: q.Get("to"), League: q.Get("league"), BetID: q.Get("betId"), Page: 1, PageSize: 20}
	switch f.Category {
	case "":
		f.Category = "review"
	case "report", "review", "strategy", "market":
	default:
		return f, fmt.Errorf("档案分类无效")
	}
	switch f.View {
	case "":
		f.View = "final"
	case "first", "final", "saved":
	default:
		return f, fmt.Errorf("档案视角无效")
	}
	switch q.Get("followed") {
	case "1", "true":
		f.Followed = true
	case "", "0", "false":
	default:
		return f, fmt.Errorf("关注范围无效")
	}
	for _, d := range []string{f.From, f.To} {
		if d != "" {
			if _, err := time.Parse(time.DateOnly, d); err != nil {
				return f, fmt.Errorf("日期格式无效")
			}
		}
	}
	if f.To != "" && f.From > f.To {
		return f, fmt.Errorf("日期范围无效")
	}
	for k, target := range map[string]*int{"page": &f.Page, "pageSize": &f.PageSize, "matchId": &f.MatchID} {
		if q.Get(k) == "" || all && k != "matchId" {
			continue
		}
		n, err := strconv.Atoi(q.Get(k))
		if err != nil || n <= 0 {
			return f, fmt.Errorf("参数 %s 无效", k)
		}
		*target = n
	}
	if v := q.Get("version"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 || f.Category != "report" || f.MatchID == 0 {
			return f, fmt.Errorf("请指定研判场次和对应版本")
		}
		f.Version = n
	}
	if f.BetID != "" {
		if f.Category != "review" && f.Category != "strategy" {
			return f, fmt.Errorf("单号仅适用于策略或复盘")
		}
		f.View = "saved"
	}
	return f, nil
}

func (s *Server) handleArchive(w http.ResponseWriter, r *http.Request, uid string) {
	s.archiveResponse(w, r, uid, false)
}
func (s *Server) handleArchiveCSV(w http.ResponseWriter, r *http.Request, uid string) {
	s.archiveResponse(w, r, uid, true)
}

func (s *Server) archiveResponse(w http.ResponseWriter, r *http.Request, uid string, all bool) {
	f, err := archiveFilter(r, all)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	data, err := s.Eng.ReadArchive(r.Context(), uid, f, all)
	if err != nil {
		handleSvcErr(w, err)
		return
	}
	if all {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="archive.csv"`)
		writeArchiveCSV(w, data)
		return
	}
	writeJSON(w, http.StatusOK, data)
}
