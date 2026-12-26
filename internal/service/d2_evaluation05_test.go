package service_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

func d2Provider(t *testing.T, c *settlementCase, before func(http.ResponseWriter) bool) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if before(w) {
			fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"verdict\":\"谨慎可行\",\"summary\":\"边路推进有利于主队争取机会。\"}"}}]}`)
		}
	}))
	t.Cleanup(srv.Close)
	cfg, err := c.GetSystemConfig(c.ctx)
	if err != nil {
		t.Fatal(err)
	}
	cfg.LLMEnabled, cfg.LLMProvider, cfg.LLMModel, cfg.LLMBaseURL, cfg.LLMAPIKey = true, "openai_compat", "fixture", srv.URL+"/v1", "fixture"
	if _, err := c.SaveSystemConfig(c.ctx, cfg); err != nil {
		t.Fatal(err)
	}
}

func TestD2C03Repeat(t *testing.T) {
	c := newSettlementCase(t)
	var calls atomic.Int32
	d2Provider(t, c, func(http.ResponseWriter) bool { calls.Add(1); return true })
	a, b := c.match(5), c.match(6)
	legs := []quant.Leg{{M: 5, Play: "rq", Hcap: &a.Hcap, SP: a.Odds.RQ[0], Mult: 2}, {M: 6, Play: "spf", SP: b.Odds.SPF[1], Opt: 1}}
	ps := []string{"single", "2x1"}
	first, u, err := c.EvaluatePlan(c.ctx, c.uid, legs, ps, 3)
	if err != nil || first.QuotaSource != "free" || u.EvalFreeRemaining != 0 {
		t.Fatalf("initial: %+v %v", first, err)
	}
	c.exec("UPDATE matches SET settled=1 WHERE id=5")
	repeat, _, err := c.EvaluatePlan(c.ctx, c.uid, []quant.Leg{legs[1], legs[0]}, []string{"2x1", "single"}, 3)
	if err != nil || repeat.ID != first.ID || !repeat.Reused || calls.Load() != 1 {
		t.Fatalf("repeat %+v %v", repeat, err)
	}
	c.exec("UPDATE matches SET settled=0 WHERE id=5")
	if _, _, err = c.EvaluatePlan(c.ctx, c.uid, legs, ps, 4); !errors.Is(err, service.ErrEvalQuotaExhausted) {
		t.Fatal(err)
	}
	other := ledgerUser(t, c.Engine, "13900009832")
	if _, err = c.GetPlanEvaluation(c.ctx, other.ID, first.ID); !errors.Is(err, service.ErrNotFound) {
		t.Fatal("foreign read", err)
	}
	c.exec("UPDATE users SET eval_credits=1 WHERE id=?", c.uid)
	paid, u, err := c.EvaluatePlan(c.ctx, c.uid, legs, ps, 4)
	if err != nil || paid.QuotaSource != "credit" || paid.ID == first.ID || u.EvalCredits != 0 {
		t.Fatal(paid, err)
	}
	again, _, err := c.EvaluatePlan(c.ctx, c.uid, legs, ps, 4)
	if err != nil || again.ID != paid.ID || calls.Load() != 2 {
		t.Fatal(again, err)
	}
	c.exec(`INSERT INTO plan_evaluations SELECT 'later'||value,user_id,match_date,legs_json,passes_json,5,stake,metrics_json,diagnosis_json,quota_source,provider,created_at+value FROM plan_evaluations,json_each('[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31]') WHERE plan_evaluations.id=?`, first.ID)
	state, _, err := c.ConfirmPlan(c.ctx, c.uid, legs, ps, 3, false, "earlier-evaluation")
	if err != nil || len(state.Plans) == 0 || state.Plans[0].EvaluationID != first.ID || state.Plans[0].EvaluationProvider != first.Provider {
		t.Fatal("older exact evaluation missing", err)
	}
	if ev, err := c.GetPlanEvaluation(c.ctx, c.uid, first.ID); err != nil || ev.ID != first.ID {
		t.Fatal(ev, err)
	}
	if err = c.Store.Tx(c.ctx, func(tx *sql.Tx) error {
		for _, field := range []string{"same", "owner", "pass", "sp", "handicap", "opt", "play", "mult", "multiple"} {
			uid, m, ls, p := c.uid, 3, append([]quant.Leg{}, legs...), ps
			switch field {
			case "owner":
				uid = other.ID
			case "pass":
				p = []string{"single"}
			case "sp":
				ls[0].SP += 0.01
			case "handicap":
				ls[0].Hcap = nil
			case "opt":
				ls[0].Opt++
			case "play":
				ls[0].Play = "spf"
			case "mult":
				ls[0].Mult++
			case "multiple":
				m = 2
			}
			got, err := c.FindPlanEvaluationTx(tx, uid, ls, p, m)
			if err != nil || (got != nil) != (field == "same") {
				return fmt.Errorf("%s: %v %v", field, got, err)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestD2C03Concurrent(t *testing.T) {
	c := newSettlementCase(t)
	start := make(chan struct{}, 2)
	release := make(chan struct{})
	d2Provider(t, c, func(http.ResponseWriter) bool { start <- struct{}{}; <-release; return true })
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	defer cancel()
	type result struct {
		ev  *service.PlanEvaluationRecord
		err error
	}
	out := make(chan result, 2)
	sp := c.match(5).Odds.SPF[0]
	for range 2 {
		go func() {
			ev, _, err := c.EvaluatePlan(ctx, c.uid, []quant.Leg{{M: 5, Play: "spf", SP: sp}}, []string{"single"}, 1)
			out <- result{ev, err}
		}()
	}
	for range 2 {
		select {
		case <-start:
		case r := <-out:
			close(release)
			t.Fatal(r.err)
		case <-ctx.Done():
			close(release)
			t.Fatal(ctx.Err())
		}
	}
	close(release)
	a, b := <-out, <-out
	rows, err := c.ListPlanEvaluations(c.ctx, c.uid, 30)
	if a.err != nil || b.err != nil || a.ev.ID != b.ev.ID || a.ev.Reused == b.ev.Reused || err != nil || len(rows) != 1 || c.user().EvalFreeUsed != 1 {
		t.Fatal(a, b, err, len(rows))
	}
}

func TestD2C03Recheck(t *testing.T) {
	for _, tc := range []struct{ name, sql string }{
		{"quote", `UPDATE matches SET odds_json=json_set(odds_json,'$.spf[0]',3.01) WHERE id=20`},
		{"paused", `UPDATE matches SET meta_json=json_set(meta_json,'$.saleFact.status','paused') WHERE id=20`},
		{"single", `UPDATE matches SET meta_json=json_set(meta_json,'$.singlePlays.spf',json('false')) WHERE id=20`},
		{"permission", `UPDATE membership_tiers SET perms_json=json_set(perms_json,'$.canUsePlanEvaluate',json('false'))`},
		{"insert", `CREATE TRIGGER reject_d2 BEFORE INSERT ON plan_evaluations BEGIN SELECT RAISE(ABORT,'fixture'); END`},
		{"fallback", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newSettlementCase(t)
			future := time.Now().In(time.FixedZone("CST", 28800)).AddDate(0, 0, 2)
			c.exec("UPDATE matches SET id=20,match_date=?,ko=?,meta_json=? WHERE id=5", future.Format(time.DateOnly), future.Format("01-02 15:04"), activeMarket(t, `{"singlePlays":{"spf":true},"passPlays":{"spf":true}}`))
			var called atomic.Bool
			d2Provider(t, c, func(w http.ResponseWriter) bool {
				called.Store(true)
				if tc.sql == "" {
					http.Error(w, "fixture", 500)
					return false
				}
				if _, err := c.Store.DB.Exec(tc.sql); err != nil {
					t.Error(err)
				}
				return true
			})
			ev, _, err := c.EvaluatePlan(c.ctx, c.uid, []quant.Leg{{M: 20, Play: "spf", SP: c.match(20).Odds.SPF[0]}}, []string{"single"}, 1)
			hist, listErr := c.ListPlanEvaluations(c.ctx, c.uid, 30)
			if !called.Load() || listErr != nil || c.user().EvalFreeUsed != 0 {
				t.Fatal(called.Load(), err, listErr)
			}
			if tc.sql == "" {
				if err != nil || ev.Provider != "quant" || ev.QuotaSource != "none" || len(hist) != 1 {
					t.Fatal(ev, err)
				}
			} else if err == nil || len(hist) != 0 {
				t.Fatal(ev, err, len(hist))
			}
		})
	}
}

func TestD2C04DeleteRecheck(t *testing.T) {
	c := newSettlementCase(t)
	a := c.place([]quant.Leg{{M: 5, Play: "spf"}}, "single", 2, false)
	b := c.place([]quant.Leg{{M: 6, Play: "spf"}}, "single", 3, false)
	c.confirm(6, [2]int{0, 1})
	for i := range 2 {
		u, n, refund, err := c.DeletePlans(c.ctx, c.uid, []string{a, a, b})
		if err != nil || n != 2*(1-i) || refund != float64(4*(1-i)) || len(u.Plans) != 0 {
			t.Fatal(n, refund, err)
		}
	}
	c.confirm(6, [2]int{2, 1})
	after := c.user()
	if len(after.Plans) != 0 || after.Wallet.Done != 1 || after.Wallet.Held != 0 || after.Wallet.Net <= after.Initial {
		t.Fatal(after.Wallet)
	}
}

func TestD2C05MixedSavedAndSettled(t *testing.T) {
	c := newSettlementCase(t)
	c.exec(`UPDATE matches SET odds_json=json_set(odds_json,'$.spf',json('[2,3.2,3.5]')) WHERE id IN (5,6)`)
	legs := []quant.Leg{{M: 5, Play: "spf", SP: 2, Mult: 10}, {M: 5, Play: "spf", Opt: 1, SP: 3.2, Mult: 1}, {M: 6, Play: "spf", SP: 2, Mult: 1}}
	passes := []string{"single", "2x1"}
	ev, _, err := c.EvaluatePlan(c.ctx, c.uid, legs, passes, 1)
	if err != nil || ev.Stake != 28 || ev.Metrics.NoteCount != 5 || ev.Metrics.MaxPrize != 52 {
		t.Fatal(ev, err)
	}
	u, b, err := c.PlacePlan(c.ctx, c.uid, legs, passes, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if b.Count != 5 || b.Stake != 28 || b.MaxPrize != 52 || u.Wallet.Held != 28 || len(u.Plans) != 1 {
		t.Fatal(b, u.Wallet)
	}
	p := u.Plans[0]
	if p.BetID != b.ID || p.At != b.At || p.Multiple != 1 || p.Stake != 28 || p.Count != 5 || p.MaxPrize != 52 {
		t.Fatal(p)
	}
	for i, l := range p.Legs {
		if l.SP != legs[i].SP || l.Mult != legs[i].Mult || l.Opt != legs[i].Opt || l.M != legs[i].M || l.Play != legs[i].Play {
			t.Fatal(l)
		}
	}
	c.exec(`UPDATE matches SET odds_json=json_set(odds_json,'$.spf[0]',3.99) WHERE id IN (5,6)`)
	c.confirm(5, [2]int{1, 0})
	c.confirm(6, [2]int{2, 1})
	u = c.user()
	if u.Bets[0].Payout != 52 || u.Wallet.PL != 24 || u.Wallet.Held != 0 {
		t.Fatal(u.Bets, u.Wallet)
	}
	c.confirm(5, [2]int{1, 1})
	u = c.user()
	if u.Bets[0].Payout != 23.2 || u.Wallet.PL != -4.8 || u.Plans[0].Legs[0].SP != 2 {
		t.Fatal(u.Bets, u.Wallet)
	}
}

func TestD2C03FreeExhaustedDuringGeneration(t *testing.T) {
	c := newSettlementCase(t)
	c.exec(`UPDATE users SET eval_credits=3 WHERE id=?`, c.uid)
	d2Provider(t, c, func(http.ResponseWriter) bool {
		if _, err := c.Store.DB.Exec(`UPDATE users SET eval_free_used_date=?,eval_free_used_count=1 WHERE id=?`, service.BaseRelativeDays()[1].Date, c.uid); err != nil {
			t.Error(err)
		}
		return true
	})
	_, _, err := c.EvaluatePlan(c.ctx, c.uid, []quant.Leg{{M: 5, Play: "spf", SP: c.match(5).Odds.SPF[0]}}, []string{"single"}, 1)
	hist, listErr := c.ListPlanEvaluations(c.ctx, c.uid, 30)
	if !errors.Is(err, service.ErrBadRequest) || listErr != nil || len(hist) != 0 || c.user().EvalCredits != 3 {
		t.Fatal(err, listErr, hist)
	}
}
