package quant

import (
	"math"
	"slices"
	"testing"
)

func TestB05E07BehaviorAndLegacy(t *testing.T) {
	base := Profile{Budget: 2000, Drawdown: 12, Answers: []int{1, 1, 1, 1, 1, 1, 1}}
	before := ScoreProfile(base)
	if before.Score != 5 || before.Risk != "保守" {
		t.Fatal(before)
	}
	for _, i := range []int{0, 3, 5} {
		for _, v := range []int{2, 3} {
			after := base
			after.Answers = slices.Clone(base.Answers)
			after.Answers[i] = v
			got := ScoreProfile(after)
			if got.Score != before.Score || got.Risk != before.Risk || got.Cap > before.Cap || got.Kelly > before.Kelly || got.Answers[i] != v || (i != 5 || v == 3) && !got.ChaseRisk {
				t.Fatal(i, v, got)
			}
			stake := func(p Profile) float64 { return SuggestStake(2000, 2000, 0, p, StakeConfig{}, 0, 0) }
			if stake(got) > stake(before) {
				t.Fatalf("increased stake %+v", got)
			}
		}
	}
	p := ScoreProfile(Profile{Answers: []int{1, 3, 3, 1}, Risk: "保守", Cap: .01, ChaseRisk: true})
	if p.Cap != .01 || p.Risk != "保守" || !p.ChaseRisk {
		t.Fatal(p)
	}
	base.Target = 100
	base.Freq = "low"
	base.Budget = 99999
	if p := ScoreProfile(base); p.Risk != before.Risk || p.Score != before.Score {
		t.Fatal(p)
	}
}

func TestB05A07A08Cash(t *testing.T) {
	models := map[int]MatchModel{1: {Model: ModelProbs{SPF: [3]float64{.4, .3, .3}}}}
	legs := []Leg{{M: 1, Play: "spf", SP: 2}, {M: 1, Play: "spf", Opt: 1, SP: 1.92}}
	p := EvaluateDaily(legs[:1], []string{"single"}, 1, models)
	checkDaily(t, p, .4, .4, 0, .6, 2, -.4)
	if p.AvgGain != 2 || p.AvgLoss != 2 || p.FullLoss != .6 {
		t.Fatal(p)
	}
	p = EvaluateDaily(legs, []string{"single"}, 10, models)
	checkDaily(t, p, .7, 0, .4, .6, 40, 40*.4+38.4*.3-40)
	if p.MaxPrize != 40 || math.Abs(p.FullLoss-.3) > 1e-14 || math.Abs(p.AvgLoss-20.8) > 1e-10 {
		t.Fatal(p)
	}
}

func TestB05A10Exhaustive(t *testing.T) {
	// Compare each fixed fixture set and shape independently, including
	// simultaneous user limits, a dominated option, ties and a waiting play.
	for trial := range 9 {
		games := make([]DailyMarket, 3)
		models := map[int]MatchModel{}
		for i := range games {
			sp := [3]float64{1.55 + .13*float64(i), 3.2, 4.35}
			if trial == 1 {
				sp = [3]float64{2.8, 2.8, 2.82}
			}
			if trial == 2 {
				sp = [3]float64{1.01, 120, 300}
			}
			if trial == 3 {
				sp = [3]float64{1.01, 1.05, 1.19}
			}
			if trial == 5 {
				sp = [3]float64{2, 2, 2}
			}
			mm := MatchModel{Model: ModelProbs{SPF: PowerDeVig(sp), TTG: [8]float64{.16, .21, .63}}}
			g := DailyMarket{M: i + 1, Model: mm, Pass: map[string]bool{"spf": true, "ttg": true}, ReviewOnly: map[string]bool{"ttg": trial == 4 && i == 0}}
			for j, x := range sp {
				g.Legs = append(g.Legs, Leg{M: g.M, Play: "spf", Opt: j, SP: x})
			}
			for j, x := range []float64{3.1, 4.88, 1.3} {
				g.Legs = append(g.Legs, Leg{M: g.M, Play: "ttg", Opt: j, SP: x})
			}
			models[g.M] = mm
			games[i] = g
		}
		a, b, c, d := .8, .92, .999, .75
		limits := [3]RiskLimit{{MaxFullLoss: &a}, {MaxFullLoss: &b, MaxLossRate: &d}, {MaxFullLoss: &c}}
		if trial == 6 {
			limits = [3]RiskLimit{}
		}
		if trial == 7 {
			limits = [3]RiskLimit{{MaxLossRate: &d}, {}, {MaxFullLoss: &b}}
		}
		if trial == 8 {
			a, b, d = .15, .35, .24
		}
		type key struct {
			mask, notes, tier int
			formal            bool
		}
		type result map[key][10]float64
		record := func(table result, p DailyPlan) {
			if !p.Known || p.Profit <= 0 {
				return
			}
			mask, ready := 0, true
			for _, l := range p.Legs {
				mask |= 1 << l.M
				ready = ready && !games[l.M-1].ReviewOnly[l.Play]
			}
			for i, l := range limits {
				for _, formal := range []bool{false, true} {
					if formal && (!ready || !p.DailyFit(i) || !l.Accepts(&p)) {
						continue
					}
					k := key{mask, p.NoteCount, i, formal}
					rank := p.RiskKey(i, 0)
					if old, ok := table[k]; !ok || slices.Compare(rank[:], old[:]) > 0 {
						table[k] = rank
					}
				}
			}
		}
		full, fast := result{}, result{}
		for i, x := range games {
			for _, a := range x.Legs {
				for j := i + 1; j < len(games); j++ {
					for _, b := range games[j].Legs {
						record(full, EvaluateDaily([]Leg{a, b}, []string{"2x1"}, 1, models))
						for k := j + 1; k < len(games); k++ {
							for _, c := range games[k].Legs {
								for _, passes := range [][]string{{"3x1"}, {"2x1", "3x1"}} {
									record(full, EvaluateDaily([]Leg{a, b, c}, passes, 1, models))
								}
							}
						}
					}
				}
			}
		}
		DailyCandidates(games, func(p DailyPlan) { record(fast, p) }, limits)
		for k, want := range full {
			if got := fast[k]; got != want {
				t.Fatalf("trial=%d key=%+v optimized %v exhaustive %v", trial, k, got, want)
			}
		}
		if len(fast) != len(full) {
			t.Fatalf("extra decisions %v", fast)
		}
	}
}
