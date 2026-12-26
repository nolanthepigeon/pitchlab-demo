package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pitchlab/internal/auth"
	"pitchlab/internal/config"
	"pitchlab/internal/db"
	"pitchlab/internal/providers"
	"pitchlab/internal/service"
)

func TestMembershipTiersCRUDAndRBACEnforcement(t *testing.T) {
	ctx := context.Background()
	s := signupServer(t)
	s.Eng.Cfg.AdminPassword = "rbac-admin-test-pass"
	if err := s.Eng.Store.SeedIfEmpty(ctx, s.Eng.Cfg); err != nil {
		t.Fatal(err)
	}

	// Admin cookie
	admRec := httptest.NewRecorder()
	if _, err := s.issueAdminSession(admRec, "admin_root", "admin"); err != nil {
		t.Fatal(err)
	}
	admCookie := signupCookie(t, admRec, auth.AdminCookieName)

	// Register a real user and unlock today's matches
	u, err := s.Eng.RegisterUser(ctx, "权限测试用户", "13955556666", onboardingData())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Eng.UnlockDay(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	uRec := httptest.NewRecorder()
	if _, err := s.issueUserSession(uRec, u.ID, u.Name, false); err != nil {
		t.Fatal(err)
	}
	uCookie := signupCookie(t, uRec, auth.UserCookieName)

	req := func(method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
		var rBody string
		if body != nil {
			b, _ := json.Marshal(body)
			rBody = string(b)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(rBody))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}

	// 1. Admin creates a restricted custom membership tier (all major RBAC switches OFF).
	wCreate := req("POST", "/api/admin/tiers", db.MembershipTier{
		Name:           "受限测试版",
		BadgeColor:     "#94a3b8",
		Description:    "用于验证 RBAC 403 拦截",
		DailyEvalQuota: 2,
		Permissions: db.TierPermissions{
			CanViewAiAnalysis:   true,
			CanViewGossip:       false,
			CanViewBias:         false,
			CanUseAutoRecommend: false,
			CanUsePlanEvaluate:  false,
			CanUseLiveIntel:     false,
		},
		SortOrder: 90,
	}, admCookie)
	if wCreate.Code != http.StatusOK {
		t.Fatalf("create custom tier failed: %d %s", wCreate.Code, wCreate.Body.String())
	}
	var createResp struct {
		Tier db.MembershipTier `json:"tier"`
	}
	_ = json.Unmarshal(wCreate.Body.Bytes(), &createResp)
	customTierID := createResp.Tier.ID
	if customTierID == "" {
		t.Fatalf("missing custom tier id: %s", wCreate.Body.String())
	}

	// 2. Admin assigns user to this restricted custom tier.
	wAssign := req("PUT", "/api/admin/users/"+u.ID+"/tier", map[string]any{
		"tierId":   customTierID,
		"subUntil": "",
	}, admCookie)
	if wAssign.Code != http.StatusOK {
		t.Fatalf("assign custom tier failed: %d %s", wAssign.Code, wAssign.Body.String())
	}

	// 3. Verify strict HTTP 403 interception across ALL disabled RBAC endpoints!
	if w := req("GET", "/api/matches/5/bias", nil, uCookie); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on bias for restricted tier, got %d %s", w.Code, w.Body.String())
	}
	if w := req("GET", "/api/matches/5/intel", nil, uCookie); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on live intel for restricted tier, got %d %s", w.Code, w.Body.String())
	}
	if w := req("POST", "/api/plans/evaluate", map[string]any{
		"legs": []map[string]any{{"m": 5, "play": "spf", "opt": 0}}, "passes": []string{"single"}, "multiple": 10,
	}, uCookie); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on plan evaluate for restricted tier, got %d %s", w.Code, w.Body.String())
	}
	if w := req("POST", "/api/plans/place", map[string]any{
		"legs": []map[string]any{{"m": 5, "play": "spf", "opt": 0}}, "passes": []string{"single"}, "multiple": 10, "isPriority": true,
	}, uCookie); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on priority auto-recommend bet for restricted tier, got %d %s", w.Code, w.Body.String())
	}

	// 4. Admin updates custom tier via PUT to enable all 6 permissions -> ALL endpoints MUST now return 200!
	wUpd := req("PUT", "/api/admin/tiers/"+customTierID, db.MembershipTier{
		Name:           "全开定制版",
		BadgeColor:     "#20d39a",
		Description:    "全量放行验证",
		DailyEvalQuota: 5,
		Permissions: db.TierPermissions{
			CanViewAiAnalysis:   true,
			CanViewGossip:       true,
			CanViewBias:         true,
			CanUseAutoRecommend: true,
			CanUsePlanEvaluate:  true,
			CanUseLiveIntel:     true,
		},
		SortOrder: 90,
	}, admCookie)
	if wUpd.Code != http.StatusOK {
		t.Fatalf("update custom tier failed: %d %s", wUpd.Code, wUpd.Body.String())
	}
	if w := req("GET", "/api/matches/5/bias", nil, uCookie); w.Code != http.StatusOK {
		t.Fatalf("expected 200 on bias after enabling perm, got %d %s", w.Code, w.Body.String())
	}
	if w := req("GET", "/api/matches/5/intel", nil, uCookie); w.Code != http.StatusOK {
		t.Fatalf("expected 200 on live intel after enabling perm, got %d %s", w.Code, w.Body.String())
	}
	if w := req("POST", "/api/plans/evaluate", map[string]any{
		"legs": []map[string]any{{"m": 5, "play": "spf", "opt": 0}}, "passes": []string{"single"}, "multiple": 10,
	}, uCookie); w.Code != http.StatusOK {
		t.Fatalf("expected 200 on plan evaluate after enabling perm, got %d %s", w.Code, w.Body.String())
	}

	// Verify /api/me reflects updated custom tier & permissions cleanly
	wMe := req("GET", "/api/me", nil, uCookie)
	if wMe.Code != http.StatusOK || !strings.Contains(wMe.Body.String(), "全开定制版") {
		t.Fatalf("/api/me did not reflect custom tier: %d %s", wMe.Code, wMe.Body.String())
	}

	// 5. Delete custom tier -> user automatically migrates safely back to default tier!
	if w := req("DELETE", "/api/admin/tiers/"+customTierID, nil, admCookie); w.Code != http.StatusOK {
		t.Fatalf("delete custom tier failed: %d %s", w.Code, w.Body.String())
	}
	uAfter, err := s.Eng.GetUserState(ctx, u.ID)
	if err != nil || uAfter.TierID != "tier_trial" {
		t.Fatalf("user should fallback to default tier_trial after tier deletion, got %+v err=%v", uAfter.TierID, err)
	}
}

