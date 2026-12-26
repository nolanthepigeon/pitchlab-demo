package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

type settlementCase struct {
	*testing.T
	*service.Engine
	ctx context.Context
	uid string
}

func newSettlementCase(t *testing.T) *settlementCase {
	t.Helper()
	e, _ := newTestEngine(t)
	u := ledgerUser(t, e, "13900009001")
	c := &settlementCase{t, e, t.Context(), u.ID}
	c.exec("UPDATE matches SET result_calibrated=0, settled=0 WHERE id IN (5,6)")
	return c
}

func (c *settlementCase) exec(query string, args ...any) {
	c.Helper()
	if _, err := c.Store.DB.ExecContext(c.ctx, query, args...); err != nil {
		c.Fatal(err)
	}
}

func (c *settlementCase) user() *service.UserState {
	c.Helper()
	u, err := c.GetUserState(c.ctx, c.uid)
	if err != nil {
		c.Fatal(err)
	}
	return u
}

func (c *settlementCase) match(id int) service.MatchRecord {
	c.Helper()
	ms, err := c.ListMatches(c.ctx)
	if err != nil {
		c.Fatal(err)
	}
	for _, m := range ms {
		if m.ID == id {
			return m
		}
	}
	c.Fatalf("missing fixture %d", id)
	return service.MatchRecord{}
}

func (c *settlementCase) place(legs []quant.Leg, pass string, multiple int, priority bool) string {
	c.Helper()
	u, _, err := c.PlacePlan(c.ctx, c.uid, legs, []string{pass}, multiple, priority)
	if err != nil {
		c.Fatal(err)
	}
	return u.Plans[0].ID
}

func (c *settlementCase) confirm(id int, ft [2]int) {
	c.Helper()
	if err := c.CalibrateMatchResult(c.ctx, id, ft, [2]int{}); err != nil {
		c.Fatal(err)
	}
}

func TestLedgerAutoResultHalfAndManualPrecedence(t *testing.T) {
	c := newSettlementCase(t)
	c.exec("UPDATE matches SET meta_json=json_set(meta_json,'$.saleOpen',json('true'),'$.source','testFeed') WHERE id=5")
	c.place([]quant.Leg{{M: 5, Play: "spf", Opt: 0}}, "single", 50, false)
	c.place([]quant.Leg{{M: 5, Play: "hafu", Opt: 0}}, "single", 10, false)
	c.place([]quant.Leg{{M: 5, Play: "hafu", Opt: 0}, {M: 6, Play: "spf", Opt: 0}}, "2x1", 10, false)
	c.confirm(6, [2]int{1, 0})
	c.exec("UPDATE matches SET meta_json=json_set(meta_json,'$.liveStatus','比赛中','$.liveScore',json('[1,0]')) WHERE id=5")
	ft, ht := [2]int{2, 0}, [2]int{1, 0}
	if err := c.ApplyAutoResult(c.ctx, 5, [2]int{-1, 0}, nil); err == nil {
		t.Fatal("negative score accepted")
	}
	if err := c.ApplyAutoResult(c.ctx, 5, ft, nil); err != nil {
		t.Fatal(err)
	}
	m := c.match(5)
	var meta map[string]any
	if err := json.Unmarshal(m.Meta, &meta); err != nil {
		t.Fatal(err)
	}
	_, liveScore := meta["liveScore"]
	_, liveStatus := meta["liveStatus"]
	if !m.Settled || m.HTKnown || m.FT != ft || meta["htKnown"] != false || liveScore || liveStatus ||
		meta["saleOpen"] != false || meta["source"] != "testFeed" {
		t.Fatal("final score must close sales, remove live state and preserve unrelated metadata")
	}
	u, err := c.SettleUserMatches(c.ctx, c.uid, []int{5, 6}, false)
	if err != nil || u.Wallet.Done != 1 || u.Wallet.Held != 40 || u.Bets[0].Status != "won" {
		t.Fatalf("partial settlement: %v %+v", err, u.Wallet)
	}
	if err := c.ApplyAutoResult(c.ctx, 5, [2]int{1, 1}, &ht); err != nil {
		t.Fatal(err)
	}
	if c.match(5).HTKnown {
		t.Fatal("half attached to conflicting full time")
	}
	ch := make(chan error, 4)
	for _, h := range []*[2]int{&ht, nil, &ht, nil} {
		go func() { ch <- c.ApplyAutoResult(c.ctx, 5, ft, h) }()
	}
	for range 4 {
		if err := <-ch; err != nil {
			t.Fatal(err)
		}
	}
	u = c.user()
	m = c.match(5)
	if !m.HTKnown || m.HT != ht || u.Wallet.Hits != 3 || u.Wallet.Held != 0 || u.Wallet.Done != 3 {
		t.Fatalf("half not completed: %+v", u.Wallet)
	}
	old := u.Bets[1].SettledAt
	c.confirm(5, ft)
	if err := c.ApplyAutoResult(c.ctx, 5, [2]int{1, 1}, &ht); err != nil {
		t.Fatal(err)
	}
	if err := c.ApplyAutoResult(c.ctx, 5, ft, &ht); err != nil {
		t.Fatal(err)
	}
	m = c.match(5)
	u = c.user()
	if !m.HTKnown || m.HT != [2]int{} || m.FT != ft || u.Wallet.Hits != 1 || u.Bets[1].SettledAt != old || u.Wallet.Done != 3 {
		t.Fatalf("manual result overwritten: %+v", u.Wallet)
	}
}

