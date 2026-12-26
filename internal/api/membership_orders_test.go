package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"pitchlab/internal/auth"
	"pitchlab/internal/config"
	"pitchlab/internal/db"
	"pitchlab/internal/providers"
	"pitchlab/internal/service"
)

func TestMembershipOrderResumeReviewAndTarget(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.AdminPassword, cfg.JWTSecret = t.Name(), strings.Repeat(t.Name(), 2)
	cfg.AllowDemoUsers, cfg.PayAllowMockConfirm = true, true
	cfg.PayProvider = "manual_qr"
	store, err := db.Open(":memory:")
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
	s := NewServer(eng, nil)
	u, err := eng.RegisterUser(ctx, "续付测试", "13900000010", onboardingData())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.AdminGrantPoints(ctx, u.ID, -u.Points, "试用结束"); err != nil {
		t.Fatal(err)
	}
	session := httptest.NewRecorder()
	if _, err := s.issueUserSession(session, u.ID, u.Name, false); err != nil {
		t.Fatal(err)
	}
	cookie := signupCookie(t, session, auth.UserCookieName)
	type response struct {
		Order    service.OrderRecord     `json:"order"`
		Checkout *providers.CheckoutInfo `json:"checkout"`
		User     *service.UserState      `json:"user"`
		Already  bool                    `json:"alreadyProcessed"`
	}
	post := func(path string, body any) response {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("POST %s returned %d: %s", path, w.Code, w.Body.String())
		}
		var r response
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	makeOrder := func(pkgID, date string) service.OrderRecord {
		t.Helper()
		p, err := eng.GetPackage(ctx, pkgID)
		if err != nil {
			t.Fatal(err)
		}
		quote := service.OrderQuote{Name: p.Name, CycleType: p.CycleType, Price: p.Price, ValidDays: p.ValidDays,
			Points: p.Points, TierID: p.TierID, EvalCredits: p.EvalCredits, UnlockDate: date}
		o := post("/api/pay/orders", map[string]any{"packageId": p.ID, "channel": "wx", "quote": quote}).Order
		if o.Status != "pending" || o.UnlockDate != date {
			t.Fatal("missing checkout date")
		}
		return o
	}
	target := service.BaseRelativeDays()[2].Date
	order := makeOrder("pkg_promo_1", target)
	if _, err := store.DB.Exec("UPDATE packages SET price=2, enabled=0 WHERE id=?", order.PackageID); err != nil {
		t.Fatal(err)
	}
	path := "/api/orders/" + order.ID
	resumed := post(path+"/resume", nil)
	if resumed.Checkout == nil || resumed.Checkout.OrderID != order.ID || resumed.Checkout.Amount != 1 || resumed.Order.UnlockDate != target {
		t.Fatal("resume did not retain original order terms")
	}
	for _, action := range []string{"/review", "/review", "/resume"} {
		got := post(path+action, nil)
		if got.Order.Status != "review" || got.Checkout != nil {
			t.Fatalf("review state must not request another transfer: %s", action)
		}
	}
	orders, err := eng.ListUserOrders(ctx, u.ID)
	if err != nil || len(orders) != 1 || orders[0].Status != "review" || orders[0].UnlockDate != target {
		t.Fatalf("unexpected order history: %v", err)
	}
	if _, err := store.DB.Exec("UPDATE users SET current_match_date=? WHERE id=?", target, u.ID); err != nil {
		t.Fatal(err)
	}
	for _, duplicate := range []bool{false, true} {
		r := post(path+"/confirm", nil)
		if r.Already != duplicate || r.User == nil || r.User.Points != 40 || r.User.EvalCredits != 2 || !slices.Equal(r.User.UnlockedDates, []string{target}) {
			t.Fatal("expected one credit and one deduction for the chosen date")
		}
	}
	if r := post(path+"/review", nil); r.Order.Status != "paid" || r.Checkout != nil {
		t.Fatal("late review downgraded paid order")
	}
	if r := post(path+"/resume", nil); r.Order.Status != "paid" || r.Checkout != nil {
		t.Fatal("paid checkout was reissued")
	}
	if got := post("/api/day/unlock", map[string]string{"date": target}); got.User.Points != 40 {
		t.Fatal("repeat click debited again")
	}
	late := makeOrder("pkg_day", service.BaseRelativeDays()[1].Date)
	r := post("/api/orders/"+late.ID+"/confirm", nil)
	if r.User.Points != 50 || !slices.Equal(r.User.UnlockedDates, []string{target}) {
		t.Fatal("past target must preserve the purchase balance and never unlock another date")
	}
	future := service.BaseRelativeDays()[3].Date
	next := makeOrder("pkg_day", future)
	r = post("/api/orders/"+next.ID+"/confirm", nil)
	if r.User.Points != 50 || !slices.Equal(r.User.UnlockedDates, []string{target, future}) {
		t.Fatal("future target was not opened independently of the account date")
	}
}

func TestMembershipReportUsesSubscriptionScope(t *testing.T) {
	d := "2027-01-01"
	u := &service.UserState{TierID: "tier_vip", Level: 2, DataSubscription: true, SubUntil: "2099-01-01",
		Permissions: db.TierPermissions{CanViewAiAnalysis: true, CanViewGossip: true}}
	check := func(note, gossip bool) {
		t.Helper()
		items := []service.MatchRecord{{MatchDate: d, Gossip: json.RawMessage(`{"cards":[]}`), Meta: json.RawMessage(`{"note":"analysis"}`)}}
		filterAnalysis(items, u)
		if (items[0].Gossip != nil) != gossip || strings.Contains(string(items[0].Meta), "note") != note {
			t.Fatalf("expected strategy=%v, data=%v", note, gossip)
		}
	}
	check(false, true)
	u.UnlockedDates = []string{d}
	check(true, true)
	u.DataSubscription = false
	check(true, true)
	u.UnlockedDates = nil
	check(false, false)
	u.FullSubscription, u.DataSubscription = true, true
	check(true, true)
}
