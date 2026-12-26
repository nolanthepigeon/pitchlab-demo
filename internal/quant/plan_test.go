package quant

import "testing"

func TestPlanExpansionBoundaries(t *testing.T) {
	var legs []Leg
	for i := 0; i < 20; i++ {
		for j := 0; j < 3; j++ {
			legs = append(legs, Leg{M: i, Play: "spf", Opt: j, SP: 2})
		}
	}
	if p := ExpandPlan(legs, []string{"8x1"}, 1); !p.Overflow || len(p.Notes) != 0 {
		t.Fatal("oversized plan must not expand")
	}
	if p := ExpandPlan(legs[:6], []string{"2x1", "single", "single"}, 3); p.Count != 15 || p.Stake != 90 || p.Overflow {
		t.Fatalf("unexpected ticket %+v", p)
	}
	if p := ExpandPlan(legs, []string{"single"}, 50); p.Count != 60 || p.Stake != MaxTicketStake || p.Overflow {
		t.Fatal("exact limit rejected")
	}
}

func TestTicketStakeAfterExpansion(t *testing.T) {
	var legs []Leg
	for i := range 5 {
		for o := range 3 {
			legs = append(legs, Leg{M: i, Play: "spf", Opt: o, SP: 2})
		}
	}
	// 5 choose 2 times 9 = 90 notes. 33 and 34 multiples straddle 6000.
	ok := ExpandPlan(legs, []string{"2x1"}, 33)
	if ok.Count != 90 || ok.Stake != 5940 || ok.Overflow {
		t.Fatalf("valid ticket %+v", ok)
	}
	if bad := ExpandPlan(legs, []string{"2x1"}, 34); !bad.Overflow || bad.Count != 0 || len(bad.Notes) > 0 {
		t.Fatal("accepted 6120 yuan")
	}
	for _, n := range []int{0, 51} {
		if ExpandPlan(legs, []string{"2x1"}, n).Count != 0 {
			t.Fatalf("accepted %d", n)
		}
	}
	for _, tc := range []struct {
		play  string
		limit int
	}{{"spf", 8}, {"rq", 8}, {"crs", 4}, {"ttg", 6}, {"hafu", 4}} {
		var ticket []Leg
		for i := range tc.limit + 1 {
			ticket = append(ticket, Leg{M: i, Play: "spf", SP: 2})
		}
		ticket[0].Play = tc.play
		valid := string(rune('0'+tc.limit)) + "x1"
		invalid := string(rune('1'+tc.limit)) + "x1"
		if ExpandPlan(ticket[:tc.limit], []string{valid}, 50).Count != 1 || ExpandPlan(ticket, []string{invalid}, 1).Count != 0 {
			t.Fatal(tc)
		}
	}
}

func TestIntegerHedgeBoundedBothSides(t *testing.T) {
	odds, mm := BuildMatchFromOdds([3]float64{1.33, 4.44, 7}, [3]float64{}, false, 0)
	h := BuildSingleSideDrawHedge(1, mm, odds, 200)
	if !h.BothNonLoss || h.PrimaryMult > 50 || h.HedgeMult > 50 || h.TotalStake != 132 || h.TotalStake != h.PrimaryAmt+h.HedgeAmt {
		t.Fatalf("bounded hedge %+v", h)
	}
}

func TestSportteryPerUnitPrize(t *testing.T) {
	// Sporttery 273604: the four notes of a three-match ticket, at 5x.
	legs := []Leg{{M: 1, Play: "spf", SP: 1.65}, {M: 2, Play: "spf", SP: 1.75}, {M: 3, Play: "spf", SP: 1.46}}
	summary := ExpandPlan(legs, []string{"2x1", "3x1"}, 5)
	if summary.Count != 4 || summary.Stake != 40 || summary.MaxPrize != 120.70 || summary.MinHitPrize != 24.10 {
		t.Fatalf("official example: %+v", summary)
	}
	for _, tc := range []struct {
		prices []float64
		want   float64
	}{
		{[]float64{1.65, 1.75}, 5.78},
		{[]float64{1.65, 1.46}, 4.82},
		{[]float64{1.75, 1.46}, 5.11},
		{[]float64{1.65, 1.75, 1.46}, 8.43},
		{[]float64{3.35, 3.75}, 25.12},
		{[]float64{1.01, 1.25}, 2.52},
		{[]float64{1.01, 1.26}, 2.54},   // 2.5452: third digit 5, second even
		{[]float64{1.5485, 2.27}, 7.03}, // more precision than hundredth-SP path
		{[]float64{1.91, 1.32}, 5.04},
	} {
		if got := FixedPrize(2, tc.prices...); got != tc.want {
			t.Errorf("SP %v -> %.2f, want %.2f", tc.prices, got, tc.want)
		}
	}
	if FixedPrize(100, 1.91, 1.32) != 252 || LegacyFixedPrize(100, 1.91, 1.32) != 252.12 || LegacyFixedPrize(2, 3.35, 3.75) != 25.13 {
		t.Fatal("per-unit/legacy rounding")
	}
	for _, invalid := range []float64{-2, 0, 1, 3, 102} {
		if FixedPrize(invalid, 1.75) != 0 {
			t.Errorf("accepted stake %v", invalid)
		}
	}
}

func TestSportteryUnitPrizeCeilings(t *testing.T) {
	for i, limit := range []float64{100000, 200000, 200000, 500000, 500000, 1000000, 1000000, 1000000} {
		sp := make([]float64, i+1)
		for j := range sp {
			sp[j] = 1000
		}
		if i == 0 {
			sp[0] = 60000
		}
		if FixedPrize(2, sp...) != limit || FixedPrize(100, sp...) != 50*limit {
			t.Fatalf("%d legs: %v, %v", i+1, FixedPrize(2, sp...), FixedPrize(100, sp...))
		}
	}
	if LegacyFixedPrize(100, 1000, 1000) != 100000000 {
		t.Fatal("old ticket was capped retrospectively")
	}
	b := StakeBounds{HardCap: 500000, TargetBase: 500000}
	for _, tc := range []struct {
		count, units int
		stake        float64
	}{{1, 50, 100}, {60, 50, 6000}, {61, 49, 5978}, {3000, 1, 6000}, {3001, 0, 0}} {
		units, stake := b.TicketSize(tc.count)
		if units != tc.units || stake != tc.stake {
			t.Fatalf("%d notes: %d x %.2f", tc.count, units, stake)
		}
	}
}