func TestLedgerKnownZeroAndReplay(t *testing.T) {
	c := newSettlementCase(t)
	c.place([]quant.Leg{{M: 5, Play: "hafu", Opt: 4}}, "single", 1, false)
	zero := [2]int{}
	if err := c.ApplyAutoResult(c.ctx, 5, zero, &zero); err != nil {
		t.Fatal(err)
	}
	c.exec("UPDATE matches SET updated_at=123 WHERE id=5")
	for _, h := range []*[2]int{nil, &zero} {
		if err := c.ApplyAutoResult(c.ctx, 5, zero, h); err != nil {
			t.Fatal(err)
		}
	}
	var ts int64
	if err := c.Store.DB.QueryRow("SELECT updated_at FROM matches WHERE id=5").Scan(&ts); err != nil {
		t.Fatal(err)
	}
	if ts != 123 || c.user().Wallet.Hits != 1 || !c.match(5).HTKnown {
		t.Fatal("real 0:0 or idempotence failed")
	}
}

func TestLedgerPartialParlayDeletionPreservesExposure(t *testing.T) {
	c := newSettlementCase(t)
	pid := c.place([]quant.Leg{{M: 5, Play: "spf"}, {M: 6, Play: "spf"}}, "2x1", 50, false)
	c.confirm(5, [2]int{0, 1})
	u, n, r, err := c.DeletePlans(c.ctx, c.uid, []string{pid, pid})
	if err != nil || n != 1 || r != 0 || len(u.Plans) != 0 || u.Wallet.Held != 100 || u.Wallet.Available != 9900 {
		t.Fatalf("partial delete %v %d %.2f %+v", err, n, r, u.Wallet)
	}
	c.confirm(6, [2]int{1, 0})
	if w := c.user().Wallet; w.Done != 1 || w.PL != -100 || w.Held != 0 {
		t.Fatalf("hidden bet not settled: %+v", w)
	}
	c.confirm(5, [2]int{1, 0})
	if w := c.user().Wallet; w.Done != 1 || w.PL <= 0 {
		t.Fatalf("hidden bet correction: %+v", w)
	}
}

