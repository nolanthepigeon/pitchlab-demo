package quant

import (
	"cmp"
	"math"
	"slices"
)

type dailyOption struct {
	leg       Leg
	prob      float64
	ready     bool
	maxReturn float64
}

func DailyCandidates(markets []DailyMarket, emit func(DailyPlan), limits ...[3]RiskLimit) {
	models := make(map[int]MatchModel, len(markets))
	var games [][]dailyOption
	var exclude func([]Leg, []string) bool
	var hold func([]Leg, []string) bool
	var exposure map[int]float64
	for i := range markets {
		if markets[i].Exclude != nil {
			exclude, exposure, hold = markets[i].Exclude, markets[i].Exposure, markets[i].HoldInstead
			break
		}
	}

	markets = slices.Clone(markets)
	slices.SortStableFunc(markets, func(a, b DailyMarket) int { return cmp.Compare(a.M, b.M) })
	offer := func(legs []Leg, passes []string) {
		p := EvaluateDaily(legs, passes, 1, models)
		if p.NoteCount > 0 {
			emit(p)
		}
	}
	for _, m := range markets {
		if _, exists := models[m.M]; exists {
			continue
		}
		models[m.M] = m.Model
		var singles []Leg
		var pass []dailyOption
		type selection struct {
			play string
			opt  int
		}
		seen := make(map[selection]bool)

		plays := [...]string{"spf", "rq", "ttg", "hafu", "crs"}
		legs := slices.Clone(m.Legs)
		slices.SortFunc(legs, func(a, b Leg) int {
			if a.Play != b.Play {
				return cmp.Compare(slices.Index(plays[:], a.Play), slices.Index(plays[:], b.Play))
			}
			return cmp.Compare(a.Opt, b.Opt)
		})
		for _, l := range legs {
			if l.M != 0 && l.M != m.M {
				continue
			}
			l.M, l.Mult = m.M, 0
			if l.Play == "rq" {
				if l.Hcap != nil && *l.Hcap != m.Hcap {
					continue
				}
				l.Hcap = &m.Hcap
			}
			key := selection{l.Play, l.Opt}
			if !dailyQuote(l) || seen[key] {
				continue
			}
			seen[key] = true
			if m.Single[l.Play] {
				offer([]Leg{l}, []string{"single"})
				for _, a := range singles {
					offer([]Leg{a, l}, []string{"single"})
				}
				singles = append(singles, l)
			}
			if m.Pass[l.Play] && dailyMarginalKnown(m.Model, l) {
				p := legModelProb(m.Model, l.Play, l.Opt)
				pass = append(pass, dailyOption{leg: l, prob: p, ready: !m.ReviewOnly[l.Play]})
			}
		}
		if len(pass) > 0 {

			slices.SortStableFunc(pass, func(a, b dailyOption) int { return cmp.Compare(b.prob, a.prob) })
			var hi float64
			for i, o := range slices.Backward(pass) {
				hi = max(hi, o.prob*o.leg.SP)
				pass[i].maxReturn = hi
			}
			games = append(games, pass)
		}
	}

	var rules [3]RiskLimit
	if len(limits) != 0 {
		rules = limits[0]
	}
	check := func(games ...[]dailyOption) func([]Leg, []string) bool {
		if exclude != nil && exposure != nil {
			for _, game := range games {
				if _, exists := exposure[game[0].leg.M]; !exists {
					return nil
				}
			}
		}
		return exclude
	}
	for i, a := range games {
		for j, b := range games[:i] {
			dailyCross(b, a, nil, offer, &rules, check(b, a), hold)
			for _, c := range games[:j] {
				dailyCross(c, b, a, offer, &rules, check(c, b, a), hold)
			}
		}
	}
}

type passWinner struct {
	key  [10]float64
	legs [3]*dailyOption
}
type passWinners struct {
	hold   func([]Leg, []string) bool
	top    [2][3][3][2]passWinner
	passes []string
}

