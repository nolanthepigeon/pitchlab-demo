package quant

import (
	"math"
	"slices"
	"sort"
)

// A match contributes one of these mutually exclusive sets of winning legs.
// The amounts are cents, rounded once per note just as in settlement.
type matchCase struct {
	hits   []int
	single float64
	prob   float64
}

type OutcomeBounds struct {
	Hit    [2]float64 `json:"hit"`
	Profit [2]float64 `json:"profit"`
}

// All four intersections are feasible. The two marginals constrain their
// overlap; each payout event is linear in it and bounded by the endpoints.
func boundTwoSelections(cases []matchCase, legs []Leg, mm MatchModel, cost float64) *OutcomeBounds {
	a, b := legModelProb(mm, legs[0].Play, legs[0].Opt), legModelProb(mm, legs[1].Play, legs[1].Opt)
	if a < 0 || b < 0 || a > 1 || b > 1 {
		return nil
	}
	var out OutcomeBounds
	for i, both := range [2]float64{math.Max(0, a+b-1), math.Min(a, b)} {
		out.Hit[i] = math.Min(1, a+b-both)
		for _, v := range cases {
			if v.single <= cost {
				continue
			}
			p := both
			if len(v.hits) == 1 {
				p = [2]float64{a, b}[v.hits[0]] - both
			}
			out.Profit[i] += math.Max(0, p)
		}
	}
	slices.Sort(out.Hit[:])
	slices.Sort(out.Profit[:])
	return &out
}

type planOdds struct {
	ticket                              ticket
	bounds                              *OutcomeBounds
	hit, profit, expected               float64
	weighted, unknownHit, unknownProfit bool
}

// A quoted handicap market has its own de-vig when evaluated alone. When
// both sides of an exact partition occur on a ticket, use the primary 1X2
// marginal for the common event. Never add two independent market estimates.
func ticketMarginal(mm MatchModel, legs []Leg, indices []int, i int) float64 {
	l := legs[i]
	if l.Play == "rq" && l.Hcap != nil &&
		(*l.Hcap == -1 && l.Opt == 2 || *l.Hcap == 1 && l.Opt == 0) {
		for _, j := range indices {
			s := legs[j]
			if s.Play == "spf" && s.Opt == 2-l.Opt {
				p := mm.Model.SPF[s.Opt]
				if p > 0 || mm.Model.SPF[0]+mm.Model.SPF[1]+mm.Model.SPF[2] == 1 {
					return 1 - p
				}
			}
		}
	}
	return legModelProb(mm, l.Play, l.Opt)
}

