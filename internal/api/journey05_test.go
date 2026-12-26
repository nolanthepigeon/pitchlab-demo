package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"pitchlab/internal/auth"
	"pitchlab/internal/providers"
	"pitchlab/internal/service"
)

// In-memory end-to-end fixture. Neither users nor calls reach the test site.
func TestJourney05(t *testing.T) {
	openFixtureDay(t)
	ctx := t.Context()
	s := signupServer(t)
	s.Eng.Cfg.AllowDemoUsers = false
	s.Eng.Cfg.AdminPassword = "local-fixture-only"
	e := s.Eng
	if err := e.Store.SeedIfEmpty(ctx, e.Cfg); err != nil {
		t.Fatal(err)
	}
	scheduler := &service.Scheduler{Eng: e}
	s = NewServer(e, scheduler)
	users := [2]*service.UserState{}
	var cookies [2]*http.Cookie
	for i := range users {
		u, err := e.RegisterUser(ctx, fmt.Sprintf("核验%d", i), fmt.Sprintf("1390000720%d", i), onboardingData())
		if err != nil {
			t.Fatal(err)
		}
		users[i] = u
		w := httptest.NewRecorder()
		if _, err = s.issueUserSession(w, u.ID, u.Name, false); err != nil {
			t.Fatal(err)
		}
		cookies[i] = signupCookie(t, w, auth.UserCookieName)
	}
	call := func(i int, method, path string, req any, want int) string {
		t.Helper()
		raw, _ := json.Marshal(req)
		r := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		r.AddCookie(cookies[i])
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s HTTP %d %.250s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	read := func(i int, path string) string { t.Helper(); return call(i, "GET", path, nil, 200) }
	sqlExec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := e.Store.DB.Exec(stmt, args...); err != nil {
			t.Fatal(err)
		}
	}
	u := users[0]
	now := time.Now().In(time.FixedZone("CST", 28800))
	up := providers.ExternalSPUpdate{Source: "fixture", SaleFact: providers.SaleFact{Source: "fixture", Status: "open"}, MatchNo: "周一001", MatchDate: u.CurrentDate, Kickoff: now.Add(3 * time.Hour).Format("01-02 15:04"), League: "对照联赛", HomeName: "北方联合", AwayName: "海滨竞技", SPF: [3]float64{2, 3.2, 3.5}, SinglePlays: map[string]bool{"spf": true}, PassPlays: map[string]bool{"spf": true}, SaleEnd: now.Add(2 * time.Hour)}
	syncMarket := func() {
		t.Helper()
		if a, b, err := scheduler.ApplySportteryUpdates(ctx, []providers.ExternalSPUpdate{up}); err != nil || a+b != 1 {
			t.Fatal(a, b, err)
		}
	}
	syncMarket()
	matches, err := e.ListMatches(ctx)
	if err != nil || len(matches) != 1 {
		t.Fatal(len(matches), err)
	}
	m := matches[0]
	mid := fmt.Sprint(m.ID)
	first := now.Add(-time.Minute).UnixMilli()
	publish := func(at int64, v string) {
		data, _ := json.Marshal(map[string]any{"at": at, "matchDate": u.CurrentDate, "koIso": m.KOISO, "verdict": v, "preview": "首次比赛对照", "cards": []map[string]string{{"key": "a", "content": "临场数据"}}, "facts": "never-export"})
		sqlExec("UPDATE matches SET gossip_json=?,llm_generated=1 WHERE id=?", string(data), m.ID)
	}
	publish(first, "主胜")
	call(0, "POST", "/api/me/follows", map[string]any{"mid": m.ID, "follow": true}, 200)
	if !strings.Contains(read(0, "/api/me/follows"), "["+mid+"]") || strings.Contains(read(1, "/api/me/follows"), "["+mid+"]") {
		t.Fatal("follow leaked")
	}
	set := func(lim string, status int) {
		var req any
		json.Unmarshal([]byte(`{"risk":"保守","limit":`+lim+`}`), &req)
		call(0, "PUT", "/api/profile", req, status)
	}
	set(`{"maxFullLoss":1.2}`, 400)
	set(`{"maxFullLoss":0.01}`, 200)
	if body := read(0, "/api/me"); !strings.Contains(body, `"status":"risk"`) {
		t.Fatalf("only offer must be rejectable %.280s", body)
	}
	set("{}", 200)
	call(0, "POST", "/api/day/unlock", map[string]any{"date": u.CurrentDate, "dayCost": 12}, 409)
	unchanged, err := e.GetUserState(ctx, u.ID)
	if err != nil || unchanged.Points != u.Points {
		t.Fatal("stale day cost debited", err)
	}
	call(0, "POST", "/api/day/unlock", map[string]string{"date": u.CurrentDate}, 200)
	if !strings.Contains(read(0, "/api/me"), `"status":"recommend"`) {
		t.Fatal("ordinary profile must receive a plan")
	}
	archive := "/api/me/archive"
	article := archive + "?category=report&matchId=" + mid + "&version=" + fmt.Sprint(first)
	checkAccess := func() {
		t.Helper()
		if a, b := read(0, article), read(1, article); !strings.Contains(a, "首次比赛对照") || strings.Contains(a, "never-export") || strings.Contains(b, "首次比赛对照") {
			t.Fatalf("edition access %.500s %.300s", a, b)
		}
	}
	checkAccess()
	browser := func(stage string) {
		t.Helper()
		if runner := os.Getenv("PITCHLAB_JOURNEY_BROWSER"); runner != "" {
			live := httptest.NewServer(s)
			defer live.Close()
			cmd := exec.CommandContext(ctx, "node", runner, live.URL, stage, mid)
			cmd.Env = append(os.Environ(), "LOCAL_QA_SESSION="+cookies[0].Value, "LOCAL_QA_SECOND="+cookies[1].Value)
			data, err := cmd.CombinedOutput()
			t.Log(string(data))
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	browser("before")
	ticket := map[string]any{"legs": []map[string]any{{"m": m.ID, "play": "spf", "opt": 0, "sp": 2}}, "passes": []string{"single"}, "multiple": 2, "requestId": "same-click", "reportVersions": map[string]int64{mid: first}}
	var evaluated struct{ Evaluation service.PlanEvaluationRecord }
	evaluationInput := map[string]any{"legs": ticket["legs"], "passes": ticket["passes"], "multiple": ticket["multiple"]}
	if err := json.Unmarshal([]byte(call(0, "POST", "/api/plans/evaluate", evaluationInput, 200)), &evaluated); err != nil || evaluated.Evaluation.ID == "" {
		t.Fatal(err)
	}
	lookup := "/api/plans/evaluations?id=" + evaluated.Evaluation.ID
	if !strings.Contains(read(0, lookup), evaluated.Evaluation.ID) {
		t.Fatal("missing evaluation")
	}
	call(1, "GET", lookup, nil, 404)
	var receipt struct{ Bet service.BetRecord }
	for range 2 {
		body := call(0, "POST", "/api/plans/place", ticket, 200)
		if !strings.Contains(body, `"evaluationId":"`+evaluated.Evaluation.ID+`"`) {
			t.Fatal("saved evaluation mismatch")
		}
		if err := json.Unmarshal([]byte(body), &receipt); err != nil {
			t.Fatal(err)
		}
	}
	if receipt.Bet.ID == "" || receipt.Bet.Stake != 4 {
		t.Fatal("no receipt")
	}
	up.SPF[0] = 2.01
	syncMarket()
	syncMarket()
	ticket["requestId"] = "new-click"
	call(0, "POST", "/api/plans/place", ticket, 400)
	var inbox struct{ Notifications []service.NotificationRecord }
	if err := json.Unmarshal([]byte(read(0, "/api/notifications")), &inbox); err != nil || len(inbox.Notifications) != 1 || inbox.Notifications[0].Source != "both" || len(inbox.Notifications[0].PlanIDs) != 1 || inbox.Notifications[0].PlanIDs[0] != receipt.Bet.ID {
		t.Fatal("links", inbox, err)
	}
	call(0, "POST", "/api/notifications/read", map[string]int64{"id": inbox.Notifications[0].ID}, 200)
	if strings.Contains(read(1, "/api/notifications"), "北方联合") {
		t.Fatal("notification leaked")
	}
	sqlExec("INSERT INTO match_report_history SELECT id,?,gossip_json FROM matches WHERE id=?", first, m.ID)
	publish(time.Now().UnixMilli(), "平局")
	checkAccess()
	if err = e.CalibrateMatchResult(ctx, m.ID, [2]int{1, 1}, [2]int{0, 1}); err != nil {
		t.Fatal(err)
	}
	checkAccess()
	for _, v := range []string{"first", "final", "saved"} {
		var out service.Archive
		raw := read(0, archive+"?category=review&view="+v+"&followed=1")
		if json.Unmarshal([]byte(raw), &out) != nil {
			t.Fatal(raw)
		}
		if v != "saved" {
			if out.Stats.Samples != 1 || out.Stats.DailySamples != 1 || out.Stats.DailyProfit != 1 {
				t.Fatal(v, out.Stats)
			}
			reports := []service.ArchiveItem{}
			for _, r := range out.Items {
				if r.Kind == "report" {
					reports = append(reports, r)
				}
			}
			out.Items = reports
		}
		if len(out.Items) != 1 {
			t.Fatal(v, raw)
		}
		it := out.Items[0]
		if v == "saved" {
			if it.Net == nil || *it.Net != -4 || len(it.Legs) != 1 || it.Legs[0].SP != 2 || it.Legs[0].Version != first || it.Legs[0].Hit == nil || *it.Legs[0].Hit {
				t.Fatal(it)
			}
		} else if it.Hit == nil || *it.Hit != (v == "final") {
			t.Fatal(v, it)
		}
	}
	export := archive + ".csv?category=review&view=saved&betId=" + receipt.Bet.ID
	if a, b := read(0, export), read(1, export); !strings.Contains(a, "-4.00") || strings.Contains(b, receipt.Bet.ID) || strings.Contains(a, "never-export") {
		t.Fatalf("CSV %.600s", a)
	}
	browser("after")
	call(0, "POST", "/api/me/follows", map[string]any{"mid": m.ID, "follow": false}, 200)
	checkAccess()
	updated, err := e.GetUserState(ctx, u.ID)
	if err != nil || updated.Points != u.Points-10 || len(updated.Bets) != 1 || updated.Wallet.PL != -4 || len(updated.Plans) != 1 {
		t.Fatal("account mismatch", err)
	}
}