func TestLedgerRecoverOriginalLineOrReview(t *testing.T) {
	c := newSettlementCase(t)
	c.exec("UPDATE matches SET hcap=-1 WHERE id=5")
	for range 2 {
		c.place([]quant.Leg{{M: 5, Play: "rq", Opt: 1}}, "single", 50, false)
	}
	c.place([]quant.Leg{{M: 5, Play: "spf", Opt: 0}}, "single", 1, false)
	u := c.user()
	c.exec("UPDATE bets SET legs_json=json_remove(legs_json,'$[0].hcap') WHERE user_id=?", c.uid)
	c.exec("UPDATE plans SET legs_json=json_remove(legs_json,'$[0].hcap') WHERE bet_id=?", u.Bets[1].ID)
	c.exec("UPDATE plans SET deleted=1 WHERE bet_id=?", u.Bets[0].ID)
	c.exec("UPDATE matches SET hcap=-2 WHERE id=5")
	for _, ft := range [][2]int{{1, 0}, {2, 0}, {1, 0}} {
		c.confirm(5, ft)
	}
	u, err := c.SettleUserMatches(c.ctx, c.uid, []int{5}, false)
	if err != nil {
		t.Fatal(err)
	}
	a, b := u.Bets[0], u.Bets[1]
	if a.Legs[0].Hcap == nil || *a.Legs[0].Hcap != -1 || a.Payout != a.MaxPrize || b.Status != "pending" || b.ReviewReason == "" || u.Wallet.Held != 100 || u.Wallet.Hits != 2 {
		t.Fatalf("legacy line review %+v %+v", a, b)
	}
}

func TestLedgerLiveSaleAndCancellationWithDemoEnabled(t *testing.T) {
	c := newSettlementCase(t)
	future := time.Now().In(time.FixedZone("CST", 8*3600)).AddDate(0, 0, 2)
	meta := activeMarket(t, `{"singlePlays":{"spf":true}}`)
	c.exec("UPDATE matches SET id=20,match_date=?,ko=?,meta_json=? WHERE id=5", future.Format(time.DateOnly), future.Format("01-02 15:04"), meta)
	legs := []quant.Leg{{M: 20, Play: "spf", SP: c.match(20).Odds.SPF[0]}}
	for _, closed := range []string{
		`{"saleOpen":false,"singlePlays":{"spf":true}}`,
		fmt.Sprintf(`{"saleEnd":%q,"singlePlays":{"spf":true}}`, time.Now().Add(-time.Minute).Format(time.RFC3339)),
		`{"salePlays":{"spf":false},"singlePlays":{"spf":true}}`,
		`{"singlePlays":{"spf":false}}`,
	} {
		c.exec("UPDATE matches SET meta_json=? WHERE id=20", closed)
		if _, _, err := c.PlacePlan(c.ctx, c.uid, legs, []string{"single"}, 1, false); err == nil {
			t.Fatalf("closed market %s", closed)
		}
		if _, _, err := c.EvaluatePlan(c.ctx, c.uid, legs, []string{"single"}, 1); err == nil {
			t.Fatalf("evaluated closed market %s", closed)
		}
	}
	if u := c.user(); u.EvalFreeUsed != 0 || u.Wallet.Held != 0 {
		t.Fatal("closed market deducted quota or held funds")
	}
	c.exec("UPDATE matches SET meta_json=? WHERE id=20", meta)
	pid := c.place(legs, "single", 50, false)
	a := c.user().Bets[0].Legs[0]
	if a.Quoted == nil || !*a.Quoted {
		t.Fatal("quote source missing")
	}
	// A reschedule keeps the same fixture and the new pre-kickoff cancellation window.
	c.exec("UPDATE matches SET ko=? WHERE id=20", future.AddDate(0, 0, 1).Format("01-02 15:04"))
	if _, _, r, err := c.DeletePlans(c.ctx, c.uid, []string{pid}); err != nil || r != 100 {
		t.Fatalf("postponed: %.2f %v", r, err)
	}
	pid = c.place(legs, "single", 50, false)
	c.exec("UPDATE matches SET ko=? WHERE id=20", future.AddDate(0, 0, -3).Format("01-02 15:04"))
	if _, _, err := c.PlacePlan(c.ctx, c.uid, legs, []string{"single"}, 1, false); err == nil {
		t.Fatal("live kickoff bypassed by demo flag")
	}
	if u, _, r, err := c.DeletePlans(c.ctx, c.uid, []string{pid}); err != nil || r != 0 || u.Wallet.Held != 100 {
		t.Fatalf("started: %.2f %v", r, err)
	}
}

