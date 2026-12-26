package service

import (
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"pitchlab/internal/providers"
)

// Compare with the published edition, so small successive moves accumulate.
// These thresholds control when to request copy. They never enter the forecast.
func marketJump(old, next columnContext) bool {
	a, b := old.Analysis, next.Analysis
	if (a == nil) != (b == nil) || (a != nil && (a.Method != b.Method || a.Play != b.Play || a.Featured != b.Featured || !reflect.DeepEqual(a.Opt, b.Opt))) ||
		old.Direction != "" && old.Direction != next.Direction || old.KOISO != "" && old.KOISO != next.KOISO || old.MatchDate != "" && old.MatchDate != next.MatchDate || (old.SP == nil) != (next.SP == nil) {
		return true
	}
	if old.SP != nil {
		for i, v := range old.SP {
			if math.Abs(old.Probabilities[i]-next.Probabilities[i])+1e-10 >= .02 || quoteJump(v, next.SP[i]) {
				return true
			}
		}
	}
	left, prices, _ := strings.Cut(old.RQQuote, " SP ")
	right, latest, _ := strings.Cut(next.RQQuote, " SP ")
	if left != right {
		return true
	}
	if prices != latest {
		prev, now := strings.Split(strings.TrimSuffix(prices, "。"), " / "), strings.Split(strings.TrimSuffix(latest, "。"), " / ")
		if len(prev) != len(now) {
			return true
		}
		for i := range prev {
			v, _ := strconv.ParseFloat(prev[i], 64)
			w, _ := strconv.ParseFloat(now[i], 64)
			if quoteJump(v, w) {
				return true
			}
		}
	}
	return false
}
func quoteJump(v, w float64) bool { return v > 1 && math.Abs(w-v)+1e-9 >= .08*v }

// The same evidence lines exist in legacy and current editions. Ignore ordering,
// unconfirmed projections, fixture-independent headlines and paraphrased notes.
func availability(facts string) []string {
	var out []string
	for _, line := range strings.Split(facts, "\n") {
		if strings.HasPrefix(line, "主队本场确认首发") || strings.HasPrefix(line, "客队本场确认首发") {
			out = append(out, line)
		} else if strings.HasPrefix(line, "主队伤停 ") || strings.HasPrefix(line, "客队伤停 ") {
			if name, _, confirmed := strings.Cut(line, " 本场缺阵"); confirmed {
				out = append(out, name+" 本场缺阵")
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func knownNews(items []providers.LiveIntelHighlight, item providers.LiveIntelHighlight) bool {
	return slices.ContainsFunc(items, func(old providers.LiveIntelHighlight) bool {
		return old.Title == item.Title && old.Excerpt == item.Excerpt
	})
}

func (c columnContext) urgentSince(old columnContext) bool {
	if marketJump(old, c) || !slices.Equal(availability(old.Facts), availability(c.Facts)) {
		return true
	}
	for _, item := range c.Evidence {
		if item.AvailabilityUpdate() && !knownNews(old.Evidence, item) {
			return true
		}
	}
	return false
}

func (c columnContext) reviewDue(old columnContext, now time.Time) bool {
	if old.At == 0 || c.urgentSince(old) {
		return true
	}
	if now.Sub(time.UnixMilli(old.At)) < time.Hour {
		return false
	}
	return c.newFacts(old)
}

func (c columnContext) newFacts(old columnContext) bool {
	for _, item := range c.Evidence {
		if !knownNews(old.Evidence, item) {
			return true
		}
	}
	return c.Probabilities != old.Probabilities || !reflect.DeepEqual(old.SP, c.SP) || c.RQQuote != old.RQQuote ||
		footballFacts(c.Facts) != footballFacts(old.Facts)
}

func footballFacts(s string) string {
	_, details, _ := strings.Cut(s, "对位与反证材料：")
	return details
}
