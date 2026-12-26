package quant

import (
	"math"
	"slices"
	"testing"
)

func TestDailyConditionalCash(t *testing.T) {
	m := MatchModel{Model: ModelProbs{SPF: PowerDeVig([3]float64{1.24, 5, 7.50})}}
	legs := []Leg{{M: 1, Play: "spf", SP: 1.24}, {M: 1, Play: "spf", SP: 7.50, Opt: 2}}
	eval := func() DailyPlan {
		return EvaluateDaily(legs, []string{"single"}, 1, map[int]MatchModel{1: m})
	}
	p := eval()
	a, b, c := m.Model.SPF[0], m.Model.SPF[1], m.Model.SPF[2]
	checkDaily(t, p, a+c, c, 0, a+b, 4, c*11-a*1.52-b*4)
	if p.MedianGain != 11 || p.MedianLoss != 1.52 || math.Abs(p.PartialLoss-a) > 1e-14 ||
		math.Abs(p.PeakGainShare-1) > 1e-14 || math.Abs(p.FullLoss-b) > 1e-14 {
		t.Fatal(p)
	}
	t.Logf("1.24+7.50 g=%.6f d=%.6f partial=%.6f full=%.6f medians=+%.2f/-%.2f", p.Profit*p.AvgGain/p.Stake, p.Loss*p.AvgLoss/p.Stake, p.PartialLoss, p.FullLoss, p.MedianGain, p.MedianLoss)
	// Fix the ticket and model. Only one quote changes.
	m.Model.SPF = [3]float64{.5, .25, .25}
	legs[1].SP = 3.2
	for i, sp := range []float64{1.99, 2, 2.01, 2, 1.99} {
		legs[0].SP = sp
		p = eval()
		if p.Outcomes[1].Prize != 2*sp || p.PartialLoss != [5]float64{.5, 0, 0, 0, .5}[i] ||
			p.Flat != [5]float64{0, .5, 0, .5, 0}[i] {
			t.Fatal(sp, p)
		}
		if sp == 2.01 && (p.MedianGain != .02 || math.Abs(p.PeakGainShare-.6/.61) > 1e-14) {
			t.Fatal(p)
		}
	}
	legs[0].SP, legs[1].SP = 2, 1.92
	p = eval()
	if p.MedianGain != 0 || p.PeakGainShare != 0 || p.MedianLoss != .16 || p.PartialLoss != .25 {
		t.Fatal(p)
	}
}

func TestDailyUnknownMarginalHasNoBounds(t *testing.T) {
	legs := []Leg{{M: 1, Play: "spf", SP: 2}, {M: 1, Play: "ttg", SP: 3, Opt: 2}}
	m := MatchModel{Model: ModelProbs{SPF: [3]float64{.5, .3, .2}}}
	p := EvaluateDaily(legs, []string{"single"}, 1, map[int]MatchModel{1: m})
	if p.Bounds != nil || p.Known || p.NoteCount != 2 {
		t.Fatal(p)
	}
	m.Model.TTG = [8]float64{.1, .4, .5}
	p = EvaluateDaily(legs, []string{"single"}, 1, map[int]MatchModel{1: m})
	if p.Bounds == nil || p.Known || p.Bounds.Hit != [2]float64{.5, 1} {
		t.Fatal(p)
	}
}

func TestDailyTierRunnerUp(t *testing.T) {
	sp := [3]float64{1.24, 5, 7.5}
	m := DailyMarket{M: 1, Single: map[string]bool{"spf": true}, Model: MatchModel{Model: ModelProbs{SPF: PowerDeVig(sp)}}}
	for i, price := range sp {
		m.Legs = append(m.Legs, Leg{Play: "spf", Opt: i, SP: price})
	}
	var pools [3][]DailyPlan
	DailyCandidates([]DailyMarket{m}, func(p DailyPlan) {
		for tier := range pools {
			if p.DailyFit(tier) {
				pools[tier] = append(pools[tier], p)
			}
		}
	})
	for tier, pool := range pools {
		slices.SortFunc(pool, func(a, b DailyPlan) int {
			ka, kb := a.RiskKey(tier, 0), b.RiskKey(tier, 0)
			return slices.Compare(kb[:], ka[:])
		})
		// The two splits containing a short-priced home win lose money
		// on that win. Only the straight home win passes the defensive preference.
		if tier == 0 && len(pool) != 1 || tier != 0 && len(pool) < 2 {
			t.Fatal(tier, pool)
		}
		for i, p := range pool[:min(2, len(pool))] {
			var opts []int
			for _, l := range p.Legs {
				opts = append(opts, l.Opt)
			}
			t.Logf("tier=%d rank=%d spf=%v p+=%.6f loss=%.6f g=%.6f d=%.6f first=%.6f", tier, i+1, opts, p.Profit, p.Loss, p.Profit*p.AvgGain/p.Stake, p.Loss*p.AvgLoss/p.Stake, p.RiskKey(tier, 0)[0])
		}
		if (tier == 2) != (len(pool[0].Legs) == 2) {
			t.Fatal(tier, pool[:2])
		}
	}
}

