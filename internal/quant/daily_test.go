package quant

import (
	"math"
	"slices"
	"testing"
)

func checkDaily(t *testing.T, p DailyPlan, hit, profit, flat, loss, maxLoss, ev float64) {
	t.Helper()
	if !p.Known || p.MaxLoss != maxLoss || math.Abs(p.Hit-hit) > 1e-10 || math.Abs(p.Profit-profit) > 1e-10 ||
		math.Abs(p.Flat-flat) > 1e-10 || math.Abs(p.Loss-loss) > 1e-10 || math.Abs(p.EV-ev) > 1e-10 {
		t.Fatalf("wrong distribution: %+v", p)
	}
	sum := 0.
	for _, o := range p.Outcomes {
		sum += o.Prob
	}
	if math.Abs(sum-1) > 1e-10 {
		t.Fatalf("mass %v", sum)
	}
}

func TestDailySystemTicket(t *testing.T) {
	models := map[int]MatchModel{}
	var legs []Leg
	for i, sp := range []float64{1.66, 1.22, 1.55} {
		models[i] = MatchModel{Model: ModelProbs{SPF: [3]float64{.5, .25, .25}}}
		legs = append(legs, Leg{M: i, Play: "spf", SP: sp})
	}
	p := EvaluateDaily(legs, []string{"2x1", "3x1"}, 1, models)
	ab, ac, bc := FixedPrize(2, 1.66, 1.22), FixedPrize(2, 1.66, 1.55), FixedPrize(2, 1.22, 1.55)
	total := math.Round((ab+ac+bc+FixedPrize(2, 1.66, 1.22, 1.55))*100) / 100
	checkDaily(t, p, .5, .125, 0, .875, 8, (ab+ac+bc+total)/8-8)
	if p.Stake != 8 || p.NoteCount != 4 || p.MaxPrize != total || p.MinHitPrize != bc || len(p.Outcomes) != 5 {
		t.Fatalf("3x4: %+v", p)
	}
	for i := range legs {
		legs[i].SP = 2
	}
	p = EvaluateDaily(legs, []string{"2x1", "3x1"}, 1, models)
	checkDaily(t, p, .5, .125, .375, .5, 8, 0)
	if len(p.Outcomes) != 3 {
		t.Fatalf("equal gains not grouped: %+v", p)
	}
}

func TestDailyHandicapPartition(t *testing.T) {
	h := -1
	legs := []Leg{{M: 1, Play: "spf", Opt: 2, SP: 1.70}, {M: 2, Play: "spf", SP: 1.22}, {M: 2, Play: "rq", Opt: 2, Hcap: &h, SP: 3.25}}
	models := map[int]MatchModel{
		1: {Model: ModelProbs{SPF: [3]float64{.2, .2562, .5438}}},
		2: {Model: ModelProbs{SPF: [3]float64{.7848, .1152, .1}, RQ: [3]float64{.4, .3398, .2602}}},
	}
	p := EvaluateDaily(legs, []string{"2x1"}, 1, models)
	checkDaily(t, p, .5438, .5438, 0, .4562, 4, .5438*(.7848*4.15+.2152*11.05)-4)
	if p.MaxPrize != 11.05 || p.MinHitPrize != 4.15 || p.NoteCount != 2 {
		t.Fatalf("covered pair %+v", p)
	}
	m := ComputePlanEvalMetrics(legs, p.Passes, 1, models, 1000, 1000, 0, Profile{}, StakeConfig{})
	if m.ProfitProbUnavailable || m.JointHitProb != .5438 || m.ExpectedReturnPct != math.Round(p.EV/p.Stake*10000)/100 {
		t.Fatalf("calculator drift: %+v", m)
	}
	h = -2
	p = EvaluateDaily(legs[1:], []string{"single"}, 1, models)
	checkDaily(t, p, 1, .2602, 0, .7398, 1.56, .7848*2.44+.2602*6.5-4)
	if p.MaxPrize != 8.94 {
		t.Fatalf("overlap: %+v", p)
	}
	h = 1
	legs[1].Opt, legs[2].Opt = 2, 0
	p = EvaluateDaily(legs[1:], []string{"single"}, 1, models)
	checkDaily(t, p, 1, .9, 0, .1, 1.56, .1*2.44+.9*6.5-4)
}

func TestDailyUnknownIntersectionAndMissingModel(t *testing.T) {
	_, model := BuildMatchFromOdds([3]float64{2, 3, 4}, [3]float64{}, false, -1)
	legs := []Leg{{M: 1, Play: "spf", SP: 2}, {M: 1, Play: "ttg", Opt: 2, SP: 3}}
	for _, models := range []map[int]MatchModel{nil, {}, {1: model}} {
		p := EvaluateDaily(legs, []string{"single"}, 1, models)
		if p.Known || len(p.Outcomes) != 0 || p.MaxPrize != 10 || p.MinHitPrize != 4 {
			t.Fatalf("unknown: %+v", p)
		}
	}
	if p := EvaluateDaily(legs[:1], []string{"single"}, 1, map[int]MatchModel{1: {}}); p.Known {
		t.Fatal("missing model counted as certain loss")
	}
	if p := EvaluateDaily(legs, []string{"2x1"}, 1, map[int]MatchModel{1: model}); p.Known || p.NoteCount != 0 {
		t.Fatalf("same-game parlay %+v", p)
	}
	legs[0] = Leg{M: 1, Play: "crs", Opt: 0, SP: 8}
	legs[1].Opt = 1
	p := EvaluateDaily(legs, []string{"single"}, 1, map[int]MatchModel{1: model})
	q := model.Model.TTG[1]
	checkDaily(t, p, q, q, 0, 1-q, 4, model.Model.CRS[0]*16+q*6-4)
}

