package quant

import (
	"math"
	"slices"
)

type prize struct {
	legs  []int
	cents float64
}

type ticket struct {
	legs    []Leg
	games   [][]matchCase
	parlays []prize
	won     []bool
	k       int
}

// In a complete expansion, interchanging the same winning prices between
// fixtures leaves the sum of rounded prizes unchanged.
func (t ticket) sameChoices(a, b []matchCase) bool {
	if len(a) != len(b) {
		return false
	}
	for i, c := range a {
		if !t.dominates(c, b[i]) || !t.dominates(b[i], c) {
			return false
		}
	}
	return true
}

func (t ticket) mark(c matchCase, won bool) {
	for _, i := range c.hits {
		t.won[i] = won
	}
}

func (t ticket) pay(singles float64) float64 {
	total := singles
	for _, nt := range t.parlays {
		hit := true
		for _, i := range nt.legs {
			if !t.won[i] {
				hit = false
				break
			}
		}
		if hit {
			total += nt.cents
		}
	}
	return total
}

// Each pass includes every choice from its participating games. Replacing
// a set of winning prices with componentwise higher prices cannot lower any
// parlay payout. Single stakes may differ and must be compared separately.
func (t ticket) dominates(a, b matchCase) bool {
	if a.single < b.single || len(a.hits) < len(b.hits) {
		return false
	}
	for i, j := range b.hits {
		if t.legs[a.hits[i]].SP < t.legs[j].SP {
			return false
		}
	}
	return true
}

// With singles plus doubles, the higher single payout may use the
// lower SP. Compare the worst difference against each possible partner
// separately before deciding that both choices need to be searched.
func (t ticket) doubleAdvantage(a, b matchCase, game int, high bool, doubles map[[2]int]float64) bool {
	if doubles == nil {
		return false
	}
	delta := a.single - b.single
	for j, partners := range t.games {
		if j == game {
			continue
		}
		worst := math.Inf(1)
		for _, p := range partners {
			if high && len(p.hits) == 0 {
				continue
			}
			diff := 0.0
			for _, i := range p.hits {
				for _, x := range a.hits {
					diff += doubles[[2]int{x, i}]
				}
				for _, x := range b.hits {
					diff -= doubles[[2]int{x, i}]
				}
			}
			worst = math.Min(worst, diff)
		}
		delta += worst
	}
	return delta >= 0
}

func (t ticket) frontier(game int, high bool, doubles map[[2]int]float64) []matchCase {
	better := func(a, b matchCase) bool {
		if !high {
			a, b = b, a
		}
		return t.dominates(a, b) || t.doubleAdvantage(a, b, game, high, doubles)
	}
	var keep []matchCase
	for _, c := range t.games[game] {
		if len(c.hits) == 0 {
			continue
		}
		dropped := false
		for i := 0; i < len(keep); {
			if better(keep[i], c) {
				dropped = true
				break
			}
			if better(c, keep[i]) {
				keep[i] = keep[len(keep)-1]
				keep = keep[:len(keep)-1]
			} else {
				i++
			}
		}
		if !dropped {
			keep = append(keep, c)
		}
	}
	return keep
}

func (t ticket) bounds() (float64, float64) {
	// A single option per fixture lets every note win together. Exactly
	// the k fixtures of a cheapest shortest note can also win in isolation.
	if len(t.legs) == len(t.games) && t.k >= 2 {
		lo, hi := math.Inf(1), 0.
		for _, p := range t.parlays {
			hi += p.cents
			if len(p.legs) == t.k {
				lo = math.Min(lo, p.cents)
			}
		}
		return lo, hi
	}
	// For singles the minimum positive sum includes every forced win,
	// or just the cheapest winning game when all games can miss.
	if len(t.parlays) == 0 {
		lo, hi, cheapest := 0.0, 0.0, math.Inf(1)
		for _, cases := range t.games {
			a, b := math.Inf(1), 0.0
			for _, c := range cases {
				a = math.Min(a, c.single)
				b = math.Max(b, c.single)
				if c.single > 0 {
					cheapest = math.Min(cheapest, c.single)
				}
			}
			lo += a
			hi += b
		}
		if lo == 0 && hi > 0 {
			lo = cheapest
		}
		return lo, hi
	}
	var doubles map[[2]int]float64
	if len(t.legs) > len(t.games) && len(t.games) > 2 && !slices.ContainsFunc(t.parlays, func(p prize) bool { return len(p.legs) != 2 }) {
		doubles = make(map[[2]int]float64, 2*len(t.parlays))
		for _, nt := range t.parlays {
			i, j := nt.legs[0], nt.legs[1]
			doubles[[2]int{i, j}], doubles[[2]int{j, i}] = nt.cents, nt.cents
		}
	}
	return t.extreme(false, doubles), t.extreme(true, doubles)
}

