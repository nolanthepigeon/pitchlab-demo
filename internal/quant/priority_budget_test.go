package quant

import "testing"

func TestPartialReturnCannotIncreaseStakeOrReduceRisk(t *testing.T) {
	// Both slips profit only on three wins. Three doubles increase coverage
	// from 21.6% to 64.8%, but each lone double returns less than 32 yuan.
	models := map[int]MatchModel{}
	var legs []Leg
	for i, price := range []float64{1.24, 1.25, 1.34} {
		models[i] = MatchModel{Model: ModelProbs{SPF: [3]float64{.6, .25, .15}}}
		legs = append(legs, Leg{M: i, Play: "spf", SP: price})
	}
	p := Profile{Budget: 1000, FundType: "fun", Freq: "high", Risk: "激进"}
	eval := func(passes []string, mult int) PlanEvalMetrics {
		return ComputePlanEvalMetrics(legs, passes, mult, models, 1000, 1000, 0, p, StakeConfig{})
	}
	treble := eval([]string{"3x1"}, 16)
	mixed := eval([]string{"2x1", "3x1"}, 4)
	if mixed.Stake != 32 || mixed.MinHitNet != -19.6 || mixed.ProfitProb != .216 || mixed.JointHitProb != .648 ||
		treble.ProfitProb != mixed.ProfitProb || treble.JointHitProb != .216 || treble.RiskScore != mixed.RiskScore ||
		mixed.SuggestedStake != 32 || mixed.SuggestedStake > treble.SuggestedStake {
		t.Fatalf("treble=%+v mixed=%+v", treble, mixed)
	}
	for i := range legs {
		legs[i].SP = 2
	}
	tie := eval([]string{"2x1", "3x1"}, 4)
	if tie.MinHitNet != 0 || tie.ProfitProb != .216 || tie.RiskScore != mixed.RiskScore {
		t.Fatalf("break-even double counted as profit: %+v", tie)
	}
	for i := range legs {
		legs[i].SP = 2.01
	}
	gain := eval([]string{"2x1", "3x1"}, 4)
	if gain.ProfitProb != .648 || gain.SuggestedStake != mixed.SuggestedStake || gain.RiskScore >= mixed.RiskScore {
		t.Fatalf("profitable doubles: %+v", gain)
	}
}

func TestTicketUsesBudgetOnce(t *testing.T) {
	p := Profile{Budget: 1000, FundType: "fun", Freq: "high", Risk: "保守"}
	sc := StakeConfig{MonthDays: 31}
	for _, tc := range []struct{ net, available, dd, want float64 }{
		{1000, 1000, 0, 26}, {1500, 1500, 0, 26}, {900, 900, .1, 18}, {900, 5, .1, 4},
	} {
		for _, prob := range []float64{.1, .9} {
			got := SuggestStake(tc.net, tc.available, tc.dd, p, sc, prob, prob)
			if got != tc.want {
				t.Errorf("budget %+v, probability %g: got %g", tc, prob, got)
			}
		}
	}
}

func TestSingleGameOverlapRanges(t *testing.T) {
	var m MatchModel
	m.Model.HAFU[0] = .4
	m.Model.TTG[2] = .25
	legs := []Leg{{M: 1, Play: "hafu", Opt: 0, SP: 2.5}, {M: 1, Play: "ttg", Opt: 2, SP: 4}}
	estimate := func() PlanEvalMetrics {
		return ComputePlanEvalMetrics(legs, []string{"single"}, 1, map[int]MatchModel{1: m}, 1000, 1000, 0, Profile{}, StakeConfig{})
	}
	a := estimate()
	if a.Bounds == nil || a.Bounds.Hit != [2]float64{.4, .65} || a.Bounds.Profit != a.Bounds.Hit || !a.ProfitProbUnavailable {
		t.Fatal(a)
	}
	legs[0].SP = 1.6
	if p := estimate().Bounds.Profit; p != [2]float64{.25, .25} {
		t.Fatal(p)
	}
}
