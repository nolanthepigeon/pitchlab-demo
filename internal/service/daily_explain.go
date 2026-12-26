package service

import (
	"fmt"
	"math"
	"pitchlab/internal/quant"
	"strings"
)

// A narrative always carries its own example. Neither the unrestricted research
// winner nor a different profile is a fallback for an actionable runner-up.
func limitReason(p *quant.DailyPlan, l quant.RiskLimit) string {
	var reasons []string
	for _, pair := range []struct {
		name   string
		actual float64
		cap    *float64
	}{
		{"亏损", p.Loss, l.MaxLossRate}, {"没有回款", p.FullLoss, l.MaxFullLoss},
	} {
		if pair.cap != nil && pair.actual > *pair.cap {
			actual, cap := fmt.Sprintf("%.2f", 100*pair.actual), fmt.Sprintf("%.2f", 100**pair.cap)
			if actual == cap {
				reasons = append(reasons, pair.name+"的概率略高于原设上限 "+cap+"%")
			} else {
				reasons = append(reasons, fmt.Sprintf("%s的概率 %s%%，超过原设上限 %s%%", pair.name, actual, cap))
			}
		}
	}
	return strings.Join(reasons, "。")
}

func missedAccount(p *quant.DailyPlan) string {
	if p == nil {
		return ""
	}
	if len(p.Legs) == 2 && p.Legs[0].M == p.Legs[1].M && p.Legs[0].Play == p.Legs[1].Play {
		return "两项各投 2 元，" + splitReturns(p) + "，两项都未中亏 4 元。"
	}
	if len(p.Passes) == 1 && p.Passes[0] != "single" {
		return fmt.Sprintf("任何一场未中，整单亏 %.2f 元。", p.Stake)
	}
	if len(p.Legs) == 1 {
		return fmt.Sprintf("投入 %.2f 元，命中净赚 %.2f 元，未中亏 %.2f 元。", p.Stake, p.MaxPrize-p.Stake, p.Stake)
	}
	for _, o := range p.Outcomes {
		if o.Prize > 0 && o.Prize < p.Stake && o.Prob > 0 {
			return fmt.Sprintf("投入 %.2f 元，部分命中回款 %.2f 元时仍亏 %.2f 元。", p.Stake, o.Prize, p.Stake-o.Prize)
		}
	}
	return fmt.Sprintf("投入 %.2f 元，最多亏 %.2f 元。", p.Stake, p.MaxLoss)
}

func (s *dailySelector) explain(i int, plan *quant.DailyPlan, fixtures map[int]MatchRecord, waiting map[int]map[string]string, funds DailyFunds) (DailyTier, *quant.DailyPlan) {
	tier := DailyTier{Limit: s.limits[i]}
	result := func(status, reason string, example *quant.DailyPlan) (DailyTier, *quant.DailyPlan) {
		tier.Status = status
		tier.Reason = reason
		return tier, example
	}
	if plan != nil {
		return result("recommend", dailyBasis(dailyRiskLevels[i])+"。", plan)
	}
	// A blocked plan passed the system's own preferences. Candidates that
	// failed them do not become examples of restrictions on the account.
	if p := s.reserved.first(i); p != nil {
		why := choiceNames(p, fixtures) + " 已保存在清单，继续按原价跟踪。"
		if old := s.existing(p.Legs, p.Passes); old != nil {
			for _, a := range old.Legs {
				for _, b := range p.Legs {
					if a.M == b.M && a.Play == b.Play && a.Opt == b.Opt && a.SP != b.SP {
						why += fmt.Sprintf("%s %s 保存时 %.2f，当前 %.2f。", fixtures[a.M].No, dailyChoiceLabel(a), a.SP, b.SP)
					}
				}
			}
		}
		return result("held", why, p)
	}
	if p := s.blocked.first(i); p != nil {
		return result("risk", choiceNames(p, fixtures)+" 的"+limitReason(p, tier.Limit)+"。报价变化后再评估。", p)
	}
	var wait string
	pending := s.awaiting.first(i)
	if pending != nil {
		for _, l := range pending.Legs {
			if who := waiting[l.M][l.Play]; who != "" {
				wait = fmt.Sprintf("%s 出场待定，首发确认后重看%s。", who, dailyChoiceLabel(l))
				break
			}
		}
	}
	if p := s.declined.first(i); p != nil {
		why := fmt.Sprintf("%s 亏损概率 %.1f%%。", choiceNames(p, fixtures), 100*p.Loss)
		switch i {
		case 0:
			why += "亏损的机会不低于持平和盈利的机会之和。"
		case 1:
			why += fmt.Sprintf("每投入 1 元，平均有 %.2f 元本金无法收回。", p.Loss*p.AvgLoss/p.Stake)
		case 2:
			why += "较高的回款集中在少数结果上，失手的代价偏大。"
		}
		if wait != "" {
			return result("lineup", wait+why, p)
		}
		return result("empty", why+"等报价变化再评估。", p)
	}
	if wait != "" {
		return result("lineup", wait, pending)
	}
	if p := s.tied.first(i); p != nil {
		return result("empty", choiceNames(p, fixtures)+" 涉及并列方向，当前组合没有同时覆盖。等报价拉开差距再看。", p)
	}
	if p := s.limited.first(i); p != nil {
		for _, l := range p.Legs {
			if funds.Exposure[l.M]+p.Stake > funds.Cap {
				return result("held", fmt.Sprintf("%s 已有 %.2f 元待结，剩余可用额度 %.2f 元，低于这组方案所需的 %.2f 元。", fixtures[l.M].No, funds.Exposure[l.M], max(0, funds.Cap-funds.Exposure[l.M]), p.Stake), p)
			}
		}
	}
	if p := s.unaffordable.first(i); p != nil {
		return result("budget", fmt.Sprintf("本轮可用 %.2f 元，%s 需要 %.2f 元。", funds.Remaining, choiceNames(p, fixtures), p.Stake), p)
	}
	return result("restricted", "暂时没有能独立执行的方案，等资格或报价更新。", nil)
}