// Distinguish the five markets, including all three "other score" buckets.
// Beyond the last explicit score and 7+ goals only the goal difference and
// whether each side scored matter. A half-time lead requires that side to score.
func matchCases(legs []Leg, indices []int, mm *MatchModel) ([]matchCase, bool) {
	if len(indices) == 1 {
		l := legs[indices[0]]
		p := 0.
		if mm != nil {
			p = legModelProb(*mm, l.Play, l.Opt)
		}
		return []matchCase{{hits: indices, prob: p}, {prob: 1 - p}}, mm != nil && p >= 0 && p <= 1
	}
	markets := map[string]int{"spf": 0, "rq": 1, "crs": 2, "ttg": 3, "hafu": 4}
	var use [5]bool
	var options [5]map[int][]int
	hcap, n := 0, 0
	for _, i := range indices {
		l := legs[i]
		k := markets[l.Play]
		if !use[k] {
			use[k] = true
			n++
			options[k] = make(map[int][]int)
		}
		options[k][l.Opt] = append(options[k][l.Opt], i)
		if l.Play == "rq" && l.Hcap != nil {
			hcap = *l.Hcap
		}
	}
	var cases []matchCase
	if n == 1 {
		play := legs[indices[0]].Play
		byOpt := options[markets[play]]
		mass := 0.0
		count := [...]int{3, 3, 31, 8, 9}[markets[play]]
		for opt := 0; opt < count; opt++ {
			if hits := byOpt[opt]; len(hits) > 0 {
				c := matchCase{hits: hits}
				if mm != nil {
					c.prob = legModelProb(*mm, play, opt)
					mass += c.prob
				}
				cases = append(cases, c)
			}
		}
		if len(byOpt) < count {
			cases = append(cases, matchCase{prob: math.Max(0, 1-mass)})
		}
		return cases, mm != nil && mass <= 1.000001 && (len(byOpt) < count || math.Abs(mass-1) < 0.000001)
	}

	// The score grid provides the joint law for exact score and total goals.
	// Blended 1X2, handicap and half-time probabilities need not have that law.
	grid := mm != nil && !mm.Model.MarketGoals && !use[0] && !use[1] && !use[4] && len(mm.Model.Grid) > 0
	if len(indices) == 2 {
		return twoMatchCases(legs, indices, mm, hcap, grid)
	}
	seen := make(map[[5]int]int)
	total := 0.0
	// For goal differences of seven or more every score falls into both
	// the 7+ bucket and "other". The three line relations still exist.
	hcap = max(-7, min(7, hcap))
	limit := GridN
	for h := 0; h <= limit; h++ {
		for a := 0; a <= limit; a++ {
			ft := [2]int{h, a}
			dir := Outcome("spf", ft, [2]int{}, 0)
			opts := [5]int{dir, Outcome("rq", ft, [2]int{}, hcap), Outcome("crs", ft, [2]int{}, 0), min(7, h+a), 0}
			for half := 0; half < 3; half++ {
				if !use[4] && half != 1 || half == 0 && h == 0 || half == 2 && a == 0 {
					continue
				}
				opts[4] = half*3 + dir
				var key [5]int
				for k, o := range opts {
					if len(options[k][o]) > 0 {
						key[k] = o + 1
					}
				}
				j, ok := seen[key]
				if !ok {
					j = len(cases)
					seen[key] = j
					var c matchCase
					for k, o := range key {
						if o > 0 {
							c.hits = append(c.hits, options[k][o-1]...)
						}
					}
					cases = append(cases, c)
				}
				if grid && h < len(mm.Model.Grid) && a < len(mm.Model.Grid[h]) {
					p := mm.Model.Grid[h][a]
					cases[j].prob += p
					total += p
				}
			}
		}
	}
	if mm == nil {
		return cases, false
	}
	if grid && math.Abs(total-1) < 1e-6 {
		return cases, true
	}
	return cases, resolveMarginals(cases, legs, indices, *mm)
}

// Eliminate known atoms from the marginal equations. This resolves identical,
// nested and disjoint events even without a score grid. Leave a genuinely
// undetermined overlap unpriced instead of multiplying same-match marginals.
func resolveMarginals(cases []matchCase, legs []Leg, indices []int, mm MatchModel) bool {
	for i := range cases {
		cases[i].prob = -1
	}
	for {
		progress := false
		// Also use the complement of each marginal. For a two-event
		// cover with overlap, the two exclusive atoms are its complements.
		for row := -1; row < 2*len(indices); row++ {
			left := 1.0
			var idx int
			if row >= 0 {
				idx = indices[row/2]
				left = ticketMarginal(mm, legs, indices, idx)
				if row%2 == 1 {
					left = 1 - left
				}
			}
			unknown := -1
			for j, c := range cases {
				if row >= 0 && slices.Contains(c.hits, idx) != (row%2 == 0) {
					continue
				}
				if c.prob >= 0 {
					left -= c.prob
				} else if unknown == -1 {
					unknown = j
				} else {
					unknown = -2
				}
			}
			if left < -1e-6 || unknown == -1 && left > 1e-6 {
				return false
			}
			if unknown >= 0 {
				cases[unknown].prob = math.Max(0, left)
				progress = true
			}
		}
		if !progress {
			break
		}
	}
	for _, c := range cases {
		if c.prob < 0 {
			return false
		}
	}
	return true
}

