package quant

import (
	"math"
	"slices"
)

type HeldComparison struct {
	Known, PreferSecond bool
	Loss                [2]float64
}

func CompareHeld(held []DailyPlan, a, b *DailyPlan, models map[int]MatchModel) HeldComparison {
	if len(held) == 0 || a == nil || b != nil && a.Stake != b.Stake {
		return HeldComparison{}
	}
	var book ticket
	var ids []int
	groups := map[int][]int{}
	lines := map[int]int{}
	var cuts [2]int
	stake := a.Stake
	tickets := append(slices.Clip(held), *a)
	if b != nil {
		tickets = append(tickets, *b)
	}
	for k, p := range tickets {
		if k < len(held) {
			stake += p.Stake
		} else {
			cuts[k-len(held)] = len(book.parlays)
		}
		info := ExpandPlan(p.Legs, p.Passes, p.Mult)
		if info.Count == 0 || info.Stake != p.Stake || len(info.Passes) != len(p.Passes) {
			return HeldComparison{}
		}
		off := len(book.legs)
		for _, l := range p.Legs {
			if !dailyQuote(l) || !dailyMarginalKnown(models[l.M], l) {
				return HeldComparison{}
			}
			if l.Play == "rq" {
				if h, ok := lines[l.M]; ok && h != *l.Hcap {
					return HeldComparison{}
				}
				lines[l.M] = *l.Hcap
			}
			if groups[l.M] == nil {
				ids = append(ids, l.M)
			}
			groups[l.M] = append(groups[l.M], len(book.legs))
			book.legs = append(book.legs, l)
		}
		for _, note := range info.Notes {
			units := p.Mult
			if len(note) == 1 && p.Legs[note[0]].Mult > 0 {
				units = p.Legs[note[0]].Mult
			}
			var prices []float64
			for i, j := range note {
				prices = append(prices, p.Legs[j].SP)
				note[i] += off
			}
			book.parlays = append(book.parlays, prize{note, math.Round(FixedPrize(float64(2*units), prices...) * 100)})
		}
	}
	if b == nil {
		cuts[1] = len(book.parlays)
	}
	size := 1
	for _, id := range ids {
		m := models[id]
		cases, ok := matchCases(book.legs, groups[id], &m)
		if !ok {
			return HeldComparison{}
		}
		cases = slices.DeleteFunc(cases, func(c matchCase) bool { return c.prob <= 0 })

		if len(cases) == 0 || size > MaxNotes/len(cases) {
			return HeldComparison{}
		}
		size *= len(cases)
		book.games = append(book.games, cases)
	}
	book.won = make([]bool, len(book.legs))
	old, left, right := book, book, book
	old.parlays = book.parlays[:cuts[0]]
	left.parlays = book.parlays[cuts[0]:cuts[1]]
	right.parlays = book.parlays[cuts[1]:]
	delta := map[int]float64{}
	var points []int
	var means [2]float64
	res := HeldComparison{Known: true}
	var visit func(int, float64)
	visit = func(i int, mass float64) {
		if i < len(book.games) {
			for _, c := range book.games[i] {
				book.mark(c, true)
				visit(i+1, mass*c.prob)
				book.mark(c, false)
			}
			return
		}
		base := old.pay(0) - stake*100

		for j, pay := range [2]float64{left.pay(0), right.pay(0)} {
			if j == 1 && b == nil {
				pay = a.Stake * 100
			}
			net := int(base + pay)
			if net < 0 {
				res.Loss[j] += mass
			}
			means[j] += mass * pay / 100
			if _, ok := delta[net]; !ok {
				points = append(points, net)
			}
			delta[net] += mass * float64(1-2*j)
		}
	}
	visit(0, 1)

	eps := float64(size+len(book.legs)) * (math.Nextafter(1, 2) - 1)
	for i, p := range []*DailyPlan{a, b} {
		if p == nil {
			continue
		}
		if math.Abs(means[i]-p.Stake-p.EV) > eps*max(p.MaxPrize, p.Stake) {
			return HeldComparison{}
		}
	}
	slices.Sort(points)
	var diff float64
	for _, x := range points {
		diff += delta[x]
		if diff < -eps {
			res.PreferSecond = false
			break
		}
		if diff > eps {
			res.PreferSecond = true
		}
	}
	return res
}
