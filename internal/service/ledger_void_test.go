package service_test

import (
	"strings"
	"testing"
	"time"

	"pitchlab/internal/quant"
)

func (c *settlementCase) void(id int) {
	c.Helper()
	if err := c.ConfirmMatchVoid(c.ctx, id); err != nil {
		c.Fatal(err)
	}
}

func TestLedgerPostponementUsesRevisedKickoff(t *testing.T) {
	c := newSettlementCase(t)
	today := time.Now().In(time.FixedZone("CST", 8*3600))
	next := today.AddDate(0, 0, 1)
	c.exec(`UPDATE matches SET id=20,match_date=?,ko=?,meta_json=? WHERE id=5`, today.Format(time.DateOnly), next.Format("01-02 15:04"), activeMarket(t, `{"singlePlays":{"spf":true}}`))
	id := c.place([]quant.Leg{{M: 20, Play: "spf", SP: c.match(20).Odds.SPF[0]}}, "single", 50, false)
	// The original kickoff has elapsed. A pending postponement is not a void.
	c.exec(`UPDATE matches SET ko=?,meta_json=json_set(meta_json,'$.liveStatus','延期','$.saleOpen',json('false')) WHERE id=20`, today.Add(-time.Hour).Format("01-02 15:04"))
	u, err := c.SettleUserMatches(c.ctx, c.uid, []int{20}, false)
	if err != nil || u.Wallet.Held != 100 || u.Wallet.Done != 0 || c.match(20).Voided {
		t.Fatal("postponement released or settled an active ticket")
	}
	c.exec(`UPDATE matches SET ko=?, match_date=?,meta_json=json_remove(meta_json,'$.liveStatus') WHERE id=20`, next.AddDate(0, 0, 2).Format("01-02 15:04"), next.AddDate(0, 0, 2).Format(time.DateOnly))
	u, n, refund, err := c.DeletePlans(c.ctx, c.uid, []string{id})
	if err != nil || n != 1 || refund != 100 || u.Wallet.Available != 10000 || u.Wallet.Done != 0 || u.Wallet.PL != 0 {
		t.Fatalf("revised kickoff: %v n=%d refund=%.2f", err, n, refund)
	}
}

func TestLedgerVoidSingleAndRejectZeroScore(t *testing.T) {
	c := newSettlementCase(t)
	pid := c.place([]quant.Leg{{M: 5, Play: "spf", Opt: 1}, {M: 5, Play: "hafu", Opt: 4}}, "single", 25, false)
	c.exec(`UPDATE matches SET meta_json=json_set(meta_json,'$.liveStatus','比赛中','$.liveScore',json('[0,0]')) WHERE id=5`)
	c.void(5)
	before := c.user()
	if before.Wallet.Held != 0 || before.Wallet.Available != 10000 || before.Wallet.PL != 0 || before.Wallet.Done != 0 || before.Bets[0].Status != "cancelled" {
		t.Fatalf("void booked a score: %+v", before.Wallet)
	}
	c.void(5)
	zero := [2]int{}
	if err := c.ApplyAutoResult(c.ctx, 5, zero, &zero); err != nil {
		t.Fatal(err)
	}
	if err := c.CalibrateMatchResult(c.ctx, 5, zero, zero); err == nil {
		t.Fatal("void accepted a regular score")
	}
	after, err := c.SettleUserMatches(c.ctx, c.uid, []int{5}, false)
	if err != nil || after.Wallet != before.Wallet || len(after.Events) != len(before.Events) {
		t.Fatal("void applied more than once")
	}
	m := c.match(5)
	if !m.Voided || m.ResultCalibrated || m.HTKnown || strings.Contains(string(m.Meta), "liveScore") {
		t.Fatal("cancelled match classified as scored")
	}
	if _, _, refund, err := c.DeletePlans(c.ctx, c.uid, []string{pid}); err != nil || refund != 0 {
		t.Fatal("duplicate refund")
	}
}

