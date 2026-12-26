package service_test

import (
	"context"
	"testing"
	"time"

	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

func ledgerUser(t *testing.T, e *service.Engine, phone string) *service.UserState {
	t.Helper()
	u, err := e.RegisterUser(context.Background(), "账本复核", phone, quant.Profile{
		Budget: 10000, Target: 10, Family: 1, Drawdown: 10, Answers: []int{1, 1, 1, 1, 1, 1, 1},
		Cycle: "按周管理", PlayPref: "单关稳健", Leagues: "五大联赛", InfoSrc: "none",
	})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestLedgerCalendarMatchesBootstrapAndNoEmptyDayCharge(t *testing.T) {
	e, s := newTestEngine(t)
	ctx := context.Background()
	other := ledgerUser(t, e, "13988880111")
	if _, err := s.DB.Exec("UPDATE users SET current_match_date='2001-02-03' WHERE id=?", other.ID); err != nil {
		t.Fatal(err)
	}
	u := ledgerUser(t, e, "13988880112")
	if len(u.UnlockedDates) != 0 || len(u.Settled) != 0 {
		t.Errorf("unexpected free days or settled fixtures on signup: %v %v", u.UnlockedDates, u.Settled)
	}
	days := e.DynamicDays()
	if days[u.Day].Date != u.CurrentDate {
		t.Errorf("account calendar date %s resolves as %s", u.CurrentDate, days[u.Day].Date)
	}
	ms, err := e.ListMatches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if days[m.Day].Date != m.MatchDate {
			t.Errorf("fixture %d date %s resolves as %s", m.ID, m.MatchDate, days[m.Day].Date)
			break
		}
	}
	if _, err := s.DB.Exec("DELETE FROM matches"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.UnlockDay(ctx, u.ID); err == nil {
		t.Error("charged for a day without fixtures")
	}
	current, err := e.GetUserState(ctx, u.ID)
	if err != nil || current.Points != u.Points || len(current.Events) != len(u.Events) {
		t.Fatal("empty day consumed points or added a log")
	}
}

func TestLedgerTrialGrantRequiresFreshSettledLoss(t *testing.T) {
	e, s := newTestEngine(t)
	ctx := context.Background()
	u := ledgerUser(t, e, "13988880201")
	if _, _, _, _, err := e.ClaimTrialGrant(ctx, u.ID); err == nil {
		t.Error("new user could claim loss grant")
	}
	if _, _, err := e.PlacePlan(ctx, u.ID, []quant.Leg{{M: 5, Play: "spf", Opt: 0}}, []string{"single"}, 50, false); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := e.ClaimTrialGrant(ctx, u.ID); err == nil {
		t.Error("held funds counted as a settled loss")
	}
	if err := e.CalibrateMatchResult(ctx, 5, [2]int{0, 1}, [2]int{}); err != nil {
		t.Fatal(err)
	}
	after, err := e.GetUserState(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Inbox) != 1 || after.Inbox[0].Key != "trialLossGrant" {
		t.Errorf("missing calibration grant prompt: %v", after.Inbox)
	}
	if _, err := e.PopInbox(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	after, pts, _, _, err := e.ClaimTrialGrant(ctx, u.ID)
	if err != nil || pts != 50 || after.Points != u.Points+pts {
		t.Fatalf("claim after dismissing the popup failed: %v", err)
	}
	if _, _, _, _, err := e.ClaimTrialGrant(ctx, u.ID); err == nil {
		t.Fatal("duplicate grant on same day")
	}
	if _, err := e.SettleUserMatches(ctx, u.ID, nil, true); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := e.ClaimTrialGrant(ctx, u.ID); err == nil {
		t.Fatal("advancing without a new loss allowed repeat grant")
	}
	if _, err := s.DB.Exec("UPDATE users SET sub_until='2001-01-01', recovery_used_json='{}' WHERE id=?", u.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := e.ClaimTrialGrant(ctx, u.ID); err == nil {
		t.Fatal("expired subscriber received trial grant")
	}
}

func TestLedgerClosedFixtureAndCorrection(t *testing.T) {
	e, _ := newTestEngine(t)
	ctx := context.Background()
	u := ledgerUser(t, e, "13988880301")
	other := ledgerUser(t, e, "13988880302")
	legs := []quant.Leg{{M: 5, Play: "spf", Opt: 0}}
	if _, _, err := e.PlacePlan(ctx, u.ID, legs, []string{"single"}, 50, false); err != nil {
		t.Fatal(err)
	}
	if err := e.CalibrateMatchResult(ctx, 5, [2]int{0, 1}, [2]int{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.PlacePlan(ctx, other.ID, legs, []string{"single"}, 50, false); err == nil {
		t.Error("non-holder could enter a settled fixture")
	}
	if err := e.CalibrateMatchResult(ctx, 5, [2]int{1, 0}, [2]int{2, 0}); err == nil {
		t.Error("half-time score exceeds full-time score")
	}
	if err := e.CalibrateMatchResult(ctx, 5, [2]int{1, 0}, [2]int{}); err != nil {
		t.Fatal(err)
	}
	after, err := e.GetUserState(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Wallet.Net <= u.Initial || after.Low != u.Initial || after.Wallet.DD != 0 {
		t.Fatalf("correction did not restore wallet: low=%v wallet=%+v", after.Low, after.Wallet)
	}
	for _, msg := range after.Inbox {
		if msg.Key == "trialLossGrant" {
			t.Error("obsolete loss notification remained after correction")
		}
	}
	if _, _, _, _, err := e.ClaimTrialGrant(ctx, u.ID); err == nil {
		t.Fatal("corrected winner received a grant")
	}
}

func TestLedgerHandicapLockedAtPlacement(t *testing.T) {
	e, s := newTestEngine(t)
	ctx := context.Background()
	u := ledgerUser(t, e, "13988880401")
	if _, err := s.DB.Exec("UPDATE matches SET hcap=-1 WHERE id=5"); err != nil {
		t.Fatal(err)
	}
	_, bet, err := e.PlacePlan(ctx, u.ID, []quant.Leg{{M: 5, Play: "rq", Opt: 1}}, []string{"single"}, 50, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE matches SET hcap=-2 WHERE id=5"); err != nil {
		t.Fatal(err)
	}
	if err := e.CalibrateMatchResult(ctx, 5, [2]int{1, 0}, [2]int{}); err != nil {
		t.Fatal(err)
	}
	after, err := e.GetUserState(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Bets[0].Status != "won" || after.Bets[0].Payout != bet.MaxPrize {
		t.Fatalf("handicap changed after placement: %+v", after.Bets)
	}
}

func TestLedgerBatchLowIncludesIntermediateDrawdown(t *testing.T) {
	e, _ := newTestEngine(t)
	ctx := context.Background()
	u := ledgerUser(t, e, "13988880501")
	for _, opt := range []int{0, 2} {
		if _, _, err := e.PlacePlan(ctx, u.ID, []quant.Leg{{M: 5, Play: "spf", Opt: opt}}, []string{"single"}, 50, false); err != nil {
			t.Fatal(err)
		}
	}
	after, err := e.SettleUserMatches(ctx, u.ID, []int{5}, false)
	if err != nil {
		t.Fatal(err)
	}
	if after.Low != 9900 || after.Wallet.DD != 0.01 {
		t.Errorf("low=%.2f dd=%.4f", after.Low, after.Wallet.DD)
	}
}

func TestLedgerDeleteMixedPlansOnlyRefundsPending(t *testing.T) {
	e, _ := newTestEngine(t)
	ctx := context.Background()
	u := ledgerUser(t, e, "13988880801")
	var ids []string
	for _, id := range []int{5, 6} {
		after, _, err := e.PlacePlan(ctx, u.ID, []quant.Leg{{M: id, Play: "spf", Opt: 0}}, []string{"single"}, 50, false)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, after.Plans[0].ID)
	}
	if err := e.CalibrateMatchResult(ctx, 5, [2]int{0, 1}, [2]int{}); err != nil {
		t.Fatal(err)
	}
	before, err := e.GetUserState(ctx, u.ID)
	if err != nil || before.Wallet.Held != 100 || len(before.Inbox) != 0 {
		t.Fatalf("unexpected pending ledger: %v %v", before, err)
	}
	after, count, refund, err := e.DeletePlans(ctx, u.ID, ids)
	if err != nil || count != 2 || refund != 100 || after.Wallet.Held != 0 || after.Wallet.Net != 9900 || len(after.Bets) != 1 || len(after.Plans) != 0 {
		t.Fatalf("mixed deletion lost ledger history: %v %v %d %v", after, err, count, refund)
	}
	if len(after.Inbox) != 1 || after.Inbox[0].Key != "trialLossGrant" || after.Events[len(after.Events)-1][1] != "撤销 1 笔进行中模拟单（退回资金）" {
		t.Fatalf("incorrect grant or cancellation count: %v %v", after.Inbox, after.Events)
	}
	_, count, refund, err = e.DeletePlans(ctx, u.ID, ids)
	if err != nil || count != 0 || refund != 0 {
		t.Fatalf("duplicate refund: %d %v %v", count, refund, err)
	}
}

func TestLedgerLiveDateRolloverAndCutoff(t *testing.T) {
	e, s := newTestEngine(t)
	ctx := context.Background()
	e.Cfg.AllowDemoUsers = false
	u := ledgerUser(t, e, "13988880601")
	days := service.BaseRelativeDays()
	yesterday, today := days[0].Date, days[1].Date
	if _, err := s.DB.Exec("UPDATE users SET current_match_date=? WHERE id=?", yesterday, u.ID); err != nil {
		t.Fatal(err)
	}
	after, err := e.GetUserState(ctx, u.ID)
	if err != nil || after.CurrentDate != today {
		t.Fatalf("stuck on stale empty day: %v %v", after, err)
	}
	// Real fixtures may kick off after civil midnight on the next day.
	later := time.Now().In(time.FixedZone("CST", 8*3600)).Add(30 * time.Minute).Format("01-02 15:04")
	if _, err := s.DB.Exec("UPDATE matches SET id=20,match_date=?,ko=?,result_calibrated=0,settled=0 WHERE id=5", yesterday, later); err != nil {
		t.Fatal(err)
	}
	after, err = e.GetUserState(ctx, u.ID)
	if err != nil || after.CurrentDate != yesterday {
		t.Fatalf("skipped remaining cross-midnight fixture: %v %v", after, err)
	}
	if _, err := s.DB.Exec("UPDATE matches SET ko=? WHERE id=20", yesterday[5:]+" 23:59"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE matches SET id=21,match_date=?,ko=?,meta_json=json_set(meta_json,'$.singlePlays.spf',json('true')),result_calibrated=0,settled=0 WHERE id=6", today, today[5:]+" 00:00"); err != nil {
		t.Fatal(err)
	}
	after, err = e.GetUserState(ctx, u.ID)
	if err != nil || after.CurrentDate != today {
		t.Fatalf("unconfirmed old fixture stalled navigation: %v %v", after, err)
	}
	if _, err := e.UnlockDate(ctx, u.ID, yesterday); err == nil {
		t.Fatal("stale unlock charged a different date")
	}
	if _, _, err := e.PlacePlan(ctx, u.ID, []quant.Leg{{M: 21, Play: "spf", Opt: 1}}, []string{"single"}, 50, false); err == nil {
		t.Fatal("entry accepted after kickoff")
	}
	if _, err := s.DB.Exec("UPDATE matches SET ko=?,meta_json=? WHERE id=21", later, activeMarket(t, `{"singlePlays":{"spf":true}}`)); err != nil {
		t.Fatal(err)
	}
	after, err = e.UnlockDate(ctx, u.ID, today)
	if err != nil || after.Points != u.Points-10 {
		t.Fatalf("valid report should be charged once: %v %v", after, err)
	}
	live, err := e.ListMatches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var sp float64
	for _, m := range live {
		if m.ID == 21 {
			sp = m.Odds.SPF[1]
		}
	}
	if _, _, err := e.PlacePlan(ctx, u.ID, []quant.Leg{{M: 21, Play: "spf", Opt: 1, SP: sp}}, []string{"single"}, 50, false); err != nil {
		t.Fatal(err)
	}
}

func TestLedgerMultiUserCalibrationWithPendingOrderUpgrade(t *testing.T) {
	e, s := newTestEngine(t)
	ctx := context.Background()
	trial := ledgerUser(t, e, "13988880701")
	paid := ledgerUser(t, e, "13988880702")
	if _, err := s.DB.Exec("UPDATE matches SET result_calibrated=0,settled=0 WHERE id IN (5,6)"); err != nil {
		t.Fatal(err)
	}
	for _, u := range []*service.UserState{trial, paid} {
		_, _, err := e.PlacePlan(ctx, u.ID, []quant.Leg{{M: 5, Play: "spf", Opt: 1}, {M: 6, Play: "spf", Opt: 1}}, []string{"2x1"}, 50, false)
		if err != nil {
			t.Fatal(err)
		}
	}
	ord, _, err := e.CreateOrder(ctx, paid.ID, "pkg_day", "", "wx")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.CompleteOrderIdempotent(ctx, ord.ID, "local test"); err != nil {
		t.Fatal(err)
	}
	after, err := e.GetUserState(ctx, paid.ID)
	if err != nil || after.Level != 1 || after.Epoch != paid.Epoch || after.Wallet.Held != 100 || after.Wallet.Available != 9900 {
		t.Fatalf("upgrading detached a pending entry: %v %v", after, err)
	}
	// Two operator confirmations can overlap. The second transaction must
	// observe both legs, even if both calls started before either committed.
	results := make(chan error, 2)
	for _, mid := range []int{5, 6} {
		go func(id int) { results <- e.CalibrateMatchResult(ctx, id, [2]int{1, 0}, [2]int{}) }(mid)
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	for _, u := range []*service.UserState{trial, paid} {
		after, err := e.GetUserState(ctx, u.ID)
		if err != nil || after.Wallet.Held != 0 || after.Wallet.Net != 9900 || after.Wallet.Done != 1 {
			t.Fatalf("global calibration skipped %s: %v %v", u.ID, after, err)
		}
		hasGrant := false
		for _, m := range after.Inbox {
			if m.Key == "trialLossGrant" {
				hasGrant = true
			}
		}
		if hasGrant != (u == trial) {
			t.Fatalf("incorrect grant eligibility: %s, %v", u.ID, after.Inbox)
		}
	}
	for _, mid := range []int{5, 6} {
		if err := e.CalibrateMatchResult(ctx, mid, [2]int{1, 1}, [2]int{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, u := range []*service.UserState{trial, paid} {
		after, err := e.GetUserState(ctx, u.ID)
		if err != nil || after.Wallet.Net <= u.Initial || after.Wallet.Done != 1 || after.Wallet.Held != 0 {
			t.Fatalf("global correction skipped %s: %v %v", u.ID, after, err)
		}
	}
}