func TestDailyCandidatePermissions(t *testing.T) {
	no := false
	var markets []DailyMarket
	for i := 1; i <= 3; i++ {
		markets = append(markets, DailyMarket{M: i, Hcap: -1,
			Model:  MatchModel{Model: ModelProbs{SPF: [3]float64{.4, .3, .3}, RQ: [3]float64{.3, .3, .4}, TTG: [8]float64{.2, .8}}},
			Legs:   []Leg{{Play: "spf", SP: 2.5}, {Play: "ttg", SP: 5}, {Play: "ttg", Opt: 1, SP: 1.2}, {Play: "rq", SP: 3}, {Play: "hafu", SP: 2, Quoted: &no}},
			Single: map[string]bool{"ttg": i == 1, "hafu": true},
			Pass:   map[string]bool{"spf": i != 3, "rq": i == 3, "hafu": true},
		})
	}
	markets = append(markets, markets[0])
	var singles, splits, pairs, mixed, triples, systems int
	DailyCandidates(markets, func(p DailyPlan) {
		if p.Mult != 1 || !p.Known || p.Stake != float64(p.NoteCount*2) {
			t.Fatalf("candidate %+v", p)
		}
		for _, l := range p.Legs {
			if l.Play == "hafu" || l.Play == "rq" && (l.Hcap == nil || *l.Hcap != -1) || l.Mult != 0 {
				t.Fatalf("fake or stale: %+v", p)
			}
		}
		switch {
		case slices.Equal(p.Passes, []string{"single"}):
			for _, l := range p.Legs {
				if l.Play != "ttg" || l.M != 1 {
					t.Fatal("pass used as single")
				}
			}
			if len(p.Legs) == 1 {
				singles++
			} else {
				splits++
			}
		case len(p.Passes) == 2:
			systems++
		case p.Passes[0] == "3x1":
			triples++
		case p.Passes[0] == "2x1":
			pairs++
			if p.Legs[0].Play != p.Legs[1].Play {
				mixed++
			}
		}
	})
	if singles != 2 || splits != 1 || pairs != 3 || mixed != 2 || triples != 1 || systems != 1 {
		t.Fatalf("singles %d splits %d pairs %d mixed %d triples %d systems %d", singles, splits, pairs, mixed, triples, systems)
	}
}

func BenchmarkDailyCandidates(b *testing.B) {
	for _, nGames := range []int{10, 20} {
		b.Run(map[int]string{10: "10", 20: "20"}[nGames], func(b *testing.B) {
			var games []DailyMarket
			for i := 1; i <= nGames; i++ {
				o, model := BuildMatchFromOdds([3]float64{float64(170+2*i) / 100, 3.4, 4.3}, [3]float64{3.6, 3.5, 1.85}, true, -1)
				flags := map[string]bool{"spf": true, "rq": true, "ttg": true, "crs": true, "hafu": true}
				m := DailyMarket{M: i, Hcap: -1, Model: model, Single: flags, Pass: flags}
				for _, play := range []string{"spf", "rq", "ttg", "crs", "hafu"} {
					for opt, sp := range map[string][]float64{"spf": o.SPF[:], "rq": o.RQ[:], "ttg": o.TTG[:], "crs": o.CRS[:], "hafu": o.HAFU[:]}[play] {
						m.Legs = append(m.Legs, Leg{M: i, Play: play, Opt: opt, SP: sp})
					}
				}
				games = append(games, m)
			}
			n := 0
			for b.Loop() {
				DailyCandidates(games, func(p DailyPlan) { n++ })
			}
			b.ReportMetric(float64(n)/float64(b.N), "plans/op")
		})
	}
}

func TestDailyAvailabilityIsolation(t *testing.T) {
	var markets []DailyMarket
	for i := range 3 {
		markets = append(markets, DailyMarket{M: i, ReviewOnly: map[string]bool{"ttg": true}, Pass: map[string]bool{"spf": true, "ttg": true},
			Model: MatchModel{Model: ModelProbs{SPF: [3]float64{.4, .35, .25}, TTG: [8]float64{.8, .2}}},
			Legs:  []Leg{{Play: "spf", SP: 1.7}, {Play: "ttg", SP: 3.5}}})
	}
	pairs, trebles, systems := 0, 0, 0
	DailyCandidates(markets, func(p DailyPlan) {
		for _, l := range p.Legs {
			if l.Play != "spf" {
				return
			}
		}
		switch p.NoteCount {
		case 4:
			systems++
		case 1:
			if len(p.Legs) == 3 {
				trebles++
			} else {
				pairs++
			}
		}
	})
	if pairs != 3 || trebles != 1 || systems != 1 {
		t.Fatalf("SPF displaced: %d %d %d", pairs, trebles, systems)
	}
}

func TestDailyUnitPrize(t *testing.T) {
	for _, prices := range [][2]float64{{1.01, 1.25}, {1.22, 1.55}, {1.5485, 2.27}, {300, 300}} {
		legs := []Leg{{M: 1, Play: "spf", SP: prices[0]}, {M: 2, Play: "spf", SP: prices[1]}}
		mm := MatchModel{Model: ModelProbs{SPF: [3]float64{.5, .2, .3}}}
		plan := EvaluateDaily(legs, []string{"2x1"}, 7, map[int]MatchModel{1: mm, 2: mm})
		if plan.MaxPrize != FixedPrize(14, prices[:]...) {
			t.Fatalf("quote %v %+v", prices, plan)
		}
	}
}