func TestLedgerVoidMixedPreservesStartedRisk(t *testing.T) {
	c := newSettlementCase(t)
	now := time.Now().In(time.FixedZone("CST", 8*3600))
	c.exec(`UPDATE matches SET id=20,match_date=?,ko=?,meta_json=? WHERE id=6`, now.Format(time.DateOnly), now.Add(time.Hour).Format("01-02 15:04"), activeMarket(t, `{"passPlays":{"spf":true}}`))
	pid := c.place([]quant.Leg{{M: 5, Play: "spf", Opt: 1}, {M: 20, Play: "spf", SP: c.match(20).Odds.SPF[0]}}, "2x1", 50, false)
	c.exec("UPDATE matches SET ko=? WHERE id=20", now.Add(-time.Hour).Format("01-02 15:04"))
	c.void(5)
	assertReview := func() {
		t.Helper()
		u := c.user()
		if len(u.Bets) != 1 || u.Bets[0].Status != "pending" || !strings.Contains(u.Bets[0].ReviewReason, "等待其余场次") || u.Wallet.Held != 100 || u.Wallet.Available != 9900 || u.Wallet.Done != 0 || u.Wallet.PL != 0 {
			t.Fatalf("mixed void lost exposure: %+v", u.Wallet)
		}
	}
	assertReview()
	if _, _, r, err := c.DeletePlans(c.ctx, c.uid, []string{pid}); err != nil || r != 0 {
		t.Fatal("mixed void accepted refund after kickoff")
	}
	c.confirm(20, [2]int{0, 1})
	if _, err := c.SettleUserMatches(c.ctx, c.uid, []int{5, 20}, false); err != nil {
		t.Fatal(err)
	}
	if w := c.user().Wallet; w.Held != 0 || w.PL != -100 || w.Done != 1 {
		t.Fatalf("remaining leg lost: %+v", w)
	}
	c.exec("UPDATE matches SET odds_json=json_set(odds_json,'$.spf[0]',99),meta_json='{}' WHERE id=20")
	c.confirm(20, [2]int{1, 0})
	b := c.user().Bets[0]
	if b.Status != "won" || b.Payout != quant.FixedPrize(100, b.Legs[1].SP) {
		t.Fatalf("void must retain the original quote: %+v", b)
	}
}

func TestLedgerVoidReversesPriorScore(t *testing.T) {
	c := newSettlementCase(t)
	order := c.buyPass("pkg_day")
	c.place([]quant.Leg{{M: 5, Play: "spf", Opt: 1}}, "single", 50, true)
	c.place([]quant.Leg{{M: 5, Play: "spf", Opt: 1}, {M: 6, Play: "spf"}}, "2x1", 50, false)
	c.confirm(5, [2]int{})
	c.confirm(6, [2]int{1, 0})
	if w := c.user().Wallet; w.Hits != 2 {
		t.Fatal("actual 0:0 not scored")
	}
	if !hasLedgerPrompt(c.user(), "priorityRenew_"+order) {
		t.Fatal("expected positive close before void")
	}
	c.void(5)
	if hasLedgerPrompt(c.user(), "priorityRenew_"+order) {
		t.Fatal("void left an obsolete profit notification")
	}
	c.assertGrant(order, 0)
	if w := c.user().Wallet; w.Done != 1 || w.PL <= 0 || w.Held != 0 || w.Available != 10000+w.PL {
		t.Fatalf("score reversal: %+v", w)
	}
	c.void(6)
	if w := c.user().Wallet; w.Done != 0 || w.PL != 0 || w.Held != 0 || w.Available != 10000 {
		t.Fatalf("all void: %+v", w)
	}
}

func TestMixedSinglesRefundAndEvenSettlement(t *testing.T) {
	c := newSettlementCase(t)
	c.exec("UPDATE matches SET odds_json=json_set(odds_json,'$.spf[0]',2) WHERE id=6")
	c.place([]quant.Leg{{M: 5, Play: "spf", Mult: 4}, {M: 6, Play: "spf", Opt: 0, Mult: 2}, {M: 6, Play: "spf", Opt: 1, Mult: 2}}, "single", 1, false)
	c.void(5)
	c.confirm(6, [2]int{1, 0})
	b := c.user().Bets[0]
	if b.Payout != 16 || b.Status != "even" {
		t.Fatalf("expected 8 refunded + 8 paid, got %+v", b)
	}
	c.confirm(6, [2]int{0, 1})
	b = c.user().Bets[0]
	if b.Payout != 8 || b.Status != "lost" {
		t.Fatalf("refund should survive correction %+v", b)
	}
}