func TestPassRightsForPlacementAndEvaluation(t *testing.T) {
	c := newSettlementCase(t)
	future := time.Now().In(time.FixedZone("CST", 8*3600)).AddDate(0, 0, 2)
	both := activeMarket(t, `{"singlePlays":{"spf":true},"passPlays":{"spf":true}}`)
	for _, id := range []int{5, 6} {
		c.exec("UPDATE matches SET id=?,match_date=?,ko=?,meta_json=? WHERE id=?", id+15, future.Format(time.DateOnly), future.Format("01-02 15:04"), both, id)
	}
	legs := []quant.Leg{{M: 20, Play: "spf", SP: c.match(20).Odds.SPF[0]}, {M: 21, Play: "spf", SP: c.match(21).Odds.SPF[0]}}
	for _, meta := range []string{
		`{"singlePlays":{"spf":true},"passPlays":{"spf":false,"rq":true}}`,
		`{"singlePlays":{"spf":true}}`,
		`{"passPlays":{"spf":true},"salePlays":{"spf":false}}`,
	} {
		c.exec("UPDATE matches SET meta_json=? WHERE id=21", meta)
		for _, ps := range [][]string{{"2x1"}, {"single", "2x1"}, {"2x1", "single"}} {
			if _, _, err := c.PlacePlan(c.ctx, c.uid, legs, ps, 1, false); err == nil {
				t.Fatalf("placed unavailable pass %v", ps)
			}
			if _, _, err := c.EvaluatePlan(c.ctx, c.uid, legs, ps, 1); err == nil {
				t.Fatalf("evaluated unavailable pass %v", ps)
			}
		}
	}
	if u := c.user(); u.Wallet.Held != 0 || u.EvalFreeUsed != 0 {
		t.Fatal("invalid pass changed account")
	}
	c.exec("UPDATE matches SET meta_json=? WHERE id in (20,21)", activeMarket(t, `{"passPlays":{"spf":true},"singlePlays":{"spf":false}}`))
	if _, _, err := c.PlacePlan(c.ctx, c.uid, legs, []string{"single", "2x1"}, 1, false); err == nil {
		t.Fatal("accepted single in combined ticket")
	}
	c.place(legs, "2x1", 1, false)
	c.exec("UPDATE matches SET meta_json=? WHERE id in (20,21)", both)
	if _, b, err := c.PlacePlan(c.ctx, c.uid, legs, []string{"single", "2x1"}, 1, false); err != nil || b.Stake != 6 {
		t.Fatalf("both modes: %v %v", b, err)
	}
}

func TestLiveTicketRequiresQuotedLineAndCurrentOdds(t *testing.T) {
	c := newSettlementCase(t)
	future := time.Now().In(time.FixedZone("CST", 8*3600)).AddDate(0, 0, 2)
	c.exec("UPDATE matches SET id=20, match_date=?, ko=?, hcap=-1, meta_json=? WHERE id=5", future.Format(time.DateOnly), future.Format("01-02 15:04"), activeMarket(t, `{"singlePlays":{"rq":true}}`))
	line := -1
	leg := quant.Leg{M: 20, Play: "rq", SP: c.match(20).Odds.RQ[0], Hcap: &line}
	reject := func(l quant.Leg, n int) {
		t.Helper()
		if _, _, err := c.PlacePlan(c.ctx, c.uid, []quant.Leg{l}, []string{"single"}, n, false); err == nil {
			t.Fatalf("accepted %+v x%d", l, n)
		}
		if _, _, err := c.EvaluatePlan(c.ctx, c.uid, []quant.Leg{l}, []string{"single"}, n); err == nil {
			t.Fatal("evaluated invalid ticket")
		}
	}
	reject(leg, 51)
	missing := leg
	missing.Hcap = nil
	reject(missing, 1)
	stale := leg
	stale.SP += 0.01
	reject(stale, 1)
	stale.SP = 0
	reject(stale, 1)
	c.place([]quant.Leg{leg}, "single", 50, false)
	c.exec("UPDATE matches SET hcap=-2 WHERE id=20")
	reject(leg, 1)
	c.exec("UPDATE matches SET meta_json='{}' WHERE id=20")
	c.confirm(20, [2]int{2, 0})
	u := c.user()
	if len(u.Bets) != 1 || u.Bets[0].Status != "won" || u.Bets[0].Payout != quant.FixedPrize(100, leg.SP) || u.EvalFreeUsed != 0 {
		t.Fatalf("reinterpreted original ticket: %+v", u.Bets)
	}
}

