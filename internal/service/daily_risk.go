package service

import (
	"cmp"
	"math"
	"slices"

	"pitchlab/internal/quant"
)

var dailyRiskLevels = [...]string{"保守", "稳健", "激进"}

// Candidates arrive already priced, sized and checked against the sale rules.
// Keep only the personal optima (including exact ties) on each track.
type dailySelector struct {
	budget  float64
	exposed map[int]bool
	limits  *[3]quant.RiskLimit
	held    map[int]float64

	daily                                                              bool
	runner                                                             dailyLeaders
	declined, blocked, reserved, awaiting, tied, limited, unaffordable dailyLeaders
	pending                                                            []BetRecord
	study                                                              dailyLeaders
	action                                                             dailyLeaders
}

type dailyLeaders [3][]dailyRiskChoice

type dailyRiskChoice struct {
	plan quant.DailyPlan
	key  [10]float64
	ids  []int
}

func newDailySelector(budget float64, exposed map[int]bool) *dailySelector {
	return &dailySelector{budget: budget, exposed: exposed}
}

// Rank the executable simulations and the broader research pool separately.
// The study can remain visible when the account cannot afford a unit.
func (s *dailySelector) add(p quant.DailyPlan, executable bool) {
	if !p.Known || len(p.Legs) == 0 || !(p.Stake > 0 && p.Profit > 0) ||
		p.MaxLoss < 0 || p.MaxLoss > p.Stake || math.IsNaN(p.EV) || math.IsInf(p.EV, 0) {
		return
	}
	s.collect(p, executable, nil)
}

// A held position is identified by its selections, even after a price change.
// Confirmation separately requires the exact price, multiplier and origin.
func samePosition(a, b []quant.Leg, pa, pb []string) bool {
	if len(a) != len(b) || len(pa) != len(pb) {
		return false
	}
	for _, v := range pa {
		if !slices.Contains(pb, v) {
			return false
		}
	}
	for _, l := range a {
		if !slices.ContainsFunc(b, func(o quant.Leg) bool {
			return l.M == o.M && l.Play == o.Play && l.Opt == o.Opt && (l.Play != "rq" || l.Hcap != nil && o.Hcap != nil && *l.Hcap == *o.Hcap)
		}) {
			return false
		}
	}
	return true
}

func (s *dailySelector) existing(legs []quant.Leg, passes []string) *BetRecord {
	for i := range s.pending {
		b := &s.pending[i]
		if samePosition(legs, b.Legs, passes, b.Passes) {
			return b
		}
	}
	return nil
}

func (s *dailySelector) collect(p quant.DailyPlan, executable bool, excluded *dailyLeaders) {
	var ids []int
	held := 0
	for _, leg := range p.Legs {
		if !slices.Contains(ids, leg.M) {
			ids = append(ids, leg.M)
			if s.exposed[leg.M] || s.held[leg.M] > 0 {
				held++
			}
		}
	}
	slices.Sort(ids)
	s.study.consider(p, ids, held)
	if excluded != nil {
		excluded.consider(p, ids, held)
		return
	}
	if !executable || p.Stake > s.budget {
		return
	}
	owned := s.existing(p.Legs, p.Passes) != nil
	for i := range s.action {
		if s.daily && !p.DailyFit(i) {
			s.declined.keep(i, p, ids, held)
			continue
		}
		if s.limits != nil && !s.limits[i].Accepts(&p) {
			s.blocked.keep(i, p, ids, held)
			continue
		}
		if owned {
			s.reserved.keep(i, p, ids, held)
			continue
		}
		// Maintain the best distinct lower-ranked alternative as well as
		// the equally ranked choices used for cross-profile diversification.
		if best := s.action[i]; len(best) > 0 {
			k := p.RiskKey(i, held)
			switch slices.Compare(k[:], best[0].key[:]) {
			case 1:
				s.runner[i] = slices.Clone(best)
			case -1:
				s.runner.keep(i, p, ids, held)
				continue
			case 0:
				if !slices.Equal(p.Outcomes, best[0].plan.Outcomes) {
					s.runner.keep(i, p, ids, held)
					continue
				}
			}
		}
		s.action.keep(i, p, ids, held)
	}
}

func (b dailyLeaders) first(i int) *quant.DailyPlan {
	if len(b[i]) == 0 {
		return nil
	}
	return &b[i][0].plan
}

func (s *dailySelector) next(i int, p *quant.DailyPlan) *quant.DailyPlan {
	if p == nil {
		return nil
	}
	for _, pool := range [][]dailyRiskChoice{s.action[i], s.runner[i]} {
		for j := range pool {
			q := &pool[j].plan
			if !samePosition(p.Legs, q.Legs, p.Passes, q.Passes) {
				return q
			}
		}
	}
	return nil
}

func (b *dailyLeaders) consider(p quant.DailyPlan, ids []int, held int) {
	for i := range b {
		b.keep(i, p, ids, held)
	}
}

func (b *dailyLeaders) keep(i int, p quant.DailyPlan, ids []int, held int) {
	key := p.RiskKey(i, held)
	if len(b[i]) > 0 {
		switch slices.Compare(key[:], b[i][0].key[:]) {
		case -1:
			return
		case 0:
			if !slices.Equal(p.Outcomes, b[i][0].plan.Outcomes) {
				return
			}
		case 1:
			b[i] = b[i][:0]
		}
	}
	b[i] = append(b[i], dailyRiskChoice{p, key, ids})
}

func (s *dailySelector) choose(risk string, actionable bool) *quant.DailyPlan {
	i := slices.Index(dailyRiskLevels[:], risk)
	if i < 0 {
		return nil
	}
	return s.choices(actionable)[i]
}

// Minimise the number of shared fixtures across pairs of profiles, strictly
// within ties on all personal metrics. Shared fixtures count once per pair,
// even for different markets or several selections on one fixture.
func (s *dailySelector) choices(actionable bool) [3]*quant.DailyPlan {
	b := &s.study
	if actionable {
		b = &s.action
	}
	var result [3]*quant.DailyPlan
	var order []int
	for i := range b {
		if len(b[i]) > 0 {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(i, j int) int { return cmp.Compare(len(b[i]), len(b[j])) })
	for i := range b {
		slices.SortStableFunc(b[i], func(x, y dailyRiskChoice) int {
			return slices.Compare(x.ids, y.ids)
		})
	}
	var selected [3]*dailyRiskChoice
	best := math.MaxInt
	var search func(int, int)
	search = func(depth, cost int) {
		if depth == len(order) {
			best = cost
			for i, c := range selected {
				if c == nil {
					continue
				}
				p := c.plan
				result[i] = &p
			}
			return
		}
		i := order[depth]
		for j := range b[i] {
			if cost >= best {
				break
			}
			c := &b[i][j]
			if j > 0 && slices.Equal(c.ids, b[i][j-1].ids) {
				continue
			}
			next := cost
			for _, k := range order[:depth] {
				for _, id := range c.ids {
					if slices.Contains(selected[k].ids, id) {
						next++
					}
				}
			}
			if next < best {
				selected[i] = c
				search(depth+1, next)
			}
		}
	}
	search(0, 0)
	return result
}