func decisionTradeoff(p, q *quant.DailyPlan, fixtures map[int]MatchRecord, i int) string {
	msg := fmt.Sprintf("可行备选 %s，投入 %.2f 元，净赚概率 %.1f%%，亏损概率 %.1f%%。", choiceNames(q, fixtures), q.Stake, 100*q.Profit, 100*q.Loss)
	if math.Round(p.Loss*1000) != math.Round(q.Loss*1000) {
		label := "低"
		if p.Loss > q.Loss {
			label = "高"
		}
		msg += fmt.Sprintf("主选的亏损概率%s %.1f 个百分点。", label, math.Abs(p.Loss-q.Loss)*100)
	}
	if p.AvgGain > 0 && q.AvgGain > 0 {
		msg += fmt.Sprintf("若整单盈利，每投入 1 元，主选平均赚 %.2f 元，备选 %.2f 元。", p.AvgGain/p.Stake, q.AvgGain/q.Stake)
	}
	return msg
}

// Explain an omitted score on the original board. This is a fixed-ticket
// counterfactual, not a second recommendation or a change in team opinion.
func structureCost(p *quant.DailyPlan, markets []quant.DailyMarket, models map[int]quant.MatchModel, fixtures map[int]MatchRecord) string {
	if len(p.Legs) < 2 {
		return ""
	}
	a, b := p.Legs[0], p.Legs[1]
	if a.M != b.M {
		if len(p.Passes) != 1 {
			return ""
		}
		l := p.Legs[len(p.Legs)-1]
		return fmt.Sprintf("加上%s的%s后，整单需全部命中。单看这一项，未中的概率为 %.1f%%，届时整单没有回款。", fixtures[l.M].No, dailyChoiceLabel(l), 100*(1-quant.DailyLegProbability(models[l.M], l)))
	}
	if a.Play != "ttg" || b.Play != "ttg" || b.Opt <= a.Opt+1 {
		return ""
	}
	var lines []string
	for _, m := range markets {
		if m.M != a.M || !m.Single["ttg"] {
			continue
		}
		for _, mid := range m.Legs {
			if mid.Play != "ttg" || mid.Opt <= a.Opt || mid.Opt >= b.Opt {
				continue
			}
			// Preserve the lower pick, price the upper substitution with the same notes.
			alt := quant.EvaluateDaily([]quant.Leg{a, mid}, p.Passes, p.Mult, models)
			if !alt.Known || alt.Stake != p.Stake {
				continue
			}
			lines = append(lines, fmt.Sprintf("同额试算，保留 %d 球，把%s换成 %d 球，整单净赚概率从 %.1f%% 变为 %.1f%%，该注命中时整单净额从 %+.2f 元变为 %+.2f 元。", a.Opt, dailyChoiceLabel(b), mid.Opt, 100*p.Profit, 100*alt.Profit, quant.FixedPrize(2, b.SP)-p.Stake, quant.FixedPrize(2, mid.SP)-alt.Stake))
		}
	}
	return strings.Join(lines, "")
}
