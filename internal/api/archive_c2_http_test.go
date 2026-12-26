package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"pitchlab/internal/auth"
	"pitchlab/internal/service"
)

type c2HTTP struct {
	*Server
	t *testing.T
}

func (h c2HTTP) exec(query string, args ...any) {
	h.t.Helper()
	if _, err := h.Eng.Store.DB.Exec(query, args...); err != nil {
		h.t.Fatal(err)
	}
}
func c2HTTPArchive(t *testing.T) c2HTTP {
	t.Helper()
	h := c2HTTP{signupServer(t), t}
	h.Eng.Cfg.AllowDemoUsers = false
	h.Eng.Cfg.AdminPassword = "fixture-only"
	if err := h.Eng.Store.SeedIfEmpty(t.Context(), h.Eng.Cfg); err != nil {
		t.Fatal(err)
	}
	h.exec(`INSERT INTO users(id,name,phone,unlocked_dates_json,unlocked_days_json,created_at,updated_at,points,eval_credits,eval_free_used_count)
 VALUES('a','甲','test-a','["2026-12-20"]','[]',1,1,56,7,2),('b','乙','test-b','[]','[]',1,1,56,7,2)`)
	h.exec(`INSERT INTO matches(id,day,seq,match_date,no,ko,home,away,league,stage,hcap,odds_json,meta_json,model_json,gossip_json,updated_at,llm_generated)
 VALUES(81,1,1,'2026-12-20','001','12-20 21:00','主甲','客甲','甲联赛','',1,'{}','{"recommendation":{"at":1797751800000,"featured":true,"play":"spf","opt":0,"sp":2.1}}','{}','{}',1,1),
 (82,1,2,'2026-12-20','002','12-20 21:00','主乙','客乙','乙联赛','',1,'{}','{}','{}','{}',1,0)`)
	h.exec(`INSERT INTO match_follows(user_id,match_id,created_at) VALUES('a',81,1),('b',82,1)`)
	for _, id := range []int{81, 82} {
		h.exec(`INSERT INTO match_report_history(match_id,published_at,report_json)
 VALUES(?,1797751800000,'{"at":1797751800000,"koIso":"2026-12-20T21:00:00+08:00","matchDate":"2026-12-20","verdict":"主胜","preview":"旧稿密文","cards":[{"key":"a"}],"scores":["1：1"],"facts":"SECRET-PROMPT","token":"SECRET-TOKEN"}')`, id)
	}
	h.exec(`UPDATE matches SET gossip_json='{"at":1797765120000,"koIso":"2026-12-20T21:00:00+08:00","matchDate":"2026-12-20","verdict":"平局","preview":"新稿密文","cards":[{"key":"b"}],"scores":["1:1"],"facts":"SECRET-PROMPT"}' WHERE id=81`)
	return h
}
func (h c2HTTP) get(uid, path string, status int) string {
	h.t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/api/me/archive"+path, nil)
	if uid != "" {
		w := httptest.NewRecorder()
		if _, err := h.issueUserSession(w, uid, uid, false); err != nil {
			h.t.Fatal(err)
		}
		r.AddCookie(signupCookie(h.t, w, auth.UserCookieName))
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	body := w.Body.String()
	if w.Code != status || strings.Contains(body, "SECRET-") {
		h.t.Fatalf("GET %s as %s: %d %s", path, uid, w.Code, body)
	}
	if status == 200 && strings.HasPrefix(path, ".csv") && (!strings.HasPrefix(body, "\ufeff") || w.Header().Get("Content-Type") != "text/csv; charset=utf-8" || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment")) {
		h.t.Fatal("CSV headers")
	}
	return body
}
func (h c2HTTP) read(uid, q string) service.Archive {
	h.t.Helper()
	var a service.Archive
	if err := json.Unmarshal([]byte(h.get(uid, "?"+q, 200)), &a); err != nil {
		h.t.Fatal(err)
	}
	return a
}
func (h c2HTTP) rows(uid, q string) [][]string {
	h.t.Helper()
	text := strings.TrimPrefix(h.get(uid, ".csv?"+q, 200), "\ufeff")
	rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	if err != nil {
		h.t.Fatal(err)
	}
	return rows
}
func (h c2HTTP) unchanged() {
	h.t.Helper()
	var n int
	err := h.Eng.Store.DB.QueryRow(`SELECT count(*) FROM users WHERE id IN ('a','b') AND points=56 AND eval_credits=7 AND eval_free_used_count=2 AND updated_at=1`).Scan(&n)
	if err != nil || n != 2 {
		h.t.Fatalf("account mutated: %d %v", n, err)
	}
}
func TestArchiveC2HTTPF05F07F08(t *testing.T) {
	h := c2HTTPArchive(t)
	const old = "category=report&matchId=81&version=1797751800000"
	for _, path := range []string{"?" + old, ".csv?" + old} {
		h.get("", path, 401)
	}
	for _, query := range []string{"category=x", "view=x", "version=123", "matchId=-1", "from=2026-12-21&to=2026-12-20", "from=2026-02-29", "followed=x", "pageSize=0", "category=market&betId=x"} {
		h.get("a", "?"+query, 400)
	}
	a := h.read("a", old)
	if a.Total != 1 || a.Items[0].LatestVersion != 1797765120000 || !strings.Contains(string(a.Items[0].Report), "旧稿密文") || strings.Contains(string(a.Items[0].Report), "新稿密文") {
		t.Fatalf("old %+v", a)
	}
	if a = h.read("a", fmt.Sprintf("category=report&matchId=81&version=%d", a.Items[0].LatestVersion)); a.Total != 1 || a.Items[0].PreviousVersion != 1797751800000 || !strings.Contains(string(a.Items[0].Report), "新稿密文") {
		t.Fatalf("latest %+v", a)
	}
	if h.read("a", "category=report&matchId=82&version=1797765120000").Total != 0 {
		t.Fatal("wrong fixture")
	}
	q := "category=report&followed=true&league=" + url.QueryEscape("甲联赛") + "&from=2026-12-20&to=2026-12-20"
	if h.read("a", q).Total != 2 || h.read("b", q).Total != 0 || h.read("a", "category=report&from=2026-12-21").Total != 0 {
		t.Fatal("scope")
	}
	for _, tc := range []struct {
		tier, until, days string
		report, strategy  bool
	}{
		{"tier_trial", "", "[]", false, false},
		{"tier_data", "2999-01-01", "[]", true, false},
		{"tier_vip", "2999-01-01", "[]", true, true},
		{"tier_vip", "2000-01-01", "[]", false, false},
		{"tier_vip", "2000-01-01", `["2026-12-20"]`, true, true},
	} {
		h.exec("UPDATE users SET tier_id=?,level=?,sub_until=?,unlocked_dates_json=? WHERE id='b'", tc.tier, map[bool]int{true: 2}[tc.until != ""], tc.until, tc.days)
		u, err := h.Eng.GetUserState(t.Context(), "b")
		if err != nil {
			t.Fatal(err)
		}
		allowed := dataSubUnlocked(u, "2026-12-20") && (u.Permissions.CanViewGossip || isFirstDayTrialPreview(u, "2026-12-20"))
		if u.TierID == "" {
			allowed = premiumDay(u, "2026-12-20")
		}
		if allowed != tc.report {
			t.Fatalf("handler permissions %+v %v", tc, allowed)
		}
		for _, path := range []string{"?" + old, ".csv?" + old, "?category=review&view=first&matchId=81", ".csv?category=review&view=first&matchId=81"} {
			body := h.get("b", path+"&userId=a", 200)
			if strings.Contains(body, "主胜") != allowed || !allowed && (strings.Contains(body, "密文") || strings.Contains(body, "1:1")) || strings.HasPrefix(path, ".csv") && strings.Contains(body, "密文") {
				t.Fatalf("access %+v %s", tc, body)
			}
		}
		st := h.read("b", "category=strategy&matchId=81")
		if st.Total != 1 || st.Items[0].Locked == tc.strategy || (st.Items[0].Verdict != "") != tc.strategy {
			t.Fatalf("strategy %+v %+v", tc, st)
		}
	}
	h.unchanged()
}

func TestArchiveC2HTTPF14F15(t *testing.T) {
	h := c2HTTPArchive(t)
	h.exec(`UPDATE matches SET settled=1,ft_home=1,ft_away=1,ht_home=0,ht_away=0`)
	h.exec("UPDATE matches SET home=?,away=? WHERE id=81", " \t=1+1", "上海,\"甲\"\n联队")
	for i := 0; i < 24; i++ {
		uid := "a"
		if i == 23 {
			uid = "b"
		}
		id := fmt.Sprintf("ticket-%02d", i)
		h.exec(`INSERT INTO bets(id,user_id,epoch,day,legs_json,notes_json,passes_json,multiple,note_count,stake,max_prize,odds,mode,created_at,status,payout,settled_at)
 VALUES(?,?,0,1,'[{"m":81,"play":"spf","opt":1,"sp":2.5,"quoted":true},{"m":82,"play":"spf","opt":1,"sp":2,"quoted":true}]','[[0,1]]','["2x1"]',1,1,2,10,5,'2x1',?,'won',10,1797780000000)`, id, uid, 1797753600000+i)
		h.exec("INSERT INTO archive_saved(bet_id,match_id,version) VALUES(?,81,1797751800000),(?,82,1797751800000)", id, id)
	}
	q := "category=review&view=saved&matchId=81&league=" + url.QueryEscape("甲联赛") + "&from=2026-12-20&to=2026-12-20&page=2&pageSize=20"
	a := h.read("a", q)
	if len(a.Items) != 3 || a.Total != 23 || a.Stats.Samples != 1 || a.Stats.Hits != 0 || a.Stats.ScoreHits != 1 || a.Stats.Net != 184 || a.Stats.Profit != 23 {
		t.Fatalf("%+v", a)
	}
	rows := h.rows("a", q)
	if len(rows) != 24 {
		t.Fatalf("rows %d", len(rows))
	}
	col := map[string]int{}
	for i, key := range rows[0] {
		col[key] = i
	}
	sum := map[string]float64{}
	seen := map[string]bool{}
	for _, r := range rows[1:] {
		id := r[col["单号"]]
		if seen[id] || id == "ticket-23" || r[col["编号"]] != "\t001 | 002" || r[col["主队"]] != "' \t=1+1 | 主乙" || r[col["客队"]] != "上海,\"甲\"\n联队 | 客乙" || r[col["半场"]] != "\t0:0 | 0:0" || r[col["全场"]] != "\t1:1 | 1:1" || r[col["SP"]] != "2.50 | 2.00" || !strings.HasPrefix(r[col["发布或保存时间（北京）"]], "2026-12-20 16:00:00.") {
			t.Fatalf("bad row %q", r)
		}
		seen[id] = true
		for _, k := range []string{"投入", "回款", "净额", "主判样本数", "主判命中数", "比分样本数", "比分命中数"} {
			n, err := strconv.ParseFloat(r[col[k]], 64)
			if err != nil {
				t.Fatal(err)
			}
			sum[k] += n
		}
	}
	s := a.Stats
	if sum["投入"] != s.Stake || sum["回款"] != s.Payout || sum["净额"] != s.Net || sum["主判样本数"] != float64(s.Samples) || sum["主判命中数"] != float64(s.Hits) || sum["比分样本数"] != float64(s.ScoreSamples) || sum["比分命中数"] != float64(s.ScoreHits) {
		t.Fatalf("totals %+v %+v", sum, s)
	}
	if len(h.rows("a", "view=saved&matchId=81&league="+url.QueryEscape("乙联赛"))) != 1 || len(h.rows("b", "betId=ticket-00&uid=a")) != 1 || h.read("b", "betId=ticket-00").Total != 0 || h.read("a", "view=saved").Stats.Samples != 2 {
		t.Fatal("cross-leg or owner mismatch")
	}
	h.unchanged()
}

func TestArchiveC2F15FormulaPrefixes(t *testing.T) {
	for _, prefix := range []string{"=", "+", "-", "@", "＝", "＋", "－", "＠", "\t=", "\r\n@", "\uFEFF+", "\u200B \u00a0-", "\x00="} {
		s := prefix + "1+1"
		if got := csvText(s); got != "'"+s {
			t.Errorf("unsafe %q => %q", s, got)
		}
	}
	if csvTime(time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC).UnixMilli()) != "2026-12-21 00:00:00.000" {
		t.Fatal("Beijing day rollover")
	}
}
