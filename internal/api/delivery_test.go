package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"pitchlab/internal/auth"
	"pitchlab/internal/providers"
	"pitchlab/internal/service"
	"pitchlab/internal/web"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestPublicRecordOnlyAfterSettlement(t *testing.T) {
	meta := json.RawMessage(`{"analysis":{"featured":true,"opt":0,"reason":"private"},"recommendation":{"featured":true,"opt":0},"note":{"key":"private"}}`)
	rows := []service.MatchRecord{{Meta: meta}, {Meta: meta, Settled: true}, {Meta: meta, Voided: true}}
	filterAnalysis(rows, nil)
	if strings.Contains(string(rows[0].Meta), "opt") || !strings.Contains(string(rows[0].Meta), `"featured":true`) {
		t.Fatal(string(rows[0].Meta))
	}
	for _, m := range rows[1:] {
		if !strings.Contains(string(m.Meta), "recommendation") || strings.Contains(string(m.Meta), "note") {
			t.Fatal(string(m.Meta))
		}
	}
}

func TestEntitlementCalendar(t *testing.T) {
	d := "2026-12-14"
	cases := []struct {
		name      string
		me        *service.UserState
		vip, base bool
	}{
		{"guest", nil, false, false},
		{"locked", &service.UserState{Level: 2}, false, false},
		{"trial", &service.UserState{CurrentDate: d, UnlockedDates: []string{d}}, true, true},
		{"second", &service.UserState{CurrentDate: d, UnlockedDates: []string{"2026-12-13", d}}, false, true},
		{"paid", &service.UserState{Level: 1, SubUntil: "2099-01-01", UnlockedDates: []string{d}}, true, true},
		{"expired", &service.UserState{Level: 1, SubUntil: time.Now().UTC().Add(8 * time.Hour).Format(time.DateOnly), CurrentDate: d, UnlockedDates: []string{d}}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := []service.MatchRecord{{MatchDate: d, Gossip: json.RawMessage(`{"cards":[]}`), Meta: json.RawMessage(`{"note":{"key":"test"},"source":"sporttery"}`)}}
			filterAnalysis(rows, tc.me)
			if (rows[0].Gossip != nil) != tc.vip || strings.Contains(string(rows[0].Meta), "note") != tc.base || !strings.Contains(string(rows[0].Meta), "sporttery") {
				t.Fatal("incorrect report access")
			}
		})
	}
}

func TestAdminFirstRunAndScoreEntry(t *testing.T) {
	s := signupServer(t)
	s.Eng.Cfg.AdminPassword = "first-run-test-only"
	if err := s.Eng.Store.SeedIfEmpty(context.Background(), s.Eng.Cfg); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if _, err := s.issueAdminSession(rec, "admin", "admin"); err != nil {
		t.Fatal(err)
	}
	cookie := rec.Result().Cookies()[0]
	send := func(method, path, body string, expected int) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != expected || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("%s status=%d want %d", path, w.Code, expected)
		}
	}
	send(http.MethodGet, "/api/admin/state", "", 200)
	send(http.MethodGet, "/api/matches/5/bias", "", 401)
	for _, body := range []string{`{}`, `{"ft":[0,0]}`, `{"ft":[1,1],"ht":[null,0]}`, `{"ft":[1,0],"ht":[2,0]}`} {
		send(http.MethodPut, "/api/admin/matches/5/result", body, 400)
	}
	send(http.MethodPut, "/api/admin/matches/5/result", `{"ft":[0,0],"ht":[0,0]}`, 200)
	s.Eng.Cfg.AdminPassword = "rotated-test-only"
	send(http.MethodGet, "/api/admin/state", "", 401)
}