func TestProductionZeroDemoMatchesEmptyStateAndCleanup(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.DBPath = filepath.Join(t.TempDir(), "prod-empty.db")
	cfg.JWTSecret = "0123456789abcdef0123456789abcdef"
	cfg.AdminPassword = "prod-empty-admin-pass"
	// Default production settings: AllowDemoUsers=false, SeedDemo=false!
	if cfg.AllowDemoUsers || cfg.SeedDemo {
		t.Fatalf("production defaults must disable demo users and demo seed")
	}

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SeedIfEmpty(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	eng, err := service.NewEngine(store, cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(eng, &service.Scheduler{Eng: eng})

	// 1. Database MUST contain 0 demo matches on default production startup.
	var totalMatches int
	if err := store.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM matches`).Scan(&totalMatches); err != nil {
		t.Fatal(err)
	}
	if totalMatches != 0 {
		t.Fatalf("expected 0 seeded demo matches in default production DB, got %d", totalMatches)
	}

	// 2. Empty-state public & admin APIs MUST return 200 OK cleanly with empty matches array and 15 intel sources.
	for _, path := range []string{"/api/bootstrap", "/api/matches", "/api/matches/status"} {
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("empty-state GET %s returned %d: %s", path, w.Code, w.Body.String())
		}
	}

	admRec := httptest.NewRecorder()
	if _, err := srv.issueAdminSession(admRec, "admin_root", "admin"); err != nil {
		t.Fatal(err)
	}
	admCookie := signupCookie(t, admRec, auth.AdminCookieName)

	reqAdmin := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.AddCookie(admCookie)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w
	}
	wState := reqAdmin(http.MethodGet, "/api/admin/state")
	if wState.Code != http.StatusOK {
		t.Fatalf("empty-state admin/state returned %d: %s", wState.Code, wState.Body.String())
	}
	var st struct {
		DemoMatchCount int              `json:"demoMatchCount"`
		Matches        []any            `json:"matches"`
		IntelSources   []db.IntelSource `json:"intelSources"`
	}
	if err := json.Unmarshal(wState.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Matches) != 0 || st.DemoMatchCount != 0 || len(st.IntelSources) != 15 {
		t.Fatalf("unexpected empty-state admin state: matches=%d demo=%d sources=%d", len(st.Matches), st.DemoMatchCount, len(st.IntelSources))
	}

	// 3. Simulate an upgraded legacy DB containing 20 old demo matches + 1 real Sporttery match, then run cleanup-demo!
	seedCfg := cfg
	seedCfg.SeedDemo = true
	if err := store.SeedIfEmpty(ctx, seedCfg); err != nil {
		t.Fatal(err)
	}
	today := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	_, ins, err := srv.Sched.ApplySportteryUpdates(ctx, []providers.ExternalSPUpdate{{
		MatchNo: "周四001", MatchDate: today, Kickoff: today[5:] + " 23:00",
		League: "英超", HomeName: "阿森纳", AwayName: "利物浦",
		SPF: [3]float64{2.10, 3.30, 3.15}, HasRQ: true, Hcap: -1, RQ: [3]float64{3.90, 3.60, 1.68},
	}})
	if err != nil || ins != 1 {
		t.Fatalf("insert real Sporttery match failed: ins=%d err=%v", ins, err)
	}
	if cnt, _ := eng.CountDemoMatches(ctx); cnt != 20 {
		t.Fatalf("expected 20 legacy demo matches before cleanup, got %d", cnt)
	}
	wClean := reqAdmin(http.MethodPost, "/api/admin/matches/cleanup-demo")
	if wClean.Code != http.StatusOK {
		t.Fatalf("cleanup-demo returned %d: %s", wClean.Code, wClean.Body.String())
	}
	var cleanRes struct {
		Deleted int `json:"deleted"`
	}
	_ = json.Unmarshal(wClean.Body.Bytes(), &cleanRes)
	if cleanRes.Deleted != 20 {
		t.Fatalf("expected 20 deleted demo matches, got %d", cleanRes.Deleted)
	}
	if cnt, _ := eng.CountDemoMatches(ctx); cnt != 0 {
		t.Fatalf("expected 0 demo matches after cleanup, got %d", cnt)
	}
	// Real Sporttery match (ID >= 20) MUST remain untouched!
	liveMatches, err := eng.ListMatches(ctx)
	if err != nil || len(liveMatches) != 1 || liveMatches[0].No != "周四001" {
		t.Fatalf("real Sporttery match was damaged by cleanup: %+v err=%v", liveMatches, err)
	}
}
