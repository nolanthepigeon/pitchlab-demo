package service

import (
	"database/sql"
	"testing"
)

// Exercise the same order-level settlement as the D4 card descriptions.
func TestD4PassTerms(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("CREATE TABLE point_logs(user_id, label, delta, created_at)"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		pkg, status string
		follow      bool
		payout      float64
		want        int
	}{
		{"pkg_day", "lost", false, 0, 0},
		{"pkg_day", "pending", true, 0, 0},
		{"pkg_day", "cancelled", true, 0, 0},
		{"pkg_day", "won", true, 10, 10},
		{"pkg_week", "won", true, 10, 0},
		{"pkg_month", "won", true, 10, 0},
		{"pkg_promo_1", "won", true, 10, 0},
		{"pkg_week", "lost", true, 0, 30},
		{"pkg_month", "lost", true, 0, 50},
		{"pkg_promo_1", "lost", true, 0, 50},
		{"custom", "lost", true, 0, 17},
	} {
		order := &passRound{id: "isolated", pkg: tc.pkg}
		u := &UserState{ID: "local", passRounds: []*passRound{order},
			Bets: []BetRecord{{IsPriority: tc.follow, passOrderID: &order.id, Status: tc.status, Stake: 10, Payout: tc.payout}}}
		if err := settlePassRounds(tx, u, 17, 1); err != nil {
			t.Fatal(err)
		}
		if u.Points != tc.want {
			t.Errorf("%+v: credited %d", tc, u.Points)
		}
	}
}