// Minimise over exactly k winning games (or all forced wins if more).
// Additional hits cannot reduce a payout. For the maximum, fix dominated
// choices before branching and prune with the best SP per market.
func (t ticket) extreme(high bool, doubles map[[2]int]float64) float64 {
	type decision struct {
		choices  []matchCase
		canMiss  bool
		upper    matchCase
		previous int
		selected int
	}
	var branches []decision
	fixed, upper := 0.0, 0.0
	forced, optional := 0, 0
	for idx, cases := range t.games {
		d := decision{choices: t.frontier(idx, high, doubles), previous: -1}
		for _, c := range cases {
			if len(c.hits) == 0 {
				d.canMiss = true
			}
		}
		if !d.canMiss {
			forced++
		}
		if len(d.choices) == 1 && (high || !d.canMiss) {
			t.mark(d.choices[0], true)
			fixed += d.choices[0].single
			continue
		}
		if high {
			top := map[string]int{}
			for _, c := range d.choices {
				d.upper.single = math.Max(d.upper.single, c.single)
				for _, i := range c.hits {
					l := t.legs[i]
					if prev, ok := top[l.Play]; !ok || t.legs[prev].SP < l.SP {
						top[l.Play] = i
					}
				}
			}
			for _, i := range top {
				d.upper.hits = append(d.upper.hits, i)
			}
			t.mark(d.upper, true)
			upper += d.upper.single
		} else if d.canMiss {
			optional++
		}
		if len(d.choices) > 1 && (high || !d.canMiss) {
			for j := len(branches) - 1; j >= 0; j-- {
				if (high || !branches[j].canMiss) && t.sameChoices(d.choices, branches[j].choices) {
					d.previous = j
					break
				}
			}
		}
		branches = append(branches, d)
	}
	best := math.Inf(1)
	if high {
		best = 0
	}
	var search func(int, int, int, float64)
	search = func(i, need, left int, amount float64) {
		if i == len(branches) {
			if high {
				best = math.Max(best, t.pay(amount))
			} else if need == 0 {
				best = math.Min(best, t.pay(amount))
			}
			return
		}
		d := branches[i]
		if high {
			if t.pay(amount) <= best {
				return
			}
			t.mark(d.upper, false)
			amount -= d.upper.single
		} else if d.canMiss {
			left--
			if left >= need {
				search(i+1, need, left, amount)
			}
			if need == 0 {
				return
			}
			need--
		}
		first := 0
		if d.previous >= 0 {
			first = branches[d.previous].selected
		}
		for j := first; j < len(d.choices); j++ {
			branches[i].selected = j
			c := d.choices[j]
			t.mark(c, true)
			search(i+1, need, left, amount+c.single)
			t.mark(c, false)
		}
		if high {
			t.mark(d.upper, true)
		}
	}
	search(0, max(0, t.k-forced), optional, fixed+upper)
	clear(t.won)
	return best
}

// A complete ticket's parlay payout depends on the multiset of winning
// price vectors, irrespective of fixture order. Keep one representative
// per vector multiset and single return. For singles the key is just cents.
func (t ticket) profit(stake float64) (float64, bool) {
	profit := 0.0
	ok := t.eachPayout(stake, func(paid, p float64) {
		if paid > stake {
			profit += p
		}
	})
	if !ok {
		return 0, true
	}
	return profit, false
}

// A finite cutoff is for a threshold query only: once the single returns
// exceed it the other notes cannot change the answer. +Inf prices every path.
func (t ticket) eachPayout(cutoff float64, emit func(cents, probability float64)) bool {
	// Daily singles, split stakes and small combinations need no path map.
	if len(t.legs) <= 3 {
		var walk func(int, float64, float64)
		walk = func(i int, paid, p float64) {
			if i == len(t.games) {
				emit(t.pay(paid), p)
				return
			}
			for _, c := range t.games[i] {
				if c.prob > 0 {
					t.mark(c, true)
					walk(i+1, paid+c.single, p*c.prob)
					t.mark(c, false)
				}
			}
		}
		walk(0, 0, 1)
		return true
	}
	type key struct {
		singles float64
		prices  string
	}
	type path struct {
		p    float64
		hits []int
	}
	dist := map[key]path{{}: {p: 1}}
	var shapes []matchCase
	for _, cases := range t.games {
		next := make(map[key]path)
		for _, c := range cases {
			if c.prob <= 0 {
				continue
			}
			label := ""
			if len(t.parlays) > 0 && len(c.hits) > 0 {
				// Single returns are already a separate part of the key.
				shape := matchCase{hits: c.hits}
				id := 0
				for id < len(shapes) && !(t.dominates(shape, shapes[id]) && t.dominates(shapes[id], shape)) {
					id++
				}
				if id == len(shapes) {
					shapes = append(shapes, shape)
				}
				label = string(rune(id + 1))
			}
			for k, v := range dist {
				p := v.p * c.prob
				k.singles += c.single
				if k.singles > cutoff {
					emit(k.singles, p)
					continue
				}
				if label != "" {
					index := len(k.prices)
					for pos, r := range k.prices {
						if string(r) > label {
							index = pos
							break
						}
					}
					k.prices = k.prices[:index] + label + k.prices[index:]
				}
				row, exists := next[k]
				if !exists && len(t.parlays) > 0 {
					row.hits = append(slices.Clip(v.hits), c.hits...)
				}
				row.p += p
				next[k] = row
			}
		}
		dist = next
		// A sparse distribution can still grow exponentially when all prices
		// differ. Keep the quote, hit DP and EV independent of that expansion.
		if len(dist) > MaxNotes && len(t.parlays) > 0 {
			return false
		}
	}
	for k, v := range dist {
		for _, i := range v.hits {
			t.won[i] = true
		}
		emit(t.pay(k.singles), v.p)
		for _, i := range v.hits {
			t.won[i] = false
		}
	}
	return true
}
