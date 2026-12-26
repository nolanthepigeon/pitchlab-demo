package service

import (
	"cmp"
	"math"
	"slices"
)

type ArchiveStats struct {
	FirstSaved   int64          `json:"firstSaved,omitempty"`
	LosingRun    int            `json:"losingRun"`
	Drawdown     float64        `json:"drawdown"`
	PaidLoss     int            `json:"paidLoss"`
	Samples      int            `json:"samples"`
	Hits         int            `json:"hits"`
	ScoreSamples int            `json:"scoreSamples"`
	ScoreHits    int            `json:"scoreHits"`
	Pending      int            `json:"pending"`
	Excluded     map[string]int `json:"excluded"`
	Profit       int            `json:"profit"`
	Even         int            `json:"even"`
	Loss         int            `json:"loss"`
	Stake        float64        `json:"stake"`
	Payout       float64        `json:"payout"`
	Net          float64        `json:"net"`
	DailySamples int            `json:"dailySamples"`
	DailyProfit  int            `json:"dailyProfit"`
	DailyEven    int            `json:"dailyEven"`
	DailyLoss    int            `json:"dailyLoss"`
	MatchProfit  int            `json:"matchProfit"`
	MatchEven    int            `json:"matchEven"`
	MatchLoss    int            `json:"matchLoss"`
}

func archiveStats(items []ArchiveItem, view string) ArchiveStats {
	s := ArchiveStats{Excluded: map[string]int{}}
	saved := map[int]*ArchiveLeg{}
	var settled []*ArchiveItem
	addCall := func(c ArchiveCall) {
		if c.Hit != nil {
			s.Samples++
			if *c.Hit {
				s.Hits++
			}
		}
		if c.ScoreHit != nil {
			s.ScoreSamples++
			if *c.ScoreHit {
				s.ScoreHits++
			}
		}
	}
	for _, it := range items {
		if !it.Counted {
			continue
		}
		if it.Status == "pending" {
			s.Pending++
		}
		// Strategy already counts the published match pick. Only the saved
		// perspective scores linked reports, once per in-scope match.
		if view == "saved" && it.Kind == "saved" && it.Status != "cancelled" && it.Status != "void" {
			for i := range it.Legs {
				leg := &it.Legs[i]
				if !leg.selected || leg.Version == 0 {
					continue
				}
				if old, ok := saved[leg.M]; !ok {
					saved[leg.M] = leg
				} else if old != nil && old.Version != leg.Version {
					saved[leg.M] = nil
				}
			}
		}
		if it.Status == "pending" {
			continue
		}
		if it.Kind == "saved" && it.Net != nil {
			settled = append(settled, &it)
			if *it.Net < 0 && *it.Payout > 0 {
				s.PaidLoss++
			}
			switch {
			case *it.Net > 0:
				s.Profit++
			case *it.Net < 0:
				s.Loss++
			default:
				s.Even++
			}
			s.Stake += it.Stake
			s.Payout += *it.Payout
		} else if it.Kind == "match" && it.Net != nil {
			switch {
			case *it.Net > 0:
				s.MatchProfit++
			case *it.Net < 0:
				s.MatchLoss++
			default:
				s.MatchEven++
			}
		} else if it.Kind == "daily" && it.Net != nil {
			s.DailySamples++
			switch {
			case *it.Net > 0:
				s.DailyProfit++
			case *it.Net < 0:
				s.DailyLoss++
			default:
				s.DailyEven++
			}
		} else if it.Reason != "" {
			s.Excluded[it.Reason]++
		} else {
			addCall(it.ArchiveCall)
		}
	}
	for _, c := range saved {
		if c == nil {
			s.Excluded["同场采用多个版本，分单查看"]++
		} else if c.Reason != "" {
			s.Excluded[c.Reason]++
		} else {
			c.Counted = c.Hit != nil
			addCall(c.ArchiveCall)
		}
	}
	// Reconstruct in save order, independent of page order and result corrections.
	slices.SortFunc(settled, func(a, b *ArchiveItem) int {
		if a.At != b.At {
			return cmp.Compare(a.At, b.At)
		}
		return cmp.Compare(a.BetID, b.BetID)
	})
	var balance, high, draw int64
	run := 0
	for i, it := range settled {
		if i == 0 {
			s.FirstSaved = it.At
		}
		amount := int64(math.Round(*it.Net * 100))
		balance += amount
		high = max(high, balance)
		draw = max(draw, high-balance)
		if amount < 0 {
			run++
			s.LosingRun = max(s.LosingRun, run)
		} else {
			run = 0
		}
	}
	s.Drawdown = float64(draw) / 100
	s.Stake = math.Round(s.Stake*100) / 100
	s.Payout = math.Round(s.Payout*100) / 100
	s.Net = math.Round((s.Payout-s.Stake)*100) / 100
	return s
}