// All passes expand over every subset of k distinct matches. A hit therefore
// means at least the smallest requested k matches each have a winning option.
func pricePlan(info *PlanSummary, byM map[int][]int, legs []Leg, mult int, models map[int]MatchModel) planOdds {
	var r planOdds
	singles := make([]float64, len(legs))
	t := ticket{legs: legs, won: make([]bool, len(legs)), k: 8}
	for _, note := range info.Notes {
		units := mult
		if len(note) == 1 && legs[note[0]].Mult > 0 {
			units = legs[note[0]].Mult
			r.weighted = true
		}
		info.Stake += float64(2 * units)
		t.k = min(t.k, len(note))
		var sp [8]float64
		p := 1.0
		for j, i := range note {
			l := legs[i]
			sp[j] = l.SP
			if models != nil {
				p *= ticketMarginal(models[l.M], legs, byM[l.M], i)
			}
		}
		pay := FixedPrize(float64(2*units), sp[:len(note)]...)
		r.expected += p * pay
		cents := math.Round(pay * 100)
		if len(note) == 1 {
			singles[note[0]] = cents
		} else {
			t.parlays = append(t.parlays, prize{note, cents})
		}
	}
	dp := make([]float64, t.k+1)
	dp[0] = 1
	for _, m := range info.Matches {
		mm, ok := models[m]
		var model *MatchModel
		if ok {
			model = &mm
		}
		cases, known := matchCases(legs, byM[m], model)
		if !known {
			r.unknownHit = true
		}
		hit := 0.0
		for j := range cases {
			c := &cases[j]
			if len(c.hits) > 0 {
				hit += c.prob
			}
			for _, i := range c.hits {
				c.single += singles[i]
			}
			if len(c.hits) > 1 {
				sort.Slice(c.hits, func(a, b int) bool { return legs[c.hits[a]].SP > legs[c.hits[b]].SP })
			}
		}
		if !known && ok && len(info.Matches) == 1 && len(legs) == 2 && len(cases) == 4 {
			r.bounds = boundTwoSelections(cases, legs, mm, info.Stake*100)
		}
		t.games = append(t.games, cases)
		hit = math.Min(1, hit)
		dp[t.k] += dp[t.k-1] * hit
		for j := t.k - 1; j > 0; j-- {
			dp[j] = dp[j]*(1-hit) + dp[j-1]*hit
		}
		dp[0] *= 1 - hit
	}
	lo, hi := t.bounds()
	info.MinHitPrize, info.MaxPrize = lo/100, hi/100
	r.ticket = t
	if models == nil {
		return r
	}
	if !r.unknownHit {
		r.hit = math.Min(1, dp[t.k])
	}
	switch {
	case hi <= info.Stake*100:
		r.profit = 0
	case r.unknownHit:
		r.unknownProfit = true
	case lo > info.Stake*100:
		r.profit = r.hit
	default:
		r.profit, r.unknownProfit = t.profit(info.Stake * 100)
	}
	return r
}

// Two split selections have just four possible membership masks. Keep
// feasibility separate from probability, including possible zero-mass paths.
func twoMatchCases(legs []Leg, idx []int, mm *MatchModel, hcap int, grid bool) ([]matchCase, bool) {
	x, y := legs[idx[0]], legs[idx[1]]
	hcap = max(-7, min(7, hcap))
	var present [4]bool
	var mass [4]float64
	var total float64
	for h := 0; h <= GridN; h++ {
		for a := 0; a <= GridN; a++ {
			ft := [2]int{h, a}
			xo, yo := Outcome(x.Play, ft, [2]int{}, hcap), Outcome(y.Play, ft, [2]int{}, hcap)
			for half := 0; half < 3; half++ {
				if half == 0 && h == 0 || half == 2 && a == 0 {
					continue
				}
				mask := 0
				if x.Play == "hafu" {
					xo = half*3 + xo%3
				}
				if y.Play == "hafu" {
					yo = half*3 + yo%3
				}
				if x.Opt == xo {
					mask++
				}
				if y.Opt == yo {
					mask += 2
				}
				present[mask] = true
				if grid && h < len(mm.Model.Grid) && a < len(mm.Model.Grid[h]) {
					p := mm.Model.Grid[h][a]
					mass[mask] += p
					total += p
				}
				if x.Play != "hafu" && y.Play != "hafu" {
					break
				}
			}
		}
	}
	// The payout search sorts simultaneous hits by price in place.
	hits := [4][]int{nil, idx[:1], idx[1:], slices.Clone(idx)}
	cases := make([]matchCase, 0, 4)
	for k, ok := range present {
		if ok {
			cases = append(cases, matchCase{hits: hits[k], prob: mass[k]})
		}
	}
	if mm == nil {
		return cases, false
	}
	if grid && math.Abs(total-1) < 1e-6 {
		return cases, true
	}
	return cases, resolveMarginals(cases, legs, idx, *mm)
}