func (w *passWinners) consider(p *DailyPlan, x, y, z *dailyOption, limits *[3]RiskLimit) {
	if !p.Known || p.Profit <= 0 {
		return
	}
	ready := 0
	if x.ready && y.ready && (z == nil || z.ready) {
		ready = 1
	}
	checked, skip := false, false
	primary := [3]float64{-p.Loss, p.GainShare, p.Profit * p.AvgGain / p.Stake}
	for i := range 3 {
		var key [10]float64
		keyed := false
		for pool := range 3 {
			if pool == 1 && (ready == 0 || !p.DailyFit(i)) {
				break
			}
			if pool == 2 && (!limits[i].Configured() || !limits[i].Accepts(p)) {
				break
			}
			q := &w.top[ready][pool][i]
			if q[1].legs[0] != nil && primary[i] < q[1].key[0] {
				continue
			}
			if !keyed {
				key, keyed = p.RiskKey(i, 0), true
			}
			if q[1].legs[0] != nil && slices.Compare(key[:], q[1].key[:]) <= 0 {
				continue
			}
			if pool > 0 && !checked && w.hold != nil {
				checked = true
				legs := []Leg{x.leg, y.leg}
				if z != nil {
					legs = append(legs, z.leg)
				}
				skip = w.hold(legs, w.passes)
			}
			if pool > 0 && skip {
				break
			}
			candidate := passWinner{key, [3]*dailyOption{x, y, z}}
			if q[0].legs[0] == nil || slices.Compare(key[:], q[0].key[:]) > 0 {
				q[1], q[0] = q[0], candidate
			} else {
				q[1] = candidate
			}
		}
	}
}

func (w *passWinners) emit(offer func([]Leg, []string)) {
	seen := map[[3]*dailyOption]bool{}
	for i := range w.top {
		for j := range w.top[i] {
			for tier := range w.top[i][j] {
				for _, winner := range w.top[i][j][tier] {
					a := winner.legs
					if a[0] == nil || seen[a] {
						continue
					}
					seen[a] = true
					legs := []Leg{a[0].leg, a[1].leg}
					if a[2] != nil {
						legs = append(legs, a[2].leg)
					}
					offer(legs, w.passes)
				}
			}
		}
	}
}

func (w *passWinners) beaten(ready int, hit, gain float64, limits *[3]RiskLimit) bool {
	const roundoff = 64 * 0x1p-52
	hit += roundoff
	gain += roundoff * max(1, gain)
	loss := 1 - hit

	study := &w.top[ready][0]
	if study[0][1].legs[0] == nil || study[0][1].key[0] <= -loss ||
		study[1][1].key[0] <= hit || study[2][1].key[0] <= gain {
		return false
	}

	if ready == 0 || hit+min(hit, gain) < loss {
		return true
	}
	for i, upper := range [3]float64{-loss, hit, gain} {
		if i != 2 && hit < loss {
			continue
		}
		if q := &w.top[ready][1][i][1]; q.legs[0] == nil || q.key[0] <= upper {
			return false
		}
		l := limits[i]
		if l.Configured() && l.AllowsLoss(loss, loss) {
			if q := &w.top[ready][2][i][1]; q.legs[0] == nil || q.key[0] <= upper {
				return false
			}
		}
	}
	return true
}

