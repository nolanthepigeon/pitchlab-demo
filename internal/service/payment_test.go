package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"pitchlab/internal/db"
	"pitchlab/internal/service"
)

func TestPaymentMembershipExpiryAndSnapshot(t *testing.T) {
	eng, store := newTestEngine(t)
	ctx := context.Background()
	const uid = "u_demo_1"
	today := time.Now().In(time.FixedZone("CST", 8*3600))
	tomorrow := today.AddDate(0, 0, 1).Format(time.DateOnly)
	// The selected historical fixture date must not revive expired subscriptions.
	if _, err := store.DB.Exec(`UPDATE users SET level=2, sub_until=?, current_match_date='2020-01-01' WHERE id=?`,
		today.Format(time.DateOnly), uid); err != nil {
		t.Fatal(err)
	}
	u, err := eng.GetUserState(ctx, uid)
	if err != nil || u.Level != 0 {
		t.Fatalf("expired membership still active: user=%+v err=%v", u, err)
	}
	for _, typ := range []string{"", "unknown"} {
		if _, _, err := eng.CreateOrder(ctx, uid, "", typ, "wx"); !errors.Is(err, service.ErrBadRequest) {
			t.Fatalf("invalid type %q should not order another package: %v", typ, err)
		}
	}
	if _, _, err := eng.CreateOrder(ctx, uid, "pkg_day", "", "unsupported"); !errors.Is(err, service.ErrBadRequest) {
		t.Fatalf("unsupported channel accepted: %v", err)
	}
	p := db.Package{Name: "零赠分日卡", CycleType: "day", ValidDays: 1, Price: 19.999, Enabled: true}
	if _, err := eng.CreatePackage(ctx, p); !errors.Is(err, service.ErrBadRequest) {
		t.Fatalf("accepted a fractional fen: %v", err)
	}
	p.Price = 19.99
	p, err = eng.CreatePackage(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	o, _, err := eng.CreateOrder(ctx, uid, p.ID, "", "wx")
	if err != nil {
		t.Fatal(err)
	}
	// Existing orders keep the agreed terms even after changes to the catalog.
	p.Points, p.ValidDays, p.Price = 777, 30, 39.99
	if _, err := eng.UpdatePackage(ctx, p.ID, p); err != nil {
		t.Fatal(err)
	}
	if _, _, err := eng.CompleteOrderIdempotent(ctx, o.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	got, err := eng.GetUserState(ctx, uid)
	if err != nil || got.Points != u.Points || got.Level != 1 || got.SubUntil != tomorrow {
		t.Fatalf("unexpected package grant: user=%+v err=%v", got, err)
	}
}

func TestPaymentRollbackOnMissingPointLog(t *testing.T) {
	eng, store := newTestEngine(t)
	ctx := context.Background()
	const uid = "u_demo_1"
	order, _, err := eng.CreateOrder(ctx, uid, "pkg_week", "", "wx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB.Exec(`CREATE TRIGGER fail_point_log BEFORE INSERT ON point_logs
		BEGIN SELECT RAISE(ABORT, 'test point log failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := eng.CompleteOrderIdempotent(ctx, order.ID, "admin"); err == nil {
		t.Fatal("approved despite missing point log")
	}
	orders, err := eng.ListUserOrders(ctx, uid)
	if err != nil || len(orders) != 1 || orders[0].Status != "pending" || orders[0].ProcessedAt != 0 {
		t.Fatalf("settlement did not roll back: orders=%+v err=%v", orders, err)
	}
}
