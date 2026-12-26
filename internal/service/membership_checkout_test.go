package service_test

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"pitchlab/internal/db"
	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

func memberAccount(t *testing.T, eng *service.Engine, n int) *service.UserState {
	t.Helper()
	u, err := eng.RegisterUser(context.Background(), "会员验收", fmt.Sprintf("139%08d", n), quant.Profile{Budget: 3000})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func memberPurchase(t *testing.T, eng *service.Engine, uid, pkg string) *service.UserState {
	t.Helper()
	ctx := context.Background()
	o, _, err := eng.CreateOrder(ctx, uid, pkg, "", "wx")
	if err != nil {
		t.Fatal(err)
	}
	for _, duplicate := range []bool{false, true} {
		if already, _, err := eng.CompleteOrderIdempotent(ctx, o.ID, "admin"); err != nil || already != duplicate {
			t.Fatalf("purchase %s duplicate=%v, already=%v err=%v", pkg, duplicate, already, err)
		}
	}
	u, err := eng.GetUserState(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestMembershipMixedOrdersAndExpiry(t *testing.T) {
	ctx := context.Background()
	eng, store := newTestEngine(t)
	today := service.BaseRelativeDays()[1].Date
	expire := func(uid string) *service.UserState {
		t.Helper()
		if _, err := store.DB.Exec("UPDATE users SET sub_until=? WHERE id=?", today, uid); err != nil {
			t.Fatal(err)
		}
		u, err := eng.GetUserState(ctx, uid)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	for i, pair := range [][2]string{{"pkg_day", "pkg_data_month"}, {"pkg_data_month", "pkg_day"}} {
		u := memberAccount(t, eng, i)
		memberPurchase(t, eng, u.ID, pair[0])
		u = memberPurchase(t, eng, u.ID, pair[1])
		if u.TierID != "tier_vip" || u.BaseTierID != "tier_data" || !u.DataSubscription || u.FullSubscription || u.Points != 20 {
			t.Fatalf("mixed %v: tier=%s base=%s data=%v full=%v points=%d", pair, u.TierID, u.BaseTierID, u.DataSubscription, u.FullSubscription, u.Points)
		}
		for range 2 {
			got, err := eng.UnlockDate(ctx, u.ID, today)
			if err != nil || got.Points != 10 || !slices.Equal(got.UnlockedDates, []string{today}) {
				t.Fatalf("mixed subscription must debit once: %v", err)
			}
		}
		u = expire(u.ID)
		if u.TierID != "tier_vip" || u.DataSubscription || u.FullSubscription || u.Points != 10 || !u.Permissions.CanUseAutoRecommend {
			t.Fatal("expiry changed permanent pass or retained subscription")
		}
		u = memberPurchase(t, eng, u.ID, "pkg_day")
		if u.Points != 20 || u.SubUntil != "" || u.TierID != "tier_vip" {
			t.Fatal("new pass inherited expired date")
		}
	}
	u := memberAccount(t, eng, 3)
	u = memberPurchase(t, eng, u.ID, "pkg_data_year")
	if u.FullSubscription || !u.DataSubscription || u.Permissions.CanUseAutoRecommend {
		t.Fatal("data-only account gained strategy access")
	}
	if expire(u.ID).TierID != "tier_trial" {
		t.Fatal("expired account retained subscription tier")
	}
	u = memberPurchase(t, eng, u.ID, "pkg_day")
	if u.TierID != "tier_vip" || u.Level != 1 || u.Points != 20 || u.SubUntil != "" {
		t.Fatal("first pass after subscription expiry was lost")
	}
	u, err := eng.AdminSetUserTier(ctx, u.ID, "tier_vip", service.BaseRelativeDays()[2].Date, nil)
	if err != nil || !u.FullSubscription || !u.DataSubscription {
		t.Fatalf("full membership not active: %v", err)
	}
	if got, err := eng.UnlockDay(ctx, u.ID); err != nil || got.Points != u.Points {
		t.Fatalf("full subscription charged: %v", err)
	}
}

func TestMembershipDefaultAndEvaluationBonus(t *testing.T) {
	ctx := context.Background()
	eng, _ := newTestEngine(t)
	existing := memberAccount(t, eng, 1)
	memberPurchase(t, eng, existing.ID, "pkg_day")
	newTier, err := eng.CreateTier(ctx, db.MembershipTier{Name: "基础体验", IsDefault: true, DailyEvalQuota: 3,
		Permissions: db.TierPermissions{CanUsePlanEvaluate: true, CanViewBias: true}})
	if err != nil {
		t.Fatal(err)
	}
	u := memberAccount(t, eng, 2)
	if u.TierID != newTier.ID || u.EvalFreeRemaining != 3 || u.Permissions != newTier.Permissions {
		t.Fatal("registration ignored custom default")
	}
	if old, err := eng.GetUserState(ctx, existing.ID); err != nil || old.TierID != "tier_vip" {
		t.Fatalf("default changed existing membership: %v", err)
	}
	p, err := eng.GetPackage(ctx, "pkg_eval_5")
	if err != nil {
		t.Fatal(err)
	}
	p.Points = 30
	if _, err := eng.UpdatePackage(ctx, p.ID, p); err != nil {
		t.Fatal(err)
	}
	u = memberPurchase(t, eng, u.ID, p.ID)
	if u.Points != 40 || u.EvalCredits != 5 || u.RechargeCount != 1 || u.TierID != newTier.ID || u.Events[len(u.Events)-1][2] != 30 {
		t.Fatal("evaluation credits and bonus must be credited together exactly once")
	}
	u, err = eng.AdminSetUserTier(ctx, u.ID, "tier_data", service.BaseRelativeDays()[0].Date, nil)
	if err != nil || u.TierID != newTier.ID || u.EvalFreeRemaining != 3 {
		t.Fatalf("expiry default differs: %v", err)
	}
}

func TestCatalogRefreshPreservesPriceFields(t *testing.T) {
	ctx := t.Context()
	eng, store := newTestEngine(t)
	if _, err := store.DB.Exec("UPDATE packages SET original_price=28,price=15 WHERE id='pkg_day'"); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedIfEmpty(ctx, eng.Cfg); err != nil {
		t.Fatal(err)
	}
	var price, original float64
	if err := store.DB.QueryRow("SELECT price,original_price FROM packages WHERE id='pkg_day'").Scan(&price, &original); err != nil || price != 15 || original != 28 {
		t.Fatal(price, original, err)
	}
}

func TestMembershipCatalogRoundTripAndMove(t *testing.T) {
	ctx := context.Background()
	eng, store := newTestEngine(t)
	all, err := eng.ListPackages(ctx, false)
	if err != nil || len(all) != 7 {
		t.Fatalf("catalog: %v", err)
	}
	for _, before := range all {
		for _, enabled := range []bool{true, false, true} {
			p := before
			p.Enabled = enabled
			after, err := eng.UpdatePackage(ctx, p.ID, p)
			if err != nil {
				t.Fatalf("%s: %v", p.ID, err)
			}
			after.UpdatedAt = p.UpdatedAt
			if !reflect.DeepEqual(p, after) {
				t.Fatalf("changed package %s", p.ID)
			}
		}
	}
	if _, err := store.DB.Exec("UPDATE packages SET sort_order=1"); err != nil {
		t.Fatal(err)
	}
	list, err := eng.ListPackages(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(list)-1; i++ {
		if err := eng.MovePackage(ctx, list[0].ID, 1); err != nil {
			t.Fatal(err)
		}
	}
	moved, err := eng.ListPackages(ctx, false)
	if err != nil || moved[len(moved)-1].ID != list[0].ID {
		t.Fatalf("move failed: %v", err)
	}
	if _, err := store.DB.Exec(`CREATE TRIGGER fail_second BEFORE UPDATE OF sort_order ON packages WHEN OLD.sort_order=2 BEGIN SELECT RAISE(ABORT, 'sort failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := eng.MovePackage(ctx, moved[0].ID, 1); err == nil {
		t.Fatal("expected failed rank swap")
	}
	after, err := eng.ListPackages(ctx, false)
	if err != nil || !reflect.DeepEqual(moved, after) {
		t.Fatal("partial rank swap persisted")
	}
}