func TestLedgerStoredRoundingSurvivesRepricingAndCorrection(t *testing.T) {
	c := newSettlementCase(t)
	c.exec("UPDATE matches SET odds_json=json_set(odds_json,'$.spf[0]', CASE id WHEN 5 THEN 1.01 ELSE 1.25 END) WHERE id IN (5,6)")
	legs := []quant.Leg{{M: 5, Play: "spf"}, {M: 6, Play: "spf"}}
	c.place(legs, "2x1", 5, false)
	old := c.user().Bets[0]
	// Previously saved plans have no pricing flag and used stake * product.
	c.exec("UPDATE bets SET legs_json=json_remove(legs_json,'$[0].perUnitPrize','$[1].perUnitPrize'),max_prize=12.63 WHERE id=?", old.ID)
	c.exec("UPDATE plans SET legs_json=json_remove(legs_json,'$[0].perUnitPrize','$[1].perUnitPrize'),max_prize=12.63 WHERE bet_id=?", old.ID)
	c.place(legs, "2x1", 5, false)
	u := c.user()
	if u.Bets[0].Legs[0].PerUnitPrize || !u.Bets[1].Legs[0].PerUnitPrize || !u.Plans[0].Legs[0].PerUnitPrize || u.Bets[1].MaxPrize != 12.60 {
		t.Fatalf("booking rule missing or ambiguous: %+v", u.Bets)
	}
	c.exec("UPDATE matches SET odds_json=json_set(odds_json,'$.spf[0]',9),meta_json='{}' WHERE id IN (5,6)")
	c.confirm(5, [2]int{1, 0})
	for _, a := range []int{1, 0, 1} {
		c.confirm(6, [2]int{a, 0})
		u = c.user()
		if u.Bets[0].Payout != 12.63*float64(a) || u.Bets[1].Payout != 12.60*float64(a) || u.Bets[0].MaxPrize != 12.63 || u.Bets[1].MaxPrize != 12.60 {
			t.Fatalf("corrected %d: record changed %+v", a, u.Bets)
		}
	}
}

func TestLedgerTicketCapThroughSettlement(t *testing.T) {
	c := newSettlementCase(t)
	// Synthetic quote deliberately above the two-match ceiling.
	c.exec("UPDATE matches SET odds_json=json_set(odds_json,'$.crs[0]',1000) WHERE id IN (5,6)")
	var legs []quant.Leg
	for id, n := range map[int]int{5: 6, 6: 10} {
		for i := range n {
			legs = append(legs, quant.Leg{M: id, Play: "crs", Opt: i})
		}
	}
	ps := []string{"2x1"}
	tooMany := append(legs, quant.Leg{M: 5, Play: "crs", Opt: 6})
	if _, _, err := c.PlacePlan(c.ctx, c.uid, tooMany, ps, 50, false); err == nil {
		t.Fatal("accepted 7000 yuan")
	}
	if _, _, err := c.PlacePlan(c.ctx, c.uid, legs, ps, 51, false); err == nil {
		t.Fatal("accepted 51x")
	}
	if u := c.user(); len(u.Bets) != 0 || u.Wallet.Held != 0 {
		t.Fatal("invalid ticket reserved money")
	}
	u, b, err := c.PlacePlan(c.ctx, c.uid, legs, ps, 50, false)
	if err != nil {
		t.Fatal(err)
	}
	if b.Count != 60 || b.Stake != 6000 || b.MaxPrize != 10000000 || u.Wallet.Held != 6000 || u.Plans[0].MaxPrize != b.MaxPrize {
		t.Fatalf("ledger quote: %+v", b)
	}
	c.confirm(5, [2]int{1, 0})
	c.confirm(6, [2]int{1, 0})
	u = c.user()
	if u.Bets[0].Payout != b.MaxPrize || u.Wallet.PL != 9994000 || u.Wallet.Held != 0 {
		t.Fatalf("capped payout: %+v", u.Wallet)
	}
}