func TestDailyPassReplacements(t *testing.T) {
	// All replacements have both lower prices and probabilities. Removing
	// even one layer of dominated legs would lose the runner-up.
	h := -1
	games := []DailyMarket{
		{M: 1, Hcap: h, Pass: map[string]bool{"spf": true, "rq": true, "ttg": true, "hafu": true, "crs": true},
			Legs:  []Leg{{Play: "spf", SP: 3}, {Play: "rq", SP: 2.8}, {Play: "ttg", SP: 2.7}, {Play: "hafu", SP: 2.6}, {Play: "crs", SP: 2.3}},
			Model: MatchModel{Model: ModelProbs{SPF: [3]float64{.99, .01}, RQ: [3]float64{.95, .05}, TTG: [8]float64{.90, .10}, HAFU: [9]float64{.85, .15}, CRS: [31]float64{.80, .20}}}},
	}
	for id := 2; id <= 3; id++ {
		games = append(games, DailyMarket{M: id, Pass: map[string]bool{"spf": true}, Legs: []Leg{{Play: "spf", SP: 2.2}},
			Model: MatchModel{Model: ModelProbs{SPF: [3]float64{.95, .05}}}})
	}
	held := func(legs []Leg, passes []string) bool {
		return legs[0].M == 1 && (legs[0].Play == "spf" || legs[0].Play == "rq" || legs[0].Play == "crs")
	}
	for run := range 4 {
		if run == 1 {
			games[0].Exclude = held
		}
		if run == 2 {
			games[0].Exposure = map[int]float64{1: 2, 2: 2, 3: 2}
			slices.Reverse(games[0].Legs)
			slices.Reverse(games)
		}
		if run == 3 {
			// After reversal, market 1 is last. No-add must be evaluated
			// before top-two pruning, independently of saved duplicates.
			games[2].Exclude = func([]Leg, []string) bool { return false }
			games[2].HoldInstead = held
		}
		var got [3][]DailyPlan
		DailyCandidates(games, func(p DailyPlan) {
			if p.Legs[0].M != 1 || p.Legs[1].M != 2 {
				return
			}
			ix := len(p.Legs) + len(p.Passes) - 3
			got[ix] = append(got[ix], p)
		})
		for ix, plans := range got {
			seen := map[string]int{}
			var available []DailyPlan
			for _, p := range plans {
				seen[p.Legs[0].Play]++
				if run == 0 || !held(p.Legs, p.Passes) {
					available = append(available, p)
				}
			}
			want := [2]string{"spf", "rq"}
			if run != 0 {
				want = [2]string{"ttg", "hafu"}
				if seen["spf"] != 1 || seen["rq"] != 1 || run < 3 && seen["crs"] != 1 {
					t.Fatalf("held ticket missing or repeated: %v", seen)
				}
			}
			if len(available) != 2 {
				t.Fatal(run, ix, seen)
			}
			for tier := range 3 {
				slices.SortFunc(available, func(a, b DailyPlan) int {
					ka, kb := a.RiskKey(tier, 0), b.RiskKey(tier, 0)
					return slices.Compare(kb[:], ka[:])
				})
				for rank, p := range available {
					if p.Legs[0].Play != want[rank] || !p.DailyFit(tier) {
						t.Fatal(run, ix, tier, rank, p)
					}
				}
			}
			if run == 1 {
				t.Logf("passes=%v all tiers: %s / %s; held once=%v", available[0].Passes, available[0].Legs[0].Play, available[1].Legs[0].Play, seen)
			}
		}
	}
}