func TestProductionLifecycle(t *testing.T) {
	openFixtureDay(t)
	ctx := t.Context()
	s := signupServer(t)
	s.Eng.Cfg.AllowDemoUsers = false
	s.Eng.Cfg.AdminPassword = "admin-test-for-setup"
	s.Eng.Cfg.PayQRWechatURL = "https://merchant.invalid/wx.png"
	if err := s.Eng.Store.SeedIfEmpty(ctx, s.Eng.Cfg); err != nil {
		t.Fatal(err)
	}
	eng, err := service.NewEngine(s.Eng.Store, s.Eng.Cfg)
	if err != nil {
		t.Fatal(err)
	}
	scheduler := &service.Scheduler{Eng: eng}
	s = NewServer(eng, scheduler)
	call := func(method, path string, payload any, cookie *http.Cookie, dst any) *httptest.ResponseRecorder {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s status %d %s", path, rec.Code, rec.Body.String())
		}
		if dst != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
				t.Fatal(err)
			}
		}
		return rec
	}
	var state struct {
		Feed    service.CalendarStatus
		Matches []service.MatchRecord
		Users   []service.UserState
		Orders  []service.OrderRecord
	}
	ar := call("POST", "/api/admin/login", map[string]any{"username": eng.Cfg.AdminUsername, "password": eng.Cfg.AdminPassword}, nil, nil)
	admin := signupCookie(t, ar, auth.AdminCookieName)
	call("GET", "/api/admin/state", nil, admin, &state)
	if len(state.Matches)+len(state.Users)+len(state.Orders) != 0 {
		t.Fatal("nonempty production account")
	}
	call("GET", "/api/matches/status", nil, nil, &state)
	emptyRev := state.Feed.Revision
	if emptyRev == "" || state.Feed.CapturedAt != 0 {
		t.Fatal("invalid initial calendar status")
	}
	u, err := eng.RegisterUser(ctx, "QA", "13900001230", onboardingData())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if _, err := s.issueUserSession(rec, u.ID, u.Name, false); err != nil {
		t.Fatal(err)
	}
	user := signupCookie(t, rec, auth.UserCookieName)
	ko := time.Now().UTC().Add(10 * time.Hour).Format("01-02 15:04")
	_, added, err := scheduler.ApplySportteryUpdates(ctx, []providers.ExternalSPUpdate{{Source: "fixture", SaleFact: providers.SaleFact{Source: "fixture", Status: "open"}, MatchDate: u.CurrentDate, MatchNo: "周一001", HomeName: "样本甲队", AwayName: "样本乙队", League: "验收", Kickoff: ko, SPF: [3]float64{2, 3, 4}, SingleKnown: true, SingleSPF: true}})
	if err != nil || added != 1 {
		t.Fatalf("fixture: %v, added %d", err, added)
	}
	call("GET", "/api/bootstrap", nil, user, &state)
	if len(state.Matches) != 1 || state.Matches[0].IsDemo {
		t.Fatal("no real fixture")
	}
	id := state.Matches[0].ID
	importRev := state.Feed.Revision
	if importRev == emptyRev || state.Feed.CapturedAt <= 0 {
		t.Fatal("fixture not reported to open sessions")
	}
	var result struct {
		User  service.UserState
		Order service.OrderRecord
	}
	for range 2 {
		call("POST", "/api/day/unlock", map[string]string{"date": u.CurrentDate}, user, &result)
		if result.User.Points != u.Points-10 {
			t.Fatal("unlock not idempotent")
		}
	}
	call("GET", fmt.Sprintf("/api/matches/%d/bias", id), nil, user, nil)
	call("POST", "/api/plans/place", map[string]any{"legs": []map[string]any{{"m": id, "play": "spf", "opt": 0, "sp": 2}}, "passes": []string{"single"}, "multiple": 5}, user, &result)
	if result.User.Wallet.Held != 10 {
		t.Fatal("wrong hold")
	}
	call("POST", "/api/pay/orders", map[string]string{"packageId": "pkg_day", "channel": "wx"}, user, &result)
	for range 2 {
		call("POST", "/api/admin/orders/"+result.Order.ID+"/approve", nil, admin, nil)
	}
	call("PUT", fmt.Sprintf("/api/admin/matches/%d/result", id), map[string][2]int{"ft": {2, 0}, "ht": {0, 0}}, admin, nil)
	call("GET", "/api/matches/status", nil, nil, &state)
	if state.Feed.Revision == importRev {
		t.Fatal("score did not change calendar status")
	}
	call("GET", "/api/me", nil, user, &result)
	if result.User.Points != u.Points || result.User.Wallet.Held != 0 || result.User.Wallet.Net != u.Initial+10 || len(result.User.Snapshots) != 1 {
		t.Fatal("inconsistent final balance or membership")
	}
}

func TestEmbeddedFrontend(t *testing.T) {
	assets, err := web.FS()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		t.Skip("production assets not built")
	}
	s := signupServer(t)
	request := func(path string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Fatalf("%s: status %d", path, rec.Code)
		}
		return rec.Body.String()
	}
	page := request("/", 200)
	bundle := regexp.MustCompile(`src="(app\.[a-zA-Z0-9]+\.js)"`).FindStringSubmatch(page)
	if len(bundle) != 2 || !strings.Contains(page, `id="term"`) || !strings.Contains(page, `id="admin"`) {
		t.Fatal("missing frontend")
	}
	for _, file := range []string{bundle[1], "app.css", "style.css", "motion.css"} {
		body := request("/"+file, 200)
		if len(body) < 100 || body == page {
			t.Fatalf("missing asset %s", file)
		}
	}
	request("/"+bundle[1]+".map", 404)
}