func dailyCross(a, b, c []dailyOption, offer func([]Leg, []string), limits *[3]RiskLimit, exclude, hold func([]Leg, []string) bool) {
	straight := passWinners{hold: hold, passes: []string{"3x1"}}
	system := passWinners{hold: hold, passes: []string{"2x1", "3x1"}}
	var legs [3]Leg
	if len(c) == 0 {
		straight.passes = []string{"2x1"}
	}
	var mixed, mixedB bool
	for _, z := range c {
		mixed = mixed || z.ready != c[0].ready
	}
	for _, y := range b {
		mixedB = mixedB || y.ready != b[0].ready
	}
	for i := range a {
		x := &a[i]
		legs[0] = x.leg
		for j := range b {
			y := &b[j]
			hit := x.prob * y.prob

			if len(c) > 0 && exclude == nil && (!x.ready || !mixed && !mixedB) {
				ready := 0
				if x.ready && y.ready && c[0].ready {
					ready = 1
				}
				z := &c[0]
				px := x.leg.SP * x.prob
				abcMax := 2*px*y.maxReturn*z.maxReturn + .005*hit*z.prob
				anyTwo := hit + (x.prob*(1-y.prob)+(1-x.prob)*y.prob)*z.prob
				pairsMax := 2*(px*(y.maxReturn+z.maxReturn)+y.maxReturn*z.maxReturn) + .005*(hit+(x.prob+y.prob)*z.prob)
				if straight.beaten(ready, hit*z.prob, abcMax/2, limits) && system.beaten(ready, anyTwo, (pairsMax+abcMax)/8, limits) {
					break
				}
			}
			if exclude != nil {
				legs[1] = y.leg
				if len(c) == 0 && exclude(legs[:2], straight.passes) {
					offer(slices.Clone(legs[:2]), straight.passes)
					continue
				}
			}
			ab := FixedPrize(2, x.leg.SP, y.leg.SP)
			one, other, none := x.prob*(1-y.prob), (1-x.prob)*y.prob, (1-x.prob)*(1-y.prob)
			if len(c) == 0 {
				p := DailyPlan{Stake: 2, MaxLoss: 2}
				p.Outcomes = []DailyOutcome{{ab, hit}, {0, one + other + none}}
				p.measure(p.Outcomes)
				straight.consider(&p, x, y, nil, limits)
				continue
			}
			ready := 0
			if x.ready && y.ready && c[0].ready {
				ready = 1
			}
			xy := 2 * x.leg.SP * y.leg.SP
			skipStraight, skipSystem := false, false
			for k := range c {
				z := &c[k]
				q, r := z.prob, 1-z.prob

				if (!mixed || !x.ready || !y.ready) && exclude == nil {
					tripleMax := xy*z.maxReturn + .005*q
					if !skipStraight {
						skipStraight = straight.beaten(ready, hit*q, hit*tripleMax/2, limits)
					}
					if !skipSystem {
						acMax, bcMax := 2*x.leg.SP*z.maxReturn+.005*q, 2*y.leg.SP*z.maxReturn+.005*q
						gainMax := (hit*(max(0, ab-8)+tripleMax) + x.prob*acMax + y.prob*bcMax) / 8
						skipSystem = system.beaten(ready, hit+(one+other)*q, gainMax, limits)
					}
					if skipStraight && skipSystem {
						break
					}
				}

				var heldStraight, heldSystem bool
				if exclude != nil {
					legs[2] = z.leg
					heldStraight = exclude(legs[:], straight.passes)
					heldSystem = exclude(legs[:], system.passes)
					if heldStraight {
						offer(slices.Clone(legs[:]), straight.passes)
					}
					if heldSystem {
						offer(slices.Clone(legs[:]), system.passes)
					}
				}
				if mixed {
					ready = 0
					if x.ready && y.ready && z.ready {
						ready = 1
					}
				}
				sp := z.leg.SP
				hi := xy*sp + .005
				testSingle := !skipStraight && !heldStraight && !straight.beaten(ready, hit*q, hit*q*(hi-2)/2, limits)
				testSystem := !skipSystem && !heldSystem
				if testSystem {
					acHi, bcHi := 2*x.leg.SP*sp+.005, 2*y.leg.SP*sp+.005
					anyTwo := hit + (one+other)*q
					gain := (hit*q*(ab+acHi+bcHi+hi-8) + hit*r*max(0, ab-8) + one*q*max(0, acHi-8) + other*q*max(0, bcHi-8)) / 8
					testSystem = !system.beaten(ready, anyTwo, gain, limits)
				}
				if !testSingle && !testSystem {
					continue
				}
				abc := FixedPrize(2, x.leg.SP, y.leg.SP, sp)
				if testSingle {
					miss := hit*r + one*q + one*r + other*q + other*r + none*q + none*r
					p := DailyPlan{Stake: 2, MaxLoss: 2}
					p.Outcomes = []DailyOutcome{{abc, hit * q}, {0, miss}}
					p.measure(p.Outcomes)
					straight.consider(&p, x, y, z, limits)
				}
				if !testSystem {
					continue
				}

				ac, bc := FixedPrize(2, x.leg.SP, z.leg.SP), FixedPrize(2, y.leg.SP, z.leg.SP)
				total := (math.Round(ab*100) + math.Round(ac*100) + math.Round(bc*100) + math.Round(abc*100)) / 100
				values := [5]DailyOutcome{{total, hit * q}, {ab, hit * r}, {ac, one * q}, {bc, other * q}, {0, one*r + other*r + none*q + none*r}}
				n := 0
				for _, o := range values {
					if o.Prob == 0 {
						continue
					}
					t := 0
					for t < n && values[t].Prize != o.Prize {
						t++
					}
					if t == n {
						values[n] = o
						n++
					} else {
						values[t].Prob += o.Prob
					}
				}
				bundle := DailyPlan{Stake: 8, MaxLoss: 8}
				bundle.Outcomes = values[:n]
				bundle.measure(bundle.Outcomes)
				system.consider(&bundle, x, y, z, limits)
			}
		}
	}
	straight.emit(offer)
	if len(c) > 0 {
		system.emit(offer)
	}
}
