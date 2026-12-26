package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"pitchlab/internal/auth"
	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

func openFixtureDay(t *testing.T) {
	t.Helper()
	d := time.Now().In(time.FixedZone("CST", 28800)).Format(time.DateOnly)
	service.SpecialSaleHours[d] = [2]time.Duration{0, 24 * time.Hour}
	t.Cleanup(func() { delete(service.SpecialSaleHours, d) })
}
func TestDailyAccountLifecycle(t *testing.T) {
	openFixtureDay(t)
	ctx := t.Context()
	s := signupServer(t)
	s.Eng.Cfg.AllowDemoUsers = false
	s.Eng.Cfg.AdminPassword = "local-fixture-only"
	s.Eng.Cfg.PayQRWechatURL = "https://merchant.invalid/wx.png"
	if err := s.Eng.Store.SeedIfEmpty(ctx, s.Eng.Cfg); err != nil {
		t.Fatal(err)
	}
	e := s.Eng
	scheduler := &service.Scheduler{Eng: e}
	s = NewServer(e, scheduler)
	profile := onboardingData()
	profile.RiskLimits = nil // Ordinary onboarding, no advanced settings.
	u, err := e.RegisterUser(ctx, "QA模拟", "13900001722", profile)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if _, err = s.issueUserSession(rec, u.ID, u.Name, false); err != nil {
		t.Fatal(err)
	}
	cookie := signupCookie(t, rec, auth.UserCookieName)
	now := time.Now().In(time.FixedZone("CST", 28800))
	var updates []providers.ExternalSPUpdate
	for i := 1; i <= 2; i++ {
		updates = append(updates, providers.ExternalSPUpdate{Source: "fixture", SaleFact: providers.SaleFact{Source: "fixture", Status: "open"}, MatchDate: u.CurrentDate, MatchNo: fmt.Sprintf("周日%03d", i), HomeName: []string{"", "弗赖堡", "阿森纳"}[i], AwayName: []string{"", "柏林联合", "曼联"}[i], League: "测试赛程", Kickoff: now.Add(2 * time.Hour).Format("01-02 15:04"), SPF: [3]float64{1.25, 5, 9}, SinglePlays: map[string]bool{"spf": false}, PassPlays: map[string]bool{"spf": true}, SaleEnd: now.Add(time.Hour)})
	}
	if _, n, err := scheduler.ApplySportteryUpdates(ctx, updates); err != nil || n != 2 {
		t.Fatalf("schedule %+v %v", n, err)
	}
	if _, err = e.Store.DB.Exec(`UPDATE matches SET meta_json=json_set(meta_json,'$.lineupDependencies.spf',json('["前锋"]'),'$.sports.homeInjuries',json('[{"player":"前锋","status":"doubtful"}]')) WHERE match_date=?`, u.CurrentDate); err != nil {
		t.Fatal(err)
	}
	fetch := func() *service.UserState {
		req := httptest.NewRequest("GET", "/api/bootstrap", nil)
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		var data struct{ Me *service.UserState }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil || data.Me == nil || data.Me.DailyDecision == nil {
			t.Fatalf("bootstrap status=%d", w.Code)
		}
		return data.Me
	}
	locked := fetch()
	if d := locked.DailyDecision; d.Status != "lineup" || d.Research != nil || d.Plan != nil || len(d.Focus) > 0 || locked.Points != u.Points {
		t.Fatalf("preview %+v", d)
	}
	if _, err = e.UnlockDay(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	user := fetch()
	if user.Points != u.Points-10 || user.DailyDecision.Status != "lineup" || user.DailyDecision.Research == nil || user.DailyDecision.Plan != nil || user.DailyDecision.PassCount != 2 {
		t.Fatalf("unlocked %+v", user.DailyDecision)
	}
	fetch()
	var samples int
	if err = e.Store.DB.QueryRow("SELECT count(*) FROM daily_decisions WHERE user_id=? AND as_of<cutoff", u.ID).Scan(&samples); err != nil || samples != 1 {
		t.Fatalf("archive %d %v", samples, err)
	}
	post := func(p *quant.DailyPlan, mult, want int) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"legs": p.Legs, "passes": p.Passes, "multiple": mult, "isPriority": true})
		req := httptest.NewRequest("POST", "/api/plans/place", strings.NewReader(string(b)))
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("submit got %d, want %d: %.180s", w.Code, want, w.Body.String())
		}
	}
	post(user.DailyDecision.Research, 1, 400)
	browser := func(stage string) {
		if runner := os.Getenv("PITCHLAB_BROWSER_TEST"); runner != "" {
			live := httptest.NewServer(s)
			defer live.Close()
			cmd := exec.CommandContext(ctx, "node", runner, live.URL, stage)
			cmd.Env = append(os.Environ(), "LOCAL_QA_SESSION="+cookie.Value)
			data, err := cmd.CombinedOutput()
			t.Log(string(data))
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	browser("research")
	if _, err = e.Store.DB.Exec(`UPDATE matches SET meta_json=json_set(meta_json,'$.sports.homeLineup.confirmed',json('true')) WHERE match_date=?`, u.CurrentDate); err != nil {
		t.Fatal(err)
	}
	d := fetch().DailyDecision
	if d.Plan == nil || d.Status != "recommend" || len(d.Plan.Legs) != 2 || len(d.Plan.Passes) != 1 || d.Plan.Passes[0] != "2x1" || d.Risk != "保守" {
		t.Fatalf("M0 confirmed lineup %+v", d)
	}
	// A missing board, a genuine pass, then a changed quote, all on one unlock.
	setBook := func(sp [3]float64) {
		for i := range updates {
			updates[i].SPF = sp
		}
		if _, _, err := scheduler.ApplySportteryUpdates(ctx, updates); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = e.Store.DB.Exec(`UPDATE matches SET meta_json=json_set(meta_json,'$.quotedPlays.spf',json('false')) WHERE match_date=?`, u.CurrentDate); err != nil {
		t.Fatal(err)
	}
	if got := fetch().DailyDecision; got.Status != "data" || got.Plan != nil {
		t.Fatal("missing market", got.Status, got.Reason)
	}
	browser("data")
	post(d.Plan, 1, 400)
	setBook([3]float64{2.7, 3, 3.2})
	for range 2 {
		user = fetch()
		if got := user.DailyDecision; got.Status != "empty" || got.Plan != nil || got.Contrast == "" || user.Points != u.Points-10 {
			t.Fatal("active decline", got.Status, got.Reason)
		}
	}
	browser("empty")
	post(user.DailyDecision.Research, 1, 400)
	setBook([3]float64{1.25, 5, 9})
	d = fetch().DailyDecision
	if d.Plan == nil || d.Status != "recommend" {
		t.Fatal("reopen", d.Reason)
	}
	browser("positive")
	p := d.Plan
	post(p, 2, 400)
	post(p, 1, 200)
	post(p, 1, 400)
	after := fetch()
	if len(after.Bets) != 1 || len(after.Plans) != 1 || after.Wallet.Held != p.Stake || after.Bets[0].MaxPrize != p.MaxPrize || !after.Bets[0].IsPriority {
		t.Fatal("ledger mismatch")
	}
	for _, l := range p.Legs {
		if err := e.CalibrateMatchResult(ctx, l.M, [2]int{1, 0}, [2]int{}); err != nil {
			t.Fatal(err)
		}
	}
	paid := fetch()
	if paid.Wallet.Held != 0 || paid.Bets[0].Payout != p.MaxPrize || paid.Wallet.PL != p.MaxPrize-p.Stake {
		t.Fatalf("paid %+v", paid.Wallet)
	}
	post(p, 1, 400)
	if err := e.CalibrateMatchResult(ctx, p.Legs[0].M, [2]int{0, 0}, [2]int{}); err != nil {
		t.Fatal(err)
	}
	if corrected := fetch(); corrected.Bets[0].Payout != 0 || corrected.Wallet.PL != -p.Stake {
		t.Fatal("incorrect reversal")
	}
	req := httptest.NewRequest("GET", "/api/me/archive.csv?category=strategy&view=final", nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), user.DailyDecision.Contrast) {
		t.Fatalf("missing historical reason %d %.600s", w.Code, w.Body.String())
	}
}
