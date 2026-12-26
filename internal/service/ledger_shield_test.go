package service_test

import (
	"fmt"
	"pitchlab/internal/providers"
	"strings"
	"testing"
	"time"

	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

func activateDays(t *testing.T, e *service.Engine, uid string, start, n int) {
	fixtureWindow(t)
	t.Helper()
	ctx := t.Context()
	base, _ := time.Parse(time.DateOnly, service.BaseRelativeDays()[1].Date)
	s := &service.Scheduler{Eng: e}
	for i := start; i < start+n; i++ {
		d := base.AddDate(0, 0, i).Format(time.DateOnly)
		if i >= 3 {
			_, _, err := s.ApplySportteryUpdates(ctx, []providers.ExternalSPUpdate{{SaleFact: providers.SaleFact{Status: "open", Source: "fixture"}, SinglePlays: map[string]bool{"spf": true}, MatchDate: d, MatchNo: fmt.Sprintf("周日%03d", i), League: "英超", HomeName: "阿森纳", AwayName: "切尔西", Kickoff: d[5:] + " 22:00", SPF: [3]float64{2, 3, 4}}})
			if err != nil {
				t.Fatal(err)
			}
		}
		if _, err := e.UnlockDate(ctx, uid, d); err != nil {
			t.Fatal(d, err)
		}
	}
}

func (c *settlementCase) buyPass(pkg string) string {
	c.Helper()
	start := len(c.user().UnlockedDates)
	if start == 0 {
		c.exec("UPDATE users SET points=0 WHERE id=?", c.uid)
	}
	o, _, err := c.CreateOrder(c.ctx, c.uid, pkg, "", "wx")
	if err != nil {
		c.Fatal(err)
	}
	if _, _, err = c.CompleteOrderIdempotent(c.ctx, o.ID, "{}"); err != nil {
		c.Fatal(err)
	}
	activateDays(c.T, c.Engine, c.uid, start, o.Points/10)
	return o.ID
}

func (c *settlementCase) assertGrant(order string, want int) {
	c.Helper()
	var n, sum int
	err := c.Store.DB.QueryRow("SELECT count(*),coalesce(sum(delta),0) FROM point_logs WHERE user_id=? AND instr(label,?)>0 AND delta>0", c.uid, "[shield:"+order+"]").Scan(&n, &sum)
	if err != nil || n > 1 || sum != want {
		c.Fatalf("grant rows=%d delta=%d want=%d err=%v", n, sum, want, err)
	}
}

func TestLedgerPassCorrectedLossAndReplay(t *testing.T) {
	c := newSettlementCase(t)
	o := c.buyPass("pkg_day")
	c.place([]quant.Leg{{M: 5, Play: "spf"}}, "single", 50, true)
	c.confirm(5, [2]int{1, 0})
	c.assertGrant(o, 0)
	if !hasLedgerPrompt(c.user(), "priorityRenew_"+o) {
		t.Fatal("no initial positive close")
	}
	c.confirm(5, [2]int{0, 1})
	u := c.user()
	if u.Points != 10 || u.Wallet.PL != -100 || hasLedgerPrompt(u, "priorityRenew_"+o) || !hasLedgerPrompt(u, "priorityShield_"+o) {
		t.Fatalf("revised close: points=%d wallet=%+v", u.Points, u.Wallet)
	}
	c.exec("UPDATE users SET points=0 WHERE id=?", c.uid)
	c.confirm(5, [2]int{1, 0})
	if hasLedgerPrompt(c.user(), "priorityShield_"+o) {
		t.Fatal("obsolete grant prompt after correction")
	}
	c.confirm(5, [2]int{0, 1})
	if _, err := c.SettleUserMatches(c.ctx, c.uid, nil, false); err != nil {
		t.Fatal(err)
	}
	c.assertGrant(o, 10)
	if c.user().Points != 0 {
		t.Fatal("credited twice")
	}
}

func hasLedgerPrompt(u *service.UserState, k string) bool {
	for _, msg := range u.Inbox {
		if msg.Key == k {
			return true
		}
	}
	return false
}

func TestLedgerPassFinalCancellationAndRollback(t *testing.T) {
	c := newSettlementCase(t)
	o := c.buyPass("pkg_day")
	c.place([]quant.Leg{{M: 5, Play: "spf"}}, "single", 50, true)
	pid := c.place([]quant.Leg{{M: 6, Play: "spf"}}, "single", 50, true)
	c.confirm(5, [2]int{0, 1})
	c.assertGrant(o, 0)
	c.exec("CREATE TRIGGER stop_grant BEFORE INSERT ON point_logs WHEN NEW.delta>0 BEGIN SELECT RAISE(ABORT,'rollback test'); END")
	if _, _, _, err := c.DeletePlans(c.ctx, c.uid, []string{pid}); err == nil {
		t.Fatal("missing grant did not roll back cancellation")
	}
	if u := c.user(); u.Wallet.Held != 100 || u.Points != 0 || len(u.Plans) != 2 {
		t.Fatal("partial cancellation committed")
	}
	c.exec("DROP TRIGGER stop_grant")
	u, _, r, err := c.DeletePlans(c.ctx, c.uid, []string{pid})
	if err != nil || r != 100 || u.Points != 10 || u.Wallet.Held != 0 || u.Wallet.PL != -100 {
		t.Fatalf("cancel: %v refund %.2f", err, r)
	}
	c.assertGrant(o, 10)
}

func TestLedgerPassOwnershipAcrossPurchases(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		c := newSettlementCase(t)
		a := c.buyPass("pkg_day")
		c.place([]quant.Leg{{M: 5, Play: "spf"}}, "single", 50, true)
		b := c.buyPass("pkg_week")
		c.exec("UPDATE matches SET day=2,match_date=? WHERE id=6", service.BaseRelativeDays()[2].Date)
		c.place([]quant.Leg{{M: 6, Play: "spf"}}, "single", 50, true)
		if legacy {
			c.exec("UPDATE orders SET paid_at=100*seq WHERE user_id=?", c.uid)
			c.exec("UPDATE bets SET created_at=CASE WHEN pass_order_id=? THEN 110 ELSE 210 END,pass_order_id=NULL WHERE user_id=?", a, c.uid)
		} else {
			// Same-millisecond orders still have distinct ownership on new entries.
			c.exec("UPDATE orders SET paid_at=100 WHERE user_id=?", c.uid)
			c.exec("UPDATE bets SET created_at=100 WHERE user_id=?", c.uid)
		}
		c.confirm(6, [2]int{1, 0})
		c.confirm(5, [2]int{0, 1})
		c.assertGrant(a, 10)
		c.assertGrant(b, 0)
		c.exec("UPDATE users SET points=0 WHERE id=?", c.uid)
		c.confirm(6, [2]int{0, 1})
		c.assertGrant(a, 10)
		c.assertGrant(b, 30)
		if c.user().Points != 30 {
			t.Fatalf("wrong second award legacy=%t", legacy)
		}
	}
}

func TestLedgerUnexecutableAfterCorrection(t *testing.T) {
	c := newSettlementCase(t)
	c.exec("UPDATE matches SET odds_json=json_set(odds_json,'$.spf',json('[2,3,4]')) WHERE id=5")
	c.exec("UPDATE users SET initial_balance=100 WHERE id=?", c.uid)
	c.place([]quant.Leg{{M: 5, Play: "spf"}}, "single", 50, false)
	c.confirm(5, [2]int{1, 0})
	c.place([]quant.Leg{{M: 6, Play: "spf"}}, "single", 1, false)
	c.confirm(5, [2]int{0, 1})
	if w := c.user().Wallet; w.Net != 0 || w.Available != -2 {
		t.Fatalf("revision masked: %+v", w)
	}
	c.confirm(6, [2]int{0, 1})
	if w := c.user().Wallet; w.Net != -2 || w.Available != -2 || w.CurDD != 1.02 {
		t.Fatalf("negative wallet lost: %+v", w)
	}
	c.assertNotExecutable([]quant.Leg{{M: 7, Play: "spf"}})
}

func TestLedgerUnexecutableMinimumCost(t *testing.T) {
	c := newSettlementCase(t)
	c.exec("UPDATE users SET initial_balance=100 WHERE id=?", c.uid)
	c.place([]quant.Leg{{M: 5, Play: "spf"}}, "single", 49, false)
	c.assertNotExecutable([]quant.Leg{{M: 6, Play: "spf"}, {M: 7, Play: "spf"}})
}

func (c *settlementCase) assertNotExecutable(legs []quant.Leg) {
	c.Helper()
	if _, _, err := c.PlacePlan(c.ctx, c.uid, legs, []string{"single"}, 1, false); err == nil {
		c.Fatal("accepted unaffordable ticket")
	}
	ev, _, err := c.EvaluatePlan(c.ctx, c.uid, legs, []string{"single"}, 1)
	if err != nil {
		c.Fatal(err)
	}
	m := ev.Metrics
	if m.SuggestedMult != 0 || m.SuggestedStake != 0 || m.RiskLevel != "高风险" || !strings.Contains(ev.Diagnosis.Verdict, "不可执行") {
		c.Fatalf("unsafe recommendation: %+v %+v", m, ev.Diagnosis)
	}
}
